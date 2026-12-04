package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/adkham01/goals-hub/internal/model"
)

// updateColumns lists the columns scanned by scanUpdate. $1 is the viewing user's ID (0 when
// signed out), which decides the liked and is_own_post flags.
const updateColumns = `au.id, COALESCE(u.username, ''), COALESCE(u.display_name, ''), COALESCE(u.profile_image_url, ''),
	au.content, au.created_at,
	(SELECT COUNT(*) FROM likes l WHERE l.update_id = au.id),
	(SELECT COUNT(*) FROM comments c WHERE c.update_id = au.id),
	EXISTS (SELECT 1 FROM likes l WHERE l.update_id = au.id AND l.user_id = $1),
	COALESCE(au.user_id = $1, false),
	COALESCE(u.is_banned, false)`

func scanUpdate(row rowScanner) (model.Update, error) {
	var u model.Update
	err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.ProfileImageURL, &u.Content, &u.CreatedAt,
		&u.LikeCount, &u.CommentCount, &u.Liked, &u.IsOwnPost, &u.AuthorBanned)
	return u, err
}

func scanUpdates(rows *sql.Rows) ([]model.Update, error) {
	defer rows.Close()
	var updates []model.Update
	for rows.Next() {
		u, err := scanUpdate(rows)
		if err != nil {
			return nil, err
		}
		updates = append(updates, u)
	}
	return updates, rows.Err()
}

// RecentUpdates returns the latest update of each user who isn't banned, newest first.
func (s *Store) RecentUpdates(ctx context.Context, viewerID, limit int) ([]model.Update, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+updateColumns+`
		FROM aspiration_updates au
		JOIN users u ON u.id = au.user_id
		WHERE u.is_banned IS NOT TRUE
		  AND au.id = (SELECT x.id FROM aspiration_updates x
		               WHERE x.user_id = au.user_id
		               ORDER BY x.created_at DESC, x.id DESC LIMIT 1)
		ORDER BY au.created_at DESC, au.id DESC
		LIMIT $2`, viewerID, limit)
	if err != nil {
		return nil, fmt.Errorf("query recent updates: %w", err)
	}
	return scanUpdates(rows)
}

// UserUpdates returns one page of a user's updates, newest first.
func (s *Store) UserUpdates(ctx context.Context, viewerID, userID, limit, offset int) ([]model.Update, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+updateColumns+`
		FROM aspiration_updates au
		JOIN users u ON u.id = au.user_id
		WHERE au.user_id = $2
		ORDER BY au.created_at DESC, au.id DESC
		LIMIT $3 OFFSET $4`, viewerID, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("query user updates: %w", err)
	}
	return scanUpdates(rows)
}

// CountUserUpdates returns how many updates a user has posted.
func (s *Store) CountUserUpdates(ctx context.Context, userID int) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM aspiration_updates WHERE user_id = $1`, userID).Scan(&n)
	return n, err
}

// Update returns one update, or model.ErrNotFound.
func (s *Store) Update(ctx context.Context, viewerID, id int) (model.Update, error) {
	u, err := scanUpdate(s.db.QueryRowContext(ctx, `
		SELECT `+updateColumns+`
		FROM aspiration_updates au
		JOIN users u ON u.id = au.user_id
		WHERE au.id = $2`, viewerID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return model.Update{}, model.ErrNotFound
	}
	return u, err
}

// OwnedUpdateContent returns the text of an update if userID wrote it, or model.ErrNotFound.
func (s *Store) OwnedUpdateContent(ctx context.Context, id, userID int) (string, error) {
	var content string
	err := s.db.QueryRowContext(ctx,
		`SELECT content FROM aspiration_updates WHERE id = $1 AND user_id = $2`, id, userID).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return "", model.ErrNotFound
	}
	return content, err
}

// CreateUpdate posts a new update.
func (s *Store) CreateUpdate(ctx context.Context, userID int, content string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO aspiration_updates (user_id, content) VALUES ($1, $2)`, userID, content)
	if err != nil {
		return fmt.Errorf("create update: %w", err)
	}
	return nil
}

// EditUpdate changes the text of an update that userID wrote, or returns model.ErrNotFound.
func (s *Store) EditUpdate(ctx context.Context, id, userID int, content string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE aspiration_updates SET content = $1 WHERE id = $2 AND user_id = $3`, content, id, userID)
	if err != nil {
		return fmt.Errorf("edit update: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// DeleteUpdate deletes an update that userID wrote, together with its comments and likes.
// It checks the owner first, so nobody can delete the comments or likes of someone else's
// update. It returns model.ErrNotFound if the update doesn't exist or belongs to someone else.
func (s *Store) DeleteUpdate(ctx context.Context, id, userID int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("delete update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var owner int
	err = tx.QueryRowContext(ctx, `SELECT user_id FROM aspiration_updates WHERE id = $1 FOR UPDATE`, id).Scan(&owner)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return model.ErrNotFound
	case err != nil:
		return fmt.Errorf("delete update: %w", err)
	case owner != userID:
		return model.ErrNotFound
	}

	for _, q := range []string{
		`DELETE FROM comments WHERE update_id = $1`,
		`DELETE FROM likes WHERE update_id = $1`,
		`DELETE FROM aspiration_updates WHERE id = $1`,
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return fmt.Errorf("delete update: %w", err)
		}
	}
	return tx.Commit()
}
