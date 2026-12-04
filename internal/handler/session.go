package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/adkham01/goals-hub/internal/model"
)

// userFrom returns the signed-in user that requireUser put in the request context.
func userFrom(r *http.Request) (model.User, bool) {
	u, ok := r.Context().Value(ctxUser).(model.User)
	return u, ok
}

// viewer returns the signed-in user for pages that anyone can open. Visitors who aren't signed
// in, whose account no longer exists, or who are banned are treated as signed out.
func (s *server) viewer(r *http.Request) (model.User, bool) {
	if u, ok := userFrom(r); ok {
		return u, true
	}
	email := s.Sessions.Email(r)
	if email == "" {
		return model.User{}, false
	}
	u, err := s.Store.UserByEmail(r.Context(), email)
	switch {
	case err == nil && !u.IsBanned:
		return u, true
	case err != nil && !errors.Is(err, model.ErrNotFound):
		s.logger(r).Error("load signed-in user", "err", err)
	}
	return model.User{}, false
}

// requireUser runs next only for a signed-in user who isn't banned, and passes the user on in
// the request context. Everyone else is sent to the homepage, or gets a 401 when the request
// came from the page's JavaScript.
func (s *server) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := s.Sessions.Email(r)
		if email == "" {
			s.unauthenticated(w, r)
			return
		}
		u, err := s.Store.UserByEmail(r.Context(), email)
		switch {
		case errors.Is(err, model.ErrNotFound):
			// The account was deleted; forget the stale cookie.
			_ = s.Sessions.SignOut(w, r)
			s.unauthenticated(w, r)
			return
		case err != nil:
			s.serverError(w, r, err)
			return
		case u.IsBanned:
			s.fail(w, r, http.StatusForbidden, "Your account has been suspended.")
			return
		}
		next(w, r.WithContext(withUser(r.Context(), u)))
	}
}

// requireAdmin is requireUser plus a check that the user is an administrator.
func (s *server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.requireUser(func(w http.ResponseWriter, r *http.Request) {
		u, _ := userFrom(r)
		ok, err := s.Store.IsAdmin(r.Context(), u.Email)
		switch {
		case err != nil:
			s.serverError(w, r, err)
		case !ok:
			s.fail(w, r, http.StatusForbidden, "You don't have access to this page.")
		default:
			next(w, r)
		}
	})
}

func (s *server) unauthenticated(w http.ResponseWriter, r *http.Request) {
	if wantsJSON(r) {
		writeJSONError(w, http.StatusUnauthorized, "sign in required")
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json")
}
