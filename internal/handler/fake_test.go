package handler_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/adkham01/goals-hub/internal/auth"
	"github.com/adkham01/goals-hub/internal/handler"
	"github.com/adkham01/goals-hub/internal/model"
	"github.com/adkham01/goals-hub/internal/view"
	"github.com/adkham01/goals-hub/web"
)

const (
	testSecret = "a-session-secret-that-is-at-least-32-characters-long"
	testOrigin = "https://goals.example"
)

// ---- fake store ------------------------------------------------------------------------------

type updateRow struct {
	model.Update
	AuthorID int
}

// fakeStore is an in-memory handler.Store. It keeps the same rules as the PostgreSQL store, so
// the handler tests exercise real behaviour without a database.
type fakeStore struct {
	users      []model.User
	admins     map[string]bool
	updates    []updateRow
	nextUpdate int
	likes      map[[2]int]bool // {userID, updateID}
	follows    map[[2]int]bool // {followerID, followedID}
	comments   []model.Comment

	// Failure injection.
	err        error  // returned by the methods selected by failMethod
	failMethod string // "" means every method except Ping
	pingErr    error
	panicIn    string // name of a method that panics
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		admins:     map[string]bool{},
		likes:      map[[2]int]bool{},
		follows:    map[[2]int]bool{},
		nextUpdate: 1,
	}
}

func banned(u *model.User) { u.IsBanned = true }

func admin(f *fakeStore) func(*model.User) {
	return func(u *model.User) { f.admins[u.Email] = true }
}

// addUser creates a user whose email is <username>@example.com.
func (f *fakeStore) addUser(username string, opts ...func(*model.User)) model.User {
	u := model.User{
		ID:          len(f.users) + 1,
		Email:       username + "@example.com",
		Username:    username,
		DisplayName: strings.ToUpper(username[:1]) + username[1:],
	}
	for _, opt := range opts {
		opt(&u)
	}
	f.users = append(f.users, u)
	return u
}

func (f *fakeStore) addUpdate(authorID int, content string) int {
	id := f.nextUpdate
	f.nextUpdate++
	f.updates = append(f.updates, updateRow{
		Update:   model.Update{ID: id, Content: content, CreatedAt: time.Date(2026, 1, 1, 12, 0, id, 0, time.UTC)},
		AuthorID: authorID,
	})
	return id
}

func (f *fakeStore) addComment(updateID, userID int, parentID *int, content string) int {
	id := len(f.comments) + 1
	author := f.users[userID-1]
	f.comments = append(f.comments, model.Comment{
		ID: id, UpdateID: updateID, UserID: userID, ParentID: parentID, Content: content,
		CreatedAt: time.Date(2026, 1, 2, 12, 0, id, 0, time.UTC),
		Username:  author.Username, DisplayName: author.DisplayName, AuthorBanned: author.IsBanned,
	})
	return id
}

func (f *fakeStore) updateByID(id int) (int, *updateRow) {
	for i := range f.updates {
		if f.updates[i].ID == id {
			return i, &f.updates[i]
		}
	}
	return -1, nil
}

func (f *fakeStore) hasComments(updateID int) bool {
	return slices.ContainsFunc(f.comments, func(c model.Comment) bool { return c.UpdateID == updateID })
}

func (f *fakeStore) check(method string) error {
	if f.panicIn == method {
		panic("simulated crash in " + method)
	}
	if f.err != nil && (f.failMethod == "" || f.failMethod == method) {
		return f.err
	}
	return nil
}

// view builds the model.Update a viewer would get from the database.
func (f *fakeStore) view(row updateRow, viewerID int) model.Update {
	u := row.Update
	author := f.users[row.AuthorID-1]
	u.Username, u.DisplayName, u.ProfileImageURL, u.AuthorBanned = author.Username, author.DisplayName, author.ProfileImageURL, author.IsBanned
	for k := range f.likes {
		if k[1] == u.ID {
			u.LikeCount++
		}
	}
	for _, c := range f.comments {
		if c.UpdateID == u.ID {
			u.CommentCount++
		}
	}
	u.Liked = f.likes[[2]int{viewerID, u.ID}]
	u.IsOwnPost = viewerID != 0 && viewerID == row.AuthorID
	return u
}

func (f *fakeStore) Ping(context.Context) error { return f.pingErr }

func (f *fakeStore) UserByEmail(_ context.Context, email string) (model.User, error) {
	if err := f.check("UserByEmail"); err != nil {
		return model.User{}, err
	}
	for _, u := range f.users {
		if u.Email == email {
			return u, nil
		}
	}
	return model.User{}, model.ErrNotFound
}

func (f *fakeStore) UserByUsername(_ context.Context, username string) (model.User, error) {
	if err := f.check("UserByUsername"); err != nil {
		return model.User{}, err
	}
	for _, u := range f.users {
		if u.Username == username {
			return u, nil
		}
	}
	return model.User{}, model.ErrNotFound
}

func (f *fakeStore) SignIn(_ context.Context, email, picture string) (model.User, bool, error) {
	if err := f.check("SignIn"); err != nil {
		return model.User{}, false, err
	}
	for i, u := range f.users {
		if u.Email == email {
			f.users[i].ProfileImageURL = picture
			return f.users[i], false, nil
		}
	}
	u := f.addUser("user_new", func(u *model.User) { u.Email = email; u.DisplayName = ""; u.ProfileImageURL = picture })
	return u, true, nil
}

func (f *fakeStore) UpdateProfile(_ context.Context, userID int, p model.ProfileUpdate) error {
	if err := f.check("UpdateProfile"); err != nil {
		return err
	}
	for _, u := range f.users {
		if u.ID != userID && u.Username == p.Username {
			return model.ErrUsernameTaken
		}
	}
	u := &f.users[userID-1]
	u.Username, u.DisplayName, u.Bio, u.BioLink = p.Username, p.DisplayName, p.Bio, p.BioLink
	u.LifeAspirations, u.ThingsILikeToDo = p.LifeAspirations, p.ThingsILikeToDo
	return nil
}

func (f *fakeStore) IsAdmin(_ context.Context, email string) (bool, error) {
	if err := f.check("IsAdmin"); err != nil {
		return false, err
	}
	return f.admins[email], nil
}

func (f *fakeStore) SetBanned(_ context.Context, userID int, isBanned bool) (string, error) {
	if err := f.check("SetBanned"); err != nil {
		return "", err
	}
	if userID < 1 || userID > len(f.users) {
		return "", model.ErrNotFound
	}
	f.users[userID-1].IsBanned = isBanned
	return f.users[userID-1].Username, nil
}

func (f *fakeStore) RecentUsers(_ context.Context, limit int) ([]model.UserSummary, error) {
	if err := f.check("RecentUsers"); err != nil {
		return nil, err
	}
	var out []model.UserSummary
	for i := len(f.users) - 1; i >= 0 && len(out) < limit; i-- {
		u := f.users[i]
		if !u.IsBanned {
			out = append(out, model.UserSummary{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, ProfileImageURL: u.ProfileImageURL})
		}
	}
	return out, nil
}

func (f *fakeStore) RecentUpdates(_ context.Context, viewerID, limit int) ([]model.Update, error) {
	if err := f.check("RecentUpdates"); err != nil {
		return nil, err
	}
	latest := map[int]updateRow{}
	for _, row := range f.updates {
		if f.users[row.AuthorID-1].IsBanned {
			continue
		}
		if cur, ok := latest[row.AuthorID]; !ok || row.ID > cur.ID {
			latest[row.AuthorID] = row
		}
	}
	var out []model.Update
	for _, row := range latest {
		out = append(out, f.view(row, viewerID))
	}
	slices.SortFunc(out, func(a, b model.Update) int { return b.ID - a.ID })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) UserUpdates(_ context.Context, viewerID, userID, limit, offset int) ([]model.Update, error) {
	if err := f.check("UserUpdates"); err != nil {
		return nil, err
	}
	var out []model.Update
	for i := len(f.updates) - 1; i >= 0; i-- {
		if f.updates[i].AuthorID == userID {
			out = append(out, f.view(f.updates[i], viewerID))
		}
	}
	if offset > len(out) {
		offset = len(out)
	}
	out = out[offset:]
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) CountUserUpdates(_ context.Context, userID int) (int, error) {
	if err := f.check("CountUserUpdates"); err != nil {
		return 0, err
	}
	n := 0
	for _, row := range f.updates {
		if row.AuthorID == userID {
			n++
		}
	}
	return n, nil
}

func (f *fakeStore) Update(_ context.Context, viewerID, id int) (model.Update, error) {
	if err := f.check("Update"); err != nil {
		return model.Update{}, err
	}
	if _, row := f.updateByID(id); row != nil {
		return f.view(*row, viewerID), nil
	}
	return model.Update{}, model.ErrNotFound
}

func (f *fakeStore) OwnedUpdateContent(_ context.Context, id, userID int) (string, error) {
	if err := f.check("OwnedUpdateContent"); err != nil {
		return "", err
	}
	if _, row := f.updateByID(id); row != nil && row.AuthorID == userID {
		return row.Content, nil
	}
	return "", model.ErrNotFound
}

func (f *fakeStore) CreateUpdate(_ context.Context, userID int, content string) error {
	if err := f.check("CreateUpdate"); err != nil {
		return err
	}
	f.addUpdate(userID, content)
	return nil
}

func (f *fakeStore) EditUpdate(_ context.Context, id, userID int, content string) error {
	if err := f.check("EditUpdate"); err != nil {
		return err
	}
	if _, row := f.updateByID(id); row != nil && row.AuthorID == userID {
		row.Content = content
		return nil
	}
	return model.ErrNotFound
}

func (f *fakeStore) DeleteUpdate(_ context.Context, id, userID int) error {
	if err := f.check("DeleteUpdate"); err != nil {
		return err
	}
	i, row := f.updateByID(id)
	if row == nil || row.AuthorID != userID {
		return model.ErrNotFound
	}
	f.updates = slices.Delete(f.updates, i, i+1)
	f.comments = slices.DeleteFunc(f.comments, func(c model.Comment) bool { return c.UpdateID == id })
	for k := range f.likes {
		if k[1] == id {
			delete(f.likes, k)
		}
	}
	return nil
}

func (f *fakeStore) likeCount(updateID int) int {
	n := 0
	for k := range f.likes {
		if k[1] == updateID {
			n++
		}
	}
	return n
}

func (f *fakeStore) Like(_ context.Context, userID, updateID int) (int, error) {
	if err := f.check("Like"); err != nil {
		return 0, err
	}
	_, row := f.updateByID(updateID)
	switch {
	case row == nil:
		return 0, model.ErrNotFound
	case row.AuthorID == userID:
		return 0, model.ErrOwnUpdate
	}
	f.likes[[2]int{userID, updateID}] = true
	return f.likeCount(updateID), nil
}

func (f *fakeStore) Unlike(_ context.Context, userID, updateID int) (int, error) {
	if err := f.check("Unlike"); err != nil {
		return 0, err
	}
	delete(f.likes, [2]int{userID, updateID})
	return f.likeCount(updateID), nil
}

func (f *fakeStore) followerCount(userID int) int {
	n := 0
	for k := range f.follows {
		if k[1] == userID {
			n++
		}
	}
	return n
}

func (f *fakeStore) userID(username string) (int, bool) {
	for _, u := range f.users {
		if u.Username == username {
			return u.ID, true
		}
	}
	return 0, false
}

func (f *fakeStore) Follow(_ context.Context, followerID int, username string) (int, error) {
	if err := f.check("Follow"); err != nil {
		return 0, err
	}
	id, ok := f.userID(username)
	switch {
	case !ok:
		return 0, model.ErrNotFound
	case id == followerID:
		return 0, model.ErrSelfFollow
	}
	f.follows[[2]int{followerID, id}] = true
	return f.followerCount(id), nil
}

func (f *fakeStore) Unfollow(_ context.Context, followerID int, username string) (int, error) {
	if err := f.check("Unfollow"); err != nil {
		return 0, err
	}
	id, ok := f.userID(username)
	if !ok {
		return 0, model.ErrNotFound
	}
	delete(f.follows, [2]int{followerID, id})
	return f.followerCount(id), nil
}

func (f *fakeStore) FollowInfo(_ context.Context, viewerID, userID int) (model.FollowInfo, error) {
	if err := f.check("FollowInfo"); err != nil {
		return model.FollowInfo{}, err
	}
	info := model.FollowInfo{IsFollowing: f.follows[[2]int{viewerID, userID}], Count: f.followerCount(userID)}
	for _, u := range f.users {
		if f.follows[[2]int{u.ID, userID}] {
			info.Recent = append(info.Recent, model.Follower{Username: u.Username, ProfileImageURL: u.ProfileImageURL})
		}
	}
	return info, nil
}

func (f *fakeStore) Comments(_ context.Context, updateID int) ([]model.Comment, error) {
	if err := f.check("Comments"); err != nil {
		return nil, err
	}
	var out []model.Comment
	for _, c := range f.comments {
		if c.UpdateID == updateID {
			c.AuthorBanned = f.users[c.UserID-1].IsBanned // like the SQL join, read the ban live
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeStore) AddComment(_ context.Context, updateID, userID int, parentID *int, content string) error {
	if err := f.check("AddComment"); err != nil {
		return err
	}
	if _, row := f.updateByID(updateID); row == nil {
		return model.ErrNotFound
	}
	if parentID != nil {
		if !slices.ContainsFunc(f.comments, func(c model.Comment) bool { return c.ID == *parentID && c.UpdateID == updateID }) {
			return model.ErrNotFound
		}
	}
	f.addComment(updateID, userID, parentID, content)
	return nil
}

// ---- fake identity provider ------------------------------------------------------------------

type fakeProvider struct {
	identity auth.Identity
	err      error
	gotCode  string
}

func (p *fakeProvider) AuthCodeURL(state string) string {
	return "https://accounts.example/auth?state=" + url.QueryEscape(state)
}

func (p *fakeProvider) Exchange(_ context.Context, code string) (auth.Identity, error) {
	p.gotCode = code
	return p.identity, p.err
}

// ---- test environment ------------------------------------------------------------------------

type env struct {
	t        *testing.T
	store    *fakeStore
	provider *fakeProvider
	sessions *auth.Sessions
	logs     *bytes.Buffer
	h        http.Handler
}

// newEnv builds the real handler on top of the fake store and provider. Pass functions to
// change the handler's dependencies, for example to turn on Secure.
func newEnv(t *testing.T, tweaks ...func(*handler.Deps)) *env {
	t.Helper()
	views, err := view.New(web.FS)
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}
	e := &env{
		t:        t,
		store:    newFakeStore(),
		provider: &fakeProvider{},
		sessions: auth.NewSessions(testSecret, false),
		logs:     &bytes.Buffer{},
	}
	deps := handler.Deps{
		Store:    e.store,
		Sessions: e.sessions,
		Provider: e.provider,
		Views:    views,
		Logger:   slog.New(slog.NewTextHandler(e.logs, nil)),
		Origin:   testOrigin,
	}
	for _, tweak := range tweaks {
		tweak(&deps)
	}
	e.h, err = handler.New(deps)
	if err != nil {
		t.Fatalf("handler.New: %v", err)
	}
	return e
}

// response is a finished HTTP response.
type response struct {
	Code   int
	Header http.Header
	Body   string
}

func (r response) cookies() []*http.Cookie {
	return (&http.Response{Header: r.Header}).Cookies()
}

type option func(*http.Request)

func header(key, value string) option {
	return func(r *http.Request) { r.Header.Set(key, value) }
}

func withCookies(cookies []*http.Cookie) option {
	return func(r *http.Request) {
		for _, c := range cookies {
			r.AddCookie(c)
		}
	}
}

// as signs the request in as the user with that email by adding a real session cookie.
func (e *env) as(email string) option {
	rec := httptest.NewRecorder()
	if err := e.sessions.SignIn(rec, httptest.NewRequest(http.MethodGet, "/", nil), email); err != nil {
		e.t.Fatalf("sign in as %s: %v", email, err)
	}
	return withCookies(rec.Result().Cookies())
}

func (e *env) do(method, target string, body io.Reader, opts ...option) response {
	req := httptest.NewRequest(method, target, body)
	for _, opt := range opts {
		opt(req)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	res := rec.Result()
	b, _ := io.ReadAll(res.Body)
	return response{Code: res.StatusCode, Header: res.Header, Body: string(b)}
}

func (e *env) get(target string, opts ...option) response {
	return e.do(http.MethodGet, target, nil, opts...)
}

func (e *env) post(target string, form url.Values, opts ...option) response {
	opts = append([]option{header("Content-Type", "application/x-www-form-urlencoded")}, opts...)
	return e.do(http.MethodPost, target, strings.NewReader(form.Encode()), opts...)
}

func form(kv ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return v
}

// ---- assertions ------------------------------------------------------------------------------

func (r response) wantStatus(t *testing.T, want int) response {
	t.Helper()
	if r.Code != want {
		t.Fatalf("status = %d, want %d\nbody: %.400s", r.Code, want, r.Body)
	}
	return r
}

func (r response) wantBody(t *testing.T, parts ...string) response {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(r.Body, p) {
			t.Errorf("body does not contain %q\nbody: %.600s", p, r.Body)
		}
	}
	return r
}

func (r response) wantNoBody(t *testing.T, parts ...string) response {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(r.Body, p) {
			t.Errorf("body contains %q but should not", p)
		}
	}
	return r
}

func (r response) wantRedirect(t *testing.T, status int, location string) response {
	t.Helper()
	r.wantStatus(t, status)
	if got := r.Header.Get("Location"); got != location {
		t.Errorf("Location = %q, want %q", got, location)
	}
	return r
}
