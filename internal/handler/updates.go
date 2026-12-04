package handler

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/adkham01/goals-hub/internal/model"
)

// cleanContent trims the text of an update or comment and checks its length.
func cleanContent(raw string) (content, problem string) {
	content = strings.TrimSpace(raw)
	switch {
	case content == "":
		return "", "The text can't be empty."
	case utf8.RuneCountInString(content) > maxContentRunes:
		return "", "The text can be at most 2000 characters."
	}
	return content, ""
}

func (s *server) createUpdate(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r)
	content, problem := cleanContent(r.FormValue("content"))
	if problem != "" {
		s.fail(w, r, http.StatusBadRequest, problem)
		return
	}
	if err := s.Store.CreateUpdate(r.Context(), user.ID, content); err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/profile", http.StatusSeeOther)
}

func (s *server) editUpdateForm(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r)
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		s.notFound(w, r)
		return
	}
	content, err := s.Store.OwnedUpdateContent(r.Context(), id, user.ID)
	switch {
	case errors.Is(err, model.ErrNotFound):
		s.notFound(w, r)
	case err != nil:
		s.serverError(w, r, err)
	default:
		s.render(w, r, http.StatusOK, "edit_update", editUpdateView{Base: newBase("Edit update", user, true), ID: id, Content: content})
	}
}

func (s *server) editUpdateSave(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r)
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		s.notFound(w, r)
		return
	}
	content, problem := cleanContent(r.FormValue("content"))
	if problem != "" {
		s.fail(w, r, http.StatusBadRequest, problem)
		return
	}
	switch err := s.Store.EditUpdate(r.Context(), id, user.ID, content); {
	case errors.Is(err, model.ErrNotFound):
		s.notFound(w, r)
	case err != nil:
		s.serverError(w, r, err)
	default:
		http.Redirect(w, r, "/profile", http.StatusSeeOther)
	}
}

func (s *server) deleteUpdate(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r)
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		s.notFound(w, r)
		return
	}
	switch err := s.Store.DeleteUpdate(r.Context(), id, user.ID); {
	case errors.Is(err, model.ErrNotFound):
		s.notFound(w, r)
	case err != nil:
		s.serverError(w, r, err)
	default:
		http.Redirect(w, r, "/profile", http.StatusSeeOther)
	}
}
