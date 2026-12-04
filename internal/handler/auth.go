package handler

import (
	"errors"
	"net/http"

	"github.com/adkham01/goals-hub/internal/auth"
)

// googleLogin sends the visitor to Google. The random state it creates must come back unchanged.
func (s *server) googleLogin(w http.ResponseWriter, r *http.Request) {
	state, err := s.Sessions.StartOAuth(w, r)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, s.Provider.AuthCodeURL(state), http.StatusTemporaryRedirect)
}

// googleCallback finishes the sign-in: it checks the state, asks Google who the visitor is,
// creates the account on the first visit and starts the session.
func (s *server) googleCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("error") != "" {
		s.fail(w, r, http.StatusBadRequest, "Google sign-in was cancelled or denied.")
		return
	}
	if !s.Sessions.VerifyOAuth(r, q.Get("state")) {
		s.fail(w, r, http.StatusBadRequest, "Your sign-in link has expired. Please try signing in again.")
		return
	}
	code := q.Get("code")
	if code == "" {
		s.fail(w, r, http.StatusBadRequest, "Google didn't send a sign-in code. Please try again.")
		return
	}

	identity, err := s.Provider.Exchange(r.Context(), code)
	switch {
	case errors.Is(err, auth.ErrUnverifiedEmail):
		s.fail(w, r, http.StatusForbidden, "The email address of your Google account isn't verified.")
		return
	case err != nil:
		s.logger(r).Error("google sign-in failed", "err", err)
		s.fail(w, r, http.StatusBadGateway, "We couldn't complete the sign-in with Google. Please try again.")
		return
	}

	user, created, err := s.Store.SignIn(r.Context(), identity.Email, identity.Picture)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := s.Sessions.SignIn(w, r, user.Email); err != nil {
		s.serverError(w, r, err)
		return
	}

	// New accounts start with a random username, so send them to pick their own.
	dest := "/profile"
	if created {
		dest = "/profile/edit"
	}
	http.Redirect(w, r, dest, http.StatusFound)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.Sessions.SignOut(w, r); err != nil {
		s.logger(r).Error("sign out", "err", err)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
