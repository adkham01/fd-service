package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/adkham01/goals-hub/internal/model"
)

// userColumns lists the columns scanned by scanUser. NULL text columns become empty strings.
const userColumns = `id, email, COALESCE(username, ''), COALESCE(display_name, ''), COALESCE(bio, ''),
	COALESCE(bio_link, ''), COALESCE(life_aspirations, ''), COALESCE(things_i_like_to_do, ''),
	COALESCE(profile_image_url, ''), COALESCE(is_banned, false)`

func scanUser(row rowScanner) (model.User, error) {
	var u model.User
	err := row.Scan(&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.Bio, &u.BioLink,
		&u.LifeAspirations, &u.ThingsILikeToDo, &u.ProfileImageURL, &u.IsBanned)
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, model.ErrNotFound
	}
	return u, err
}

// UserByEmail returns the user with the given email, or model.ErrNotFound.
func (s *Store) UserByEmail(ctx context.Context, email string) (model.User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email))
}

// UserByUsername returns the user with the given username, or model.ErrNotFound.
func (s *Store) UserByUsername(ctx context.Context, username string) (model.User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE username = $1`, username))
}

// SignIn returns the user for a Google identity. A new account gets a random username and
// created is true; an existing account gets its profile picture refreshed.
func (s *Store) SignIn(ctx context.Context, email, picture string) (user model.User, created bool, err error) {
	user, err = s.UserByEmail(ctx, email)
	switch {
	case err == nil:
		if picture != "" && picture != user.ProfileImageURL {
			if _, err := s.db.ExecContext(ctx, `UPDATE users SET profile_image_url = $1 WHERE id = $2`, picture, user.ID); err != nil {
				return model.User{}, false, fmt.Errorf("update profile picture: %w", err)
			}
			user.ProfileImageURL = picture
		}
		return user, false, nil
	case !errors.Is(err, model.ErrNotFound):
		return model.User{}, false, err
	}
	return s.createUser(ctx, email, picture)
}

// createUser inserts a new account with a random username, retrying on the rare name clash.
func (s *Store) createUser(ctx context.Context, email, picture string) (model.User, bool, error) {
	for range 5 {
		_, err := s.db.ExecContext(ctx,
			`INSERT INTO users (email, profile_image_url, username) VALUES ($1, NULLIF($2, ''), $3)`,
			email, picture, model.RandomUsername())
		switch {
		case err == nil:
			u, err := s.UserByEmail(ctx, email)
			return u, true, err
		case isUniqueViolation(err, "users_username_key"):
			continue
		case isUniqueViolation(err, "users_email_key"):
			// Two first sign-ins raced; the other one created the account.
			u, err := s.UserByEmail(ctx, email)
			return u, false, err
		default:
			return model.User{}, false, fmt.Errorf("create user: %w", err)
		}
	}
	return model.User{}, false, errors.New("create user: could not generate a unique username")
}

// UpdateProfile saves the editable profile fields. Empty optional fields are stored as NULL.
// It returns model.ErrUsernameTaken if another account already uses the username.
func (s *Store) UpdateProfile(ctx context.Context, userID int, p model.ProfileUpdate) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE users
		SET username = $1, display_name = $2, bio = NULLIF($3, ''), bio_link = NULLIF($4, ''),
		    life_aspirations = NULLIF($5, ''), things_i_like_to_do = NULLIF($6, '')
		WHERE id = $7`,
		p.Username, p.DisplayName, p.Bio, p.BioLink, p.LifeAspirations, p.ThingsILikeToDo, userID)
	switch {
	case isUniqueViolation(err, "users_username_key"):
		return model.ErrUsernameTaken
	case err != nil:
		return fmt.Errorf("update profile: %w", err)
	}
	return nil
}

// IsAdmin reports whether the email belongs to an administrator.
func (s *Store) IsAdmin(ctx context.Context, email string) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM administrators WHERE email = $1)`, email).Scan(&ok)
	return ok, err
}

// SetBanned bans or unbans a user and returns the user's username.
func (s *Store) SetBanned(ctx context.Context, userID int, banned bool) (string, error) {
	var username string
	err := s.db.QueryRowContext(ctx,
		`UPDATE users SET is_banned = $2 WHERE id = $1 RETURNING COALESCE(username, '')`,
		userID, banned).Scan(&username)
	if errors.Is(err, sql.ErrNoRows) {
		return "", model.ErrNotFound
	}
	return username, err
}

// RecentUsers returns the newest accounts that aren't banned.
func (s *Store) RecentUsers(ctx context.Context, limit int) ([]model.UserSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, COALESCE(username, ''), COALESCE(display_name, ''), COALESCE(profile_image_url, '')
		FROM users
		WHERE is_banned IS NOT TRUE
		ORDER BY id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("query recent users: %w", err)
	}
	defer rows.Close()

	var users []model.UserSummary
	for rows.Next() {
		var u model.UserSummary
		if err := rows.Scan(&u.ID, &u.Username, &u.DisplayName, &u.ProfileImageURL); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}
