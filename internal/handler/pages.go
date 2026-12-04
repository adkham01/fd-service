package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/adkham01/goals-hub/internal/model"
)

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	viewer, signedIn := s.viewer(r)
	users, err := s.Store.RecentUsers(r.Context(), homeUsers)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	updates, err := s.Store.RecentUpdates(r.Context(), viewer.ID, homeUpdates)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "home", homeView{Base: newBase("", viewer, signedIn), Users: users, Updates: updates})
}

func (s *server) browse(w http.ResponseWriter, r *http.Request) {
	viewer, signedIn := s.viewer(r)
	users, err := s.Store.RecentUsers(r.Context(), browseUsers)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	updates, err := s.Store.RecentUpdates(r.Context(), viewer.ID, browseUpdates)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "browse", browseView{Base: newBase("Community", viewer, signedIn), Users: users, Updates: updates})
}

// profile shows the signed-in user's own profile.
func (s *server) profile(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r)
	if user.Username == "" {
		http.Redirect(w, r, "/profile/edit", http.StatusSeeOther)
		return
	}
	pv, err := s.loadProfile(r, newBase(user.Name(), user, true), user, user.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	pv.IsOwn = true
	s.render(w, r, http.StatusOK, "profile", pv)
}

// publicProfile shows anyone's profile. Banned users are visible to administrators only.
func (s *server) publicProfile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	target, err := s.Store.UserByUsername(ctx, strings.ToLower(r.PathValue("username")))
	if errors.Is(err, model.ErrNotFound) {
		s.notFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	viewer, signedIn := s.viewer(r)
	isAdmin := false
	if signedIn {
		if isAdmin, err = s.Store.IsAdmin(ctx, viewer.Email); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	if target.IsBanned && !isAdmin {
		s.fail(w, r, http.StatusForbidden, "This profile isn't available.")
		return
	}

	pv, err := s.loadProfile(r, newBase(target.Name()+" (@"+target.Username+")", viewer, signedIn), target, viewer.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	pv.IsOwn = signedIn && viewer.ID == target.ID
	pv.IsAdmin = isAdmin
	s.render(w, r, http.StatusOK, "public_profile", pv)
}

// loadProfile loads what a profile page shows: one page of updates and the follower information.
func (s *server) loadProfile(r *http.Request, base Base, target model.User, viewerID int) (profileView, error) {
	ctx := r.Context()
	total, err := s.Store.CountUserUpdates(ctx, target.ID)
	if err != nil {
		return profileView{}, err
	}
	pager := model.NewPager(model.ParsePage(r.URL.Query().Get("page")), profilePageSize, total)
	updates, err := s.Store.UserUpdates(ctx, viewerID, target.ID, pager.PerPage, pager.Offset())
	if err != nil {
		return profileView{}, err
	}
	follow, err := s.Store.FollowInfo(ctx, viewerID, target.ID)
	if err != nil {
		return profileView{}, err
	}
	return profileView{Base: base, Profile: target, Updates: updates, Pager: pager, Follow: follow}, nil
}

// permalink shows one update with its comments.
func (s *server) permalink(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		s.notFound(w, r)
		return
	}
	viewer, signedIn := s.viewer(r)
	update, err := s.Store.Update(r.Context(), viewer.ID, id)
	if errors.Is(err, model.ErrNotFound) {
		s.notFound(w, r)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if update.AuthorBanned {
		s.fail(w, r, http.StatusForbidden, "This update isn't available.")
		return
	}

	flat, err := s.Store.Comments(r.Context(), id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	roots := model.BuildCommentTree(flat)
	nodes := make([]CommentNode, len(roots))
	for i, c := range roots {
		nodes[i] = CommentNode{UpdateID: id, CanReply: signedIn, Comment: c}
	}
	s.render(w, r, http.StatusOK, "update", updateView{
		Base:          newBase("Update by "+update.Name(), viewer, signedIn),
		Update:        update,
		Comments:      nodes,
		TotalComments: model.CountComments(roots),
	})
}

// staticPage serves a page that has no data of its own, such as the terms of use.
func (s *server) staticPage(name, title string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		viewer, signedIn := s.viewer(r)
		s.render(w, r, http.StatusOK, name, pageView{Base: newBase(title, viewer, signedIn)})
	}
}

// healthz is the load balancer's health check. It answers 200 only if the database does.
func (s *server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.Store.Ping(ctx); err != nil {
		s.logger(r).Error("health check failed", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
