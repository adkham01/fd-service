package store_test

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"sync"
	"testing"

	"github.com/adkham01/goals-hub/internal/model"
	"github.com/adkham01/goals-hub/internal/store"
	"github.com/adkham01/goals-hub/internal/testdb"
)

// These tests need a PostgreSQL server. Set TEST_DATABASE_URL to run them; otherwise they are
// skipped. Every test works in its own schema (see package testdb).

var ctx = context.Background()

// openDB returns a connection to a new, empty schema.
func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(ctx, testdb.DSN(t))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// newStore returns a store on a freshly migrated schema, plus the raw handle for fixtures.
func newStore(t *testing.T) (*store.Store, *sql.DB) {
	t.Helper()
	db := openDB(t)
	if _, err := store.Migrate(ctx, db); err != nil {
		t.Fatalf("store.Migrate: %v", err)
	}
	return store.New(db), db
}

// user signs in a new user and gives them a username.
func user(t *testing.T, s *store.Store, username string) model.User {
	t.Helper()
	u, _, err := s.SignIn(ctx, username+"@example.com", "")
	if err != nil {
		t.Fatalf("SignIn(%s): %v", username, err)
	}
	if err := s.UpdateProfile(ctx, u.ID, model.ProfileUpdate{Username: username, DisplayName: username}); err != nil {
		t.Fatalf("UpdateProfile(%s): %v", username, err)
	}
	u.Username = username
	return u
}

func post(t *testing.T, s *store.Store, u model.User, content string) int {
	t.Helper()
	if err := s.CreateUpdate(ctx, u.ID, content); err != nil {
		t.Fatalf("CreateUpdate: %v", err)
	}
	updates, err := s.UserUpdates(ctx, u.ID, u.ID, 1, 0)
	if err != nil || len(updates) != 1 {
		t.Fatalf("read back the update: %v %v", updates, err)
	}
	return updates[0].ID
}

func exec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func count(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func TestMigrateAppliesEachMigrationOnce(t *testing.T) {
	db := openDB(t)

	first, err := store.Migrate(ctx, db)
	if err != nil {
		t.Fatalf("first Migrate: %v", err)
	}
	if len(first) != 1 || first[0] != 20260106091852 {
		t.Errorf("first Migrate applied %v, want [20260106091852]", first)
	}

	second, err := store.Migrate(ctx, db)
	if err != nil || len(second) != 0 {
		t.Errorf("second Migrate = %v, %v, want nothing to apply", second, err)
	}

	states, err := store.MigrationStatus(ctx, db)
	if err != nil || len(states) != 1 || !states[0].Applied || states[0].AppliedAt.IsZero() {
		t.Errorf("MigrationStatus = %+v, %v, want one applied migration", states, err)
	}
	for _, table := range []string{"users", "administrators", "aspiration_updates", "likes", "followers", "comments"} {
		if n := count(t, db, "SELECT COUNT(*) FROM "+table); n != 0 {
			t.Errorf("table %s has %d rows after migrating", table, n)
		}
	}
}

func TestMigrationStatusBeforeMigrating(t *testing.T) {
	db := openDB(t)

	states, err := store.MigrationStatus(ctx, db)

	if err != nil || len(states) != 1 || states[0].Applied {
		t.Errorf("MigrationStatus = %+v, %v, want one pending migration", states, err)
	}
}

func TestOpenReportsAnUnreachableDatabase(t *testing.T) {
	_, err := store.Open(ctx, "postgres://nobody:nothing@127.0.0.1:1/none?sslmode=disable&connect_timeout=1")
	if err == nil {
		t.Error("Open succeeded without a database")
	}
}

func TestPing(t *testing.T) {
	s, _ := newStore(t)
	if err := s.Ping(ctx); err != nil {
		t.Errorf("Ping: %v", err)
	}
}

func TestSignInCreatesTheAccountThenReusesIt(t *testing.T) {
	s, _ := newStore(t)

	created, isNew, err := s.SignIn(ctx, "ada@example.com", "https://img.example/1.png")
	if err != nil || !isNew {
		t.Fatalf("first SignIn = %v, new=%v, err=%v, want a new account", created, isNew, err)
	}
	if !regexp.MustCompile(`^user_[a-z0-9]{8}$`).MatchString(created.Username) {
		t.Errorf("username = %q, want a generated placeholder", created.Username)
	}
	if created.ProfileImageURL != "https://img.example/1.png" || created.IsBanned {
		t.Errorf("new account = %+v", created)
	}

	again, isNew, err := s.SignIn(ctx, "ada@example.com", "https://img.example/2.png")
	if err != nil || isNew {
		t.Fatalf("second SignIn new=%v, err=%v, want the existing account", isNew, err)
	}
	if again.ID != created.ID || again.Username != created.Username {
		t.Errorf("second SignIn returned a different account: %+v vs %+v", again, created)
	}
	if again.ProfileImageURL != "https://img.example/2.png" {
		t.Errorf("profile picture = %q, want it refreshed", again.ProfileImageURL)
	}

	kept, _, err := s.SignIn(ctx, "ada@example.com", "")
	if err != nil || kept.ProfileImageURL != "https://img.example/2.png" {
		t.Errorf("a sign-in without a picture should keep the old one: %+v, %v", kept, err)
	}
}

func TestSignInWithoutAPictureLeavesTheFieldEmpty(t *testing.T) {
	s, _ := newStore(t)

	u, _, err := s.SignIn(ctx, "ada@example.com", "")

	if err != nil || u.ProfileImageURL != "" {
		t.Errorf("SignIn = %+v, %v, want an empty picture", u, err)
	}
}

func TestConcurrentFirstSignInsCreateOneAccount(t *testing.T) {
	s, db := newStore(t)

	const workers = 8
	var wg sync.WaitGroup
	results := make(chan bool, workers)
	ids := make(chan int, workers)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			u, created, err := s.SignIn(ctx, "race@example.com", "")
			if err != nil {
				t.Errorf("SignIn: %v", err)
				return
			}
			results <- created
			ids <- u.ID
		}()
	}
	wg.Wait()
	close(results)
	close(ids)

	creators := 0
	for created := range results {
		if created {
			creators++
		}
	}
	if creators != 1 {
		t.Errorf("%d sign-ins reported creating the account, want exactly 1", creators)
	}
	seen := map[int]bool{}
	for id := range ids {
		seen[id] = true
	}
	if len(seen) != 1 {
		t.Errorf("sign-ins returned %d different accounts, want 1", len(seen))
	}
	if n := count(t, db, "SELECT COUNT(*) FROM users"); n != 1 {
		t.Errorf("users = %d, want 1", n)
	}
}

func TestUserLookups(t *testing.T) {
	s, _ := newStore(t)
	ada := user(t, s, "ada")

	byEmail, err := s.UserByEmail(ctx, "ada@example.com")
	if err != nil || byEmail.ID != ada.ID || byEmail.Username != "ada" {
		t.Errorf("UserByEmail = %+v, %v", byEmail, err)
	}
	byName, err := s.UserByUsername(ctx, "ada")
	if err != nil || byName.ID != ada.ID {
		t.Errorf("UserByUsername = %+v, %v", byName, err)
	}
	if _, err := s.UserByEmail(ctx, "nobody@example.com"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("UserByEmail for a stranger: %v, want ErrNotFound", err)
	}
	if _, err := s.UserByUsername(ctx, "nobody"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("UserByUsername for a stranger: %v, want ErrNotFound", err)
	}
}

func TestUpdateProfile(t *testing.T) {
	s, _ := newStore(t)
	ada := user(t, s, "ada")
	user(t, s, "grace")

	err := s.UpdateProfile(ctx, ada.ID, model.ProfileUpdate{
		Username: "ada_l", DisplayName: "Ada L.", Bio: "Bio", BioLink: "https://example.com",
		LifeAspirations: "Run", ThingsILikeToDo: "Chess",
	})
	if err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	got, _ := s.UserByEmail(ctx, "ada@example.com")
	if got.Username != "ada_l" || got.DisplayName != "Ada L." || got.Bio != "Bio" || got.BioLink != "https://example.com" ||
		got.LifeAspirations != "Run" || got.ThingsILikeToDo != "Chess" {
		t.Errorf("stored profile = %+v", got)
	}

	// Clearing the optional fields stores NULL, which reads back as "".
	if err := s.UpdateProfile(ctx, ada.ID, model.ProfileUpdate{Username: "ada_l"}); err != nil {
		t.Fatalf("UpdateProfile (clear): %v", err)
	}
	got, _ = s.UserByEmail(ctx, "ada@example.com")
	if got.Bio != "" || got.BioLink != "" || got.LifeAspirations != "" || got.ThingsILikeToDo != "" {
		t.Errorf("optional fields were not cleared: %+v", got)
	}

	if err := s.UpdateProfile(ctx, ada.ID, model.ProfileUpdate{Username: "grace"}); !errors.Is(err, model.ErrUsernameTaken) {
		t.Errorf("taking another user's username: %v, want ErrUsernameTaken", err)
	}
	if err := s.UpdateProfile(ctx, ada.ID, model.ProfileUpdate{Username: "ada_l"}); err != nil {
		t.Errorf("keeping your own username: %v", err)
	}
}

func TestTextWithQuotesAndEmojiRoundTrips(t *testing.T) {
	s, _ := newStore(t)
	ada := user(t, s, "ada")
	nasty := `Robert'); DROP TABLE users;-- 🎯 "quoted" <script>alert(1)</script>`

	id := post(t, s, ada, nasty)

	got, err := s.Update(ctx, ada.ID, id)
	if err != nil || got.Content != nasty {
		t.Errorf("content = %q, %v, want it stored verbatim", got.Content, err)
	}
	if _, err := s.UserByEmail(ctx, "ada@example.com"); err != nil {
		t.Errorf("the users table is gone: %v", err)
	}
}

func TestRecentUsersSkipsBannedAndListsNewestFirst(t *testing.T) {
	s, db := newStore(t)
	ada := user(t, s, "ada")
	spam := user(t, s, "spam")
	grace := user(t, s, "grace")
	exec(t, db, "UPDATE users SET is_banned = true WHERE id = $1", spam.ID)

	users, err := s.RecentUsers(ctx, 10)

	if err != nil || len(users) != 2 || users[0].ID != grace.ID || users[1].ID != ada.ID {
		t.Errorf("RecentUsers = %+v, %v, want grace then ada", users, err)
	}
	if limited, _ := s.RecentUsers(ctx, 1); len(limited) != 1 {
		t.Errorf("RecentUsers(1) returned %d users", len(limited))
	}
}

func TestRecentUpdatesShowsTheLatestUpdateOfEachUnbannedUser(t *testing.T) {
	s, db := newStore(t)
	ada, grace, spam := user(t, s, "ada"), user(t, s, "grace"), user(t, s, "spam")
	post(t, s, ada, "ada one")
	post(t, s, ada, "ada two")
	post(t, s, grace, "grace one")
	post(t, s, ada, "ada three")
	post(t, s, spam, "spam one")
	exec(t, db, "UPDATE users SET is_banned = true WHERE id = $1", spam.ID)

	updates, err := s.RecentUpdates(ctx, 0, 10)

	if err != nil || len(updates) != 2 {
		t.Fatalf("RecentUpdates = %+v, %v, want 2 updates", updates, err)
	}
	if updates[0].Content != "ada three" || updates[1].Content != "grace one" {
		t.Errorf("updates = %q then %q, want ada three then grace one", updates[0].Content, updates[1].Content)
	}
	if updates[0].Username != "ada" || updates[0].DisplayName != "ada" {
		t.Errorf("author fields = %+v", updates[0])
	}
	if limited, _ := s.RecentUpdates(ctx, 0, 1); len(limited) != 1 || limited[0].Content != "ada three" {
		t.Errorf("RecentUpdates(limit 1) = %+v", limited)
	}
}

func TestUserUpdatesPagination(t *testing.T) {
	s, _ := newStore(t)
	ada := user(t, s, "ada")
	for _, c := range []string{"one", "two", "three"} {
		post(t, s, ada, c)
	}

	if n, err := s.CountUserUpdates(ctx, ada.ID); err != nil || n != 3 {
		t.Errorf("CountUserUpdates = %d, %v, want 3", n, err)
	}
	first, _ := s.UserUpdates(ctx, 0, ada.ID, 2, 0)
	rest, _ := s.UserUpdates(ctx, 0, ada.ID, 2, 2)
	if len(first) != 2 || first[0].Content != "three" || first[1].Content != "two" {
		t.Errorf("first page = %+v, want three, two", first)
	}
	if len(rest) != 1 || rest[0].Content != "one" {
		t.Errorf("second page = %+v, want one", rest)
	}
	if none, _ := s.UserUpdates(ctx, 0, ada.ID, 2, 10); len(none) != 0 {
		t.Errorf("a page past the end = %+v, want nothing", none)
	}
}

func TestUpdateCarriesTheViewersFlagsAndTheCounters(t *testing.T) {
	s, db := newStore(t)
	ada, grace := user(t, s, "ada"), user(t, s, "grace")
	id := post(t, s, ada, "hello")
	if _, err := s.Like(ctx, grace.ID, id); err != nil {
		t.Fatal(err)
	}
	if err := s.AddComment(ctx, id, grace.ID, nil, "nice"); err != nil {
		t.Fatal(err)
	}

	asAda, _ := s.Update(ctx, ada.ID, id)
	asGrace, _ := s.Update(ctx, grace.ID, id)
	asVisitor, _ := s.Update(ctx, 0, id)

	if !asAda.IsOwnPost || asAda.Liked || asAda.LikeCount != 1 || asAda.CommentCount != 1 {
		t.Errorf("as the author: %+v", asAda)
	}
	if asGrace.IsOwnPost || !asGrace.Liked {
		t.Errorf("as a fan: %+v", asGrace)
	}
	if asVisitor.IsOwnPost || asVisitor.Liked || asVisitor.LikeCount != 1 {
		t.Errorf("as a visitor: %+v", asVisitor)
	}
	if asVisitor.AuthorBanned {
		t.Error("the author is not banned")
	}
	exec(t, db, "UPDATE users SET is_banned = true WHERE id = $1", ada.ID)
	if banned, _ := s.Update(ctx, 0, id); !banned.AuthorBanned {
		t.Error("AuthorBanned is false for a banned author")
	}
	if _, err := s.Update(ctx, 0, 99999); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("Update for a missing id: %v, want ErrNotFound", err)
	}
}

func TestEditUpdate(t *testing.T) {
	s, _ := newStore(t)
	ada, grace := user(t, s, "ada"), user(t, s, "grace")
	id := post(t, s, ada, "before")

	if got, err := s.OwnedUpdateContent(ctx, id, ada.ID); err != nil || got != "before" {
		t.Errorf("OwnedUpdateContent = %q, %v", got, err)
	}
	if _, err := s.OwnedUpdateContent(ctx, id, grace.ID); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("OwnedUpdateContent as another user: %v, want ErrNotFound", err)
	}
	if err := s.EditUpdate(ctx, id, grace.ID, "hijacked"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("EditUpdate as another user: %v, want ErrNotFound", err)
	}
	if err := s.EditUpdate(ctx, id, ada.ID, "after"); err != nil {
		t.Fatalf("EditUpdate: %v", err)
	}
	if got, _ := s.OwnedUpdateContent(ctx, id, ada.ID); got != "after" {
		t.Errorf("content = %q, want after", got)
	}
}

func TestDeleteUpdateRemovesCommentsAndLikesButOnlyForTheOwner(t *testing.T) {
	s, db := newStore(t)
	ada, grace := user(t, s, "ada"), user(t, s, "grace")
	id := post(t, s, ada, "to delete")
	other := post(t, s, ada, "to keep")
	root := mustComment(t, s, id, grace.ID, nil, "root")
	mustComment(t, s, id, ada.ID, &root, "reply")
	mustComment(t, s, other, grace.ID, nil, "on the other update")
	if _, err := s.Like(ctx, grace.ID, id); err != nil {
		t.Fatal(err)
	}

	// Someone else can't delete it, and nothing may change.
	if err := s.DeleteUpdate(ctx, id, grace.ID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("DeleteUpdate by another user: %v, want ErrNotFound", err)
	}
	if n := count(t, db, "SELECT COUNT(*) FROM comments WHERE update_id = $1", id); n != 2 {
		t.Errorf("comments = %d after a refused delete, want 2", n)
	}
	if n := count(t, db, "SELECT COUNT(*) FROM likes WHERE update_id = $1", id); n != 1 {
		t.Errorf("likes = %d after a refused delete, want 1", n)
	}

	if err := s.DeleteUpdate(ctx, id, ada.ID); err != nil {
		t.Fatalf("DeleteUpdate: %v", err)
	}
	if n := count(t, db, "SELECT COUNT(*) FROM aspiration_updates WHERE id = $1", id); n != 0 {
		t.Error("the update still exists")
	}
	if n := count(t, db, "SELECT COUNT(*) FROM comments WHERE update_id = $1", id); n != 0 {
		t.Errorf("%d comments were kept", n)
	}
	if n := count(t, db, "SELECT COUNT(*) FROM likes WHERE update_id = $1", id); n != 0 {
		t.Errorf("%d likes were kept", n)
	}
	if n := count(t, db, "SELECT COUNT(*) FROM comments WHERE update_id = $1", other); n != 1 {
		t.Errorf("the other update's comments changed: %d", n)
	}
	if err := s.DeleteUpdate(ctx, id, ada.ID); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("deleting twice: %v, want ErrNotFound", err)
	}
}

func TestLikes(t *testing.T) {
	s, _ := newStore(t)
	ada, grace, linus := user(t, s, "ada"), user(t, s, "grace"), user(t, s, "linus")
	id := post(t, s, ada, "hello")

	if _, err := s.Like(ctx, ada.ID, id); !errors.Is(err, model.ErrOwnUpdate) {
		t.Errorf("cheering your own update: %v, want ErrOwnUpdate", err)
	}
	if _, err := s.Like(ctx, grace.ID, 99999); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("cheering a missing update: %v, want ErrNotFound", err)
	}

	n, err := s.Like(ctx, grace.ID, id)
	if err != nil || n != 1 {
		t.Errorf("Like = %d, %v, want 1", n, err)
	}
	if n, _ := s.Like(ctx, grace.ID, id); n != 1 {
		t.Errorf("liking twice gave %d likes, want 1", n)
	}
	if n, _ := s.Like(ctx, linus.ID, id); n != 2 {
		t.Errorf("a second fan gave %d likes, want 2", n)
	}
	if n, err := s.Unlike(ctx, grace.ID, id); err != nil || n != 1 {
		t.Errorf("Unlike = %d, %v, want 1", n, err)
	}
	if n, err := s.Unlike(ctx, grace.ID, id); err != nil || n != 1 {
		t.Errorf("unliking twice = %d, %v, want 1", n, err)
	}
}

func TestFollows(t *testing.T) {
	s, _ := newStore(t)
	ada, grace, linus := user(t, s, "ada"), user(t, s, "grace"), user(t, s, "linus")

	if _, err := s.Follow(ctx, ada.ID, "ada"); !errors.Is(err, model.ErrSelfFollow) {
		t.Errorf("following yourself: %v, want ErrSelfFollow", err)
	}
	if _, err := s.Follow(ctx, ada.ID, "nobody"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("following a stranger: %v, want ErrNotFound", err)
	}
	if _, err := s.Unfollow(ctx, ada.ID, "nobody"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("unfollowing a stranger: %v, want ErrNotFound", err)
	}

	if n, err := s.Follow(ctx, grace.ID, "ada"); err != nil || n != 1 {
		t.Errorf("Follow = %d, %v, want 1", n, err)
	}
	if n, _ := s.Follow(ctx, grace.ID, "ada"); n != 1 {
		t.Errorf("following twice gave %d followers, want 1", n)
	}
	if n, _ := s.Follow(ctx, linus.ID, "ada"); n != 2 {
		t.Errorf("a second follower gave %d, want 2", n)
	}

	info, err := s.FollowInfo(ctx, grace.ID, ada.ID)
	if err != nil || !info.IsFollowing || info.Count != 2 || len(info.Recent) != 2 || info.Recent[0].Username != "linus" {
		t.Errorf("FollowInfo as grace = %+v, %v, want following, 2 followers, linus most recent", info, err)
	}
	if visitor, _ := s.FollowInfo(ctx, 0, ada.ID); visitor.IsFollowing || visitor.Count != 2 {
		t.Errorf("FollowInfo as a visitor = %+v", visitor)
	}
	if n, err := s.Unfollow(ctx, grace.ID, "ada"); err != nil || n != 1 {
		t.Errorf("Unfollow = %d, %v, want 1", n, err)
	}
}

func mustComment(t *testing.T, s *store.Store, updateID, userID int, parent *int, text string) int {
	t.Helper()
	if err := s.AddComment(ctx, updateID, userID, parent, text); err != nil {
		t.Fatalf("AddComment(%q): %v", text, err)
	}
	comments, err := s.Comments(ctx, updateID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range comments {
		if c.Content == text {
			return c.ID
		}
	}
	t.Fatalf("comment %q not found after adding it", text)
	return 0
}

func TestComments(t *testing.T) {
	s, db := newStore(t)
	ada, grace, spam := user(t, s, "ada"), user(t, s, "grace"), user(t, s, "spam")
	id := post(t, s, ada, "an update")
	other := post(t, s, grace, "another update")

	root := mustComment(t, s, id, grace.ID, nil, "first")
	reply := mustComment(t, s, id, ada.ID, &root, "second")
	mustComment(t, s, id, spam.ID, &reply, "spam")
	foreign := mustComment(t, s, other, ada.ID, nil, "on another update")
	exec(t, db, "UPDATE users SET is_banned = true WHERE id = $1", spam.ID)

	comments, err := s.Comments(ctx, id)
	if err != nil || len(comments) != 3 {
		t.Fatalf("Comments = %+v, %v, want 3", comments, err)
	}
	if comments[0].Content != "first" || comments[1].Content != "second" || comments[2].Content != "spam" {
		t.Errorf("comments are not oldest first: %+v", comments)
	}
	if comments[0].ParentID != nil || comments[1].ParentID == nil || *comments[1].ParentID != root {
		t.Errorf("parent links = %v, %v", comments[0].ParentID, comments[1].ParentID)
	}
	if comments[0].Username != "grace" || comments[0].AuthorBanned || !comments[2].AuthorBanned {
		t.Errorf("author fields = %+v / %+v", comments[0], comments[2])
	}

	tree := model.BuildCommentTree(comments)
	if len(tree) != 1 || len(tree[0].Replies) != 1 || len(tree[0].Replies[0].Replies) != 1 {
		t.Fatalf("tree shape = %+v", tree)
	}
	if got := tree[0].Replies[0].Replies[0].Content; got != model.BannedPlaceholder {
		t.Errorf("the banned user's comment shows %q, want the placeholder", got)
	}

	if err := s.AddComment(ctx, 99999, grace.ID, nil, "x"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("commenting on a missing update: %v, want ErrNotFound", err)
	}
	missing := 99999
	if err := s.AddComment(ctx, id, grace.ID, &missing, "x"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("replying to a missing comment: %v, want ErrNotFound", err)
	}
	if err := s.AddComment(ctx, id, grace.ID, &foreign, "x"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("replying to a comment from another update: %v, want ErrNotFound", err)
	}
	if none, err := s.Comments(ctx, 99999); err != nil || len(none) != 0 {
		t.Errorf("Comments of a missing update = %+v, %v", none, err)
	}
}

func TestAdministratorsAndBans(t *testing.T) {
	s, db := newStore(t)
	ada, grace := user(t, s, "ada"), user(t, s, "grace")
	exec(t, db, "INSERT INTO administrators (email, username) VALUES ($1, $2)", ada.Email, "ada")

	if ok, err := s.IsAdmin(ctx, ada.Email); err != nil || !ok {
		t.Errorf("IsAdmin(ada) = %v, %v, want true", ok, err)
	}
	if ok, err := s.IsAdmin(ctx, grace.Email); err != nil || ok {
		t.Errorf("IsAdmin(grace) = %v, %v, want false", ok, err)
	}

	name, err := s.SetBanned(ctx, grace.ID, true)
	if err != nil || name != "grace" {
		t.Fatalf("SetBanned = %q, %v, want grace", name, err)
	}
	if u, _ := s.UserByUsername(ctx, "grace"); !u.IsBanned {
		t.Error("grace is not banned")
	}
	if _, err := s.SetBanned(ctx, grace.ID, false); err != nil {
		t.Fatalf("unban: %v", err)
	}
	if u, _ := s.UserByUsername(ctx, "grace"); u.IsBanned {
		t.Error("grace is still banned")
	}
	if _, err := s.SetBanned(ctx, 99999, true); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("banning a missing user: %v, want ErrNotFound", err)
	}
}
