// Package handler wires the HTTP routes, middleware and page handlers together.
package handler

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/adkham01/goals-hub/internal/auth"
	"github.com/adkham01/goals-hub/internal/model"
	"github.com/adkham01/goals-hub/internal/view"
)

// Store is what the handlers need from the database layer.
type Store interface {
	Ping(ctx context.Context) error

	UserByEmail(ctx context.Context, email string) (model.User, error)
	UserByUsername(ctx context.Context, username string) (model.User, error)
	SignIn(ctx context.Context, email, picture string) (user model.User, created bool, err error)
	UpdateProfile(ctx context.Context, userID int, p model.ProfileUpdate) error
	IsAdmin(ctx context.Context, email string) (bool, error)
	SetBanned(ctx context.Context, userID int, banned bool) (username string, err error)
	RecentUsers(ctx context.Context, limit int) ([]model.UserSummary, error)

	RecentUpdates(ctx context.Context, viewerID, limit int) ([]model.Update, error)
	UserUpdates(ctx context.Context, viewerID, userID, limit, offset int) ([]model.Update, error)
	CountUserUpdates(ctx context.Context, userID int) (int, error)
	Update(ctx context.Context, viewerID, id int) (model.Update, error)
	OwnedUpdateContent(ctx context.Context, id, userID int) (string, error)
	CreateUpdate(ctx context.Context, userID int, content string) error
	EditUpdate(ctx context.Context, id, userID int, content string) error
	DeleteUpdate(ctx context.Context, id, userID int) error

	Like(ctx context.Context, userID, updateID int) (count int, err error)
	Unlike(ctx context.Context, userID, updateID int) (count int, err error)
	Follow(ctx context.Context, followerID int, username string) (followers int, err error)
	Unfollow(ctx context.Context, followerID int, username string) (followers int, err error)
	FollowInfo(ctx context.Context, viewerID, userID int) (model.FollowInfo, error)

	Comments(ctx context.Context, updateID int) ([]model.Comment, error)
	AddComment(ctx context.Context, updateID, userID int, parentID *int, content string) error
}

// Deps are the collaborators the handlers need.
type Deps struct {
	Store    Store
	Sessions *auth.Sessions
	Provider auth.Provider
	Views    *view.Renderer
	Logger   *slog.Logger
	// Origin is the site's public origin, such as "https://example.com". Browsers may send
	// cross-origin POST requests from it, which matters behind a proxy that rewrites Host.
	Origin string
	// Secure turns on HTTPS-only behaviour such as the Strict-Transport-Security header.
	Secure bool
}

type server struct {
	Deps
}

const (
	profilePageSize = 5
	homeUsers       = 50
	homeUpdates     = 5
	browseUsers     = 50
	browseUpdates   = 20
	maxContentRunes = 2000
)

// New builds the HTTP handler for the whole site.
func New(d Deps) (http.Handler, error) {
	if d.Logger == nil {
		d.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	s := &server{Deps: d}
	rt := newRouter(s)

	// Public pages.
	rt.handleFunc("GET", "/{$}", s.home)
	rt.handleFunc("GET", "/browse", s.browse)
	rt.handleFunc("GET", "/users/{username}", s.publicProfile)
	rt.handleFunc("GET", "/update/{id}", s.permalink)
	rt.handleFunc("GET", "/terms", s.staticPage("terms"))
	rt.handleFunc("GET", "/privacy", s.staticPage("privacy"))
	rt.handleFunc("GET", "/community-guidelines", s.staticPage("guidelines"))
	rt.handleFunc("GET", "/healthz", s.healthz)
	rt.handle("GET", "/static/", s.Views.StaticHandler())

	// Sign-in.
	rt.handleFunc("GET", "/auth/google/login", s.googleLogin)
	rt.handleFunc("GET", "/auth/google/callback", s.googleCallback)
	rt.handleFunc("POST", "/auth/logout", s.logout)

	// Signed-in pages and actions.
	rt.handleFunc("GET", "/profile", s.requireUser(s.profile))
	rt.handleFunc("GET", "/profile/edit", s.requireUser(s.profileEditForm))
	rt.handleFunc("POST", "/profile/edit", s.requireUser(s.profileEditSave))
	rt.handleFunc("POST", "/aspiration-update", s.requireUser(s.createUpdate))
	rt.handleFunc("GET", "/aspiration-update/edit/{id}", s.requireUser(s.editUpdateForm))
	rt.handleFunc("POST", "/aspiration-update/edit/{id}", s.requireUser(s.editUpdateSave))
	rt.handleFunc("POST", "/aspiration-update/delete/{id}", s.requireUser(s.deleteUpdate))
	rt.handleFunc("POST", "/like", s.requireUser(s.like))
	rt.handleFunc("POST", "/unlike", s.requireUser(s.unlike))
	rt.handleFunc("POST", "/follow", s.requireUser(s.follow))
	rt.handleFunc("POST", "/unfollow", s.requireUser(s.unfollow))
	rt.handleFunc("POST", "/comment/add", s.requireUser(s.addComment))

	// Administrator actions.
	rt.handleFunc("POST", "/admin/ban-user", s.requireAdmin(s.setBanned(true)))
	rt.handleFunc("POST", "/admin/unban-user", s.requireAdmin(s.setBanned(false)))

	// Browsers send Sec-Fetch-Site and Origin headers; requests that change data must be
	// same-origin. This replaces CSRF tokens.
	csrf := http.NewCrossOriginProtection()
	if d.Origin != "" {
		if err := csrf.AddTrustedOrigin(d.Origin); err != nil {
			return nil, fmt.Errorf("trusted origin %q: %w", d.Origin, err)
		}
	}
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.fail(w, r, http.StatusForbidden, "This request came from another site and was blocked.")
	}))

	var h http.Handler = rt.build()
	h = limitBody(h)
	h = csrf.Handler(h)
	h = s.securityHeaders(h)
	h = s.accessLog(h)
	h = s.recoverPanics(h)
	h = withRequestID(h)
	return h, nil
}

// Page data. The field names are the ones the templates use.

type homeView struct {
	UserLoggedIn  bool
	RecentUsers   []model.UserSummary
	RecentUpdates []model.Update
}

type browseView struct {
	UserLoggedIn  bool
	Users         []model.UserSummary
	RecentUpdates []model.Update
}

// ProfileView is the data of a profile page.
type ProfileView struct {
	User            model.User
	Updates         []model.Update
	IsFollowing     bool
	FollowerCount   int
	RecentFollowers []model.Follower
	CurrentPage     int
	TotalPages      int
	PreviousPage    int
	NextPage        int
}

type publicProfileView struct {
	ProfileView
	IsOwnProfile bool
	IsLoggedIn   bool
	IsAdmin      bool
	IsBanned     bool
}

type updateView struct {
	Update          model.Update
	Comments        []CommentNode
	TotalComments   int
	IsAuthenticated bool
}

// CommentNode is a comment plus what its template needs to draw the reply form.
type CommentNode struct {
	UpdateID        int
	IsAuthenticated bool
	Comment         *model.Comment
}

// Child returns the node for one of the comment's replies.
func (n CommentNode) Child(c *model.Comment) CommentNode {
	n.Comment = c
	return n
}

type profileEditView struct {
	User         model.User
	ErrorMessage string
}

type editUpdateView struct {
	UpdateID int
	Content  string
}

type errorView struct {
	Status    int
	Heading   string
	Message   string
	RequestID string
}
