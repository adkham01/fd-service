package handler_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adkham01/goals-hub/internal/model"
)

// seeded returns an environment with two users, ada and grace, who each posted one update.
func seeded(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	ada := e.store.addUser("ada", func(u *model.User) {
		u.Bio = "Learning in public."
		u.BioLink = "https://example.com/ada"
		u.LifeAspirations = "Run a marathon."
		u.ThingsILikeToDo = "Sketching"
	})
	grace := e.store.addUser("grace")
	e.store.addUpdate(ada.ID, "Finished my first 10k")
	e.store.addUpdate(grace.ID, "Sailing season has started")
	return e
}

func TestPublicPagesRenderForVisitors(t *testing.T) {
	e := seeded(t)
	tests := []struct {
		path string
		want []string
	}{
		{"/", []string{"New members", "Finished my first 10k", "Sailing season has started", "Continue with Google"}},
		{"/browse", []string{"Community", "Latest updates", "Finished my first 10k"}},
		{"/users/ada", []string{"@ada", "Learning in public.", "https://example.com/ada", "Run a marathon.", "Sketching", "Finished my first 10k"}},
		{"/update/1", []string{"Finished my first 10k", "0 comments", "Sign in to join the conversation"}},
		{"/terms", []string{"Terms of Use"}},
		{"/privacy", []string{"Privacy Policy"}},
		{"/community-guidelines", []string{"Community Guidelines"}},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			res := e.get(tt.path).wantStatus(t, http.StatusOK).wantBody(t, tt.want...)
			if ct := res.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
				t.Errorf("Content-Type = %q, want text/html", ct)
			}
		})
	}
}

func TestHomeShowsOnlyTheLatestUpdateOfEachUser(t *testing.T) {
	e := seeded(t)
	e.store.addUpdate(1, "Second update from ada")
	e.store.addUpdate(1, "Third update from ada")

	e.get("/").wantStatus(t, http.StatusOK).
		wantBody(t, "Third update from ada", "Sailing season has started").
		wantNoBody(t, "Second update from ada", "Finished my first 10k")
}

func TestHomeHidesBannedUsers(t *testing.T) {
	e := seeded(t)
	spam := e.store.addUser("spammer", banned)
	e.store.addUpdate(spam.ID, "Buy cheap watches")

	e.get("/").wantStatus(t, http.StatusOK).wantNoBody(t, "Buy cheap watches", "spammer")
	e.get("/browse").wantStatus(t, http.StatusOK).wantNoBody(t, "Buy cheap watches", "spammer")
}

func TestHomeForASignedInUser(t *testing.T) {
	e := seeded(t)

	res := e.get("/", e.as("grace@example.com")).wantStatus(t, http.StatusOK)

	res.wantBody(t, `action="/auth/logout"`, `href="/profile"`, "Welcome back").wantNoBody(t, "Continue with Google", "Sign in with Google")
	// Grace can cheer Ada's update but not her own.
	res.wantBody(t, `data-cheer="1"`).wantNoBody(t, `data-cheer="2"`)
}

func TestEverySignedOutPageOffersSignIn(t *testing.T) {
	e := seeded(t)
	for _, path := range []string{"/", "/browse", "/users/ada"} {
		e.get(path).wantStatus(t, http.StatusOK).wantBody(t, "/auth/google/login")
	}
}

func TestPublicProfileForAnUnknownUser(t *testing.T) {
	e := seeded(t)
	e.get("/users/nobody").wantStatus(t, http.StatusNotFound).wantBody(t, "404")
}

func TestPublicProfileIgnoresCase(t *testing.T) {
	e := seeded(t)
	e.get("/users/ADA").wantStatus(t, http.StatusOK).wantBody(t, "@ada")
}

func TestPublicProfileOfABannedUser(t *testing.T) {
	e := seeded(t)
	e.store.addUser("spammer", banned)
	e.store.addUser("root", admin(e.store))

	e.get("/users/spammer").wantStatus(t, http.StatusForbidden).wantNoBody(t, "@spammer")
	e.get("/users/spammer", e.as("grace@example.com")).wantStatus(t, http.StatusForbidden)

	e.get("/users/spammer", e.as("root@example.com")).wantStatus(t, http.StatusOK).
		wantBody(t, "This account is banned", "Unban user")
}

func TestPublicProfileButtons(t *testing.T) {
	e := seeded(t)
	e.store.addUser("root", admin(e.store))
	e.store.follows[[2]int{2, 1}] = true // grace follows ada

	t.Run("a visitor can't follow", func(t *testing.T) {
		e.get("/users/ada").wantNoBody(t, "data-follow data-username", "Ban user")
	})
	t.Run("someone who doesn't follow yet", func(t *testing.T) {
		e.get("/users/grace", e.as("ada@example.com")).wantBody(t, "data-follow data-username", ">Follow<").wantNoBody(t, ">Following<", "Ban user")
	})
	t.Run("a follower can unfollow", func(t *testing.T) {
		e.get("/users/ada", e.as("grace@example.com")).wantBody(t, "data-follow data-username", ">Following<").wantNoBody(t, ">Follow<")
	})
	t.Run("nobody follows themselves", func(t *testing.T) {
		e.get("/users/ada", e.as("ada@example.com")).wantNoBody(t, "data-follow data-username", "Ban user")
	})
	t.Run("administrators can ban", func(t *testing.T) {
		e.get("/users/ada", e.as("root@example.com")).wantBody(t, "Ban user", `name="user_id" value="1"`)
	})
}

func TestPublicProfilePagination(t *testing.T) {
	e := newEnv(t)
	e.store.addUser("ada")
	for i := 1; i <= 7; i++ {
		e.store.addUpdate(1, fmt.Sprintf("update number %d", i))
	}

	page1 := e.get("/users/ada").wantStatus(t, http.StatusOK)
	page1.wantBody(t, "Page 1 of 2", "update number 7", "update number 3", `href="?page=2"`).
		wantNoBody(t, "update number 2<", "update number 1<", `href="?page=0"`)

	e.get("/users/ada?page=2").wantStatus(t, http.StatusOK).
		wantBody(t, "Page 2 of 2", "update number 2", "update number 1", `href="?page=1"`).
		wantNoBody(t, "update number 7")

	// Nonsense and out-of-range values fall back to a real page instead of an error.
	e.get("/users/ada?page=abc").wantStatus(t, http.StatusOK).wantBody(t, "Page 1 of 2")
	e.get("/users/ada?page=-5").wantStatus(t, http.StatusOK).wantBody(t, "Page 1 of 2")
	e.get("/users/ada?page=99").wantStatus(t, http.StatusOK).wantBody(t, "Page 2 of 2")
}

func TestOwnProfile(t *testing.T) {
	e := seeded(t)

	e.get("/profile").wantRedirect(t, http.StatusSeeOther, "/")

	e.get("/profile", e.as("ada@example.com")).wantStatus(t, http.StatusOK).
		wantBody(t, "Edit profile", "Finished my first 10k",
			`action="/aspiration-update/delete/1"`, `href="/aspiration-update/edit/1"`, "Share an update")
}

func TestOwnProfileRedirectsToTheEditorWhileTheUsernameIsEmpty(t *testing.T) {
	e := newEnv(t)
	e.store.addUser("tmp", func(u *model.User) { u.Username = "" })

	e.get("/profile", e.as("tmp@example.com")).wantRedirect(t, http.StatusSeeOther, "/profile/edit")
}

func TestPermalink(t *testing.T) {
	e := seeded(t)

	t.Run("a visitor is asked to sign in to comment", func(t *testing.T) {
		e.get("/update/1").wantStatus(t, http.StatusOK).wantBody(t, "Finished my first 10k", "Sign in to join the conversation").wantNoBody(t, `action="/comment/add"`)
	})
	t.Run("a signed-in user can comment", func(t *testing.T) {
		e.get("/update/1", e.as("grace@example.com")).wantStatus(t, http.StatusOK).wantBody(t, `action="/comment/add"`, `name="update_id" value="1"`)
	})
	t.Run("ids that aren't numbers are not found", func(t *testing.T) {
		for _, id := range []string{"abc", "0", "-1", "1.5"} {
			e.get("/update/"+id).wantStatus(t, http.StatusNotFound)
		}
	})
	t.Run("unknown update", func(t *testing.T) {
		e.get("/update/999").wantStatus(t, http.StatusNotFound)
	})
}

func TestPermalinkNestsCommentsAndHidesBannedOnes(t *testing.T) {
	e := seeded(t)
	spam := e.store.addUser("spammer", banned)
	first := e.store.addComment(1, 2, nil, "Great job!")
	e.store.addComment(1, 1, &first, "Thank you!")
	e.store.addComment(1, spam.ID, nil, "Visit my watch shop")

	res := e.get("/update/1", e.as("grace@example.com")).wantStatus(t, http.StatusOK)

	res.wantBody(t, "Great job!", "Thank you!", model.BannedPlaceholder, "comment-replies", `name="parent_id" value="1"`).
		wantNoBody(t, "Visit my watch shop", "Comment ID:", "Parent ID:")
	if strings.Index(res.Body, "Great job!") > strings.Index(res.Body, "Thank you!") {
		t.Error("a reply is shown before the comment it answers")
	}
}

func TestPermalinkOfABannedUsersUpdate(t *testing.T) {
	e := seeded(t)
	spam := e.store.addUser("spammer", banned)
	id := e.store.addUpdate(spam.ID, "Buy cheap watches")

	e.get(fmt.Sprintf("/update/%d", id)).wantStatus(t, http.StatusForbidden).wantNoBody(t, "Buy cheap watches")
}

func TestHealthz(t *testing.T) {
	e := newEnv(t)

	res := e.get("/healthz").wantStatus(t, http.StatusOK).wantBody(t, `"status":"ok"`)
	if ct := res.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	e.store.pingErr = errors.New("connection refused")
	e.get("/healthz").wantStatus(t, http.StatusServiceUnavailable).wantBody(t, "unavailable").wantNoBody(t, "connection refused")
}

func TestUnknownPathShowsTheNotFoundPage(t *testing.T) {
	e := newEnv(t)

	res := e.get("/definitely/not/here").wantStatus(t, http.StatusNotFound).wantBody(t, "404", "Go to the homepage")
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want an HTML page", ct)
	}
	e.get("/users/").wantStatus(t, http.StatusNotFound)
}

func TestWrongMethodAnswers405WithAnAllowHeader(t *testing.T) {
	e := seeded(t)
	tests := []struct {
		method, path, wantAllow string
	}{
		{http.MethodGet, "/like", "POST"},
		{http.MethodGet, "/unlike", "POST"},
		{http.MethodGet, "/follow", "POST"},
		{http.MethodGet, "/unfollow", "POST"},
		{http.MethodGet, "/comment/add", "POST"},
		{http.MethodGet, "/aspiration-update", "POST"},
		{http.MethodGet, "/aspiration-update/delete/1", "POST"},
		{http.MethodGet, "/auth/logout", "POST"},
		{http.MethodGet, "/admin/ban-user", "POST"},
		{http.MethodPost, "/", "GET, HEAD"},
		{http.MethodPost, "/browse", "GET, HEAD"},
		{http.MethodPut, "/users/ada", "GET, HEAD"},
		{http.MethodDelete, "/update/1", "GET, HEAD"},
		{http.MethodPost, "/healthz", "GET, HEAD"},
		{http.MethodPost, "/auth/google/login", "GET, HEAD"},
		{http.MethodPut, "/profile/edit", "GET, HEAD, POST"},
		{http.MethodDelete, "/aspiration-update/edit/1", "GET, HEAD, POST"},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			res := e.do(tt.method, tt.path, nil).wantStatus(t, http.StatusMethodNotAllowed)
			if got := res.Header.Get("Allow"); got != tt.wantAllow {
				t.Errorf("Allow = %q, want %q", got, tt.wantAllow)
			}
		})
	}
}

func TestHeadRequestsWork(t *testing.T) {
	e := seeded(t)
	// httptest.ResponseRecorder keeps the body of a HEAD response; a real server drops it.
	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)

	resp, err := http.Head(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK || len(body) != 0 {
		t.Errorf("HEAD / = %d with %d body bytes, want 200 and none", resp.StatusCode, len(body))
	}
}

func TestStaticFiles(t *testing.T) {
	e := newEnv(t)

	css := e.get("/static/css/style.css").wantStatus(t, http.StatusOK)
	if ct := css.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Errorf("css Content-Type = %q", ct)
	}
	js := e.get("/static/js/main.js").wantStatus(t, http.StatusOK)
	if ct := js.Header.Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Errorf("js Content-Type = %q", ct)
	}

	e.get("/static/").wantStatus(t, http.StatusNotFound).wantNoBody(t, "style.css")
	e.get("/static/css/").wantStatus(t, http.StatusNotFound).wantNoBody(t, "style.css")
	e.get("/static/nope.css").wantStatus(t, http.StatusNotFound)
	// A path that climbs out of static/ is redirected to its cleaned form, which is not a file.
	e.get("/static/../../go.mod").wantRedirect(t, http.StatusTemporaryRedirect, "/go.mod")
	e.get("/go.mod").wantStatus(t, http.StatusNotFound).wantNoBody(t, "module github.com")
}

// Every handler that reads from the database must answer with a generic page when the database
// fails: no SQL details for the visitor, and the details in the log under the same request ID.
func TestDatabaseErrorsShowAGenericPageAndAreLogged(t *testing.T) {
	const secretDetail = `pq: password authentication failed for user "app_secret_user"`
	tests := []struct {
		name, path, failMethod string
		signedIn               bool
	}{
		{"home users", "/", "RecentUsers", false},
		{"home updates", "/", "RecentUpdates", false},
		{"browse users", "/browse", "RecentUsers", false},
		{"browse updates", "/browse", "RecentUpdates", false},
		{"public profile lookup", "/users/ada", "UserByUsername", false},
		{"public profile count", "/users/ada", "CountUserUpdates", false},
		{"public profile updates", "/users/ada", "UserUpdates", false},
		{"public profile followers", "/users/ada", "FollowInfo", false},
		{"permalink", "/update/1", "Update", false},
		{"permalink comments", "/update/1", "Comments", false},
		{"own profile", "/profile", "CountUserUpdates", true},
		{"profile editor", "/profile/edit", "UserByEmail", true},
		{"edit update form", "/aspiration-update/edit/1", "OwnedUpdateContent", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := seeded(t)
			var opts []option
			if tt.signedIn {
				opts = append(opts, e.as("ada@example.com"))
			}
			e.store.err = errors.New(secretDetail)
			e.store.failMethod = tt.failMethod

			res := e.get(tt.path, opts...).wantStatus(t, http.StatusInternalServerError)

			res.wantBody(t, "Something went wrong").wantNoBody(t, "app_secret_user", "pq:", "password")
			id := res.Header.Get("X-Request-Id")
			if id == "" {
				t.Fatal("no X-Request-Id header")
			}
			res.wantBody(t, id) // the page shows the same reference as the log
			if !strings.Contains(e.logs.String(), "app_secret_user") || !strings.Contains(e.logs.String(), id) {
				t.Errorf("the log should hold the details and request ID %s:\n%s", id, e.logs.String())
			}
		})
	}
}

func TestAPanicInAHandlerBecomesAGenericErrorPage(t *testing.T) {
	e := seeded(t)
	e.store.panicIn = "RecentUsers"

	e.get("/").wantStatus(t, http.StatusInternalServerError).
		wantBody(t, "Something went wrong").wantNoBody(t, "simulated crash", "goroutine")
	if !strings.Contains(e.logs.String(), "simulated crash") {
		t.Errorf("the panic was not logged:\n%s", e.logs.String())
	}

	// The server keeps working afterwards.
	e.store.panicIn = ""
	e.get("/").wantStatus(t, http.StatusOK)
}
