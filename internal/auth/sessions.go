// Package auth handles Google sign-in and the cookie session that remembers who is signed in.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"

	"github.com/gorilla/sessions"
)

const (
	cookieName = "goals_session"
	keyEmail   = "email"
	keyState   = "oauth_state"
	maxAge     = 30 * 24 * 60 * 60 // 30 days, in seconds
)

// Sessions stores the signed-in user's email and the pending OAuth state in a cookie that is
// both signed and encrypted. Both keys are derived from one secret.
type Sessions struct {
	store *sessions.CookieStore
}

// NewSessions creates a session manager. Set secure when the site is served over HTTPS.
func NewSessions(secret string, secure bool) *Sessions {
	store := sessions.NewCookieStore(deriveKey(secret, "hash"), deriveKey(secret, "block"))
	store.Options = &sessions.Options{
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	}
	store.MaxAge(maxAge)
	return &Sessions{store: store}
}

// deriveKey returns a 32-byte key: an HMAC-SHA256 key, or an AES-256 key.
func deriveKey(secret, purpose string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("goals-hub/session/" + purpose))
	return mac.Sum(nil)
}

// get returns the request's session. A missing, tampered or expired cookie gives an empty one.
func (s *Sessions) get(r *http.Request) *sessions.Session {
	sess, _ := s.store.Get(r, cookieName)
	return sess
}

// Email returns the signed-in user's email, or "" if nobody is signed in.
func (s *Sessions) Email(r *http.Request) string {
	email, _ := s.get(r).Values[keyEmail].(string)
	return email
}

// SignIn remembers email as the signed-in user. It also drops any pending OAuth state.
func (s *Sessions) SignIn(w http.ResponseWriter, r *http.Request, email string) error {
	sess := s.get(r)
	sess.Values = map[any]any{keyEmail: email}
	return sess.Save(r, w)
}

// SignOut forgets the user and deletes the cookie.
func (s *Sessions) SignOut(w http.ResponseWriter, r *http.Request) error {
	sess := s.get(r)
	sess.Values = map[any]any{}
	sess.Options.MaxAge = -1
	return sess.Save(r, w)
}

// StartOAuth creates a random state value, stores it in the cookie and returns it.
// The OAuth callback must present the same value, which stops forged sign-in requests.
func (s *Sessions) StartOAuth(w http.ResponseWriter, r *http.Request) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	state := base64.RawURLEncoding.EncodeToString(buf)

	sess := s.get(r)
	sess.Values[keyState] = state
	if err := sess.Save(r, w); err != nil {
		return "", err
	}
	return state, nil
}

// VerifyOAuth reports whether got matches the state stored by StartOAuth.
func (s *Sessions) VerifyOAuth(r *http.Request, got string) bool {
	want, _ := s.get(r).Values[keyState].(string)
	return want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}
