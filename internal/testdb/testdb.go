// Package testdb gives tests a private PostgreSQL schema to work in. Only tests import it.
package testdb

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq" // registers the "postgres" driver
)

// DSN returns a connection string for a new, empty schema in the database that the
// TEST_DATABASE_URL environment variable points to, and drops the schema when the test ends.
// Each test gets its own schema, so tests never see each other's data and the rest of the
// database is never touched. The test is skipped when TEST_DATABASE_URL is not set.
func DSN(t testing.TB) string {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping the database test (run `make test-integration`)")
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Fatalf("TEST_DATABASE_URL must be a postgres:// URL, got %q", base)
	}

	admin, err := sql.Open("postgres", base)
	if err != nil {
		t.Fatalf("open the test database: %v", err)
	}
	schema := fmt.Sprintf("test_%d_%s", os.Getpid(), strings.ToLower(rand.Text()[:10]))
	ctx := context.Background()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		_ = admin.Close()
		t.Fatalf("create schema %s: %v", schema, err)
	}
	t.Cleanup(func() {
		_, _ = admin.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE")
		_ = admin.Close()
	})

	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}
