package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/adkham01/goals-hub/internal/config"
	"github.com/adkham01/goals-hub/internal/store"
)

// migrate applies the database migrations that are built into the binary, or with the argument
// "status" lists which ones have been applied.
func migrate(ctx context.Context, getenv func(string) string, args []string, out io.Writer) error {
	if len(args) > 1 || (len(args) == 1 && args[0] != "status") {
		return fmt.Errorf("usage: goals-hub migrate [status]")
	}
	dsn, err := config.DatabaseURL(getenv)
	if err != nil {
		return err
	}
	db, err := store.Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer func(db *sql.DB) {
		if err := db.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "goals-hub: close the database: %v\n", err)
		}
	}(db)

	if len(args) == 1 {
		states, err := store.MigrationStatus(ctx, db)
		if err != nil {
			return err
		}
		for _, s := range states {
			state := "pending"
			if s.Applied {
				state = "applied " + s.AppliedAt.Format(time.RFC3339)
			}
			if _, err := fmt.Fprintf(out, "%-40s %s\n", s.Name, state); err != nil {
				return err
			}
		}
		return nil
	}

	applied, err := store.Migrate(ctx, db)
	if err != nil {
		return err
	}
	if len(applied) == 0 {
		_, err = fmt.Fprintln(out, "database is up to date")
		return err
	}
	_, err = fmt.Fprintf(out, "applied %d migration(s): %v\n", len(applied), applied)
	return err
}
