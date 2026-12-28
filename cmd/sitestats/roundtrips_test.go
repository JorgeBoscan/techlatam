package main

// v1-76 WP02 (FR-008): the database transactions one sitestats run makes over the fixture. Each statement outside a
// transaction is one, so the count is the statements of the run, read from Postgres's own counter (the run opens its
// own pool). `TRANSFER_MEASURE=1 go test -run TestRoundTrips -v ./cmd/sitestats/` logs it.

import (
	"context"
	"io"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// xacts is the committed and rolled back transactions on the current database so far.
func xacts(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()

	time.Sleep(1500 * time.Millisecond) // Postgres folds a backend's counters in at most once a second

	var n int64
	if err := pool.QueryRow(
		context.Background(),
		"SELECT xact_commit + xact_rollback FROM pg_stat_database WHERE datname = current_database()",
	).Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func TestRoundTrips(t *testing.T) {
	if os.Getenv("TRANSFER_MEASURE") == "" {
		t.Skip("TRANSFER_MEASURE is not set")
	}

	pool, dsn := testPool(t)
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("LOG_LEVEL", "error")

	getenv := func(k string) string { return map[string]string{"SITE_HOST": "techlatam.example"}[k] }

	opts, err := parseFlags([]string{"-dir", fixtureDir, "-day", "2026-12-15"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	setClock(t, fixtureDay.Add(27*time.Hour))

	before := xacts(t, pool)

	if err = run(context.Background(), noParameter, opts, getenv); err != nil {
		t.Fatal(err)
	}

	t.Logf("sitestats run over the fixture: %d transactions", xacts(t, pool)-before-1) // the first read's own commit
}
