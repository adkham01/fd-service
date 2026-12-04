package auth_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adkham01/goals-hub/internal/auth"
)

const secret = "a-session-secret-that-is-at-least-32-characters-long"

func signIn(t *testing.T, s *auth.Sessions, email string) []*http.Cookie {
	t.Helper()
	rec := httptest.NewRecorder()
	if err := s.SignIn(rec, httptest.NewRequest(http.MethodGet, "/", nil), email); err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	return rec.Result().Cookies()
}

func requestWith(cookies []*http.Cookie) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range cookies {
		r.AddCookie(c)
	}
	return r
}

func TestSignInThenEmail(t *testing.T) {
	s := auth.NewSessions(secret, false)

	cookies := signIn(t, s, "ada@example.com")

	if got := s.Email(requestWith(cookies)); got != "ada@example.com" {
		t.Errorf("Email() = %q, want ada@example.com", got)
	}
}

func TestEmailIsEmptyWithoutACookie(t *testing.T) {
	s := auth.NewSessions(secret, false)

	if got := s.Email(httptest.NewRequest(http.MethodGet, "/", nil)); got != "" {
		t.Errorf("Email() = %q, want empty", got)
	}
}

func TestEmailRejectsATamperedCookie(t *testing.T) {
	s := auth.NewSessions(secret, false)
	cookies := signIn(t, s, "ada@example.com")

	// Change one character in the middle of the value. (The last characters of a base64
	// string can be padding bits, which would not change the decoded bytes.)
	v := []byte(cookies[0].Value)
	mid := len(v) / 2
	if v[mid] == 'A' {
		v[mid] = 'Q'
	} else {
		v[mid] = 'A'
	}
	cookies[0].Value = string(v)

	if got := s.Email(requestWith(cookies)); got != "" {
		t.Errorf("Email() with a tampered cookie = %q, want empty", got)
	}
}

func TestEmailRejectsACookieFromAnotherSecret(t *testing.T) {
	other := auth.NewSessions("another-secret-that-is-also-at-least-32-chars", false)
	cookies := signIn(t, other, "mallory@example.com")

	s := auth.NewSessions(secret, false)
	if got := s.Email(requestWith(cookies)); got != "" {
		t.Errorf("Email() with a forged cookie = %q, want empty", got)
	}
}

func TestCookieCannotBeReadWithoutTheKey(t *testing.T) {
	s := auth.NewSessions(secret, false)
	cookies := signIn(t, s, "ada@example.com")

	if strings.Contains(cookies[0].Value, "ada") {
		t.Error("the cookie value contains the email in plain text; it should be encrypted")
	}
}

func TestSignOutClearsTheSession(t *testing.T) {
	s := auth.NewSessions(secret, false)
	cookies := signIn(t, s, "ada@example.com")

	rec := httptest.NewRecorder()
	if err := s.SignOut(rec, requestWith(cookies)); err != nil {
		t.Fatalf("SignOut: %v", err)
	}

	cleared := rec.Result().Cookies()
	if len(cleared) != 1 || cleared[0].MaxAge >= 0 {
		t.Fatalf("SignOut should send a cookie that expires immediately, got %+v", cleared)
	}
	if got := s.Email(requestWith(cleared)); got != "" {
		t.Errorf("Email() after sign-out = %q, want empty", got)
	}
}

func TestCookieAttributes(t *testing.T) {
	tests := []struct {
		name   string
		secure bool
	}{
		{"over http", false},
		{"over https", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := signIn(t, auth.NewSessions(secret, tt.secure), "ada@example.com")[0]

			if !c.HttpOnly {
				t.Error("cookie is readable from JavaScript; want HttpOnly")
			}
			if c.SameSite != http.SameSiteLaxMode {
				t.Errorf("SameSite = %v, want Lax", c.SameSite)
			}
			if c.Secure != tt.secure {
				t.Errorf("Secure = %v, want %v", c.Secure, tt.secure)
			}
			if c.Path != "/" {
				t.Errorf("Path = %q, want /", c.Path)
			}
			if c.MaxAge <= 0 {
				t.Errorf("MaxAge = %d, want a positive lifetime", c.MaxAge)
			}
		})
	}
}

func TestOAuthStateRoundTrip(t *testing.T) {
	s := auth.NewSessions(secret, false)

	rec := httptest.NewRecorder()
	state, err := s.StartOAuth(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		t.Fatalf("StartOAuth: %v", err)
	}
	if len(state) < 40 {
		t.Errorf("state %q is too short to be unguessable", state)
	}
	cookies := rec.Result().Cookies()

	if !s.VerifyOAuth(requestWith(cookies), state) {
		t.Error("VerifyOAuth rejected the state it just issued")
	}
	if s.VerifyOAuth(requestWith(cookies), state+"x") {
		t.Error("VerifyOAuth accepted a different state")
	}
	if s.VerifyOAuth(requestWith(cookies), "") {
		t.Error("VerifyOAuth accepted an empty state")
	}
}

func TestOAuthStatesAreDifferentEachTime(t *testing.T) {
	s := auth.NewSessions(secret, false)
	a, _ := s.StartOAuth(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	b, _ := s.StartOAuth(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if a == b {
		t.Errorf("two sign-ins got the same state %q", a)
	}
}

func TestVerifyOAuthFailsWithoutAStartedSignIn(t *testing.T) {
	s := auth.NewSessions(secret, false)

	if s.VerifyOAuth(httptest.NewRequest(http.MethodGet, "/", nil), "anything") {
		t.Error("VerifyOAuth accepted a state although no sign-in was started")
	}
	if s.VerifyOAuth(httptest.NewRequest(http.MethodGet, "/", nil), "") {
		t.Error("VerifyOAuth accepted an empty state with no sign-in started")
	}
}

func TestSignInForgetsThePendingOAuthState(t *testing.T) {
	s := auth.NewSessions(secret, false)
	rec := httptest.NewRecorder()
	state, _ := s.StartOAuth(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	rec2 := httptest.NewRecorder()
	if err := s.SignIn(rec2, requestWith(rec.Result().Cookies()), "ada@example.com"); err != nil {
		t.Fatalf("SignIn: %v", err)
	}

	if s.VerifyOAuth(requestWith(rec2.Result().Cookies()), state) {
		t.Error("the OAuth state is still valid after signing in, so it could be replayed")
	}
}
