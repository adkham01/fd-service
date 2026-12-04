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
	s.render(w, r, http.StatusOK, "home", homeView{UserLoggedIn: signedIn, RecentUsers: users, RecentUpdates: updates})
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
	s.render(w, r, http.StatusOK, "browse", browseView{UserLoggedIn: signedIn, Users: users, RecentUpdates: updates})
}

// profile shows the signed-in user's own profile.
func (s *server) profile(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r)
	if user.Username == "" {
		http.Redirect(w, r, "/profile/edit", http.StatusSeeOther)
		return
	}
	pv, err := s.profileView(r, user.ID, user)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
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

	pv, err := s.profileView(r, viewer.ID, target)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "public_profile", publicProfileView{
		ProfileView:  pv,
		IsOwnProfile: signedIn && viewer.ID == target.ID,
		IsLoggedIn:   signedIn,
		IsAdmin:      isAdmin,
		IsBanned:     target.IsBanned,
	})
}

// profileView loads what a profile page shows: one page of updates and the follower info.
func (s *server) profileView(r *http.Request, viewerID int, target model.User) (ProfileView, error) {
	ctx := r.Context()
	total, err := s.Store.CountUserUpdates(ctx, target.ID)
	if err != nil {
		return ProfileView{}, err
	}
	pager := model.NewPager(model.ParsePage(r.URL.Query().Get("page")), profilePageSize, total)
	updates, err := s.Store.UserUpdates(ctx, viewerID, target.ID, pager.PerPage, pager.Offset())
	if err != nil {
		return ProfileView{}, err
	}
	follow, err := s.Store.FollowInfo(ctx, viewerID, target.ID)
	if err != nil {
		return ProfileView{}, err
	}
	return ProfileView{
		User:            target,
		Updates:         updates,
		IsFollowing:     follow.IsFollowing,
		FollowerCount:   follow.Count,
		RecentFollowers: follow.Recent,
		CurrentPage:     pager.Page,
		TotalPages:      pager.TotalPages(),
		PreviousPage:    pager.Page - 1,
		NextPage:        pager.Page + 1,
	}, nil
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
		nodes[i] = CommentNode{UpdateID: id, IsAuthenticated: signedIn, Comment: c}
	}
	s.render(w, r, http.StatusOK, "update", updateView{
		Update:          update,
		Comments:        nodes,
		TotalComments:   model.CountComments(roots),
		IsAuthenticated: signedIn,
	})
}

// staticPage serves a page that has no data, such as the terms of use.
func (s *server) staticPage(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.render(w, r, http.StatusOK, name, nil)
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
