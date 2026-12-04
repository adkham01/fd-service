// Package config reads the application settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	defaultPort            = "8080"
	minSessionSecretLength = 32
)

// Config holds every setting the server needs.
type Config struct {
	Port          string
	DatabaseURL   string
	SessionSecret string
	LogFormat     string // "text" (default) or "json"
	Google        Google
}

// Google holds the OAuth client settings.
type Google struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

// Load reads the full server configuration using getenv (usually os.Getenv).
// It reports every problem at once so that one run is enough to fix the setup.
func Load(getenv func(string) string) (Config, error) {
	get := func(key string) string { return strings.TrimSpace(getenv(key)) }
	cfg := Config{
		Port:          get("PORT"),
		DatabaseURL:   get("POSTGRES_URL"),
		SessionSecret: get("SESSION_SECRET"),
		LogFormat:     strings.ToLower(get("LOG_FORMAT")),
		Google: Google{
			ClientID:     get("GOOGLE_CLIENT_ID"),
			ClientSecret: get("GOOGLE_CLIENT_SECRET"),
			RedirectURL:  get("GOOGLE_REDIRECT_URL"),
		},
	}

	var problems []error

	var missing []string
	for _, v := range []struct{ name, value string }{
		{"POSTGRES_URL", cfg.DatabaseURL},
		{"SESSION_SECRET", cfg.SessionSecret},
		{"GOOGLE_CLIENT_ID", cfg.Google.ClientID},
		{"GOOGLE_CLIENT_SECRET", cfg.Google.ClientSecret},
		{"GOOGLE_REDIRECT_URL", cfg.Google.RedirectURL},
	} {
		if v.value == "" {
			missing = append(missing, v.name)
		}
	}
	if len(missing) > 0 {
		problems = append(problems, fmt.Errorf("missing environment variables: %s", strings.Join(missing, ", ")))
	}

	if cfg.SessionSecret != "" && len(cfg.SessionSecret) < minSessionSecretLength {
		problems = append(problems, fmt.Errorf(
			"SESSION_SECRET must be at least %d characters (generate one with: openssl rand -base64 48)",
			minSessionSecretLength))
	}

	if cfg.Google.RedirectURL != "" {
		if _, err := originOf(cfg.Google.RedirectURL); err != nil {
			problems = append(problems, fmt.Errorf("GOOGLE_REDIRECT_URL: %w", err))
		}
	}

	port, err := parsePort(cfg.Port)
	if err != nil {
		problems = append(problems, err)
	}
	cfg.Port = port

	switch cfg.LogFormat {
	case "", "text", "json":
	default:
		problems = append(problems, fmt.Errorf("LOG_FORMAT must be \"text\" or \"json\", got %q", cfg.LogFormat))
	}

	if len(problems) > 0 {
		return Config{}, errors.Join(problems...)
	}
	return cfg, nil
}

// DatabaseURL reads only the database setting, for commands that don't start the server.
func DatabaseURL(getenv func(string) string) (string, error) {
	u := strings.TrimSpace(getenv("POSTGRES_URL"))
	if u == "" {
		return "", errors.New("missing environment variable: POSTGRES_URL")
	}
	return u, nil
}

// Port reads only the listen port, for the health check command.
func Port(getenv func(string) string) (string, error) {
	return parsePort(strings.TrimSpace(getenv("PORT")))
}

// Addr returns the address to listen on, such as ":8080".
func (c Config) Addr() string { return ":" + c.Port }

// SecureCookies reports whether the site is served over HTTPS, judging by the OAuth redirect URL.
func (c Config) SecureCookies() bool {
	return strings.HasPrefix(strings.ToLower(c.Google.RedirectURL), "https://")
}

// Origin returns the public origin of the site, such as "https://example.com", taken from the
// OAuth redirect URL. It is empty if the URL is invalid; Load rejects that case.
func (c Config) Origin() string {
	origin, err := originOf(c.Google.RedirectURL)
	if err != nil {
		return ""
	}
	return origin
}

func parsePort(s string) (string, error) {
	if s == "" {
		return defaultPort, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 65535 {
		return defaultPort, fmt.Errorf("PORT must be a number between 1 and 65535, got %q", s)
	}
	return strconv.Itoa(n), nil
}

func originOf(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid URL %q", raw)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%q must be an absolute http or https URL", raw)
	}
	return u.Scheme + "://" + u.Host, nil
}
