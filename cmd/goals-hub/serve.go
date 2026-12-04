package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/adkham01/goals-hub/internal/auth"
	"github.com/adkham01/goals-hub/internal/config"
	"github.com/adkham01/goals-hub/internal/handler"
	"github.com/adkham01/goals-hub/internal/store"
	"github.com/adkham01/goals-hub/internal/view"
	"github.com/adkham01/goals-hub/web"
)

// serve runs the web server until ctx is cancelled, then finishes the requests in flight.
func serve(ctx context.Context, getenv func(string) string, logOut io.Writer) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}
	logger := newLogger(cfg.LogFormat, logOut)

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func(db *sql.DB) {
		if err := db.Close(); err != nil {
			logger.Error("close the database", "err", err)
		}
	}(db)
	logger.Info("connected to the database")

	views, err := view.New(web.FS)
	if err != nil {
		return err
	}
	h, err := handler.New(handler.Deps{
		Store:    store.New(db),
		Sessions: auth.NewSessions(cfg.SessionSecret, cfg.SecureCookies()),
		Provider: auth.NewGoogle(cfg.Google.ClientID, cfg.Google.ClientSecret, cfg.Google.RedirectURL),
		Views:    views,
		Logger:   logger,
		Origin:   cfg.Origin(),
		Secure:   cfg.SecureCookies(),
	})
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	errc := make(chan error, 1)
	go func() {
		logger.Info("server listening", "addr", srv.Addr)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("server stopped: %w", err)
	case <-ctx.Done():
	}

	// A SIGTERM from ECS or Docker: stop taking new connections and let requests finish.
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	return nil
}

func newLogger(format string, w io.Writer) *slog.Logger {
	if format == "json" {
		return slog.New(slog.NewJSONHandler(w, nil))
	}
	return slog.New(slog.NewTextHandler(w, nil))
}
