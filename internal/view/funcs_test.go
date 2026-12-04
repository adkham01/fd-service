package view

import (
	"strings"
	"testing"
	"time"
)

func TestTimeAgo(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		ago  time.Duration
		want string
	}{
		{-5 * time.Minute, "just now"}, // a clock that is slightly ahead
		{10 * time.Second, "just now"},
		{time.Minute, "1 minute ago"},
		{59 * time.Minute, "59 minutes ago"},
		{time.Hour, "1 hour ago"},
		{5 * time.Hour, "5 hours ago"},
		{24 * time.Hour, "1 day ago"},
		{6 * 24 * time.Hour, "6 days ago"},
		{30 * 24 * time.Hour, "Nov 4"},
		{400 * 24 * time.Hour, "Oct 30, 2025"},
	}
	for _, tt := range tests {
		if got := timeAgo(now, now.Add(-tt.ago)); got != tt.want {
			t.Errorf("timeAgo(%v ago) = %q, want %q", tt.ago, got, tt.want)
		}
	}
}

func TestPlural(t *testing.T) {
	for n, want := range map[int]string{0: "0 cheers", 1: "1 cheer", 2: "2 cheers"} {
		if got := plural(n, "cheer"); got != want {
			t.Errorf("plural(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestAvatarShowsThePictureOrTheInitial(t *testing.T) {
	img := string(avatar(`https://img.example/a.png?x="1"&y=2`, "Ada", "lg"))
	for _, want := range []string{`<img`, `avatar-lg`, `width="96"`, `src="https://img.example/a.png?x=&#34;1&#34;&amp;y=2"`, `alt=""`, `referrerpolicy="no-referrer"`} {
		if !strings.Contains(img, want) {
			t.Errorf("picture %q does not contain %q", img, want)
		}
	}

	for _, url := range []string{"", "javascript:alert(1)", "data:text/html,x"} {
		got := string(avatar(url, "ada", "sm"))
		if strings.Contains(got, "<img") || !strings.Contains(got, ">A<") {
			t.Errorf("avatar(%q) = %q, want the initial A and no image", url, got)
		}
	}

	if got := string(avatar("", "<script>", "bogus")); strings.Contains(got, "<script>") || !strings.Contains(got, "avatar-md") {
		t.Errorf("avatar with a bad name and size = %q", got)
	}
}

func TestDict(t *testing.T) {
	m, err := dict("a", 1, "b", "two")
	if err != nil || m["a"] != 1 || m["b"] != "two" {
		t.Errorf("dict = %v, %v", m, err)
	}
	if _, err := dict("a"); err == nil {
		t.Error("dict accepted an odd number of arguments")
	}
	if _, err := dict(1, 2); err == nil {
		t.Error("dict accepted a key that is not a string")
	}
}

func TestLinkText(t *testing.T) {
	tests := map[string]string{
		"https://example.com/ada/": "example.com/ada",
		"http://example.com":       "example.com",
		"https://example.com/a/b":  "example.com/a/b",
		"not a url":                "not a url",
	}
	for in, want := range tests {
		if got := linkText(in); got != want {
			t.Errorf("linkText(%q) = %q, want %q", in, got, want)
		}
	}
}
