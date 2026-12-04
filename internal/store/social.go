package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/adkham01/goals-hub/internal/model"
)

// Like records that userID cheered an update and returns the update's new like count.
// It returns model.ErrNotFound for an unknown update and model.ErrOwnUpdate for your own.
func (s *Store) Like(ctx context.Context, userID, updateID int) (int, error) {
	var owner int
	err := s.db.QueryRowContext(ctx, `SELECT user_id FROM aspiration_updates WHERE id = $1`, updateID).Scan(&owner)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, model.ErrNotFound
	case err != nil:
		return 0, fmt.Errorf("like: %w", err)
	case owner == userID:
		return 0, model.ErrOwnUpdate
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO likes (user_id, update_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, updateID); err != nil {
		return 0, fmt.Errorf("like: %w", err)
	}
	return s.likeCount(ctx, updateID)
}

// Unlike removes userID's cheer and returns the update's new like count.
func (s *Store) Unlike(ctx context.Context, userID, updateID int) (int, error) {
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM likes WHERE user_id = $1 AND update_id = $2`, userID, updateID); err != nil {
		return 0, fmt.Errorf("unlike: %w", err)
	}
	return s.likeCount(ctx, updateID)
}

func (s *Store) likeCount(ctx context.Context, updateID int) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM likes WHERE update_id = $1`, updateID).Scan(&n)
	return n, err
}

// Follow makes followerID follow the user with the given username and returns that user's new
// follower count. It returns model.ErrNotFound for an unknown user and model.ErrSelfFollow
// when you try to follow yourself.
func (s *Store) Follow(ctx context.Context, followerID int, username string) (int, error) {
	followedID, err := s.userID(ctx, username)
	if err != nil {
		return 0, err
	}
	if followedID == followerID {
		return 0, model.ErrSelfFollow
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO followers (follower_id, followed_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		followerID, followedID); err != nil {
		return 0, fmt.Errorf("follow: %w", err)
	}
	return s.followerCount(ctx, followedID)
}

// Unfollow stops followerID following the user with the given username and returns that user's
// new follower count.
func (s *Store) Unfollow(ctx context.Context, followerID int, username string) (int, error) {
	followedID, err := s.userID(ctx, username)
	if err != nil {
		return 0, err
	}
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM followers WHERE follower_id = $1 AND followed_id = $2`, followerID, followedID); err != nil {
		return 0, fmt.Errorf("unfollow: %w", err)
	}
	return s.followerCount(ctx, followedID)
}

// FollowInfo returns whether viewerID follows userID, how many followers userID has and the
// most recent ones.
func (s *Store) FollowInfo(ctx context.Context, viewerID, userID int) (model.FollowInfo, error) {
	var info model.FollowInfo
	if viewerID != 0 {
		err := s.db.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM followers WHERE follower_id = $1 AND followed_id = $2)`,
			viewerID, userID).Scan(&info.IsFollowing)
		if err != nil {
			return model.FollowInfo{}, fmt.Errorf("follow info: %w", err)
		}
	}

	count, err := s.followerCount(ctx, userID)
	if err != nil {
		return model.FollowInfo{}, fmt.Errorf("follow info: %w", err)
	}
	info.Count = count

	rows, err := s.db.QueryContext(ctx, `
		SELECT COALESCE(u.username, ''), COALESCE(u.profile_image_url, '')
		FROM followers f
		JOIN users u ON u.id = f.follower_id
		WHERE f.followed_id = $1
		ORDER BY f.created_at DESC, f.follower_id DESC
		LIMIT 10`, userID)
	if err != nil {
		return model.FollowInfo{}, fmt.Errorf("follow info: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var f model.Follower
		if err := rows.Scan(&f.Username, &f.ProfileImageURL); err != nil {
			return model.FollowInfo{}, err
		}
		info.Recent = append(info.Recent, f)
	}
	return info, rows.Err()
}

func (s *Store) followerCount(ctx context.Context, userID int) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM followers WHERE followed_id = $1`, userID).Scan(&n)
	return n, err
}

func (s *Store) userID(ctx context.Context, username string) (int, error) {
	var id int
	err := s.db.QueryRowContext(ctx, `SELECT id FROM users WHERE username = $1`, username).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, model.ErrNotFound
	}
	return id, err
}
