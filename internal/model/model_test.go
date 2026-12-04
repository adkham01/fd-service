package model_test

import (
	"regexp"
	"testing"

	"github.com/adkham01/goals-hub/internal/model"
)

func TestRandomUsernameHasTheExpectedShape(t *testing.T) {
	shape := regexp.MustCompile(`^user_[a-z0-9]{8}$`)
	for range 200 {
		if name := model.RandomUsername(); !shape.MatchString(name) {
			t.Fatalf("RandomUsername() = %q, want user_ followed by 8 lowercase letters or digits", name)
		}
	}
}

func TestRandomUsernameIsRandom(t *testing.T) {
	seen := map[string]bool{}
	for range 500 {
		seen[model.RandomUsername()] = true
	}
	if len(seen) < 495 {
		t.Errorf("500 calls gave only %d different names", len(seen))
	}
}

func TestRandomUsernamePassesProfileValidation(t *testing.T) {
	// The placeholder must be a valid username, so saving the profile unchanged works.
	p := model.ProfileUpdate{Username: model.RandomUsername()}
	if errs := p.Validate(); len(errs) != 0 {
		t.Errorf("%q is not a valid username: %v", p.Username, errs)
	}
}

func TestNameFallsBackToTheUsername(t *testing.T) {
	tests := []struct {
		display, username, want string
	}{
		{"Ada Lovelace", "ada", "Ada Lovelace"},
		{"", "ada", "ada"},
		{"   ", "ada", "ada"},
	}
	for _, tt := range tests {
		if got := (model.User{DisplayName: tt.display, Username: tt.username}).Name(); got != tt.want {
			t.Errorf("User.Name() with display %q = %q, want %q", tt.display, got, tt.want)
		}
		if got := (model.UserSummary{DisplayName: tt.display, Username: tt.username}).Name(); got != tt.want {
			t.Errorf("UserSummary.Name() with display %q = %q, want %q", tt.display, got, tt.want)
		}
		if got := (model.Update{DisplayName: tt.display, Username: tt.username}).Name(); got != tt.want {
			t.Errorf("Update.Name() with display %q = %q, want %q", tt.display, got, tt.want)
		}
		if got := (model.Comment{DisplayName: tt.display, Username: tt.username}).Name(); got != tt.want {
			t.Errorf("Comment.Name() with display %q = %q, want %q", tt.display, got, tt.want)
		}
	}
}

func TestInitial(t *testing.T) {
	tests := map[string]string{
		"ada":       "A",
		"Grace":     "G",
		"  linus":   "L",
		"élodie":    "É",
		"日本":        "日",
		"":          "?",
		"   ":       "?",
		"user_ab12": "U",
	}
	for input, want := range tests {
		if got := model.Initial(input); got != want {
			t.Errorf("Initial(%q) = %q, want %q", input, got, want)
		}
	}
}
