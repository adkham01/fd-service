package handler

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/adkham01/goals-hub/internal/model"
)

// setBanned returns the handler that bans or unbans the user named by the user_id form field.
func (s *server) setBanned(banned bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		admin, _ := userFrom(r)
		id, ok := parseID(r.FormValue("user_id"))
		if !ok {
			s.fail(w, r, http.StatusBadRequest, "That isn't a valid user.")
			return
		}
		if id == admin.ID {
			s.fail(w, r, http.StatusBadRequest, "You can't change your own ban status.")
			return
		}

		username, err := s.Store.SetBanned(r.Context(), id, banned)
		switch {
		case errors.Is(err, model.ErrNotFound):
			s.notFound(w, r)
		case err != nil:
			s.serverError(w, r, err)
		default:
			http.Redirect(w, r, "/users/"+url.PathEscape(username), http.StatusSeeOther)
		}
	}
}
