// Package model defines the data types shared by the store, the handlers and the templates.
package model

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Errors returned by the store and interpreted by the handlers.
var (
	ErrNotFound      = errors.New("not found")
	ErrUsernameTaken = errors.New("username already taken")
	ErrOwnUpdate     = errors.New("cannot cheer your own update")
	ErrSelfFollow    = errors.New("cannot follow yourself")
)

// User is a registered account. Optional text columns are empty strings when NULL.
type User struct {
	ID              int
	Email           string
	Username        string
	DisplayName     string
	Bio             string
	BioLink         string
	LifeAspirations string
	ThingsILikeToDo string
	ProfileImageURL string
	IsBanned        bool
}

// Name returns the display name, falling back to the username.
func (u User) Name() string { return nameOf(u.DisplayName, u.Username) }

// UserSummary is a user shown in a grid or list.
type UserSummary struct {
	ID              int
	Username        string
	DisplayName     string
	ProfileImageURL string
}

// Name returns the display name, falling back to the username.
func (u UserSummary) Name() string { return nameOf(u.DisplayName, u.Username) }

// Follower is a user who follows another user.
type Follower struct {
	Username        string
	ProfileImageURL string
}

// FollowInfo describes who follows a user, as seen by one viewer.
type FollowInfo struct {
	IsFollowing bool
	Count       int
	Recent      []Follower
}

// Update is one aspiration update with its author and counters.
type Update struct {
	ID              int
	Username        string
	DisplayName     string
	ProfileImageURL string
	Content         string
	CreatedAt       time.Time
	LikeCount       int
	CommentCount    int
	Liked           bool
	IsOwnPost       bool
	AuthorBanned    bool
}

// Name returns the author's display name, falling back to the username.
func (u Update) Name() string { return nameOf(u.DisplayName, u.Username) }

func nameOf(displayName, username string) string {
	if strings.TrimSpace(displayName) != "" {
		return displayName
	}
	return username
}

// Initial returns the upper-case first letter of s, or "?" when s is empty.
func Initial(s string) string {
	r, _ := utf8.DecodeRuneInString(strings.TrimSpace(s))
	if r == utf8.RuneError {
		return "?"
	}
	return string(unicode.ToUpper(r))
}
