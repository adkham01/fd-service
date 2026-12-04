package handler_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/adkham01/goals-hub/internal/auth"
	"github.com/adkham01/goals-hub/internal/handler"
	"github.com/adkham01/goals-hub/internal/view"
	"github.com/adkham01/goals-hub/web"
)

func TestSecurityHeaders(t *testing.T) {
	e := seeded(t)
	for _, path := range []string{"/", "/users/ada", "/nope", "/healthz", "/static/css/style.css"} {
		res := e.get(path)
		for key, want := range map[string]string{
			"X-Content-Type-Options": "nosniff",
			"X-Frame-Options":        "DENY",
			"Referrer-Policy":        "strict-origin-when-cross-origin",
		} {
			if got := res.Header.Get(key); got != want {
				t.Errorf("GET %s: %s = %q, want %q", path, key, got, want)
			}
		}
		if got := res.Header.Get("Strict-Transport-Security"); got != "" {
			t.Errorf("GET %s: HSTS sent over plain http: %q", path, got)
		}
	}
}

func TestStrictTransportSecurityOnlyWhenSecure(t *testing.T) {
	e := newEnv(t, func(d *handler.Deps) { d.Secure = true })

	if got := e.get("/").Header.Get("Strict-Transport-Security"); !strings.Contains(got, "max-age=") {
		t.Errorf("Strict-Transport-Security = %q, want a max-age", got)
	}
}

func TestEveryRequestGetsItsOwnRequestID(t *testing.T) {
	e := seeded(t)

	a := e.get("/").Header.Get("X-Request-Id")
	b := e.get("/").Header.Get("X-Request-Id")

	if a == "" || b == "" || a == b {
		t.Errorf("request IDs %q and %q should be set and different", a, b)
	}
}

func TestRequestsAreLoggedExceptHealthChecks(t *testing.T) {
	e := seeded(t)

	e.get("/users/ada").wantStatus(t, http.StatusOK)
	e.get("/healthz").wantStatus(t, http.StatusOK)

	logs := e.logs.String()
	if !strings.Contains(logs, "path=/users/ada") || !strings.Contains(logs, "status=200") {
		t.Errorf("the request was not logged:\n%s", logs)
	}
	if strings.Contains(logs, "path=/healthz") {
		t.Errorf("health checks should not fill the log:\n%s", logs)
	}
}

func TestCrossSitePostsAreBlocked(t *testing.T) {
	tests := []struct {
		name       string
		headers    map[string]string
		wantStatus int
	}{
		{"fetch metadata says cross-site", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"fetch metadata says same-site", map[string]string{"Sec-Fetch-Site": "same-site"}, http.StatusForbidden},
		{"an old browser with a foreign Origin", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"same-origin fetch metadata", map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusSeeOther},
		{"user-initiated navigation", map[string]string{"Sec-Fetch-Site": "none"}, http.StatusSeeOther},
		{"the site's own Origin behind a proxy", map[string]string{"Origin": testOrigin}, http.StatusSeeOther},
		{"a command-line client without headers", nil, http.StatusSeeOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := seeded(t)
			opts := []option{e.as("ada@example.com")}
			for k, v := range tt.headers {
				opts = append(opts, header(k, v))
			}

			res := e.post("/aspiration-update", form("content", "from a test"), opts...).wantStatus(t, tt.wantStatus)

			created := e.store.updates[len(e.store.updates)-1].Content == "from a test"
			if (tt.wantStatus == http.StatusSeeOther) != created {
				t.Errorf("update created = %v, want %v", created, tt.wantStatus == http.StatusSeeOther)
			}
			if tt.wantStatus == http.StatusForbidden {
				res.wantBody(t, "another site")
			}
		})
	}
}

func TestCrossSiteGetsAreAllowed(t *testing.T) {
	e := seeded(t)
	// Links from other sites must keep working; only changes of data are protected.
	e.get("/users/ada", header("Sec-Fetch-Site", "cross-site")).wantStatus(t, http.StatusOK)
}

func TestHugeRequestBodiesAreRefused(t *testing.T) {
	e := seeded(t)
	huge := strings.Repeat("x", 2<<20)

	res := e.post("/aspiration-update", form("content", huge), e.as("ada@example.com"))

	if res.Code == http.StatusSeeOther {
		t.Error("a 2 MiB update was accepted")
	}
	for _, row := range e.store.updates {
		if len(row.Content) > 10000 {
			t.Error("the oversized update was stored")
		}
	}
}

func TestNewRejectsAnInvalidTrustedOrigin(t *testing.T) {
	views, err := view.New(web.FS)
	if err != nil {
		t.Fatal(err)
	}

	_, err = handler.New(handler.Deps{
		Store:    newFakeStore(),
		Sessions: auth.NewSessions(testSecret, false),
		Provider: &fakeProvider{},
		Views:    views,
		Origin:   "not a url",
	})

	if err == nil {
		t.Error("handler.New accepted an invalid trusted origin")
	}
}

func TestContentSecurityPolicyAllowsOnlyTheSitesOwnScripts(t *testing.T) {
	e := seeded(t)

	csp := e.get("/").Header.Get("Content-Security-Policy")

	for _, want := range []string{"default-src 'self'", "object-src 'none'", "frame-ancestors 'none'", "form-action 'self'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("Content-Security-Policy %q is missing %q", csp, want)
		}
	}
	if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
		t.Errorf("the policy allows inline code: %q", csp)
	}
}

// The policy only works if no page contains inline scripts, inline styles or event handlers.
func TestPagesHaveNoInlineScriptsOrStyles(t *testing.T) {
	e := seeded(t)
	e.store.addComment(1, 2, nil, "hi")
	grace := e.as("grace@example.com")
	for _, path := range []string{"/", "/browse", "/users/ada", "/update/1", "/profile", "/profile/edit", "/aspiration-update/edit/2", "/terms", "/privacy", "/community-guidelines", "/nope"} {
		body := e.get(path, grace).Body
		for _, bad := range []string{"<script>", " style=", " onclick=", " onsubmit=", "javascript:"} {
			if strings.Contains(body, bad) {
				t.Errorf("GET %s contains %q, which the Content-Security-Policy blocks", path, bad)
			}
		}
		if !strings.Contains(body, "/static/css/style.css?v=") {
			t.Errorf("GET %s does not link the versioned stylesheet", path)
		}
	}
}
