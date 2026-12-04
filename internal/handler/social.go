package handler

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/adkham01/goals-hub/internal/model"
)

// The like and follow endpoints are called by the page's JavaScript, so they answer in JSON.

func (s *server) like(w http.ResponseWriter, r *http.Request)   { s.cheer(w, r, true) }
func (s *server) unlike(w http.ResponseWriter, r *http.Request) { s.cheer(w, r, false) }

func (s *server) cheer(w http.ResponseWriter, r *http.Request, liked bool) {
	user, _ := userFrom(r)
	id, ok := parseID(r.FormValue("update_id"))
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "missing or invalid update_id")
		return
	}

	var (
		count int
		err   error
	)
	if liked {
		count, err = s.Store.Like(r.Context(), user.ID, id)
	} else {
		count, err = s.Store.Unlike(r.Context(), user.ID, id)
	}
	switch {
	case errors.Is(err, model.ErrNotFound):
		writeJSONError(w, http.StatusNotFound, "update not found")
	case errors.Is(err, model.ErrOwnUpdate):
		writeJSONError(w, http.StatusBadRequest, "you can't cheer your own update")
	case err != nil:
		s.logger(r).Error("cheer", "err", err)
		writeJSONError(w, http.StatusInternalServerError, "something went wrong")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"liked": liked, "count": count})
	}
}

func (s *server) follow(w http.ResponseWriter, r *http.Request)   { s.followAction(w, r, true) }
func (s *server) unfollow(w http.ResponseWriter, r *http.Request) { s.followAction(w, r, false) }

func (s *server) followAction(w http.ResponseWriter, r *http.Request, following bool) {
	user, _ := userFrom(r)
	username := r.FormValue("username")
	if username == "" {
		writeJSONError(w, http.StatusBadRequest, "missing username")
		return
	}

	var (
		followers int
		err       error
	)
	if following {
		followers, err = s.Store.Follow(r.Context(), user.ID, username)
	} else {
		followers, err = s.Store.Unfollow(r.Context(), user.ID, username)
	}
	switch {
	case errors.Is(err, model.ErrNotFound):
		writeJSONError(w, http.StatusNotFound, "user not found")
	case errors.Is(err, model.ErrSelfFollow):
		writeJSONError(w, http.StatusBadRequest, "you can't follow yourself")
	case err != nil:
		s.logger(r).Error("follow", "err", err)
		writeJSONError(w, http.StatusInternalServerError, "something went wrong")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"following": following, "followers": followers})
	}
}

// addComment adds a comment to an update, or a reply when parent_id is set.
func (s *server) addComment(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r)
	updateID, ok := parseID(r.FormValue("update_id"))
	if !ok {
		s.fail(w, r, http.StatusBadRequest, "That comment isn't attached to an update.")
		return
	}
	content, problem := cleanContent(r.FormValue("content"))
	if problem != "" {
		s.fail(w, r, http.StatusBadRequest, problem)
		return
	}
	var parent *int
	if raw := r.FormValue("parent_id"); raw != "" {
		id, ok := parseID(raw)
		if !ok {
			s.fail(w, r, http.StatusBadRequest, "That reply isn't attached to a comment.")
			return
		}
		parent = &id
	}

	switch err := s.Store.AddComment(r.Context(), updateID, user.ID, parent, content); {
	case errors.Is(err, model.ErrNotFound):
		s.fail(w, r, http.StatusNotFound, "That update or comment no longer exists.")
	case err != nil:
		s.serverError(w, r, err)
	default:
		http.Redirect(w, r, fmt.Sprintf("/update/%d#comments", updateID), http.StatusSeeOther)
	}
}
