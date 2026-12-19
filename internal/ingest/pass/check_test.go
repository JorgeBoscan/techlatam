package pass

import (
	"bytes"
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

const cedroPath = greenhouseHost + "/v1/boards/cedro-data/jobs"

// yesterdayPartialRun is the last full run of greenhouse: partial, one failed target, finished before the set loaded.
const yesterdayPartialRun = `INSERT INTO source_runs
	(source, started_at, finished_at, outcome, error, returned, stored, updated, rejected, target_failures)
	VALUES ('greenhouse', now() - interval '1 day', now() - interval '1 day' + interval '1 minute', 'partial',
	        'one company failed', 5, 3, 1, 1,
	        '[{"target":"cedro-data","kind":"http","status":404,"at":"2026-12-01T00:00:00Z"}]')`

// A one-company Check is not a run of the source: it never opens, finishes or updates the source's run row (so the
// day's resume skip and the last full run's failures and counts are untouched), but it still fetches its company.
func TestRun_BoardRunLeavesTheSourceRunRowAlone(t *testing.T) {
	for name, seed := range map[string]bool{"after a full run": true, "with no run row": false} {
		t.Run(name, func(t *testing.T) {
			pool := freshPool(t)
			log := recordingSources(t)
			activate(t, pool, sampleFS(t))
			ctx := context.Background()
			if seed {
				if _, err := pool.Exec(ctx, yesterdayPartialRun); err != nil {
					t.Fatal(err)
				}
			}
			before := runRows(ctx, t, pool)

			if err := Run(ctx, pool, &bytes.Buffer{}, Options{Only: "greenhouse", Board: "cedro-data"}); err != nil {
				t.Fatalf("Run = %v", err)
			}

			if !log.has(cedroPath) || log.has(northwindPath) {
				t.Fatalf("control: the check fetched the wrong companies: %v", log.seen)
			}
			after := runRows(ctx, t, pool)
			if len(after) != len(before) || after["greenhouse"] != before["greenhouse"] {
				t.Errorf("the check changed source_runs:\nbefore %v\nafter  %v", before, after)
			}

			// The same day's daily pass still reads every company of the source.
			if err := Run(ctx, pool, &bytes.Buffer{}, Options{}); err != nil {
				t.Fatalf("daily Run = %v", err)
			}
			if !log.has(northwindPath) {
				t.Error("the daily pass skipped greenhouse after a check: Northwind was not fetched")
			}
		})
	}
}

func companyHealth(ctx context.Context, t *testing.T, pool *pgxpool.Pool, board string) (streak int, failed, ok bool) {
	t.Helper()
	err := pool.QueryRow(ctx, `SELECT fail_streak, last_failed_at IS NOT NULL, last_ok_at IS NOT NULL
		FROM companies WHERE source = 'greenhouse' AND board = $1`, board).Scan(&streak, &failed, &ok)
	if err != nil {
		t.Fatal(err)
	}
	return streak, failed, ok
}

// Every run that fetches a company updates that company's own row: a failure adds one to its streak, a success
// resets it, and a Check counts like any other run. No other company is touched.
func TestRun_FailStreakCountsRunsInARow(t *testing.T) {
	pool := freshPool(t)
	log := recordingSources(t)
	activate(t, pool, sampleFS(t))
	ctx := context.Background()
	check := func() { _ = Run(ctx, pool, &bytes.Buffer{}, Options{Only: "greenhouse", Board: "cedro-data"}) }
	log.setFailing(func(p string) bool { return p == cedroPath })

	check()
	if n, failed, ok := companyHealth(ctx, t, pool, "cedro-data"); n != 1 || !failed || ok {
		t.Fatalf("after a failed check: streak %d failed %v ok %v, want 1 true false", n, failed, ok)
	}
	_ = Run(ctx, pool, &bytes.Buffer{}, Options{Only: "greenhouse"}) // a failed one-source run is a second failure
	if n, _, _ := companyHealth(ctx, t, pool, "cedro-data"); n != 2 {
		t.Fatalf("after a second failed run: streak %d, want 2", n)
	}
	if n, failed, _ := companyHealth(ctx, t, pool, "northwind-software"); n != 0 || failed {
		t.Errorf("an unrelated company: streak %d failed %v, want 0 false", n, failed)
	}

	log.setFailing(nil)
	check()
	if n, _, ok := companyHealth(ctx, t, pool, "cedro-data"); n != 0 || !ok {
		t.Fatalf("after a successful check: streak %d ok %v, want 0 true", n, ok)
	}

	log.setFailing(func(p string) bool { return p == cedroPath })
	check()
	if n, _, _ := companyHealth(ctx, t, pool, "cedro-data"); n != 1 {
		t.Errorf("a failed check after a success: streak %d, want 1", n)
	}
}
