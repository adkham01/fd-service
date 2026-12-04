package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const googleUserInfoURL = "https://www.googleapis.com/oauth2/v2/userinfo"

// ErrUnverifiedEmail is returned when Google reports that the account's email is not verified.
var ErrUnverifiedEmail = errors.New("google account email is not verified")

// Identity is who Google says the user is.
type Identity struct {
	Email   string
	Name    string
	Picture string
}

// Provider signs users in with an external identity provider.
type Provider interface {
	// AuthCodeURL returns the URL to send the user to. state must come back unchanged.
	AuthCodeURL(state string) string
	// Exchange trades the authorization code for the user's identity.
	Exchange(ctx context.Context, code string) (Identity, error)
}

// Google signs users in with Google OAuth 2.0.
type Google struct {
	config      *oauth2.Config
	userInfoURL string
}

// NewGoogle creates a Google provider for the given OAuth client.
func NewGoogle(clientID, clientSecret, redirectURL string) *Google {
	return &Google{
		config: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Scopes: []string{
				"https://www.googleapis.com/auth/userinfo.email",
				"https://www.googleapis.com/auth/userinfo.profile",
			},
			Endpoint: google.Endpoint,
		},
		userInfoURL: googleUserInfoURL,
	}
}

// AuthCodeURL implements Provider.
func (g *Google) AuthCodeURL(state string) string {
	return g.config.AuthCodeURL(state)
}

// Exchange implements Provider. It requires a verified email address.
func (g *Google) Exchange(ctx context.Context, code string) (Identity, error) {
	token, err := g.config.Exchange(ctx, code)
	if err != nil {
		return Identity{}, fmt.Errorf("exchange authorization code: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.userInfoURL, nil)
	if err != nil {
		return Identity{}, err
	}
	resp, err := g.config.Client(ctx, token).Do(req)
	if err != nil {
		return Identity{}, fmt.Errorf("fetch user info: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Identity{}, fmt.Errorf("fetch user info: unexpected status %s", resp.Status)
	}

	var info struct {
		Email         string `json:"email"`
		VerifiedEmail bool   `json:"verified_email"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&info); err != nil {
		return Identity{}, fmt.Errorf("decode user info: %w", err)
	}
	if info.Email == "" {
		return Identity{}, errors.New("user info has no email address")
	}
	if !info.VerifiedEmail {
		return Identity{}, ErrUnverifiedEmail
	}
	return Identity{Email: info.Email, Name: info.Name, Picture: info.Picture}, nil
}
