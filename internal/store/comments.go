package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/adkham01/goals-hub/internal/model"
)

// Comments returns every comment on an update, oldest first, as a flat list.
// model.BuildCommentTree nests them.
func (s *Store) Comments(ctx context.Context, updateID int) ([]model.Comment, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.update_id, c.user_id, c.parent_id, c.content, c.created_at,
		       COALESCE(u.username, ''), COALESCE(u.display_name, ''), COALESCE(u.profile_image_url, ''),
		       COALESCE(u.is_banned, false)
		FROM comments c
		JOIN users u ON u.id = c.user_id
		WHERE c.update_id = $1
		ORDER BY c.created_at, c.id`, updateID)
	if err != nil {
		return nil, fmt.Errorf("query comments: %w", err)
	}
	defer rows.Close()

	var comments []model.Comment
	for rows.Next() {
		var (
			c      model.Comment
			parent sql.NullInt64
		)
		if err := rows.Scan(&c.ID, &c.UpdateID, &c.UserID, &parent, &c.Content, &c.CreatedAt,
			&c.Username, &c.DisplayName, &c.ProfileImageURL, &c.AuthorBanned); err != nil {
			return nil, err
		}
		if parent.Valid {
			id := int(parent.Int64)
			c.ParentID = &id
		}
		comments = append(comments, c)
	}
	return comments, rows.Err()
}

// AddComment adds a comment, or a reply when parentID is set. It returns model.ErrNotFound if
// the update doesn't exist or the parent comment belongs to a different update.
func (s *Store) AddComment(ctx context.Context, updateID, userID int, parentID *int, content string) error {
	var parent sql.NullInt64
	if parentID != nil {
		parent = sql.NullInt64{Int64: int64(*parentID), Valid: true}
	}

	var id int
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO comments (update_id, user_id, parent_id, content)
		SELECT $1::int, $2::int, $3::int, $4::text
		WHERE EXISTS (SELECT 1 FROM aspiration_updates WHERE id = $1::int)
		  AND ($3::int IS NULL OR EXISTS (SELECT 1 FROM comments WHERE id = $3::int AND update_id = $1::int))
		RETURNING id`, updateID, userID, parent, content).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return model.ErrNotFound
	case err != nil:
		return fmt.Errorf("add comment: %w", err)
	}
	return nil
}
