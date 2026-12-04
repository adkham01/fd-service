package handler_test

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/adkham01/goals-hub/internal/auth"
)

// startLogin plays the first half of the sign-in: it returns the state that was sent to the
// provider and the cookies the browser has to send back.
func startLogin(t *testing.T, e *env) (state string, cookies []*http.Cookie) {
	t.Helper()
	res := e.get("/auth/google/login").wantStatus(t, http.StatusTemporaryRedirect)
	loc, err := url.Parse(res.Header.Get("Location"))
	if err != nil {
		t.Fatalf("bad Location: %v", err)
	}
	if loc.Host != "accounts.example" {
		t.Fatalf("redirected to %q, want the provider", loc.Host)
	}
	state = loc.Query().Get("state")
	if state == "" {
		t.Fatal("the redirect to the provider has no state")
	}
	return state, res.cookies()
}

func callback(e *env, state, code string, cookies []*http.Cookie) response {
	q := url.Values{}
	if state != "" {
		q.Set("state", state)
	}
	if code != "" {
		q.Set("code", code)
	}
	return e.get("/auth/google/callback?"+q.Encode(), withCookies(cookies))
}

func TestLoginSendsTheVisitorToTheProviderWithAFreshState(t *testing.T) {
	e := newEnv(t)

	s1, c1 := startLogin(t, e)
	s2, _ := startLogin(t, e)

	if s1 == s2 {
		t.Error("two sign-ins used the same state")
	}
	if len(c1) == 0 || !c1[0].HttpOnly {
		t.Errorf("the state must be kept in an HttpOnly cookie, got %+v", c1)
	}
}

func TestCallbackSignsInAnExistingUser(t *testing.T) {
	e := seeded(t)
	e.provider.identity = auth.Identity{Email: "ada@example.com", Name: "Ada", Picture: "https://img.example/ada.png"}
	state, cookies := startLogin(t, e)

	res := callback(e, state, "the-code", cookies).wantRedirect(t, http.StatusFound, "/profile")

	if e.provider.gotCode != "the-code" {
		t.Errorf("the provider got code %q, want the-code", e.provider.gotCode)
	}
	if got := e.store.users[0].ProfileImageURL; got != "https://img.example/ada.png" {
		t.Errorf("profile picture = %q, want it refreshed", got)
	}
	// The cookie from the callback opens the signed-in pages.
	e.get("/profile", withCookies(res.cookies())).wantStatus(t, http.StatusOK).wantBody(t, "@ada", "Edit profile")
}

func TestCallbackCreatesAnAccountForANewUserAndAsksThemToPickAUsername(t *testing.T) {
	e := seeded(t)
	e.provider.identity = auth.Identity{Email: "new@example.com", Picture: "https://img.example/new.png"}
	state, cookies := startLogin(t, e)

	res := callback(e, state, "code", cookies).wantRedirect(t, http.StatusFound, "/profile/edit")

	if got := len(e.store.users); got != 3 {
		t.Fatalf("users = %d, want 3", got)
	}
	e.get("/profile/edit", withCookies(res.cookies())).wantStatus(t, http.StatusOK)
}

func TestCallbackRejectsBadRequests(t *testing.T) {
	e := seeded(t)
	state, cookies := startLogin(t, e)

	tests := []struct {
		name       string
		url        string
		cookies    []*http.Cookie
		wantStatus int
		wantBody   string
	}{
		{"a state that doesn't match", "/auth/google/callback?state=forged&code=c", cookies, 400, "expired"},
		{"no state", "/auth/google/callback?code=c", cookies, 400, "expired"},
		{"no cookie at all", "/auth/google/callback?state=" + state + "&code=c", nil, 400, "expired"},
		{"no code", "/auth/google/callback?state=" + state, cookies, 400, "code"},
		{"the user denied access", "/auth/google/callback?error=access_denied", cookies, 400, "cancelled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := e.get(tt.url, withCookies(tt.cookies)).wantStatus(t, tt.wantStatus).wantBody(t, tt.wantBody)
			if len(res.cookies()) != 0 {
				t.Errorf("a failed sign-in must not set a cookie: %+v", res.cookies())
			}
		})
	}
	if e.provider.gotCode != "" {
		t.Errorf("the provider was asked to exchange a code (%q) although the state was wrong", e.provider.gotCode)
	}
	e.get("/profile").wantStatus(t, http.StatusSeeOther)
}

func TestCallbackHandlesProviderFailures(t *testing.T) {
	tests := []struct {
		name       string
		providerEr error
		storeErr   error
		wantStatus int
		wantBody   string
		wantLeakNo string
	}{
		{"the provider fails", errors.New("dial tcp: lookup oauth2.googleapis.com: no such host"), nil, http.StatusBadGateway, "try again", "googleapis"},
		{"the email isn't verified", auth.ErrUnverifiedEmail, nil, http.StatusForbidden, "Google account isn&#39;t verified", ""},
		{"the database fails", nil, errors.New(`pq: relation "users" does not exist`), http.StatusInternalServerError, "Something went wrong", "relation"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := seeded(t)
			e.provider.identity = auth.Identity{Email: "ada@example.com"}
			e.provider.err = tt.providerEr
			if tt.storeErr != nil {
				e.store.err, e.store.failMethod = tt.storeErr, "SignIn"
			}
			state, cookies := startLogin(t, e)

			res := callback(e, state, "code", cookies).wantStatus(t, tt.wantStatus).wantBody(t, tt.wantBody)
			if tt.wantLeakNo != "" {
				res.wantNoBody(t, tt.wantLeakNo)
			}
			for _, c := range res.cookies() {
				if c.Name == "goals_session" && c.MaxAge > 0 && e.sessions.Email(requestWithCookie(c)) != "" {
					t.Error("a failed sign-in must not start a session")
				}
			}
		})
	}
}

func requestWithCookie(c *http.Cookie) *http.Request {
	r, _ := http.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(c)
	return r
}

func TestACallbackCannotBeReplayed(t *testing.T) {
	e := seeded(t)
	e.provider.identity = auth.Identity{Email: "ada@example.com"}
	state, cookies := startLogin(t, e)
	first := callback(e, state, "code", cookies).wantStatus(t, http.StatusFound)

	// The browser now holds the signed-in cookie. Replaying the callback URL with it must fail.
	callback(e, state, "code", first.cookies()).wantStatus(t, http.StatusBadRequest)
}

func TestLogout(t *testing.T) {
	e := seeded(t)

	res := e.post("/auth/logout", nil, e.as("ada@example.com")).wantRedirect(t, http.StatusSeeOther, "/")

	var cleared bool
	for _, c := range res.cookies() {
		if c.Name == "goals_session" && c.MaxAge < 0 {
			cleared = true
			e.get("/profile", withCookies(res.cookies())).wantRedirect(t, http.StatusSeeOther, "/")
		}
	}
	if !cleared {
		t.Errorf("logout did not clear the session cookie: %+v", res.cookies())
	}

	// Signing out when nobody is signed in is harmless.
	e.post("/auth/logout", nil).wantRedirect(t, http.StatusSeeOther, "/")
	// And it must be a POST, so another site can't sign you out with a link.
	e.get("/auth/logout", e.as("ada@example.com")).wantStatus(t, http.StatusMethodNotAllowed)
}

func TestSignedOutRequestsToProtectedPagesAreRedirected(t *testing.T) {
	e := seeded(t)
	protected := []struct{ method, path string }{
		{"GET", "/profile"}, {"GET", "/profile/edit"}, {"POST", "/profile/edit"},
		{"POST", "/aspiration-update"}, {"GET", "/aspiration-update/edit/1"}, {"POST", "/aspiration-update/edit/1"},
		{"POST", "/aspiration-update/delete/1"}, {"POST", "/like"}, {"POST", "/unlike"},
		{"POST", "/follow"}, {"POST", "/unfollow"}, {"POST", "/comment/add"},
		{"POST", "/admin/ban-user"}, {"POST", "/admin/unban-user"},
	}
	for _, p := range protected {
		t.Run(p.method+" "+p.path, func(t *testing.T) {
			e.do(p.method, p.path, strings.NewReader(""), header("Content-Type", "application/x-www-form-urlencoded")).
				wantRedirect(t, http.StatusSeeOther, "/")
			// JavaScript callers get a status code they can act on instead of a redirect.
			e.do(p.method, p.path, strings.NewReader(""),
				header("Content-Type", "application/x-www-form-urlencoded"), header("Accept", "application/json")).
				wantStatus(t, http.StatusUnauthorized).wantBody(t, "sign in required")
		})
	}
}

func TestACookieForADeletedAccountIsTreatedAsSignedOutAndCleared(t *testing.T) {
	e := seeded(t)

	res := e.get("/profile", e.as("ghost@example.com")).wantRedirect(t, http.StatusSeeOther, "/")

	if cs := res.cookies(); len(cs) == 0 || cs[0].MaxAge >= 0 {
		t.Errorf("the stale cookie should be cleared: %+v", cs)
	}
}

func TestBannedUsersAreLockedOutOfSignedInPages(t *testing.T) {
	e := seeded(t)
	e.store.addUser("spammer", banned)

	e.get("/profile", e.as("spammer@example.com")).wantStatus(t, http.StatusForbidden).wantBody(t, "suspended")
	e.post("/aspiration-update", form("content", "hello"), e.as("spammer@example.com")).wantStatus(t, http.StatusForbidden)
	// Public pages treat them as signed out.
	e.get("/", e.as("spammer@example.com")).wantStatus(t, http.StatusOK).wantBody(t, "Sign in with Google")
}

func TestATamperedCookieIsTreatedAsSignedOut(t *testing.T) {
	e := seeded(t)
	e.get("/profile", header("Cookie", "goals_session=not-a-real-session")).wantRedirect(t, http.StatusSeeOther, "/")
}
