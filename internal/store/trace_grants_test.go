// Integration tests for the monthly trace budget (v1-65): the cap is the cost control, so only the database can
// prove it holds under concurrent grants. They share one database, so none calls t.Parallel().
package store_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// countingDB counts the queries a budget sends, and can be made to fail every one.
type countingDB struct {
	store.DBTX
	n    atomic.Int64
	fail bool
}

type failRow struct{}

func traceDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	ctx := context.Background()
	dsn := testDSN(t)

	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("reset database: %v", err)
	}

	if out, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply migrations: %v\n%s", err, out)
	}

	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	return pool
}

func (c *countingDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	c.n.Add(1)

	if c.fail {
		return failRow{}
	}

	return c.DBTX.QueryRow(ctx, sql, args...)
}

func (*countingDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unused")
}

func (failRow) Scan(...any) error { return errors.New("database down") }

func fixedNow(s string) func() time.Time {
	ts, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}

	return func() time.Time { return ts }
}

func roots(t *testing.T, pool *pgxpool.Pool) (total int) {
	t.Helper()

	if err := pool.QueryRow(context.Background(), "SELECT coalesce(sum(roots), 0)::int FROM trace_budget").
		Scan(&total); err != nil {
		t.Fatal(err)
	}

	return total
}

// Falsifier (c): cap+5 concurrent grants give exactly cap, in the table and in the answers.
func TestTraceBudget_ConcurrentGrantsStopExactlyAtTheCap(t *testing.T) {
	pool := traceDB(t)
	b := store.NewTraceGrants(pool, 20, fixedNow("2026-12-10T10:00:00Z"))

	var granted atomic.Int64

	var wg sync.WaitGroup

	for range 25 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if b.Grant(context.Background()) {
				granted.Add(1)
			}
		}()
	}

	wg.Wait()

	if granted.Load() != 20 || roots(t, pool) != 20 {
		t.Errorf("granted %d, table has %d; want exactly 20 of 25", granted.Load(), roots(t, pool))
	}
}

// Several budgets (several Lambdas) share the one counter.
func TestTraceBudget_TwoBudgetsShareTheCounter(t *testing.T) {
	pool := traceDB(t)
	a := store.NewTraceGrants(pool, 3, fixedNow("2026-12-10T10:00:00Z"))
	b := store.NewTraceGrants(pool, 3, fixedNow("2026-12-10T10:00:00Z"))

	got := 0

	for range 3 {
		if a.Grant(context.Background()) {
			got++
		}

		if b.Grant(context.Background()) {
			got++
		}
	}

	if got != 3 {
		t.Errorf("two budgets granted %d, want 3", got)
	}
}

// Cap 0 grants nothing and never touches the database.
func TestTraceBudget_CapZeroGrantsNothingAndQueriesNothing(t *testing.T) {
	pool := traceDB(t)
	db := &countingDB{DBTX: pool}

	if store.NewTraceGrants(db, 0, fixedNow("2026-12-10T10:00:00Z")).Grant(context.Background()) {
		t.Error("cap 0 granted a root")
	}

	if db.n.Load() != 0 || roots(t, pool) != 0 {
		t.Errorf("cap 0 sent %d queries and wrote %d roots, want none", db.n.Load(), roots(t, pool))
	}
}

// Falsifier (d): once the cap is known reached, the month costs no more queries; the next month asks again.
func TestTraceBudget_RefusalIsCachedUntilTheMonthChanges(t *testing.T) {
	pool := traceDB(t)
	db := &countingDB{DBTX: pool}
	now := fixedNow("2026-12-10T10:00:00Z")
	b := store.NewTraceGrants(db, 2, func() time.Time { return now() })

	for range 2 {
		if !b.Grant(context.Background()) {
			t.Fatal("a grant under the cap was refused")
		}
	}

	for range 5 {
		if b.Grant(context.Background()) {
			t.Fatal("a grant over the cap was given")
		}
	}

	if n := db.n.Load(); n != 3 {
		t.Errorf("queries = %d, want 3 (two grants and the one refusal that found the cap)", n)
	}

	next := store.NewTraceGrants(db, 2, fixedNow("2027-01-01T00:00:00Z"))
	if !next.Grant(context.Background()) {
		t.Error("a new month was refused")
	}
}

// The month is the UTC calendar month, whatever zone the clock is in.
func TestTraceBudget_MonthIsUTC(t *testing.T) {
	pool := traceDB(t)
	// 2026-12-31 23:30 in New York is 2027-01-01 04:30 UTC.
	b := store.NewTraceGrants(pool, 5, fixedNow("2026-12-31T23:30:00-05:00"))

	if !b.Grant(context.Background()) {
		t.Fatal("refused")
	}

	var month time.Time
	if err := pool.QueryRow(context.Background(), "SELECT month FROM trace_budget").Scan(&month); err != nil {
		t.Fatal(err)
	}

	if month.Format("2006-01-02") != "2027-01-01" {
		t.Errorf("month = %v, want 2027-01-01", month)
	}
}

// Falsifier (e): any store error is a refusal, and is not cached as the cap (the next call asks again).
func TestTraceBudget_AnErrorIsARefusal(t *testing.T) {
	pool := traceDB(t)
	db := &countingDB{DBTX: pool, fail: true}
	b := store.NewTraceGrants(db, 100, fixedNow("2026-12-10T10:00:00Z"))

	if b.Grant(context.Background()) {
		t.Error("a failing store granted a root")
	}

	db.fail = false

	if !b.Grant(context.Background()) {
		t.Error("the store recovered but the budget stayed refused")
	}
}

// v1-76: a process takes roots in blocks (the first small, then 100), so a run of grants costs one query per block,
// and the table never passes the cap: a block that does not fit is not taken, and the last roots go one at a time.
func TestTraceBudget_BlocksCostOneQueryEachAndNeverPassTheCap(t *testing.T) {
	pool := traceDB(t)
	db := &countingDB{DBTX: pool}
	b := store.NewTraceGrants(db, 135, fixedNow("2026-12-10T10:00:00Z"))

	granted := 0

	for range 200 {
		if b.Grant(context.Background()) {
			granted++
		}
	}

	if granted != 135 || roots(t, pool) != 135 {
		t.Errorf("granted %d, table has %d; want exactly the cap 135", granted, roots(t, pool))
	}

	// 10 (first block) + 100 (second) + 25 left one at a time + the refusal that found the cap, plus the block
	// attempt that found less than a block left: 2 blocks, 1 failed block, 25 singles, 1 refusal.
	if n := db.n.Load(); n != 2+1+25+1 {
		t.Errorf("queries = %d, want 29", n)
	}
}

// Two processes with blocks still share the one counter and still stop exactly at the cap.
func TestTraceBudget_BlocksOfTwoProcessesStopAtTheCap(t *testing.T) {
	pool := traceDB(t)
	a := store.NewTraceGrants(pool, 250, fixedNow("2026-12-10T10:00:00Z"))
	b := store.NewTraceGrants(pool, 250, fixedNow("2026-12-10T10:00:00Z"))

	granted := 0

	for range 200 {
		for _, g := range []*store.TraceGrants{a, b} {
			if g.Grant(context.Background()) {
				granted++
			}
		}
	}

	if got := roots(t, pool); got != 250 || granted > 250 {
		t.Errorf(
			"table has %d, %d granted; the cap is 250 and blocks may leave some unused, never go over",
			got,
			granted,
		)
	}
}
