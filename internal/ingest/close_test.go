// Tests for close.go (WP10 T058-T062): the miss ladder.
//
// Integration tests against TEST_DATABASE_URL, because every property
// here is a database state transition across one or more calls to
// ingest.CloseMissed -- the one failure mode that matters (a failed
// reply producing misses) can only be proven end to end, never from
// close.go's code alone.
//
// Every absence assertion here is paired with a positive control on the
// SAME fixture (T061 step 4): a test that only asserted "a failed
// target writes nothing" would pass against an implementation that
// never wrote anything, for anyone, ever. The paired control (the same
// fixture succeeding) is what proves the guard discriminates.
package ingest_test

import (
	"context"
	"crypto/rand"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	closeGreenhouse = "greenhouse"
	closeGetonbrd   = "getonbrd"
)

// closeJobRow is one posting's state, read back directly since the
// generated queries this file is allowed to call (ListOpenJobURLsBySource,
// BumpMissedRuns, CloseMissedJobs) expose none of these columns.
type closeJobRow struct {
	Status      string
	MissedRuns  int32
	ClosedAt    pgtype.Timestamptz
	FirstSeenAt pgtype.Timestamptz
}

// closeTestDSN returns the test database URL, or skips the test with a
// clear reason when it is unset. Named distinctly (not "testDSN"):
// internal/ingest is one package shared with WP06-WP09's own test
// files, each written in a separate worktree with no shared test helper
// file, so a generic name risks a redeclaration once every lane merges.
func closeTestDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}
	return dsn
}

// closeFreshSchema resets TEST_DATABASE_URL to an empty schema, applies
// every migration, and returns a querier plus the pool this file's raw
// assertions read back through.
func closeFreshSchema(ctx context.Context, t *testing.T) (*store.Queries, *pgxpool.Pool) {
	t.Helper()
	dsn := closeTestDSN(t)

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	if _, err := pool.Exec(ctx, "DROP SCHEMA public CASCADE"); err != nil {
		t.Fatalf("drop schema: %v", err)
	}
	if _, err := pool.Exec(ctx, "CREATE SCHEMA public"); err != nil {
		t.Fatalf("create schema: %v", err)
	}

	// -dir is relative to this package's directory (internal/ingest), the
	// working directory go test runs from.
	// #nosec G204 -- dsn comes from TEST_DATABASE_URL, a developer-controlled
	// local setting, never external input.
	cmd := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "../store/migrations", "postgres", dsn, "up")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("apply migrations: %v\n%s", err, out)
	}

	t.Cleanup(pool.Close)
	return store.New(pool), pool
}

// closeNewJobID generates a fixture row id. Built from crypto/rand
// rather than github.com/google/uuid on purpose -- that module is an
// indirect dependency, and importing it here would promote it to direct
// on the next `go mod tidy`, editing go.mod, which WP03 owns as the
// mission's single writer of that file (the same reasoning
// internal/store/jobs_ingest_test.go's own newUUID documents).
func closeNewJobID() pgtype.UUID {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("crypto/rand: " + err.Error())
	}
	return pgtype.UUID{Bytes: b, Valid: true}
}

// closeSeedCompany upserts one company at (source, board), using the
// same id ingest.CompanyID would produce -- the id targetCompanyID
// derives from a TargetTrust naming the same (source, board) pair.
func closeSeedCompany(ctx context.Context, t *testing.T, q *store.Queries, src, board string) pgtype.UUID {
	t.Helper()
	id := ingest.CompanyID(src, board)
	err := q.UpsertCompany(ctx, store.UpsertCompanyParams{
		ID: id, Name: "Seeded " + board, Source: src, Board: board,
		Status: "discovered", DiscoveredVia: pgtype.Text{String: "manual", Valid: true},
	})
	if err != nil {
		t.Fatalf("seed company %s/%s: %v", src, board, err)
	}
	return id
}

// closeSeedPosting stores one open posting via WP01's UpsertJobByURL,
// the same write path a real run uses, so the ladder is exercised
// against a row created the way production creates one.
func closeSeedPosting(
	ctx context.Context, t *testing.T, q *store.Queries, company pgtype.UUID, src, url string,
) store.UpsertJobByURLRow {
	t.Helper()
	row, err := q.UpsertJobByURL(ctx, store.UpsertJobByURLParams{
		ID: closeNewJobID(), CompanyID: company, Source: src,
		ExternalID: pgtype.Text{String: "ext-1", Valid: true}, Url: url,
		Title:       pgtype.Text{String: "Backend Engineer", Valid: true},
		Summary:     pgtype.Text{String: "A short excerpt.", Valid: true},
		ContentHash: pgtype.Text{String: "hash-" + url, Valid: true},
	})
	if err != nil {
		t.Fatalf("seed posting %s: %v", url, err)
	}
	return row
}

func closeReadJob(ctx context.Context, t *testing.T, pool *pgxpool.Pool, url string) closeJobRow {
	t.Helper()
	var row closeJobRow
	err := pool.QueryRow(ctx, `
		SELECT status, missed_runs, closed_at, first_seen_at FROM jobs WHERE url = $1`, url,
	).Scan(&row.Status, &row.MissedRuns, &row.ClosedAt, &row.FirstSeenAt)
	if err != nil {
		t.Fatalf("read job %s: %v", url, err)
	}
	return row
}

// closeReaderVisibleCount runs the exact predicate a future reader must
// use (status = 'open' AND missed_runs = 0), inlined as raw SQL rather
// than through any helper, so T062 proves the predicate itself -- not
// ingest.Visible's own implementation -- excludes a hidden posting.
func closeReaderVisibleCount(ctx context.Context, t *testing.T, pool *pgxpool.Pool, url string) int {
	t.Helper()
	var n int
	err := pool.QueryRow(ctx,
		"SELECT count(*) FROM jobs WHERE url = $1 AND status = 'open' AND missed_runs = 0", url,
	).Scan(&n)
	if err != nil {
		t.Fatalf("count reader-visible %s: %v", url, err)
	}
	return n
}

// TestCloseMissed_HidesOnFirstMissClosesOnSecond is the ladder itself
// (FR-012, FR-013) plus NFR-003's timing claim: the hide happens on the
// FIRST run the posting is absent, not deferred to the second.
func TestCloseMissed_HidesOnFirstMissClosesOnSecond(t *testing.T) {
	ctx := context.Background()
	q, pool := closeFreshSchema(ctx, t)
	company := closeSeedCompany(ctx, t, q, closeGreenhouse, "acme")
	const url = "https://boards.example.test/acme/jobs/1"
	closeSeedPosting(ctx, t, q, company, closeGreenhouse, url)

	absentTrusted := []ingest.TargetTrust{
		{Source: closeGreenhouse, Target: "acme", Trusted: true, URLs: []string{}},
	}

	run1Now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	stats1, err := ingest.CloseMissed(ctx, q, absentTrusted, run1Now)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	if stats1 != (ingest.ClosureStats{Hidden: 1, Closed: 0}) {
		t.Errorf("run 1 stats = %+v, want Hidden=1 Closed=0", stats1)
	}
	row := closeReadJob(ctx, t, pool, url)
	if row.Status != "open" || row.MissedRuns != 1 {
		t.Fatalf("after one absence: status=%q missed_runs=%d, want open/1 (hidden on the FIRST miss, NFR-003)",
			row.Status, row.MissedRuns)
	}
	if row.ClosedAt.Valid {
		t.Errorf("after one absence, closed_at is set (%v); one miss must never close (D-4)", row.ClosedAt)
	}
	if ingest.Visible(row.Status, row.MissedRuns, false) {
		t.Error("a posting at missed_runs=1 reported Visible=true; one miss must hide it (FR-012)")
	}

	run2Now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	stats2, err := ingest.CloseMissed(ctx, q, absentTrusted, run2Now)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if stats2 != (ingest.ClosureStats{Hidden: 0, Closed: 1}) {
		t.Errorf("run 2 stats = %+v, want Hidden=0 Closed=1 (second miss closes in the SAME run, not a third)",
			stats2)
	}
	row = closeReadJob(ctx, t, pool, url)
	if row.Status != "closed" {
		t.Fatalf("after a second absence: status=%q, want closed (FR-013)", row.Status)
	}
	if !row.ClosedAt.Valid || !row.ClosedAt.Time.Equal(run2Now) {
		t.Errorf("closed_at=%v, want %v (the injected clock, not time.Now())", row.ClosedAt, run2Now)
	}
	if ingest.Visible(row.Status, row.MissedRuns, false) {
		t.Error("a posting at status=closed reported Visible=true; a closed posting must never be visible (FR-012)")
	}
}

// TestCloseMissed_ReappearanceLeavesNoTrace is T060/T061 step 3: a
// posting hidden by one miss, then seen again, ends with no trace of
// the near-closure -- missed_runs 0, status open, closed_at still null.
// Reappearance is WP08's UpsertJobByURL's job; this test only confirms
// CloseMissed does nothing to fight it.
func TestCloseMissed_ReappearanceLeavesNoTrace(t *testing.T) {
	ctx := context.Background()
	q, pool := closeFreshSchema(ctx, t)
	company := closeSeedCompany(ctx, t, q, closeGreenhouse, "acme")
	const url = "https://boards.example.test/acme/jobs/2"
	first := closeSeedPosting(ctx, t, q, company, closeGreenhouse, url)

	absent := []ingest.TargetTrust{{Source: closeGreenhouse, Target: "acme", Trusted: true, URLs: []string{}}}
	if _, err := ingest.CloseMissed(ctx, q, absent, time.Now().UTC()); err != nil {
		t.Fatalf("run 1 (miss): %v", err)
	}
	if row := closeReadJob(ctx, t, pool, url); row.MissedRuns != 1 {
		t.Fatalf("precondition: missed_runs=%d after one absence, want 1", row.MissedRuns)
	}

	// Reappears: the same URL comes back in the returned set, and the
	// upsert path (not CloseMissed) resets the count.
	closeSeedPosting(ctx, t, q, company, closeGreenhouse, url)
	present := []ingest.TargetTrust{{Source: closeGreenhouse, Target: "acme", Trusted: true, URLs: []string{url}}}
	stats, err := ingest.CloseMissed(ctx, q, present, time.Now().UTC())
	if err != nil {
		t.Fatalf("run 2 (present): %v", err)
	}
	if stats != (ingest.ClosureStats{}) {
		t.Errorf("a present posting produced stats %+v, want the zero value", stats)
	}

	row := closeReadJob(ctx, t, pool, url)
	if row.Status != "open" || row.MissedRuns != 0 {
		t.Errorf("after reappearance: status=%q missed_runs=%d, want open/0, no trace of the near-closure",
			row.Status, row.MissedRuns)
	}
	if row.ClosedAt.Valid {
		t.Errorf("after reappearance, closed_at=%v, want null -- it was never closed", row.ClosedAt)
	}
	if !row.FirstSeenAt.Time.Equal(first.FirstSeenAt.Time) {
		t.Errorf("first_seen_at moved: %v -> %v", first.FirstSeenAt.Time, row.FirstSeenAt.Time)
	}
}

// TestCloseMissed_NoMissOnFailureWithSuccessControl is FR-014's central
// guard, and T061 step 4's required positive control: a failed target's
// absent posting must gain nothing, and the SAME fixture succeeding
// afterward must gain a miss -- proving the guard discriminates rather
// than a stuck implementation that never bumps anything.
func TestCloseMissed_NoMissOnFailureWithSuccessControl(t *testing.T) {
	ctx := context.Background()
	q, pool := closeFreshSchema(ctx, t)
	company := closeSeedCompany(ctx, t, q, closeGreenhouse, "acme")
	const url = "https://boards.example.test/acme/jobs/3"
	closeSeedPosting(ctx, t, q, company, closeGreenhouse, url)

	failed := []ingest.TargetTrust{{Source: closeGreenhouse, Target: "acme", Trusted: false, URLs: nil}}
	stats, err := ingest.CloseMissed(ctx, q, failed, time.Now().UTC())
	if err != nil {
		t.Fatalf("failed run: %v", err)
	}
	if stats != (ingest.ClosureStats{}) {
		t.Errorf("a failed target produced stats %+v, want the zero value", stats)
	}
	row := closeReadJob(ctx, t, pool, url)
	if row.MissedRuns != 0 || row.Status != "open" {
		t.Fatalf("a failed reply bumped missed_runs to %d (status %q); a failed reply must produce zero misses "+
			"(FR-014) -- this is the mission's worst available mistake", row.MissedRuns, row.Status)
	}

	// Positive control, same fixture: the SAME absence, reported by a
	// reply that actually succeeded, DOES produce a miss. URLs is a literal
	// nil here on purpose, as defense in depth: run.go's storeJobs builds
	// TargetTrust.URLs as `make([]string, 0, len(jobs))`, which is never nil
	// on today's success path, but close.go's own nil-to-"{}" guard for
	// BumpMissedRuns' SeenUrls exists for whatever TargetTrust a caller
	// constructs, present or future -- this fixture is what would catch a
	// regression in that guard (T058 step 3's "successful empty reply" case).
	succeeded := []ingest.TargetTrust{{Source: closeGreenhouse, Target: "acme", Trusted: true, URLs: nil}}
	stats, err = ingest.CloseMissed(ctx, q, succeeded, time.Now().UTC())
	if err != nil {
		t.Fatalf("succeeded run: %v", err)
	}
	if stats != (ingest.ClosureStats{Hidden: 1, Closed: 0}) {
		t.Errorf("control: stats = %+v, want Hidden=1 Closed=0 -- a successful absence must bump", stats)
	}
	row = closeReadJob(ctx, t, pool, url)
	if row.MissedRuns != 1 {
		t.Errorf("control: missed_runs=%d after a successful absence, want 1", row.MissedRuns)
	}
}

// TestCloseMissed_PartialBoardProducesNoMiss is T061 step 5: a board is
// one target (task.go's trustTarget), so a board whose reply is
// untrusted -- whatever page failed -- must leave every one of its
// postings alone, across every employer company the board ever
// published, because a posting missing from a failed page is
// indistinguishable from one taken down (T058 step 4).
func TestCloseMissed_PartialBoardProducesNoMiss(t *testing.T) {
	ctx := context.Background()
	q, pool := closeFreshSchema(ctx, t)
	employer := closeSeedCompany(ctx, t, q, closeGetonbrd, "northwind")
	const url = "https://www.getonbrd.com/jobs/1"
	closeSeedPosting(ctx, t, q, employer, closeGetonbrd, url)

	// Target == "" names the whole board (task.go's trustTarget); Trusted
	// is false because WP09 already collapsed one failed page into one
	// untrusted verdict for the whole target before this file ever sees it.
	untrustedBoard := []ingest.TargetTrust{{Source: closeGetonbrd, Target: "", Trusted: false, URLs: nil}}
	stats, err := ingest.CloseMissed(ctx, q, untrustedBoard, time.Now().UTC())
	if err != nil {
		t.Fatalf("untrusted board: %v", err)
	}
	if stats != (ingest.ClosureStats{}) {
		t.Errorf("an untrusted board target produced stats %+v, want the zero value", stats)
	}
	row := closeReadJob(ctx, t, pool, url)
	if row.MissedRuns != 0 || row.Status != "open" {
		t.Errorf("a partial board bumped a posting to missed_runs=%d (status %q), want untouched",
			row.MissedRuns, row.Status)
	}

	// Positive control: the same board target, trusted and absent, DOES
	// produce a miss for that same posting.
	trustedBoard := []ingest.TargetTrust{{Source: closeGetonbrd, Target: "", Trusted: true, URLs: []string{}}}
	stats, err = ingest.CloseMissed(ctx, q, trustedBoard, time.Now().UTC())
	if err != nil {
		t.Fatalf("trusted board: %v", err)
	}
	if stats != (ingest.ClosureStats{Hidden: 1, Closed: 0}) {
		t.Errorf("control: stats = %+v, want Hidden=1 Closed=0", stats)
	}
}

// TestCloseMissed_PartialATSSourceStillClosesAnsweringCompany is the A1
// regression test (T061 step 6): at one source, one company answers and
// one fails. The answering company's absent posting must gain a miss
// and close over two runs; the failing company's posting must never
// move at all -- one permanently broken board identifier must not
// freeze the whole source's closure, for ever.
func TestCloseMissed_PartialATSSourceStillClosesAnsweringCompany(t *testing.T) {
	ctx := context.Background()
	q, pool := closeFreshSchema(ctx, t)
	answering := closeSeedCompany(ctx, t, q, closeGreenhouse, "northwind-software")
	failing := closeSeedCompany(ctx, t, q, closeGreenhouse, "quetzal-labs")
	const answeringURL = "https://boards.example.test/northwind/jobs/1"
	const failingURL = "https://boards.example.test/quetzal/jobs/1"
	closeSeedPosting(ctx, t, q, answering, closeGreenhouse, answeringURL)
	closeSeedPosting(ctx, t, q, failing, closeGreenhouse, failingURL)

	partialSource := []ingest.TargetTrust{
		{Source: closeGreenhouse, Target: "northwind-software", Trusted: true, URLs: []string{}},
		{Source: closeGreenhouse, Target: "quetzal-labs", Trusted: false, URLs: nil},
	}

	// Per-run ClosureStats are asserted here, on a fixture with TWO companies
	// at the same source, because that is exactly the shape that exposes a
	// fabricated count: the before/after read of ListOpenJobURLsBySource is
	// scoped by company, so if either read ever drifted to "the whole
	// source" instead of "this target's company", before(2 rows) minus
	// after(1 row) would report a bogus Closed=1 on run 1, when nothing
	// closed yet (the untrusted company's own posting is still open). A
	// single-company fixture can't tell "whole source" apart from "this
	// company" and would pass either way.
	wantStats := []ingest.ClosureStats{
		{Hidden: 1, Closed: 0}, // run 1: the first miss only hides, nothing closes yet.
		{Hidden: 0, Closed: 1}, // run 2: the second consecutive miss closes it.
	}
	for run := range 2 {
		now := time.Date(2026, 12, 1+run, 9, 0, 0, 0, time.UTC)
		stats, err := ingest.CloseMissed(ctx, q, partialSource, now)
		if err != nil {
			t.Fatalf("run %d: %v", run+1, err)
		}
		if stats != wantStats[run] {
			t.Errorf("run %d stats = %+v, want %+v", run+1, stats, wantStats[run])
		}
	}

	answeringRow := closeReadJob(ctx, t, pool, answeringURL)
	if answeringRow.Status != "closed" {
		t.Errorf("answering company's posting is %q after two absences, want closed", answeringRow.Status)
	}

	failingRow := closeReadJob(ctx, t, pool, failingURL)
	if failingRow.Status != "open" || failingRow.MissedRuns != 0 {
		t.Errorf("failing company's posting is status=%q missed_runs=%d after two runs of a sibling "+
			"company's failure, want open/0 untouched (finding A1)", failingRow.Status, failingRow.MissedRuns)
	}
}

// TestCloseMissed_CrossSourceIsolation is T061 step 7: one source
// failing must never affect a different source's own closure.
func TestCloseMissed_CrossSourceIsolation(t *testing.T) {
	ctx := context.Background()
	q, pool := closeFreshSchema(ctx, t)
	companyA := closeSeedCompany(ctx, t, q, closeGreenhouse, "acme")
	companyB := closeSeedCompany(ctx, t, q, closeGetonbrd, "beta")
	const urlA = "https://boards.example.test/acme/jobs/4"
	const urlB = "https://www.getonbrd.com/jobs/2"
	closeSeedPosting(ctx, t, q, companyA, closeGreenhouse, urlA)
	closeSeedPosting(ctx, t, q, companyB, closeGetonbrd, urlB)

	targets := []ingest.TargetTrust{
		{Source: closeGreenhouse, Target: "acme", Trusted: false, URLs: nil},
		{Source: closeGetonbrd, Target: "", Trusted: true, URLs: []string{}},
	}
	if _, err := ingest.CloseMissed(ctx, q, targets, time.Now().UTC()); err != nil {
		t.Fatalf("close missed: %v", err)
	}

	rowA := closeReadJob(ctx, t, pool, urlA)
	if rowA.MissedRuns != 0 || rowA.Status != "open" {
		t.Errorf("source A's posting is status=%q missed_runs=%d; source B succeeding must not affect it",
			rowA.Status, rowA.MissedRuns)
	}
	rowB := closeReadJob(ctx, t, pool, urlB)
	if rowB.MissedRuns != 1 {
		t.Errorf("source B's posting has missed_runs=%d, want 1; source A failing must not affect it",
			rowB.MissedRuns)
	}
}

// TestCloseMissed_AggregatesStatsAcrossTrustedTargets is the other half of
// T059 step 6: CrossSourceIsolation above already proves one failing target
// cannot move a sibling target's counts, but it does that by giving every
// trusted target in the slice a disjoint zero (the untrusted one hits
// `continue` before ClosureStats.add is ever reached), so it is silent on
// whether add actually SUMS two targets' non-zero stats rather than, say,
// keeping only the last one called. Reusing CrossSourceIsolation's fixture
// for that would mean making its untrusted target trusted too, which would
// remove the one thing that test is for -- a failing target in the mix --
// so this is a separate fixture instead, with two TRUSTED targets that each
// produce non-zero, and non-equal, stats.
//
// Company A gets two never-missed postings and one already-missed-once
// posting; going absent this run hides the first two and closes the third:
// {Hidden: 2, Closed: 1}. Company B gets one never-missed posting and two
// already-missed-once postings; going absent hides the one and closes the
// two: {Hidden: 1, Closed: 2}. Their sum, {Hidden: 3, Closed: 3}, is
// distinct from both the component-wise max ({2, 2}), company A's own
// total ({2, 1}, what a "first target wins" bug would report), and company
// B's own total ({1, 2}, what the "last target wins" mutant this fixture
// exists to kill actually reports) -- so only a real sum passes.
func TestCloseMissed_AggregatesStatsAcrossTrustedTargets(t *testing.T) {
	ctx := context.Background()
	q, _ := closeFreshSchema(ctx, t)
	closeSeedCompany(ctx, t, q, closeGreenhouse, "aggregator-a")
	closeSeedCompany(ctx, t, q, closeGreenhouse, "aggregator-b")

	const (
		urlA1 = "https://boards.example.test/aggregator-a/jobs/1"
		urlA2 = "https://boards.example.test/aggregator-a/jobs/2"
		urlA3 = "https://boards.example.test/aggregator-a/jobs/3"
		urlB1 = "https://boards.example.test/aggregator-b/jobs/1"
		urlB2 = "https://boards.example.test/aggregator-b/jobs/2"
		urlB3 = "https://boards.example.test/aggregator-b/jobs/3"
	)
	companyA := ingest.CompanyID(closeGreenhouse, "aggregator-a")
	companyB := ingest.CompanyID(closeGreenhouse, "aggregator-b")
	for _, u := range []string{urlA1, urlA2, urlA3} {
		closeSeedPosting(ctx, t, q, companyA, closeGreenhouse, u)
	}
	for _, u := range []string{urlB1, urlB2, urlB3} {
		closeSeedPosting(ctx, t, q, companyB, closeGreenhouse, u)
	}

	// Setup run: urlA3 and urlB2/urlB3 miss once; everything else listed is
	// still present, so only those three reach missed_runs=1 going in.
	setupNow := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	setup := []ingest.TargetTrust{
		{Source: closeGreenhouse, Target: "aggregator-a", Trusted: true, URLs: []string{urlA1, urlA2}},
		{Source: closeGreenhouse, Target: "aggregator-b", Trusted: true, URLs: []string{urlB1}},
	}
	if _, err := ingest.CloseMissed(ctx, q, setup, setupNow); err != nil {
		t.Fatalf("setup run: %v", err)
	}

	// Measured run: both targets, still trusted, now report nothing present.
	measuredNow := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	measured := []ingest.TargetTrust{
		{Source: closeGreenhouse, Target: "aggregator-a", Trusted: true, URLs: []string{}},
		{Source: closeGreenhouse, Target: "aggregator-b", Trusted: true, URLs: []string{}},
	}
	stats, err := ingest.CloseMissed(ctx, q, measured, measuredNow)
	if err != nil {
		t.Fatalf("measured run: %v", err)
	}
	if want := (ingest.ClosureStats{Hidden: 3, Closed: 3}); stats != want {
		t.Errorf("stats = %+v, want %+v (the sum of company A's {Hidden:2 Closed:1} and "+
			"company B's {Hidden:1 Closed:2} -- not either target's own total, and not a "+
			"component-wise max)", stats, want)
	}
}

// TestCloseMissed_RepublishedPostingIsReopened is the A2 regression test
// (T061 step 8): a posting closed by the ladder, then published again at
// the same link, must return to open with its miss count and closed_at
// both cleared -- it is the same record returning (url is UNIQUE), not a
// new one.
func TestCloseMissed_RepublishedPostingIsReopened(t *testing.T) {
	ctx := context.Background()
	q, pool := closeFreshSchema(ctx, t)
	company := closeSeedCompany(ctx, t, q, closeGreenhouse, "acme")
	const url = "https://boards.example.test/acme/jobs/5"
	closeSeedPosting(ctx, t, q, company, closeGreenhouse, url)

	absent := []ingest.TargetTrust{{Source: closeGreenhouse, Target: "acme", Trusted: true, URLs: []string{}}}
	for range 2 {
		if _, err := ingest.CloseMissed(ctx, q, absent, time.Now().UTC()); err != nil {
			t.Fatalf("close: %v", err)
		}
	}
	if row := closeReadJob(ctx, t, pool, url); row.Status != "closed" {
		t.Fatalf("precondition: status=%q after two absences, want closed", row.Status)
	}

	// Published again at the same link.
	reopened := closeSeedPosting(ctx, t, q, company, closeGreenhouse, url)
	if !reopened.Reopened {
		t.Fatal("UpsertJobByURL did not report a reopen for a republished, previously closed posting")
	}

	row := closeReadJob(ctx, t, pool, url)
	if row.Status != "open" {
		t.Errorf("republished posting has status=%q, want open", row.Status)
	}
	if row.MissedRuns != 0 {
		t.Errorf("republished posting has missed_runs=%d, want 0", row.MissedRuns)
	}
	if row.ClosedAt.Valid {
		t.Errorf("republished posting still carries closed_at=%v, want null", row.ClosedAt)
	}
	if closeReaderVisibleCount(ctx, t, pool, url) != 1 {
		t.Error("a republished posting is not visible to the reader predicate")
	}
}

// TestVisible_GuardsEveryReadOfJobs is T062: the predicate for "offered
// to a reader" is status = 'open' AND missed_runs = 0, never status
// alone. FR-012's 24-hour removal promise depends on missed_runs being
// checked too -- a hidden posting (missed_runs = 1) still has
// status = 'open'. Today the only readers of jobs ARE this mission's
// own three queries (ListOpenJobURLsBySource, BumpMissedRuns,
// CloseMissedJobs -- none of them reader-facing, all deliberately
// unfiltered by missed_runs so the ladder can still see a hidden
// posting), so this test exists as a forward guard: a later mission
// that adds a reader query without ANDing missed_runs = 0 must fail
// here, rather than ship a dead link to a job seeker. Do not delete
// this as redundant with ingest.Visible's own unit behaviour -- it
// re-expresses the predicate as raw SQL against a real row, which is
// what a later reader will actually run.
func TestVisible_GuardsEveryReadOfJobs(t *testing.T) {
	ctx := context.Background()
	q, pool := closeFreshSchema(ctx, t)
	company := closeSeedCompany(ctx, t, q, closeGreenhouse, "acme")
	const url = "https://boards.example.test/acme/jobs/6"
	closeSeedPosting(ctx, t, q, company, closeGreenhouse, url)

	// Positive control first: freshly stored, status=open, missed_runs=0.
	if !ingest.Visible("open", 0, false) {
		t.Error("Visible(open, 0) = false, want true")
	}
	// Negative control on the OTHER half of the AND: a closed posting must
	// never be visible, regardless of missed_runs -- without this, a mutant
	// that drops the status check entirely goes uncaught, since every other
	// call to Visible in this suite only ever passes status="open".
	if ingest.Visible("closed", 0, false) {
		t.Error("Visible(closed, 0) = true, want false -- status alone must never make a closed posting visible")
	}
	if closeReaderVisibleCount(ctx, t, pool, url) != 1 {
		t.Fatal("precondition: a fresh posting is not visible to the reader predicate")
	}

	// One miss hides it.
	absent := []ingest.TargetTrust{{Source: closeGreenhouse, Target: "acme", Trusted: true, URLs: []string{}}}
	if _, err := ingest.CloseMissed(ctx, q, absent, time.Now().UTC()); err != nil {
		t.Fatalf("close missed: %v", err)
	}
	row := closeReadJob(ctx, t, pool, url)
	if row.Status != "open" {
		t.Fatalf("precondition: status=%q after one miss, want open (status alone would show this row)",
			row.Status)
	}
	if ingest.Visible(row.Status, row.MissedRuns, false) {
		t.Error("Visible returned true for a hidden posting (status=open, missed_runs=1)")
	}
	if n := closeReaderVisibleCount(ctx, t, pool, url); n != 0 {
		t.Errorf("a hidden posting (missed_runs=1) is present in %d reader rows, want 0 -- "+
			"status = 'open' alone would wrongly return it (FR-012)", n)
	}
}
