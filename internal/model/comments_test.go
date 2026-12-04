package model_test

import (
	"testing"

	"github.com/adkham01/goals-hub/internal/model"
)

func intPtr(i int) *int { return &i }

func ids(comments []*model.Comment) []int {
	out := make([]int, len(comments))
	for i, c := range comments {
		out[i] = c.ID
	}
	return out
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestBuildCommentTreeNestsRepliesUnderTheirParents(t *testing.T) {
	flat := []model.Comment{
		{ID: 1, Content: "root A"},
		{ID: 2, ParentID: intPtr(1), Content: "reply to A"},
		{ID: 3, ParentID: intPtr(2), Content: "reply to the reply"},
		{ID: 4, Content: "root B"},
		{ID: 5, ParentID: intPtr(1), Content: "second reply to A"},
	}

	roots := model.BuildCommentTree(flat)

	if got := ids(roots); !equalInts(got, []int{1, 4}) {
		t.Fatalf("root IDs = %v, want [1 4]", got)
	}
	if got := ids(roots[0].Replies); !equalInts(got, []int{2, 5}) {
		t.Errorf("replies to comment 1 = %v, want [2 5] in the original order", got)
	}
	if got := ids(roots[0].Replies[0].Replies); !equalInts(got, []int{3}) {
		t.Errorf("replies to comment 2 = %v, want [3]", got)
	}
	if len(roots[1].Replies) != 0 {
		t.Errorf("comment 4 has replies %v, want none", ids(roots[1].Replies))
	}
	if got := model.CountComments(roots); got != 5 {
		t.Errorf("CountComments = %d, want 5", got)
	}
}

func TestBuildCommentTreeMasksBannedAuthorsButKeepsTheirReplies(t *testing.T) {
	flat := []model.Comment{
		{ID: 1, Content: "spam", AuthorBanned: true},
		{ID: 2, ParentID: intPtr(1), Content: "a good reply"},
	}

	roots := model.BuildCommentTree(flat)

	if roots[0].Content != model.BannedPlaceholder {
		t.Errorf("banned comment text = %q, want %q", roots[0].Content, model.BannedPlaceholder)
	}
	if len(roots[0].Replies) != 1 || roots[0].Replies[0].Content != "a good reply" {
		t.Errorf("the reply to a banned comment should stay: %+v", roots[0].Replies)
	}
}

func TestBuildCommentTreeDoesNotChangeItsInput(t *testing.T) {
	flat := []model.Comment{
		{ID: 1, Content: "spam", AuthorBanned: true},
		{ID: 2, ParentID: intPtr(1), Content: "reply"},
	}

	model.BuildCommentTree(flat)

	if flat[0].Content != "spam" || flat[0].Replies != nil {
		t.Errorf("input was modified: %+v", flat[0])
	}
}

func TestBuildCommentTreeKeepsRepliesWhoseParentIsMissing(t *testing.T) {
	flat := []model.Comment{
		{ID: 1, Content: "root"},
		{ID: 2, ParentID: intPtr(99), Content: "orphan"},
	}

	roots := model.BuildCommentTree(flat)

	if got := ids(roots); !equalInts(got, []int{1, 2}) {
		t.Errorf("root IDs = %v, want the orphan kept as a top-level comment: [1 2]", got)
	}
}

func TestBuildCommentTreeSurvivesACommentThatIsItsOwnParent(t *testing.T) {
	roots := model.BuildCommentTree([]model.Comment{{ID: 1, ParentID: intPtr(1)}})

	if len(roots) != 1 || len(roots[0].Replies) != 0 {
		t.Errorf("got %+v, want a single top-level comment without replies", roots)
	}
}

func TestBuildCommentTreeWithNoComments(t *testing.T) {
	if roots := model.BuildCommentTree(nil); len(roots) != 0 {
		t.Errorf("got %d roots, want 0", len(roots))
	}
	if got := model.CountComments(nil); got != 0 {
		t.Errorf("CountComments(nil) = %d, want 0", got)
	}
}
