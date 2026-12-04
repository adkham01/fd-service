package config_test

import (
	"strings"
	"testing"

	"github.com/adkham01/goals-hub/internal/config"
)

const goodSecret = "a-session-secret-that-is-at-least-32-characters-long"

func env(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func fullEnv() map[string]string {
	return map[string]string{
		"POSTGRES_URL":         "postgres://u:p@localhost:5432/db?sslmode=disable",
		"SESSION_SECRET":       goodSecret,
		"GOOGLE_CLIENT_ID":     "client-id",
		"GOOGLE_CLIENT_SECRET": "client-secret",
		"GOOGLE_REDIRECT_URL":  "http://localhost:8080/auth/google/callback",
	}
}

func TestLoadReadsEverySetting(t *testing.T) {
	vars := fullEnv()
	vars["PORT"] = "9090"
	vars["LOG_FORMAT"] = "JSON"

	cfg, err := config.Load(env(vars))
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.DatabaseURL != vars["POSTGRES_URL"] || cfg.SessionSecret != goodSecret {
		t.Errorf("database or secret not read: %+v", cfg)
	}
	if cfg.Google.ClientID != "client-id" || cfg.Google.ClientSecret != "client-secret" ||
		cfg.Google.RedirectURL != vars["GOOGLE_REDIRECT_URL"] {
		t.Errorf("Google settings not read: %+v", cfg.Google)
	}
	if cfg.Port != "9090" || cfg.Addr() != ":9090" {
		t.Errorf("Port = %q, Addr() = %q, want 9090 and :9090", cfg.Port, cfg.Addr())
	}
	if cfg.LogFormat != "json" {
		t.Errorf("LogFormat = %q, want json (lower-cased)", cfg.LogFormat)
	}
}

func TestLoadDefaultsThePortTo8080(t *testing.T) {
	cfg, err := config.Load(env(fullEnv()))
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Port != "8080" || cfg.Addr() != ":8080" {
		t.Errorf("Port = %q, Addr() = %q, want 8080 and :8080", cfg.Port, cfg.Addr())
	}
}

func TestLoadTrimsWhitespace(t *testing.T) {
	vars := fullEnv()
	vars["GOOGLE_CLIENT_ID"] = "  client-id \n"
	cfg, err := config.Load(env(vars))
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Google.ClientID != "client-id" {
		t.Errorf("ClientID = %q, want it trimmed", cfg.Google.ClientID)
	}
}

func TestLoadListsEveryMissingVariableAtOnce(t *testing.T) {
	_, err := config.Load(env(nil))
	if err == nil {
		t.Fatal("Load() with an empty environment returned no error")
	}
	for _, name := range []string{"POSTGRES_URL", "SESSION_SECRET", "GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "GOOGLE_REDIRECT_URL"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not mention %s", err, name)
		}
	}
}

func TestLoadRejectsBadValues(t *testing.T) {
	tests := []struct {
		name    string
		change  func(map[string]string)
		wantErr string
	}{
		{"short session secret", func(v map[string]string) { v["SESSION_SECRET"] = "too-short" }, "SESSION_SECRET must be at least 32"},
		{"port that is not a number", func(v map[string]string) { v["PORT"] = "http" }, "PORT must be a number"},
		{"port zero", func(v map[string]string) { v["PORT"] = "0" }, "PORT must be a number"},
		{"port too large", func(v map[string]string) { v["PORT"] = "70000" }, "PORT must be a number"},
		{"redirect URL without a scheme", func(v map[string]string) { v["GOOGLE_REDIRECT_URL"] = "localhost:8080/cb" }, "GOOGLE_REDIRECT_URL"},
		{"redirect URL that is relative", func(v map[string]string) { v["GOOGLE_REDIRECT_URL"] = "/auth/google/callback" }, "GOOGLE_REDIRECT_URL"},
		{"unknown log format", func(v map[string]string) { v["LOG_FORMAT"] = "xml" }, "LOG_FORMAT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vars := fullEnv()
			tt.change(vars)
			_, err := config.Load(env(vars))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Load() error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadReportsSeveralProblemsTogether(t *testing.T) {
	vars := fullEnv()
	vars["SESSION_SECRET"] = "short"
	vars["PORT"] = "x"
	_, err := config.Load(env(vars))
	if err == nil || !strings.Contains(err.Error(), "SESSION_SECRET") || !strings.Contains(err.Error(), "PORT") {
		t.Errorf("error %v should mention both SESSION_SECRET and PORT", err)
	}
}

func TestSecureCookiesFollowTheRedirectScheme(t *testing.T) {
	tests := map[string]bool{
		"http://localhost:8080/auth/google/callback":    false,
		"https://example.cloudfront.net/auth/google/cb": true,
		"HTTPS://EXAMPLE.COM/auth/google/callback":      true,
	}
	for redirect, want := range tests {
		vars := fullEnv()
		vars["GOOGLE_REDIRECT_URL"] = redirect
		cfg, err := config.Load(env(vars))
		if err != nil {
			t.Fatalf("Load(%q) error: %v", redirect, err)
		}
		if got := cfg.SecureCookies(); got != want {
			t.Errorf("SecureCookies() for %q = %v, want %v", redirect, got, want)
		}
	}
}

func TestOriginComesFromTheRedirectURL(t *testing.T) {
	vars := fullEnv()
	vars["GOOGLE_REDIRECT_URL"] = "https://d111.cloudfront.net/auth/google/callback"
	cfg, err := config.Load(env(vars))
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if got := cfg.Origin(); got != "https://d111.cloudfront.net" {
		t.Errorf("Origin() = %q, want https://d111.cloudfront.net", got)
	}
	if got := (config.Config{}).Origin(); got != "" {
		t.Errorf("Origin() of an empty config = %q, want empty", got)
	}
}

func TestDatabaseURL(t *testing.T) {
	if got, err := config.DatabaseURL(env(map[string]string{"POSTGRES_URL": " postgres://x "})); err != nil || got != "postgres://x" {
		t.Errorf("DatabaseURL() = %q, %v, want postgres://x", got, err)
	}
	if _, err := config.DatabaseURL(env(nil)); err == nil || !strings.Contains(err.Error(), "POSTGRES_URL") {
		t.Errorf("DatabaseURL() without the variable error = %v, want it to name POSTGRES_URL", err)
	}
}

func TestPort(t *testing.T) {
	if got, err := config.Port(env(nil)); err != nil || got != "8080" {
		t.Errorf("Port() default = %q, %v, want 8080", got, err)
	}
	if got, err := config.Port(env(map[string]string{"PORT": "3000"})); err != nil || got != "3000" {
		t.Errorf("Port() = %q, %v, want 3000", got, err)
	}
	if _, err := config.Port(env(map[string]string{"PORT": "abc"})); err == nil {
		t.Error("Port() accepted PORT=abc")
	}
}
