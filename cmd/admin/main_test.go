package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/testdb"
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

// freshDatabase resets this package's test database (internal/testdb) to an empty, fully migrated schema and
// points DATABASE_URL at it, as an operator's environment would.
func freshDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := testdb.Fresh(t)
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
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
