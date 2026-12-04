package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/adkham01/goals-hub/internal/testdb"
)

func env(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func runCmd(args []string, vars map[string]string) (stdout string, err error) {
	var out bytes.Buffer
	err = run(context.Background(), args, env(vars), &out, io.Discard)
	return out.String(), err
}

func TestRunHelp(t *testing.T) {
	for _, arg := range []string{"help", "-h", "--help"} {
		out, err := runCmd([]string{arg}, nil)
		if err != nil || !strings.Contains(out, "Usage: goals-hub") {
			t.Errorf("run(%q) = %q, %v, want the usage text", arg, out, err)
		}
	}
}

func TestRunRejectsAnUnknownCommand(t *testing.T) {
	_, err := runCmd([]string{"bogus"}, nil)

	if err == nil || !strings.Contains(err.Error(), `unknown command "bogus"`) || !strings.Contains(err.Error(), "Usage:") {
		t.Errorf("error = %v, want an unknown command error with the usage", err)
	}
}

func TestServeRefusesToStartWithABadConfiguration(t *testing.T) {
	for _, args := range [][]string{nil, {"serve"}} { // serve is the default command
		_, err := runCmd(args, nil)

		if err == nil || !strings.Contains(err.Error(), "invalid configuration") || !strings.Contains(err.Error(), "POSTGRES_URL") {
			t.Errorf("run(%v) error = %v, want it to explain the missing settings", args, err)
		}
	}
}

func TestMigrateChecksItsArguments(t *testing.T) {
	for _, args := range [][]string{{"migrate", "nonsense"}, {"migrate", "status", "extra"}} {
		_, err := runCmd(args, map[string]string{"POSTGRES_URL": "postgres://unused"})
		if err == nil || !strings.Contains(err.Error(), "usage: goals-hub migrate") {
			t.Errorf("run(%v) error = %v, want a usage error", args, err)
		}
	}
}

func TestMigrateNeedsTheDatabaseURL(t *testing.T) {
	_, err := runCmd([]string{"migrate"}, nil)

	if err == nil || !strings.Contains(err.Error(), "POSTGRES_URL") {
		t.Errorf("error = %v, want it to name POSTGRES_URL", err)
	}
}

func TestMigrateReportsAnUnreachableDatabase(t *testing.T) {
	_, err := runCmd([]string{"migrate"}, map[string]string{
		"POSTGRES_URL": "postgres://nobody:nothing@127.0.0.1:1/none?sslmode=disable&connect_timeout=1",
	})

	if err == nil || !strings.Contains(err.Error(), "database") {
		t.Errorf("error = %v, want a connection error", err)
	}
}

func TestMigrateAndStatus(t *testing.T) {
	vars := map[string]string{"POSTGRES_URL": testdb.DSN(t)}

	before, err := runCmd([]string{"migrate", "status"}, vars)
	if err != nil || !strings.Contains(before, "pending") {
		t.Fatalf("status before = %q, %v, want a pending migration", before, err)
	}

	out, err := runCmd([]string{"migrate"}, vars)
	if err != nil || !strings.Contains(out, "applied 1 migration(s)") {
		t.Fatalf("migrate = %q, %v", out, err)
	}
	again, err := runCmd([]string{"migrate"}, vars)
	if err != nil || !strings.Contains(again, "up to date") {
		t.Errorf("second migrate = %q, %v, want up to date", again, err)
	}
	after, err := runCmd([]string{"migrate", "status"}, vars)
	if err != nil || !strings.Contains(after, "applied 20") {
		t.Errorf("status after = %q, %v, want an applied migration", after, err)
	}
}

func portOf(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Port()
}

func TestHealthcheck(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			t.Errorf("health check asked for %q, want /healthz", r.URL.Path)
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	vars := map[string]string{"PORT": portOf(t, srv)}

	if _, err := runCmd([]string{"healthcheck"}, vars); err != nil {
		t.Errorf("a healthy server failed the check: %v", err)
	}

	status = http.StatusServiceUnavailable
	if _, err := runCmd([]string{"healthcheck"}, vars); err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("error = %v, want one that mentions status 503", err)
	}

	srv.Close()
	if _, err := runCmd([]string{"healthcheck"}, vars); err == nil {
		t.Error("a server that is down passed the check")
	}
}

func TestHealthcheckRejectsABadPort(t *testing.T) {
	if _, err := runCmd([]string{"healthcheck"}, map[string]string{"PORT": "abc"}); err == nil {
		t.Error("healthcheck accepted PORT=abc")
	}
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port
}

// The full server, started the way a container starts it: it must answer /healthz, then shut
// down cleanly when it receives the signal (here: a cancelled context).
func TestServeStartsAndShutsDownGracefully(t *testing.T) {
	dsn := testdb.DSN(t)
	port := freePort(t)
	vars := map[string]string{
		"POSTGRES_URL":         dsn,
		"SESSION_SECRET":       strings.Repeat("s", 40),
		"GOOGLE_CLIENT_ID":     "id",
		"GOOGLE_CLIENT_SECRET": "secret",
		"GOOGLE_REDIRECT_URL":  "http://127.0.0.1:" + port + "/auth/google/callback",
		"PORT":                 port,
		"LOG_FORMAT":           "json",
	}

	ctx, stop := context.WithCancel(context.Background())
	var logs bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- run(ctx, []string{"serve"}, env(vars), io.Discard, &logs) }()

	deadline := time.Now().Add(10 * time.Second)
	for {
		resp, err := http.Get("http://127.0.0.1:" + port + "/healthz")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		select {
		case err := <-done:
			t.Fatalf("the server stopped before it was ready: %v\n%s", err, logs.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server did not become healthy:\n%s", logs.String())
		}
		time.Sleep(50 * time.Millisecond)
	}

	if _, err := runCmd([]string{"healthcheck"}, map[string]string{"PORT": port}); err != nil {
		t.Errorf("healthcheck against the running server: %v", err)
	}

	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("the server returned an error on shutdown: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not shut down after the context was cancelled")
	}
	if !strings.Contains(logs.String(), `"msg":"shutting down"`) {
		t.Errorf("no shutdown message in the JSON log:\n%s", logs.String())
	}
}

func TestServeFailsWhenThePortIsTaken(t *testing.T) {
	dsn := testdb.DSN(t)
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = taken.Close() })
	_, port, _ := net.SplitHostPort(taken.Addr().String())

	_, err = runCmd([]string{"serve"}, map[string]string{
		"POSTGRES_URL": dsn, "SESSION_SECRET": strings.Repeat("s", 40), "PORT": port,
		"GOOGLE_CLIENT_ID": "id", "GOOGLE_CLIENT_SECRET": "secret",
		"GOOGLE_REDIRECT_URL": "http://127.0.0.1:" + port + "/cb",
	})

	if err == nil || !strings.Contains(err.Error(), "server stopped") {
		t.Errorf("error = %v, want the server to report that it could not listen", err)
	}
}

func TestRunOnlyReadsTheEnvironmentItIsGiven(t *testing.T) {
	t.Setenv("POSTGRES_URL", "postgres://should-not-be-read")

	_, err := runCmd([]string{"migrate"}, nil)

	if err == nil || !strings.Contains(err.Error(), "POSTGRES_URL") {
		t.Errorf("run used the process environment instead of the getenv it was given: %v", err)
	}
}
