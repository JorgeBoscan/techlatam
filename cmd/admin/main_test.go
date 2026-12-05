package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// capture swaps the command output streams for buffers, restored after the test.
func capture(t *testing.T) (out, errOut *bytes.Buffer) {
	t.Helper()
	oldOut, oldErr := stdout, stderr
	out, errOut = &bytes.Buffer{}, &bytes.Buffer{}
	stdout, stderr = out, errOut
	t.Cleanup(func() { stdout, stderr = oldOut, oldErr })
	return out, errOut
}

// freshDatabase resets TEST_DATABASE_URL to an empty, fully migrated schema and
// points DATABASE_URL at it, as an operator's environment would.
func freshDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for _, stmt := range []string{"DROP SCHEMA public CASCADE", "CREATE SCHEMA public"} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	goose := []string{"tool", "goose", "-dir", "../../internal/store/migrations", "postgres", dsn, "up"}
	cmd := exec.CommandContext(ctx, "go", goose...) //nolint:gosec // dsn is TEST_DATABASE_URL, set by the developer
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("migrations: %v\n%s", err, out)
	}
	t.Setenv("DATABASE_URL", dsn)
	return pool
}

func TestRun_UsageErrorsExit64(t *testing.T) {
	for name, args := range map[string][]string{"no command": nil, "unknown command": {"nope"}} {
		t.Run(name, func(t *testing.T) {
			_, errOut := capture(t)
			if code := run(context.Background(), args); code != 64 {
				t.Errorf("exit %d, want 64", code)
			}
			if !bytes.Contains(errOut.Bytes(), []byte("load-data")) {
				t.Errorf("usage must list the commands, got %q", errOut)
			}
		})
	}
}
