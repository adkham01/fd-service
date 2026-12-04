package model

import "time"

// BannedPlaceholder replaces the text of comments written by banned users.
const BannedPlaceholder = "(user banned)"

// Comment is a comment on an update. Replies holds its direct children.
type Comment struct {
	ID              int
	UpdateID        int
	UserID          int
	ParentID        *int
	Content         string
	CreatedAt       time.Time
	Username        string
	DisplayName     string
	ProfileImageURL string
	AuthorBanned    bool
	Replies         []*Comment
}

// Name returns the author's display name, falling back to the username.
func (c Comment) Name() string { return nameOf(c.DisplayName, c.Username) }

// BuildCommentTree nests a flat list of comments, oldest first, under their parents.
// The comments of banned users keep their place but lose their text. A reply whose
// parent is not in the list is kept as a top-level comment instead of being dropped.
func BuildCommentTree(flat []Comment) []*Comment {
	nodes := make([]*Comment, len(flat))
	byID := make(map[int]*Comment, len(flat))
	for i := range flat {
		c := flat[i]
		nodes[i] = &c
		byID[c.ID] = &c
	}

	var roots []*Comment
	for _, c := range nodes {
		if c.AuthorBanned {
			c.Content = BannedPlaceholder
		}
		if c.ParentID != nil {
			if parent, ok := byID[*c.ParentID]; ok && parent != c {
				parent.Replies = append(parent.Replies, c)
				continue
			}
		}
		roots = append(roots, c)
	}
	return roots
}

// CountComments returns the number of comments in a tree, replies included.
func CountComments(roots []*Comment) int {
	total := len(roots)
	for _, c := range roots {
		total += CountComments(c.Replies)
	}
	return total
}
