package model

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

var usernamePattern = regexp.MustCompile(`^[a-z0-9_]{3,30}$`)

// Limits for the profile form. The first three mirror the database column sizes.
const (
	maxDisplayName = 100
	maxBioLink     = 255
	maxBio         = 160
	maxLongText    = 2000
)

// ProfileUpdate holds the profile fields a user can edit.
type ProfileUpdate struct {
	Username        string
	DisplayName     string
	Bio             string
	BioLink         string
	LifeAspirations string
	ThingsILikeToDo string
}

// FieldError is a validation message for one form field.
type FieldError struct {
	Field   string // form field name, such as "username"
	Message string
}

// Normalize trims whitespace and lower-cases the username.
func (p ProfileUpdate) Normalize() ProfileUpdate {
	p.Username = strings.ToLower(strings.TrimSpace(p.Username))
	p.DisplayName = strings.TrimSpace(p.DisplayName)
	p.Bio = strings.TrimSpace(p.Bio)
	p.BioLink = strings.TrimSpace(p.BioLink)
	p.LifeAspirations = strings.TrimSpace(p.LifeAspirations)
	p.ThingsILikeToDo = strings.TrimSpace(p.ThingsILikeToDo)
	return p
}

// Validate returns one error per invalid field, in the order the fields appear in the form.
func (p ProfileUpdate) Validate() []FieldError {
	var errs []FieldError
	add := func(field, message string) { errs = append(errs, FieldError{field, message}) }

	if !usernamePattern.MatchString(p.Username) {
		add("username", "Username must be 3 to 30 characters: lowercase letters, digits or underscores.")
	}
	if tooLong(p.DisplayName, maxDisplayName) {
		add("display_name", "Display name can be at most 100 characters.")
	}
	if tooLong(p.Bio, maxBio) {
		add("bio", "Bio can be at most 160 characters.")
	}
	if p.BioLink != "" && (tooLong(p.BioLink, maxBioLink) || !isWebURL(p.BioLink)) {
		add("bio_link", "Bio link must be a web address starting with http:// or https://.")
	}
	if tooLong(p.LifeAspirations, maxLongText) {
		add("life_aspirations", "Life aspirations can be at most 2000 characters.")
	}
	if tooLong(p.ThingsILikeToDo, maxLongText) {
		add("things_i_like_to_do", "Things I like to do can be at most 2000 characters.")
	}
	return errs
}

func tooLong(s string, max int) bool { return utf8.RuneCountInString(s) > max }

func isWebURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
