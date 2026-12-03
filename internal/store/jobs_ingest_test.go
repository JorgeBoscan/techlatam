// Integration tests for the ingestion write path's two load-bearing
// database behaviours (WP01 T007):
//
//   - jobs.url is UNIQUE, so the DATABASE — not dedup code — is what stops
//     one posting existing twice, even when two sources return it (FR-009).
//   - a posting republished at the same link is REOPENED rather than left
//     closed and invisible for ever (FR-013 scenario 6; analysis finding A2).
//
// Both pair their assertion with a positive control on the same fixture, so
// an implementation that collapsed everything, or stored nothing, fails.
package store_test

import (
	"context"
	"testing"
	"time"

	"crypto/rand"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	postingURL = "https://boards.example.test/northwind/jobs/1"
	otherURL   = "https://boards.example.test/northwind/jobs/2"
)

// seedCompany creates one Greenhouse company to hang postings off, which is
// what most of these tests want: the behaviours under test are about the job
// row, not about which ATS it came from.
func seedCompany(ctx context.Context, t *testing.T, q *store.Queries, board string) pgtype.UUID {
	t.Helper()
	return seedCompanyAt(ctx, t, q, "greenhouse", board)
}

// seedCompanyAt creates a company at a named source, for the tests that need
// two sources to prove the miss scoping isolates them.
func seedCompanyAt(ctx context.Context, t *testing.T, q *store.Queries, source, board string) pgtype.UUID {
	t.Helper()
	id := newUUID()
	if err := q.UpsertCompany(ctx, store.UpsertCompanyParams{
		ID: id, Name: "Seeded Co " + board, Source: source, Board: board,
		Status: "discovered", DiscoveredVia: txt("manual"),
	}); err != nil {
		t.Fatalf("seed company at %s/%s: %v", source, board, err)
	}
	return id
}

// poolFor opens a pool for the handful of assertions that must read columns
// no generated query exposes — the interpreted columns this mission must
// leave untouched.
func poolFor(ctx context.Context, t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := newPool(ctx, testDSN(t))
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func upsertPosting(ctx context.Context, t *testing.T, q *store.Queries,
	company pgtype.UUID, source, url, title string,
) store.UpsertJobByURLRow {
	t.Helper()
	row, err := q.UpsertJobByURL(ctx, store.UpsertJobByURLParams{
		ID: newUUID(), CompanyID: company, Source: source,
		ExternalID: txt("ext-1"), Url: url, Title: txt(title),
		Summary: txt("A short excerpt."), ContentHash: txt("hash-" + title),
		PostedAt: pgtype.Timestamptz{},
	})
	if err != nil {
		t.Fatalf("upsert posting %s: %v", url, err)
	}
	return row
}

// TestJobs_URLUniquenessIsTheDuplicateBackstop proves the constraint, and
// its control proves the assertion discriminates.
func TestJobs_URLUniquenessIsTheDuplicateBackstop(t *testing.T) {
	ctx := context.Background()
	q := freshSchema(ctx, t)
	greenhouse := seedCompany(ctx, t, q, "northwind-software")

	first := upsertPosting(ctx, t, q, greenhouse, "greenhouse", postingURL, "Backend Engineer")
	// Positive control for the flag below: the fresh row IS an insert, so a
	// query hardcoding `false AS inserted` cannot pass this test.
	if !first.Inserted {
		t.Error("a posting at a URL never seen before was not reported as an insert")
	}
	if first.PriorContentHash.Valid {
		t.Errorf("a fresh insert reported a prior content hash (%q); WP08 branches on this being absent",
			first.PriorContentHash.String)
	}

	// The same posting, seen from a second source: one row, not two.
	second := upsertPosting(ctx, t, q, greenhouse, "getonbrd", postingURL, "Backend Engineer")
	if second.Inserted {
		t.Error("the same URL from a second source was reported as an insert; url is UNIQUE")
	}
	if !second.PriorContentHash.Valid || second.PriorContentHash.String != "hash-Backend Engineer" {
		t.Errorf("the conflict path reported prior_content_hash=%v, want the previously stored hash; "+
			"WP08 compares it to tell unchanged from changed", second.PriorContentHash)
	}

	// The conflict path deliberately does NOT rewrite source, so the row
	// stays under the source that first stored it, rather than churning on
	// every sighting.
	//
	// This is NOT PRD §8.2's preference rule. §8.2 asks for the company's
	// own posting to be preferred over a board's copy; first-seen-wins only
	// coincides with that when the ATS source happens to run before the
	// board. Choosing between two sources for the same role is
	// deduplication, which is the maintainer's work (C-011) and ships in
	// this mission as skipped cases in internal/normalize. What this test
	// pins is the weaker, real guarantee: the stored source is stable
	// across sightings.
	row, err := q.GetJobByURL(ctx, postingURL)
	if err != nil {
		t.Fatalf("read posting: %v", err)
	}
	if row.Source != "greenhouse" {
		t.Errorf("the row's source is %q; the first-seen source must stay put "+
			"so a posting's stored source is stable across sightings", row.Source)
	}

	urls, err := q.ListOpenJobURLsBySource(ctx, store.ListOpenJobURLsBySourceParams{
		Source: "greenhouse", CompanyID: greenhouse,
	})
	if err != nil {
		t.Fatalf("list open urls: %v", err)
	}
	if len(urls) != 1 {
		t.Errorf("one posting seen from two sources produced %d rows, want 1", len(urls))
	}

	// Positive control: a genuinely different posting is a second row, so a
	// test asserting "one row" cannot pass by collapsing everything.
	upsertPosting(ctx, t, q, greenhouse, "greenhouse", otherURL, "Frontend Engineer")
	urls, err = q.ListOpenJobURLsBySource(ctx, store.ListOpenJobURLsBySourceParams{
		Source: "greenhouse", CompanyID: greenhouse,
	})
	if err != nil {
		t.Fatalf("list open urls after control: %v", err)
	}
	if len(urls) != 2 {
		t.Errorf("control: two distinct URLs produced %d rows, want 2", len(urls))
	}
}

// TestJobs_RepublishedPostingIsReopened is the analysis finding A2
// regression test: without the reopen, url being UNIQUE means a closed
// posting published again stays closed and invisible for ever.
func TestJobs_RepublishedPostingIsReopened(t *testing.T) {
	ctx := context.Background()
	q := freshSchema(ctx, t)
	company := seedCompany(ctx, t, q, "northwind-software")

	first := upsertPosting(ctx, t, q, company, "greenhouse", postingURL, "Backend Engineer")

	// Two consecutive misses close it.
	for range 2 {
		if err := q.BumpMissedRuns(ctx, store.BumpMissedRunsParams{
			Source: "greenhouse", CompanyID: company, SeenUrls: []string{},
		}); err != nil {
			t.Fatalf("bump misses: %v", err)
		}
	}
	if err := q.CloseMissedJobs(ctx, store.CloseMissedJobsParams{
		Source: "greenhouse", CompanyID: company, ClosedAt: ts(time.Now().UTC()),
	}); err != nil {
		t.Fatalf("close: %v", err)
	}

	closed, err := q.GetJobByURL(ctx, postingURL)
	if err != nil {
		t.Fatalf("read closed posting: %v", err)
	}
	if closed.Status != "closed" || !closed.ClosedAt.Valid {
		t.Fatalf("precondition: posting should be closed with a closing moment, got status=%q closed_at=%v",
			closed.Status, closed.ClosedAt)
	}

	// Published again at the same link: the same record returns to open.
	reopened := upsertPosting(ctx, t, q, company, "greenhouse", postingURL, "Backend Engineer")
	if !reopened.Reopened {
		t.Error("the upsert did not report a reopen; WP08 and WP10 need that distinction")
	}

	after, err := q.GetJobByURL(ctx, postingURL)
	if err != nil {
		t.Fatalf("read reopened posting: %v", err)
	}
	if after.Status != "open" {
		t.Errorf("republished posting has status %q, want \"open\" (FR-013 scenario 6)", after.Status)
	}
	if after.ClosedAt.Valid {
		t.Errorf("republished posting still carries closed_at=%v, want nil", after.ClosedAt)
	}
	if after.MissedRuns != 0 {
		t.Errorf("republished posting has missed_runs=%d, want 0", after.MissedRuns)
	}
	if !after.FirstSeenAt.Time.Equal(first.FirstSeenAt.Time) {
		t.Errorf("first_seen_at moved on reopen: %v -> %v", first.FirstSeenAt.Time, after.FirstSeenAt.Time)
	}
}

// TestJobs_MissesAreScopedByCompany is the analysis finding A1 regression
// test: a company whose request failed must not affect a sibling company at
// the same source, or one wrong board identifier would stop that source
// closing anything, for ever.
func TestJobs_MissesAreScopedByCompany(t *testing.T) {
	ctx := context.Background()
	q := freshSchema(ctx, t)
	answering := seedCompany(ctx, t, q, "northwind-software")
	failing := seedCompany(ctx, t, q, "quetzal-labs")

	answeringURL := "https://boards.example.test/northwind/jobs/10"
	failingURL := "https://boards.example.test/quetzal/jobs/10"
	upsertPosting(ctx, t, q, answering, "greenhouse", answeringURL, "Answering Co Role")
	upsertPosting(ctx, t, q, failing, "greenhouse", failingURL, "Failing Co Role")

	// Only the company that answered establishes absence, with an empty
	// returned set. The failing company is simply not passed in.
	if err := q.BumpMissedRuns(ctx, store.BumpMissedRunsParams{
		Source: "greenhouse", CompanyID: answering, SeenUrls: []string{},
	}); err != nil {
		t.Fatalf("bump misses: %v", err)
	}

	gotAnswering, err := q.GetJobByURL(ctx, answeringURL)
	if err != nil {
		t.Fatalf("read answering company's posting: %v", err)
	}
	if gotAnswering.MissedRuns != 1 {
		t.Errorf("the answering company's absent posting has missed_runs=%d, want 1", gotAnswering.MissedRuns)
	}

	gotFailing, err := q.GetJobByURL(ctx, failingURL)
	if err != nil {
		t.Fatalf("read failing company's posting: %v", err)
	}
	if gotFailing.MissedRuns != 0 {
		t.Errorf("a sibling company's posting gained missed_runs=%d from another company's run, want 0 (FR-014)",
			gotFailing.MissedRuns)
	}
}

// newUUID returns a fresh id in the shape the generated querier takes.
//
// Built from crypto/rand rather than github.com/google/uuid on purpose:
// that module is an indirect dependency, and importing it here would make
// the next `go mod tidy` promote it to direct — editing go.mod, which WP03
// owns as the mission's single writer of that file. Sixteen random bytes
// is all a pgtype.UUID needs for a test fixture.
func newUUID() pgtype.UUID {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("crypto/rand: " + err.Error())
	}
	return pgtype.UUID{Bytes: b, Valid: true}
}

// TestJobs_MarkJobSeenTouchesOnlyFreshness is the unchanged-posting path
// (T003 validation; FR-010). An upsert that rewrote every row on every run
// would make "what changed today" unanswerable, and this is the mitigation
// the work package's risk table names.
func TestJobs_MarkJobSeenTouchesOnlyFreshness(t *testing.T) {
	ctx := context.Background()
	q := freshSchema(ctx, t)
	company := seedCompany(ctx, t, q, "northwind-software")
	upsertPosting(ctx, t, q, company, "greenhouse", postingURL, "Backend Engineer")

	before, err := q.GetJobByURL(ctx, postingURL)
	if err != nil {
		t.Fatalf("read posting: %v", err)
	}
	// One miss, so the control below can observe the reset.
	if bumpErr := q.BumpMissedRuns(ctx, store.BumpMissedRunsParams{
		Source: "greenhouse", CompanyID: company, SeenUrls: []string{},
	}); bumpErr != nil {
		t.Fatalf("bump misses: %v", bumpErr)
	}

	if seenErr := q.MarkJobSeen(ctx, postingURL); seenErr != nil {
		t.Fatalf("mark seen: %v", seenErr)
	}

	after, err := q.GetJobByURL(ctx, postingURL)
	if err != nil {
		t.Fatalf("read posting after mark-seen: %v", err)
	}

	// The absence half: the stored content is byte-identical.
	if after.Title != before.Title || after.Summary != before.Summary ||
		after.ContentHash != before.ContentHash || after.PostedAt != before.PostedAt {
		t.Errorf("MarkJobSeen rewrote stored content:\n before: title=%v summary=%v hash=%v posted=%v"+
			"\n after:  title=%v summary=%v hash=%v posted=%v",
			before.Title, before.Summary, before.ContentHash, before.PostedAt,
			after.Title, after.Summary, after.ContentHash, after.PostedAt)
	}
	if !after.FirstSeenAt.Time.Equal(before.FirstSeenAt.Time) {
		t.Error("MarkJobSeen moved first_seen_at")
	}

	// The paired positive control on the same row: it did do its job, so a
	// MarkJobSeen that wrote nothing at all cannot pass.
	if !after.LastSeenAt.Time.After(before.LastSeenAt.Time) {
		t.Errorf("MarkJobSeen did not advance last_seen_at: %v -> %v",
			before.LastSeenAt.Time, after.LastSeenAt.Time)
	}
	if after.MissedRuns != 0 {
		t.Errorf("MarkJobSeen left missed_runs at %d, want 0", after.MissedRuns)
	}
}

// TestJobs_MissesAreScopedBySource is the other half of the miss scoping
// (T003 validation; FR-017). Without the source predicate one source's run
// would touch another source's postings, and failure isolation would be a
// claim rather than a property. It also exercises the null-company branch,
// which is the board path and the only documented use of it.
func TestJobs_MissesAreScopedBySource(t *testing.T) {
	ctx := context.Background()
	q := freshSchema(ctx, t)

	northwind := seedCompany(ctx, t, q, "northwind-software")
	quetzal := seedCompany(ctx, t, q, "quetzal-labs")
	leverCo := seedCompanyAt(ctx, t, q, "lever", "ventana-cloud")

	ghOne := "https://boards.example.test/northwind/jobs/20"
	ghTwo := "https://boards.example.test/quetzal/jobs/20"
	leverURL := "https://jobs.example.test/ventana/20"
	upsertPosting(ctx, t, q, northwind, "greenhouse", ghOne, "GH One")
	upsertPosting(ctx, t, q, quetzal, "greenhouse", ghTwo, "GH Two")
	upsertPosting(ctx, t, q, leverCo, "lever", leverURL, "Lever Role")

	// A null company means "the whole source" — the board path. Every
	// Greenhouse posting is absent from an empty returned set.
	if err := q.BumpMissedRuns(ctx, store.BumpMissedRunsParams{
		Source: "greenhouse", CompanyID: pgtype.UUID{}, SeenUrls: []string{},
	}); err != nil {
		t.Fatalf("bump misses for the whole source: %v", err)
	}

	for _, url := range []string{ghOne, ghTwo} {
		got, err := q.GetJobByURL(ctx, url)
		if err != nil {
			t.Fatalf("read %s: %v", url, err)
		}
		if got.MissedRuns != 1 {
			t.Errorf("%s has missed_runs=%d, want 1 (a null company means the whole source)", url, got.MissedRuns)
		}
	}

	// The other source is untouched: this is what failure isolation rests on.
	other, err := q.GetJobByURL(ctx, leverURL)
	if err != nil {
		t.Fatalf("read the other source's posting: %v", err)
	}
	if other.MissedRuns != 0 {
		t.Errorf("a posting at another source gained missed_runs=%d from this source's run, want 0 (FR-017)",
			other.MissedRuns)
	}

	// CloseMissedJobs is scoped the same way; assert its company predicate
	// while we are here.
	if bumpErr := q.BumpMissedRuns(ctx, store.BumpMissedRunsParams{
		Source: "greenhouse", CompanyID: northwind, SeenUrls: []string{},
	}); bumpErr != nil {
		t.Fatalf("second bump: %v", bumpErr)
	}
	if closeErr := q.CloseMissedJobs(ctx, store.CloseMissedJobsParams{
		Source: "greenhouse", CompanyID: northwind, ClosedAt: ts(time.Now().UTC()),
	}); closeErr != nil {
		t.Fatalf("close: %v", closeErr)
	}
	closed, err := q.GetJobByURL(ctx, ghOne)
	if err != nil {
		t.Fatalf("read closed: %v", err)
	}
	if closed.Status != "closed" {
		t.Errorf("the company at two misses has status %q, want \"closed\"", closed.Status)
	}
	sibling, err := q.GetJobByURL(ctx, ghTwo)
	if err != nil {
		t.Fatalf("read sibling: %v", err)
	}
	if sibling.Status != "open" {
		t.Errorf("a sibling company's posting was closed by another company's close (status %q), want \"open\"",
			sibling.Status)
	}
}

// TestJobFeatures_AttributionIsNotOptional is the C-007 / FR-006 guard
// (T003 validation): sources_json is NOT NULL, so the DATABASE refuses a
// posting with no source object — no caller can forget. It also asserts the
// C-002 half: nothing interpreted is written.
func TestJobFeatures_AttributionIsNotOptional(t *testing.T) {
	ctx := context.Background()
	q := freshSchema(ctx, t)
	company := seedCompany(ctx, t, q, "northwind-software")
	job := upsertPosting(ctx, t, q, company, "greenhouse", postingURL, "Backend Engineer")

	// No attribution: the database must refuse it.
	if err := q.UpsertJobFeatures(ctx, store.UpsertJobFeaturesParams{
		JobID: job.ID, SourcesJson: nil,
	}); err == nil {
		t.Error("a features row with no sources_json was stored; attribution must not be optional (C-007)")
	}

	// The paired positive control on the same fixture: a complete
	// source.v1 object stores.
	attribution := []byte(`{"name":"Northwind Software","type":"company_board",` +
		`"url":"` + postingURL + `","attribution":"Northwind Software",` +
		`"retrieved_at":"2026-11-30T00:00:00Z"}`)
	if err := q.UpsertJobFeatures(ctx, store.UpsertJobFeaturesParams{
		JobID: job.ID, SourcesJson: attribution,
	}); err != nil {
		t.Fatalf("control: a complete source object must store: %v", err)
	}

	// Nothing interpreted was written (C-002, FR-027): the parsing mission
	// owns those columns.
	var featuresNull, eligibilityNull, rulesNull bool
	row := poolFor(ctx, t).QueryRow(ctx, `
		SELECT features_json IS NULL, eligibility_json IS NULL, rules_version IS NULL
		FROM job_features WHERE job_id = $1`, job.ID)
	if err := row.Scan(&featuresNull, &eligibilityNull, &rulesNull); err != nil {
		t.Fatalf("read features row: %v", err)
	}
	if !featuresNull || !eligibilityNull || !rulesNull {
		t.Errorf("interpreted columns were written: features_json null=%t "+
			"eligibility_json null=%t rules_version null=%t; all must be null in this mission",
			featuresNull, eligibilityNull, rulesNull)
	}
}

// TestCompanies_StatusIsForwardOnly pins the forward-only company lifecycle
// (discovered -> active, ARCHITECTURE §6.2) against the upsert.
//
// Before the fix, UpsertCompany's ON CONFLICT overwrote status
// unconditionally, so a seed load re-asserting 'discovered' walked an
// already-fetched company backwards: it read back as 'discovered' at the
// start of every run until that run re-fetched it, and the column lied
// between runs. The coverage page is the first thing that would read
// company status across runs, which is where that would have surfaced as a
// data bug months later.
//
// discovered_via is first-wins for the same reason: whatever discovered a
// company first is the truth, not whatever touched it most recently.
func TestCompanies_StatusIsForwardOnly(t *testing.T) {
	ctx := context.Background()
	q := freshSchema(ctx, t)

	const source, board = "greenhouse", "northwind-software"
	id := newUUID()
	seedLoad := func(status string, via string) {
		t.Helper()
		if err := q.UpsertCompany(ctx, store.UpsertCompanyParams{
			ID: id, Name: "Northwind Software", Source: source, Board: board,
			Status: status, DiscoveredVia: txt(via),
		}); err != nil {
			t.Fatalf("upsert company (%s): %v", status, err)
		}
	}
	read := func() (status string, via pgtype.Text) {
		t.Helper()
		row := poolFor(ctx, t).QueryRow(ctx,
			`SELECT status, discovered_via FROM companies WHERE source = $1 AND board = $2`,
			source, board)
		if err := row.Scan(&status, &via); err != nil {
			t.Fatalf("read company: %v", err)
		}
		return status, via
	}

	// First seed load: the company is known of, not yet fetched.
	seedLoad("discovered", "manual")
	if got, _ := read(); got != "discovered" {
		t.Fatalf("precondition: a newly seeded company is %q, want \"discovered\"", got)
	}

	// It answers, so the run promotes it.
	if err := q.MarkCompanyOK(ctx, store.MarkCompanyOKParams{
		Source: source, Board: board, LastOkAt: ts(time.Now().UTC()),
	}); err != nil {
		t.Fatalf("mark company ok: %v", err)
	}
	if got, _ := read(); got != "active" {
		t.Fatalf("precondition: a fetched company is %q, want \"active\"", got)
	}

	// The next run's seed load re-asserts 'discovered'. The lifecycle is
	// forward-only, so the company must stay 'active'.
	seedLoad("discovered", "rediscovered-via-board")
	status, via := read()
	if status != "active" {
		t.Errorf("a seed load walked status backwards to %q; the lifecycle is forward-only "+
			"(discovered -> active) and 'active' must keep meaning \"we have fetched this\"", status)
	}
	if !via.Valid || via.String != "manual" {
		t.Errorf("discovered_via = %v, want the original \"manual\"; provenance is first-wins, "+
			"not last-writer-wins", via)
	}

	// The positive control: the upsert still updates what it should, so this
	// test cannot pass against a DO NOTHING that freezes the whole row.
	if err := q.UpsertCompany(ctx, store.UpsertCompanyParams{
		ID: id, Name: "Northwind Software SpA", Source: source, Board: board,
		Status: "discovered", DiscoveredVia: txt("manual"),
	}); err != nil {
		t.Fatalf("control upsert: %v", err)
	}
	var name string
	if err := poolFor(ctx, t).QueryRow(ctx,
		`SELECT name FROM companies WHERE source = $1 AND board = $2`, source, board,
	).Scan(&name); err != nil {
		t.Fatalf("read name: %v", err)
	}
	if name != "Northwind Software SpA" {
		t.Errorf("control: name = %q, want the updated value — the upsert must still update "+
			"the fields that are not lifecycle-protected", name)
	}
}
