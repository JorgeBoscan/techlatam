// Tests for WP17 (T081, T082): a source can report outcome "ok" every
// day while storing zero postings, and nothing elsewhere in this
// package notices. classify (run.go) derives a source's outcome from
// per-task tallies only; a failed company resolve is a per-posting
// Rejection, never a task failure, so a getonbrd run whose every
// posting fails to resolve its employer still finishes every task
// successfully and reports "ok" with zero rows stored. run_test.go's
// own tests (TestRunIngestion_ResumeSkipsASourceThatFinishedOkToday,
// TestRunIngestion_ConcurrencyNeverExceedsConfiguredCaps) count
// requests and in-flight caps, never rows, so they stay green through
// exactly that failure. This file adds the one assertion missing from
// the mission: every configured source must have stored at least one
// row in `jobs`, counted from the table itself.
//
// This file does not change classify or any other production code --
// whether a run that stores nothing should still report "ok" is a real
// design question, recorded for v0-03, not decided here (see the WP17
// prompt). It reuses run_test.go's helpers and handlers (same package,
// ingest_test) rather than building new ones, and never edits that
// file.
package ingest_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// runSourceRowCounts counts rows in `jobs` grouped by source, so an
// assertion can name the exact source that stored nothing instead of
// reporting "a source stored nothing".
func runSourceRowCounts(ctx context.Context, t *testing.T, pool *pgxpool.Pool) map[string]int {
	t.Helper()
	rows, err := pool.Query(ctx, "SELECT source, count(*) FROM jobs GROUP BY source")
	if err != nil {
		t.Fatalf("query jobs grouped by source: %v", err)
	}
	defer rows.Close()

	counts := make(map[string]int)
	for rows.Next() {
		var src string
		var n int
		if scanErr := rows.Scan(&src, &n); scanErr != nil {
			t.Fatalf("scan jobs-by-source row: %v", scanErr)
		}
		counts[src] = n
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate jobs-by-source rows: %v", err)
	}
	return counts
}

// TestSourceYield_EveryConfiguredSourceStoresAtLeastOnePosting is T081:
// a real Load -> BuildTasks -> RunIngestion pass with all four sources
// configured must store at least one row per source, asserted from
// `jobs` itself, never from request or task counts.
func TestSourceYield_EveryConfiguredSourceStoresAtLeastOnePosting(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	ghSrv := runServer(t, runGreenhouseHandler(0, nil, nil))
	lvSrv := runServer(t, runLeverHandler(0, nil, nil))
	asSrv := runServer(t, runAshbyHandler(0, nil, nil))
	gobSrv := runServer(t, runGetonbrdOnePageHandler(nil, nil))
	runDialRoutes(t, map[string]string{
		"boards-api.greenhouse.io": ghSrv.Listener.Addr().String(),
		"api.lever.co":             lvSrv.Listener.Addr().String(),
		"api.ashbyhq.com":          asSrv.Listener.Addr().String(),
		"www.getonbrd.com":         gobSrv.Listener.Addr().String(),
	})

	companies := `
- name: Acme GH
  source: greenhouse
  board: acme-gh
- name: Acme LV
  source: lever
  board: acme-lv
- name: Acme AS
  source: ashby
  board: acme-as
`
	set, lim := runFixtureSet(t, companies, runFourSourcesLimitsYAML)
	q := store.New(pool)
	curated, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	tasks, err := ingest.BuildTasks(curated, lim)
	if err != nil {
		t.Fatalf("BuildTasks() = %v, want nil", err)
	}

	clock := newRunClock(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC))
	deps := runDeps(t, lim, pool, clock.Now)

	if _, runErr := ingest.RunIngestion(ctx, tasks, deps); runErr != nil {
		t.Fatalf("RunIngestion() = %v, want nil (every source here succeeds)", runErr)
	}

	counts := runSourceRowCounts(ctx, t, pool)

	// Derived from the loaded limits, not hardcoded: a source enabled by
	// configuration but left out of this list would go unchecked (see
	// WP17 review cycle 2).
	//
	// This derivation assumes enabledSources ends up non-empty. That
	// holds today only because of a guarantee this package does not
	// own: Load refuses a companies file whose every entry's source is
	// disabled (company.go:241-244), so a fixture with everything
	// disabled fails at the Load() call above and never reaches this
	// loop. If that refusal is ever relaxed, enabledSources can become
	// nil, wantTotal becomes 0, and both the per-source loop and the
	// total check below pass on an empty jobs table -- a silent
	// vacuous pass in the test written to catch exactly that.
	var enabledSources []string
	for _, s := range lim.Sources() {
		if s.Enabled {
			enabledSources = append(enabledSources, s.Key)
		}
	}

	// Named per-source first (Errorf, not Fatalf): the positive control
	// below sums whatever is actually in `jobs`, so if it ran first and
	// failed via Fatalf it would stop the test before naming which
	// source is missing from the map entirely (a source that stored
	// zero has no row, and so no key, in counts).
	for _, src := range enabledSources {
		if counts[src] < 1 {
			t.Errorf("%s stored %d postings, want at least 1", src, counts[src])
		}
	}

	// Positive control: one company per ATS source plus one board page
	// for getonbrd implies exactly one stored row per enabled source.
	// Pinning the total means the per-source checks above cannot pass by
	// storing something unexpected -- e.g. getonbrd's postings landing
	// under the wrong source key while greenhouse, lever and ashby each
	// still report their own 1.
	wantTotal := len(enabledSources)
	gotTotal := 0
	for _, n := range counts {
		gotTotal += n
	}
	if gotTotal != wantTotal {
		t.Errorf("total stored jobs = %d (by source: %v), want %d", gotTotal, counts, wantTotal)
	}
}
