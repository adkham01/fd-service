package handler

import "github.com/adkham01/goals-hub/internal/model"

// Base is embedded in the data of every page. It holds what the layout and the header need.
type Base struct {
	Title  string      // shown in the browser tab; empty for the homepage
	Viewer *model.User // the signed-in user, or nil
}

func newBase(title string, viewer model.User, signedIn bool) Base {
	b := Base{Title: title}
	if signedIn {
		b.Viewer = &viewer
	}
	return b
}

// pageView is the data of pages that show nothing but their text, such as the terms of use.
type pageView struct {
	Base
}

type homeView struct {
	Base
	Users   []model.UserSummary
	Updates []model.Update
}

type browseView struct {
	Base
	Users   []model.UserSummary
	Updates []model.Update
}

// profileView is the data of the own-profile page and of public profiles.
type profileView struct {
	Base
	Profile model.User
	Updates []model.Update
	Pager   model.Pager
	Follow  model.FollowInfo
	IsOwn   bool // the viewer is looking at their own profile
	IsAdmin bool // the viewer is an administrator
}

type updateView struct {
	Base
	Update        model.Update
	Comments      []CommentNode
	TotalComments int
}

// CommentNode is a comment plus what its template needs to draw the reply form.
type CommentNode struct {
	UpdateID int
	CanReply bool
	Comment  *model.Comment
}

// Child returns the node for one of the comment's replies.
func (n CommentNode) Child(c *model.Comment) CommentNode {
	n.Comment = c
	return n
}

type profileEditView struct {
	Base
	Form   model.ProfileUpdate
	Errors map[string]string // message per form field name
	Email  string
}

type editUpdateView struct {
	Base
	ID      int
	Content string
}

type errorView struct {
	Base
	Status    int
	Heading   string
	Message   string
	RequestID string
}
