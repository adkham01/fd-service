package handler_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/adkham01/goals-hub/internal/model"
)

func jsonBody(t *testing.T, res response) map[string]any {
	t.Helper()
	if ct := res.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		t.Fatalf("response is not JSON: %v\n%s", err, res.Body)
	}
	return out
}

// ---- updates ---------------------------------------------------------------------------------

func TestCreateUpdate(t *testing.T) {
	e := seeded(t)

	e.post("/aspiration-update", form("content", "  Ran 5k today \n"), e.as("ada@example.com")).
		wantRedirect(t, http.StatusSeeOther, "/profile")

	last := e.store.updates[len(e.store.updates)-1]
	if last.Content != "Ran 5k today" || last.AuthorID != 1 {
		t.Errorf("stored update = %+v, want trimmed text by user 1", last)
	}
}

func TestCreateUpdateValidatesTheText(t *testing.T) {
	tests := []struct {
		name       string
		content    string
		wantStatus int
	}{
		{"empty", "", http.StatusBadRequest},
		{"only spaces", "   \n\t ", http.StatusBadRequest},
		{"too long", strings.Repeat("x", 2001), http.StatusBadRequest},
		{"exactly the limit", strings.Repeat("x", 2000), http.StatusSeeOther},
		{"the limit in multi-byte characters", strings.Repeat("é", 2000), http.StatusSeeOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := seeded(t)
			before := len(e.store.updates)

			e.post("/aspiration-update", form("content", tt.content), e.as("ada@example.com")).wantStatus(t, tt.wantStatus)

			if created := len(e.store.updates) > before; created != (tt.wantStatus == http.StatusSeeOther) {
				t.Errorf("update created = %v for status %d", created, tt.wantStatus)
			}
		})
	}
}

func TestEditUpdate(t *testing.T) {
	e := seeded(t)
	ada := e.as("ada@example.com")

	e.get("/aspiration-update/edit/1", ada).wantStatus(t, http.StatusOK).
		wantBody(t, "Finished my first 10k", `action="/aspiration-update/edit/1"`)

	e.post("/aspiration-update/edit/1", form("content", "Finished my first half marathon"), ada).
		wantRedirect(t, http.StatusSeeOther, "/profile")
	if got := e.store.updates[0].Content; got != "Finished my first half marathon" {
		t.Errorf("content = %q, want the edited text", got)
	}
}

func TestEditUpdateOfSomeoneElseIsRefused(t *testing.T) {
	e := seeded(t)
	grace := e.as("grace@example.com")

	e.get("/aspiration-update/edit/1", grace).wantStatus(t, http.StatusNotFound).wantNoBody(t, "Finished my first 10k")
	e.post("/aspiration-update/edit/1", form("content", "hijacked"), grace).wantStatus(t, http.StatusNotFound)

	if got := e.store.updates[0].Content; got != "Finished my first 10k" {
		t.Errorf("content = %q, another user's edit went through", got)
	}
}

func TestEditUpdateEdgeCases(t *testing.T) {
	e := seeded(t)
	ada := e.as("ada@example.com")

	e.get("/aspiration-update/edit/abc", ada).wantStatus(t, http.StatusNotFound)
	e.get("/aspiration-update/edit/999", ada).wantStatus(t, http.StatusNotFound)
	e.post("/aspiration-update/edit/1", form("content", "  "), ada).wantStatus(t, http.StatusBadRequest)
	e.post("/aspiration-update/edit/999", form("content", "x"), ada).wantStatus(t, http.StatusNotFound)
	if got := e.store.updates[0].Content; got != "Finished my first 10k" {
		t.Errorf("content = %q, a rejected edit changed the update", got)
	}
}

func TestDeleteUpdateRemovesItsCommentsAndLikes(t *testing.T) {
	e := seeded(t)
	e.store.addComment(1, 2, nil, "Nice!")
	e.store.likes[[2]int{2, 1}] = true

	e.post("/aspiration-update/delete/1", nil, e.as("ada@example.com")).wantRedirect(t, http.StatusSeeOther, "/profile")

	if _, row := e.store.updateByID(1); row != nil {
		t.Error("the update still exists")
	}
	if e.store.hasComments(1) || e.store.likeCount(1) != 0 {
		t.Error("the comments or likes of the deleted update were kept")
	}
}

// Regression test: the original code deleted an update's comments and likes before it checked
// who owned the update, so any signed-in user could wipe them from someone else's update.
func TestDeleteUpdateOfSomeoneElseChangesNothing(t *testing.T) {
	e := seeded(t)
	e.store.addComment(1, 2, nil, "Nice!")
	e.store.likes[[2]int{2, 1}] = true

	e.post("/aspiration-update/delete/1", nil, e.as("grace@example.com")).wantStatus(t, http.StatusNotFound)

	if _, row := e.store.updateByID(1); row == nil {
		t.Error("another user deleted the update")
	}
	if !e.store.hasComments(1) || e.store.likeCount(1) != 1 {
		t.Error("another user removed the comments or likes")
	}
}

func TestDeleteUpdateEdgeCases(t *testing.T) {
	e := seeded(t)
	ada := e.as("ada@example.com")
	e.post("/aspiration-update/delete/abc", nil, ada).wantStatus(t, http.StatusNotFound)
	e.post("/aspiration-update/delete/999", nil, ada).wantStatus(t, http.StatusNotFound)
}

// ---- profile editor --------------------------------------------------------------------------

func TestProfileEditorShowsTheCurrentValues(t *testing.T) {
	e := seeded(t)

	e.get("/profile/edit", e.as("ada@example.com")).wantStatus(t, http.StatusOK).
		wantBody(t, `value="ada"`, `value="Ada"`, "Learning in public.", `value="https://example.com/ada"`, "Run a marathon.", "Sketching").
		wantNoBody(t, "error-message")
}

func TestProfileEditorSavesAndNormalizesTheForm(t *testing.T) {
	e := seeded(t)

	e.post("/profile/edit", form(
		"username", "  Ada_Lovelace ", "display_name", " Ada L. ", "bio", "Hi!", "bio_link", "https://example.com",
		"life_aspirations", "Run a marathon", "things_i_like_to_do", "Chess"), e.as("ada@example.com")).
		wantRedirect(t, http.StatusSeeOther, "/profile")

	got := e.store.users[0]
	if got.Username != "ada_lovelace" || got.DisplayName != "Ada L." || got.Bio != "Hi!" ||
		got.BioLink != "https://example.com" || got.LifeAspirations != "Run a marathon" || got.ThingsILikeToDo != "Chess" {
		t.Errorf("stored user = %+v", got)
	}
}

func TestProfileEditorRejectsInvalidInputAndKeepsWhatWasTyped(t *testing.T) {
	tests := []struct {
		name    string
		form    []string
		wantMsg string
	}{
		{"empty username", []string{"username", ""}, "Username must be"},
		{"username with spaces", []string{"username", "bad name"}, "Username must be"},
		{"username that is too short", []string{"username", "ab"}, "Username must be"},
		{"a script as the link", []string{"username", "ada", "bio_link", "javascript:alert(1)"}, "web address"},
		{"a bio that is too long", []string{"username", "ada", "bio", strings.Repeat("x", 161)}, "at most 160"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := seeded(t)

			res := e.post("/profile/edit", form(append(tt.form, "display_name", "Typed Name")...), e.as("ada@example.com")).
				wantStatus(t, http.StatusUnprocessableEntity).
				wantBody(t, "error-message", tt.wantMsg, `value="Typed Name"`)
			_ = res

			if got := e.store.users[0]; got.Username != "ada" || got.DisplayName != "Ada" {
				t.Errorf("an invalid form changed the user: %+v", got)
			}
		})
	}
}

func TestProfileEditorRefusesAUsernameThatIsTaken(t *testing.T) {
	e := seeded(t)

	e.post("/profile/edit", form("username", "grace"), e.as("ada@example.com")).
		wantStatus(t, http.StatusUnprocessableEntity).wantBody(t, "already taken")

	// Keeping your own username is not a clash.
	e.post("/profile/edit", form("username", "ada", "display_name", "Ada Again"), e.as("ada@example.com")).
		wantRedirect(t, http.StatusSeeOther, "/profile")
}

func TestProfileEditorDatabaseErrorShowsAGenericPage(t *testing.T) {
	e := seeded(t)
	e.store.err, e.store.failMethod = errors.New("pq: deadlock detected"), "UpdateProfile"

	e.post("/profile/edit", form("username", "ada"), e.as("ada@example.com")).
		wantStatus(t, http.StatusInternalServerError).wantNoBody(t, "deadlock")
}

// ---- cheers and follows ----------------------------------------------------------------------

func TestCheerAndUncheer(t *testing.T) {
	e := seeded(t)
	grace := e.as("grace@example.com")

	liked := jsonBody(t, e.post("/like", form("update_id", "1"), grace).wantStatus(t, http.StatusOK))
	if liked["liked"] != true || liked["count"] != float64(1) {
		t.Errorf("like response = %v, want liked:true count:1", liked)
	}

	again := jsonBody(t, e.post("/like", form("update_id", "1"), grace).wantStatus(t, http.StatusOK))
	if again["count"] != float64(1) {
		t.Errorf("cheering twice counted twice: %v", again)
	}

	unliked := jsonBody(t, e.post("/unlike", form("update_id", "1"), grace).wantStatus(t, http.StatusOK))
	if unliked["liked"] != false || unliked["count"] != float64(0) {
		t.Errorf("unlike response = %v, want liked:false count:0", unliked)
	}
}

func TestCheerValidation(t *testing.T) {
	e := seeded(t)
	grace := e.as("grace@example.com")

	tests := []struct {
		name       string
		path       string
		form       []string
		wantStatus int
		wantError  string
	}{
		{"your own update", "/like", []string{"update_id", "2"}, http.StatusBadRequest, "your own update"},
		{"an update that doesn't exist", "/like", []string{"update_id", "999"}, http.StatusNotFound, "not found"},
		{"no update id", "/like", nil, http.StatusBadRequest, "update_id"},
		{"an update id that isn't a number", "/like", []string{"update_id", "abc"}, http.StatusBadRequest, "update_id"},
		{"unlike without an id", "/unlike", nil, http.StatusBadRequest, "update_id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := e.post(tt.path, form(tt.form...), grace).wantStatus(t, tt.wantStatus)
			if got, _ := jsonBody(t, res)["error"].(string); !strings.Contains(got, tt.wantError) {
				t.Errorf("error = %q, want it to mention %q", got, tt.wantError)
			}
		})
	}
	if e.store.likeCount(2) != 0 {
		t.Error("a user cheered their own update")
	}
}

func TestCheerDatabaseErrorDoesNotLeakDetails(t *testing.T) {
	e := seeded(t)
	e.store.err, e.store.failMethod = errors.New("pq: SECRET"), "Like"

	res := e.post("/like", form("update_id", "1"), e.as("grace@example.com")).wantStatus(t, http.StatusInternalServerError)

	res.wantNoBody(t, "SECRET")
	if !strings.Contains(e.logs.String(), "SECRET") {
		t.Error("the error was not logged")
	}
}

func TestFollowAndUnfollow(t *testing.T) {
	e := seeded(t)
	grace := e.as("grace@example.com")

	followed := jsonBody(t, e.post("/follow", form("username", "ada"), grace).wantStatus(t, http.StatusOK))
	if followed["following"] != true || followed["followers"] != float64(1) {
		t.Errorf("follow response = %v, want following:true followers:1", followed)
	}
	jsonBody(t, e.post("/follow", form("username", "ada"), grace).wantStatus(t, http.StatusOK)) // idempotent
	if n := e.store.followerCount(1); n != 1 {
		t.Errorf("following twice gave %d followers", n)
	}

	unfollowed := jsonBody(t, e.post("/unfollow", form("username", "ada"), grace).wantStatus(t, http.StatusOK))
	if unfollowed["following"] != false || unfollowed["followers"] != float64(0) {
		t.Errorf("unfollow response = %v, want following:false followers:0", unfollowed)
	}
}

func TestFollowValidation(t *testing.T) {
	e := seeded(t)
	grace := e.as("grace@example.com")

	tests := []struct {
		name       string
		path       string
		form       []string
		wantStatus int
	}{
		{"yourself", "/follow", []string{"username", "grace"}, http.StatusBadRequest},
		{"an unknown user", "/follow", []string{"username", "nobody"}, http.StatusNotFound},
		{"no username", "/follow", nil, http.StatusBadRequest},
		{"unfollow an unknown user", "/unfollow", []string{"username", "nobody"}, http.StatusNotFound},
		{"unfollow without a username", "/unfollow", nil, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := e.post(tt.path, form(tt.form...), grace).wantStatus(t, tt.wantStatus)
			if jsonBody(t, res)["error"] == nil {
				t.Error("no error message in the response")
			}
		})
	}
}

// ---- comments --------------------------------------------------------------------------------

func TestAddComment(t *testing.T) {
	e := seeded(t)
	grace := e.as("grace@example.com")

	e.post("/comment/add", form("update_id", "1", "content", " Well done! "), grace).
		wantRedirect(t, http.StatusSeeOther, "/update/1#comments")
	e.post("/comment/add", form("update_id", "1", "parent_id", "1", "content", "A reply"), e.as("ada@example.com")).
		wantRedirect(t, http.StatusSeeOther, "/update/1#comments")

	if len(e.store.comments) != 2 {
		t.Fatalf("comments = %d, want 2", len(e.store.comments))
	}
	first, reply := e.store.comments[0], e.store.comments[1]
	if first.Content != "Well done!" || first.UserID != 2 || first.ParentID != nil {
		t.Errorf("first comment = %+v", first)
	}
	if reply.ParentID == nil || *reply.ParentID != 1 || reply.UserID != 1 {
		t.Errorf("reply = %+v, want a reply to comment 1 by user 1", reply)
	}
}

func TestAddCommentValidation(t *testing.T) {
	e := seeded(t)
	other := e.store.addUpdate(2, "Another update")
	e.store.addComment(other, 1, nil, "A comment on another update") // comment 1 belongs to the other update
	grace := e.as("grace@example.com")

	tests := []struct {
		name       string
		form       []string
		wantStatus int
	}{
		{"an empty comment", []string{"update_id", "1", "content", "  "}, http.StatusBadRequest},
		{"a comment that is too long", []string{"update_id", "1", "content", strings.Repeat("x", 2001)}, http.StatusBadRequest},
		{"no update id", []string{"content", "hi"}, http.StatusBadRequest},
		{"an update id that isn't a number", []string{"update_id", "x", "content", "hi"}, http.StatusBadRequest},
		{"a parent id that isn't a number", []string{"update_id", "1", "parent_id", "x", "content", "hi"}, http.StatusBadRequest},
		{"an update that doesn't exist", []string{"update_id", "999", "content", "hi"}, http.StatusNotFound},
		{"a parent that doesn't exist", []string{"update_id", "1", "parent_id", "999", "content", "hi"}, http.StatusNotFound},
		{"a parent from a different update", []string{"update_id", "1", "parent_id", "1", "content", "hi"}, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := len(e.store.comments)
			e.post("/comment/add", form(tt.form...), grace).wantStatus(t, tt.wantStatus)
			if len(e.store.comments) != before {
				t.Error("a rejected comment was stored")
			}
		})
	}
}

// ---- administrators --------------------------------------------------------------------------

func adminEnv(t *testing.T) *env {
	t.Helper()
	e := seeded(t)
	e.store.addUser("root", admin(e.store)) // id 3
	e.store.addUser("linus")                // id 4
	return e
}

func TestBanAndUnban(t *testing.T) {
	e := adminEnv(t)
	root := e.as("root@example.com")

	e.post("/admin/ban-user", form("user_id", "4"), root).wantRedirect(t, http.StatusSeeOther, "/users/linus")
	if !e.store.users[3].IsBanned {
		t.Error("linus was not banned")
	}
	e.post("/admin/unban-user", form("user_id", "4"), root).wantRedirect(t, http.StatusSeeOther, "/users/linus")
	if e.store.users[3].IsBanned {
		t.Error("linus was not unbanned")
	}
}

func TestBanIsForAdministratorsOnly(t *testing.T) {
	e := adminEnv(t)

	e.post("/admin/ban-user", form("user_id", "4"), e.as("grace@example.com")).wantStatus(t, http.StatusForbidden)
	e.post("/admin/ban-user", form("user_id", "4")).wantStatus(t, http.StatusSeeOther)

	if e.store.users[3].IsBanned {
		t.Error("someone who isn't an administrator banned a user")
	}
}

func TestBanValidation(t *testing.T) {
	e := adminEnv(t)
	root := e.as("root@example.com")

	e.post("/admin/ban-user", form("user_id", "3"), root).wantStatus(t, http.StatusBadRequest).wantBody(t, "your own")
	e.post("/admin/ban-user", form("user_id", "999"), root).wantStatus(t, http.StatusNotFound)
	e.post("/admin/ban-user", form("user_id", "abc"), root).wantStatus(t, http.StatusBadRequest)
	e.post("/admin/ban-user", nil, root).wantStatus(t, http.StatusBadRequest)
	if e.store.users[2].IsBanned {
		t.Error("an administrator banned themselves")
	}
}

func TestBannedUsersCommentsAreHiddenEverywhere(t *testing.T) {
	e := adminEnv(t)
	e.store.addComment(1, 4, nil, "A helpful tip")
	e.get("/update/1").wantBody(t, "A helpful tip")

	e.post("/admin/ban-user", form("user_id", "4"), e.as("root@example.com")).wantStatus(t, http.StatusSeeOther)

	e.get("/update/1").wantBody(t, model.BannedPlaceholder).wantNoBody(t, "A helpful tip")
}
