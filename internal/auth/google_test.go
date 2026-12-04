package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/oauth2"
)

// fakeGoogle starts a server that plays Google's token and user info endpoints.
func fakeGoogle(t *testing.T, token, userInfo http.HandlerFunc) *Google {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/token", token)
	mux.HandleFunc("/userinfo", userInfo)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	g := NewGoogle("client-id", "client-secret", "http://localhost:8080/auth/google/callback")
	g.config.Endpoint = oauth2.Endpoint{AuthURL: srv.URL + "/auth", TokenURL: srv.URL + "/token"}
	g.userInfoURL = srv.URL + "/userinfo"
	return g
}

func okToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"access_token":"the-token","token_type":"Bearer","expires_in":3600}`))
}

func userInfo(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer the-token" {
			http.Error(w, "missing token", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}
}

func TestAuthCodeURL(t *testing.T) {
	g := NewGoogle("client-id", "client-secret", "http://localhost:8080/auth/google/callback")

	u, err := url.Parse(g.AuthCodeURL("the-state"))
	if err != nil {
		t.Fatalf("AuthCodeURL is not a URL: %v", err)
	}
	q := u.Query()

	if u.Host != "accounts.google.com" {
		t.Errorf("host = %q, want accounts.google.com", u.Host)
	}
	if q.Get("state") != "the-state" || q.Get("client_id") != "client-id" ||
		q.Get("redirect_uri") != "http://localhost:8080/auth/google/callback" || q.Get("response_type") != "code" {
		t.Errorf("unexpected query: %v", q)
	}
	scope := q.Get("scope")
	if !strings.Contains(scope, "userinfo.email") || !strings.Contains(scope, "userinfo.profile") {
		t.Errorf("scope = %q, want the email and profile scopes", scope)
	}
}

func TestExchangeReturnsTheVerifiedIdentity(t *testing.T) {
	var gotForm url.Values
	g := fakeGoogle(t,
		func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			gotForm = r.PostForm
			okToken(w, r)
		},
		userInfo(`{"email":"ada@example.com","verified_email":true,"name":"Ada Lovelace","picture":"https://example.com/ada.png"}`))

	id, err := g.Exchange(context.Background(), "the-code")
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}

	want := Identity{Email: "ada@example.com", Name: "Ada Lovelace", Picture: "https://example.com/ada.png"}
	if id != want {
		t.Errorf("identity = %+v, want %+v", id, want)
	}
	if gotForm.Get("code") != "the-code" || gotForm.Get("grant_type") != "authorization_code" {
		t.Errorf("token request form = %v, want the code and grant_type=authorization_code", gotForm)
	}
}

func TestExchangeRejectsAnUnverifiedEmail(t *testing.T) {
	g := fakeGoogle(t, okToken, userInfo(`{"email":"ada@example.com","verified_email":false}`))

	_, err := g.Exchange(context.Background(), "code")

	if !errors.Is(err, ErrUnverifiedEmail) {
		t.Errorf("error = %v, want ErrUnverifiedEmail", err)
	}
}

func TestExchangeRejectsAMissingEmail(t *testing.T) {
	g := fakeGoogle(t, okToken, userInfo(`{"verified_email":true,"name":"No Email"}`))

	if _, err := g.Exchange(context.Background(), "code"); err == nil {
		t.Error("Exchange accepted a user info response without an email")
	}
}

func TestExchangeFailsWhenTheTokenRequestIsRejected(t *testing.T) {
	g := fakeGoogle(t,
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		},
		userInfo(`{}`))

	_, err := g.Exchange(context.Background(), "expired-code")

	if err == nil || !strings.Contains(err.Error(), "exchange authorization code") {
		t.Errorf("error = %v, want an authorization code exchange error", err)
	}
}

func TestExchangeFailsWhenUserInfoFails(t *testing.T) {
	g := fakeGoogle(t, okToken, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})

	_, err := g.Exchange(context.Background(), "code")

	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("error = %v, want one that mentions status 500", err)
	}
}

func TestExchangeFailsOnMalformedUserInfo(t *testing.T) {
	g := fakeGoogle(t, okToken, userInfo(`not json`))

	if _, err := g.Exchange(context.Background(), "code"); err == nil {
		t.Error("Exchange accepted malformed user info")
	}
}

func TestExchangeStopsWhenTheContextIsCancelled(t *testing.T) {
	g := fakeGoogle(t, okToken, userInfo(`{}`))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := g.Exchange(ctx, "code"); err == nil {
		t.Error("Exchange ignored a cancelled context")
	}
}
