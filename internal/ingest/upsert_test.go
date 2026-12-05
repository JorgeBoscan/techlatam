// Tests for upsert.go (WP08 T045-T048, T050).
//
// Integration tests against TEST_DATABASE_URL, because every property
// here is about what is written and what is not -- and for the unchanged
// path specifically, about which QUERY ran, not just the resulting row:
// MarkJobSeen and UpsertJobByURL can leave the identical row behind, so an
// implementation that always called the write path could still pass a
// test that only reads the final state. upsertQuerySpy below exists to
// rule that out.
//
// Every absence assertion here (the unchanged path never calls
// UpsertJobByURL, a failed write leaves no posting, nothing changes on a
// repeat run) is paired with a positive control on the same fixture: a
// changed posting that DOES update, a dated posting that DOES keep its
// date, a forced failure that IS the reason storage was refused. Without
// the pairing, an implementation that rejected or stored nothing could
// pass these tests too.
package ingest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// upsertLimitsYAML configures the four sources this mission supports, one
// ATS (greenhouse) and one board (getonbrd), which is all these tests need.
const upsertLimitsYAML = `
run:
  global_concurrency: 20
  per_host_concurrency: 5
  request_timeout: 30s
  task_timeout: 2m
  max_attempts: 3
  excerpt_max_chars: 1200
  user_agent_contact: hola@techlatam.dev
sources:
  - key: greenhouse
    kind: ats
    host: boards-api.greenhouse.io
    rate: { requests: 10, per: 1s }
    enabled: true
  - key: getonbrd
    kind: board
    host: www.getonbrd.com
    rate: { requests: 20, per: 5s }
    attribution: Get on Board
    enabled: true
`

// upsertQuerySpy wraps a *pgxpool.Pool and records every statement
// executed directly against it (not inside a transaction, since the
// unchanged path never opens one) plus whether a transaction was ever
// begun, so a test can prove WHICH query ran rather than inferring it
// from the resulting row.
type upsertQuerySpy struct {
	pool *pgxpool.Pool

	mu      sync.Mutex
	sql     []string
	beganTx bool
}

// upsertSpyTx wraps a real transaction so upsertQuerySpy sees every
// statement run inside it too.
type upsertSpyTx struct {
	pgx.Tx
	spy *upsertQuerySpy
}

// upsertFailingTx wraps a real transaction and forces one named query to
// fail, so a test can prove a failure between the job write and the
// features write rolls back both (T046 step 3) rather than only being
// told so.
type upsertFailingTx struct {
	pgx.Tx
	failOn string
}

// upsertCrashingDB wraps a pool whose transactions fail on one named
// query, via upsertFailingTx.
type upsertCrashingDB struct {
	pool   *pgxpool.Pool
	failOn string
}

// upsertJobRow is what a test reads back directly, bypassing the generated
// queries where they do not expose a column these tests need (e.g.
// first_seen_at, closed_at).
type upsertJobRow struct {
	Title       string
	Summary     string
	ContentHash string
	Status      string
	Source      string
	MissedRuns  int32
	PostedAt    pgtype.Timestamptz
	FirstSeenAt pgtype.Timestamptz
	LastSeenAt  pgtype.Timestamptz
	ClosedAt    pgtype.Timestamptz
}

// upsertSnapshotRow is one posting's full visible state: every jobs and
// job_features column, for T050's column-by-column equality check across
// two runs. An earlier version of this struct covered 6 of ~17 columns,
// which left two things untested: that features_json/eligibility_json/
// rules_version stay NULL (not an empty object) across a run, and that
// posted_at -- the one column UpsertJobByURL's ON CONFLICT actually
// rewrites -- does not silently drift. Review feedback, cycle 1.
type upsertSnapshotRow struct {
	ID              pgtype.UUID
	CompanyID       pgtype.UUID
	Source          string
	ExternalID      pgtype.Text
	Title           string
	Summary         string
	ContentHash     string
	Status          string
	PostedAt        pgtype.Timestamptz
	FirstSeenAt     pgtype.Timestamptz
	LastSeenAt      pgtype.Timestamptz
	MissedRuns      int32
	ClosedAt        pgtype.Timestamptz
	SourcesJSON     string
	FeaturesJSON    []byte
	EligibilityJSON []byte
	RulesVersion    pgtype.Text
	ParsedAt        pgtype.Timestamptz
}

// upsertTestDSN returns the test database URL, or skips the test with a
// clear reason when it is unset. Named distinctly (not "testDSN") because
// internal/ingest is one package shared with WP06, WP07, WP09 and WP10's
// own test files, each written in a separate worktree with no shared test
// helper file; a generic name risks a redeclaration once all land here.
func upsertTestDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}
	return dsn
}

// upsertFreshSchema resets TEST_DATABASE_URL to an empty schema, applies
// every migration, and returns a querier plus the pool the tests read raw
// columns from.
func upsertFreshSchema(ctx context.Context, t *testing.T) (*store.Queries, *pgxpool.Pool) {
	t.Helper()
	dsn := upsertTestDSN(t)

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

// upsertValidator compiles the project's schemas once per test.
func upsertValidator(t *testing.T) *schema.Validator {
	t.Helper()
	v, err := schema.New()
	if err != nil {
		t.Fatalf("schema.New: %v", err)
	}
	return v
}

// upsertLoadLimits builds the limits of upsertLimitsYAML through a settings set,
// so tests get a real source.Limits without depending on data-sample's limits.
func upsertLoadLimits(t *testing.T) source.Limits {
	t.Helper()
	_, lim := runFixtureSet(t, "", upsertLimitsYAML)
	return lim
}

// upsertSeedCompany upserts the one greenhouse company every test here
// seeds directly (bypassing ingest.Load, which this file does not
// exercise), using the same id ingest.CompanyID would produce, since that
// id is what Upsert's caller is required to pass. A board employer is
// seeded separately, via ingest.RecordBoardEmployer.
func upsertSeedCompany(ctx context.Context, t *testing.T, q *store.Queries) pgtype.UUID {
	t.Helper()
	const src, board = "greenhouse", "acme"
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

func (s *upsertQuerySpy) record(sql string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sql = append(s.sql, sql)
}

// reset clears every recording, so one test can reuse the spy across
// several Upsert calls and assert each call's behaviour in isolation.
func (s *upsertQuerySpy) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sql = nil
	s.beganTx = false
}

// ranQuery reports whether the generated query named name (sqlc embeds
// "-- name: <Name>" as the first line of every constant) executed
// directly against the wrapped pool since the last reset.
func (s *upsertQuerySpy) ranQuery(name string) bool {
	marker := "-- name: " + name
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, q := range s.sql {
		if strings.Contains(q, marker) {
			return true
		}
	}
	return false
}

func (s *upsertQuerySpy) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	s.record(sql)
	return s.pool.Exec(ctx, sql, args...)
}

func (s *upsertQuerySpy) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	s.record(sql)
	return s.pool.Query(ctx, sql, args...)
}

func (s *upsertQuerySpy) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	s.record(sql)
	return s.pool.QueryRow(ctx, sql, args...)
}

// Begin records that a transaction was opened and wraps it in
// upsertSpyTx, so a query run INSIDE the transaction (UpsertJobByURL,
// UpsertJobFeatures) is recorded exactly like one run directly against the
// pool -- without this, the changed/new-posting path's writes would be
// invisible to ranQuery, since they never touch Exec/Query/QueryRow above.
func (s *upsertQuerySpy) Begin(ctx context.Context) (pgx.Tx, error) {
	s.mu.Lock()
	s.beganTx = true
	s.mu.Unlock()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &upsertSpyTx{Tx: tx, spy: s}, nil
}

func (tx *upsertSpyTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	tx.spy.record(sql)
	return tx.Tx.Exec(ctx, sql, args...)
}

func (tx *upsertSpyTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	tx.spy.record(sql)
	return tx.Tx.Query(ctx, sql, args...)
}

func (tx *upsertSpyTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	tx.spy.record(sql)
	return tx.Tx.QueryRow(ctx, sql, args...)
}

func (f *upsertFailingTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, f.failOn) {
		return pgconn.CommandTag{}, fmt.Errorf("upsertFailingTx: forced failure for test, matched %q", f.failOn)
	}
	return f.Tx.Exec(ctx, sql, args...)
}

func (d *upsertCrashingDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return d.pool.Exec(ctx, sql, args...)
}

func (d *upsertCrashingDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return d.pool.Query(ctx, sql, args...)
}

func (d *upsertCrashingDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return d.pool.QueryRow(ctx, sql, args...)
}

func (d *upsertCrashingDB) Begin(ctx context.Context) (pgx.Tx, error) {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &upsertFailingTx{Tx: tx, failOn: d.failOn}, nil
}

func upsertReadJob(ctx context.Context, t *testing.T, pool *pgxpool.Pool, url string) upsertJobRow {
	t.Helper()
	var row upsertJobRow
	var title, summary, hash pgtype.Text
	err := pool.QueryRow(ctx, `
		SELECT title, summary, content_hash, status, source, missed_runs,
		       posted_at, first_seen_at, last_seen_at, closed_at
		FROM jobs WHERE url = $1`, url,
	).Scan(&title, &summary, &hash, &row.Status, &row.Source, &row.MissedRuns,
		&row.PostedAt, &row.FirstSeenAt, &row.LastSeenAt, &row.ClosedAt)
	if err != nil {
		t.Fatalf("read job %s: %v", url, err)
	}
	row.Title, row.Summary, row.ContentHash = title.String, summary.String, hash.String
	return row
}

func upsertCountJobRows(ctx context.Context, t *testing.T, pool *pgxpool.Pool, url string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM jobs WHERE url = $1", url).Scan(&n); err != nil {
		t.Fatalf("count jobs %s: %v", url, err)
	}
	return n
}

func upsertCountFeatures(ctx context.Context, t *testing.T, pool *pgxpool.Pool, jobID pgtype.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM job_features WHERE job_id = $1", jobID).Scan(&n); err != nil {
		t.Fatalf("count features: %v", err)
	}
	return n
}

// upsertReadSourcesJSON reads back one posting's stored attribution,
// decoded, so a test can inspect its fields directly.
func upsertReadSourcesJSON(ctx context.Context, t *testing.T, pool *pgxpool.Pool, url string) map[string]any {
	t.Helper()
	var raw []byte
	err := pool.QueryRow(ctx, `
		SELECT jf.sources_json FROM job_features jf JOIN jobs j ON j.id = jf.job_id WHERE j.url = $1`, url,
	).Scan(&raw)
	if err != nil {
		t.Fatalf("read sources_json for %s: %v", url, err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode sources_json for %s: %v", url, err)
	}
	return m
}

func upsertSnapshotAll(ctx context.Context, t *testing.T, pool *pgxpool.Pool) map[string]upsertSnapshotRow {
	t.Helper()
	rows, err := pool.Query(ctx, `
		SELECT j.url, j.id, j.company_id, j.source, j.external_id, j.title, j.summary,
		       j.content_hash, j.status, j.posted_at, j.first_seen_at, j.last_seen_at,
		       j.missed_runs, j.closed_at,
		       jf.sources_json, jf.features_json, jf.eligibility_json, jf.rules_version, jf.parsed_at
		FROM jobs j JOIN job_features jf ON jf.job_id = j.id
		ORDER BY j.url`)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	defer rows.Close()

	out := make(map[string]upsertSnapshotRow)
	for rows.Next() {
		var url string
		var r upsertSnapshotRow
		var title, summary, hash pgtype.Text
		var sourcesJSON []byte
		err := rows.Scan(&url, &r.ID, &r.CompanyID, &r.Source, &r.ExternalID, &title, &summary,
			&hash, &r.Status, &r.PostedAt, &r.FirstSeenAt, &r.LastSeenAt, &r.MissedRuns, &r.ClosedAt,
			&sourcesJSON, &r.FeaturesJSON, &r.EligibilityJSON, &r.RulesVersion, &r.ParsedAt)
		if err != nil {
			t.Fatalf("scan snapshot row: %v", err)
		}
		r.Title, r.Summary, r.ContentHash = title.String, summary.String, hash.String
		r.SourcesJSON = string(sourcesJSON)
		out[url] = r
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("snapshot rows: %v", err)
	}
	return out
}

// upsertGreenhouseJob builds a minimal, valid ATS RawJob fixture for url,
// so each test only states the field it actually varies.
func upsertGreenhouseJob(url, title string) source.RawJob {
	return source.RawJob{
		SourceKey:      "greenhouse",
		ExternalID:     "ext-" + url,
		URL:            url,
		Title:          title,
		RawDescription: "<p>Build and operate services.</p>",
		Attribution: source.Attribution{
			Name:        "Greenhouse",
			URL:         url,
			RetrievedAt: time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC),
		},
	}
}

// TestUpsert_NewUnchangedChanged is T048's core: a fresh posting inserts
// with a features row; an identical reply takes the MarkJobSeen-only
// path, proven by which query ran, not just the resulting row; a changed
// reply updates fields and fingerprint without moving first_seen_at.
func TestUpsert_NewUnchangedChanged(t *testing.T) {
	ctx := context.Background()
	_, pool := upsertFreshSchema(ctx, t)
	v := upsertValidator(t)
	lim := upsertLoadLimits(t)
	company := upsertSeedCompany(ctx, t, store.New(pool))
	spy := &upsertQuerySpy{pool: pool}

	raw := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/1", "Backend Engineer")

	spy.reset()
	first, err := ingest.Upsert(ctx, spy, v, company, raw, lim, ingest.Parsing{})
	if err != nil {
		t.Fatalf("Upsert (new): %v", err)
	}
	if first.Outcome != ingest.OutcomeStored {
		t.Fatalf("new posting outcome = %q, want %q", first.Outcome, ingest.OutcomeStored)
	}
	if !spy.beganTx {
		t.Error("storing a new posting did not open a transaction; the job and features rows must commit together")
	}
	if upsertCountFeatures(ctx, t, pool, first.JobID) != 1 {
		t.Error("a stored posting has no features row (C-007)")
	}
	before := upsertReadJob(ctx, t, pool, raw.URL)

	assertUnchangedTakesMarkJobSeenOnly(ctx, t, spy, v, company, raw, lim, before)
	assertChangedUpdatesFieldsAndFingerprint(ctx, t, pool, spy, v, company, raw, lim, before)
}

// assertUnchangedTakesMarkJobSeenOnly is T048 point 3.
func assertUnchangedTakesMarkJobSeenOnly(
	ctx context.Context, t *testing.T, spy *upsertQuerySpy, v *schema.Validator,
	company pgtype.UUID, raw source.RawJob, lim source.Limits, before upsertJobRow,
) {
	t.Helper()
	spy.reset()
	result, err := ingest.Upsert(ctx, spy, v, company, raw, lim, ingest.Parsing{})
	if err != nil {
		t.Fatalf("Upsert (identical): %v", err)
	}
	if result.Outcome != ingest.OutcomeUnchanged {
		t.Fatalf("identical posting outcome = %q, want %q", result.Outcome, ingest.OutcomeUnchanged)
	}
	if !spy.ranQuery("MarkJobSeen") {
		t.Error("the unchanged path did not call MarkJobSeen")
	}
	if spy.ranQuery("UpsertJobByURL") {
		t.Error("the unchanged path called UpsertJobByURL; it must touch only last_seen_at and missed_runs (FR-010)")
	}
	if spy.beganTx {
		t.Error("the unchanged path opened a transaction; MarkJobSeen alone needs none")
	}
	after := upsertReadJob(ctx, t, spy.pool, raw.URL)
	if after.Title != before.Title || after.Summary != before.Summary || after.ContentHash != before.ContentHash {
		t.Errorf("an unchanged posting's stored fields moved: before=%+v after=%+v", before, after)
	}
	if !after.LastSeenAt.Time.After(before.LastSeenAt.Time) {
		t.Errorf("last_seen_at did not advance on an unchanged posting: before=%v after=%v",
			before.LastSeenAt.Time, after.LastSeenAt.Time)
	}
}

// assertChangedUpdatesFieldsAndFingerprint is T048 point 4: the positive
// control proving the unchanged assertion above actually discriminates.
func assertChangedUpdatesFieldsAndFingerprint(
	ctx context.Context, t *testing.T, pool *pgxpool.Pool, spy *upsertQuerySpy, v *schema.Validator,
	company pgtype.UUID, raw source.RawJob, lim source.Limits, before upsertJobRow,
) {
	t.Helper()
	changed := raw
	changed.Title = "Senior Backend Engineer"

	spy.reset()
	result, err := ingest.Upsert(ctx, spy, v, company, changed, lim, ingest.Parsing{})
	if err != nil {
		t.Fatalf("Upsert (changed): %v", err)
	}
	if result.Outcome != ingest.OutcomeUpdated {
		t.Fatalf("changed posting outcome = %q, want %q", result.Outcome, ingest.OutcomeUpdated)
	}
	if !spy.ranQuery("UpsertJobByURL") {
		t.Error("a changed posting did not call UpsertJobByURL")
	}
	final := upsertReadJob(ctx, t, pool, raw.URL)
	if final.Title == before.Title {
		t.Error("a changed title was not stored")
	}
	if final.ContentHash == before.ContentHash {
		t.Error("a changed posting's content_hash did not move")
	}
	if !final.FirstSeenAt.Time.Equal(before.FirstSeenAt.Time) {
		t.Errorf(
			"first_seen_at moved on an update: before=%v after=%v",
			before.FirstSeenAt.Time,
			final.FirstSeenAt.Time,
		)
	}
}

// TestUpsert_RetrievedAtNeverAffectsTheFingerprint guards the exclusion
// documented on fingerprintInput: retrieved_at is this run's own clock, set
// fresh on every real run even when nothing at the source moved, so it
// must never make an otherwise-identical posting look changed. Without
// this test, a fixture that reused one fixed RetrievedAt across "two
// runs" (as TestUpsert_TwoRunsChangeNothingExceptLastSeen's fixture does)
// could not tell a fingerprint that wrongly includes retrieved_at from
// one that correctly excludes it.
func TestUpsert_RetrievedAtNeverAffectsTheFingerprint(t *testing.T) {
	ctx := context.Background()
	_, pool := upsertFreshSchema(ctx, t)
	v := upsertValidator(t)
	lim := upsertLoadLimits(t)
	company := upsertSeedCompany(ctx, t, store.New(pool))

	raw := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/retrieved-at", "Data Engineer")
	raw.Attribution.RetrievedAt = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	if _, err := ingest.Upsert(ctx, pool, v, company, raw, lim, ingest.Parsing{}); err != nil {
		t.Fatalf("Upsert (run 1): %v", err)
	}

	// A later run's own clock, nothing else changed -- the real shape of
	// "two runs on two different days" (T050's fixture reuses one fixed
	// RetrievedAt across both calls, which this test deliberately does not).
	raw.Attribution.RetrievedAt = time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	result, err := ingest.Upsert(ctx, pool, v, company, raw, lim, ingest.Parsing{})
	if err != nil {
		t.Fatalf("Upsert (run 2, later retrieved_at): %v", err)
	}
	if result.Outcome != ingest.OutcomeUnchanged {
		t.Errorf("outcome = %q, want %q: retrieved_at alone must never make an unchanged posting look changed",
			result.Outcome, ingest.OutcomeUnchanged)
	}

	// Positive control: a genuine content change on this same posting IS
	// still detected, so the assertion above is not just "nothing is ever
	// reported as changed".
	raw.Title = "Senior Data Engineer"
	raw.Attribution.RetrievedAt = time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	result, err = ingest.Upsert(ctx, pool, v, company, raw, lim, ingest.Parsing{})
	if err != nil {
		t.Fatalf("Upsert (run 3, real change): %v", err)
	}
	if result.Outcome != ingest.OutcomeUpdated {
		t.Errorf("control: outcome = %q, want %q for a genuine title change", result.Outcome, ingest.OutcomeUpdated)
	}
}

// TestUpsert_DatelessPostingStaysNull is T048 point 5, with a positive
// control: a sibling posting that DOES carry a date keeps it, so a bug
// that nulled every posted_at could not pass this test by coincidence.
func TestUpsert_DatelessPostingStaysNull(t *testing.T) {
	ctx := context.Background()
	_, pool := upsertFreshSchema(ctx, t)
	v := upsertValidator(t)
	lim := upsertLoadLimits(t)
	company := upsertSeedCompany(ctx, t, store.New(pool))

	dateless := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/dateless", "Support Engineer")
	// PostedAt is left at its zero value on purpose: "the source states no date".
	result, err := ingest.Upsert(ctx, pool, v, company, dateless, lim, ingest.Parsing{})
	if err != nil {
		t.Fatalf("Upsert (dateless): %v", err)
	}
	if result.Outcome != ingest.OutcomeStored {
		t.Fatalf("dateless posting outcome = %q, want %q", result.Outcome, ingest.OutcomeStored)
	}
	row := upsertReadJob(ctx, t, pool, dateless.URL)
	if row.PostedAt.Valid {
		t.Errorf("posted_at = %v, want NULL for a posting whose source states no date", row.PostedAt.Time)
	}

	dated := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/dated", "Support Engineer II")
	dated.PostedAt = time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	if _, err := ingest.Upsert(ctx, pool, v, company, dated, lim, ingest.Parsing{}); err != nil {
		t.Fatalf("Upsert (dated control): %v", err)
	}
	datedRow := upsertReadJob(ctx, t, pool, dated.URL)
	if !datedRow.PostedAt.Valid || !datedRow.PostedAt.Time.Equal(dated.PostedAt) {
		t.Errorf("control: dated posting's posted_at = %v, want %v", datedRow.PostedAt, dated.PostedAt)
	}
}

// TestUpsert_ClosedPostingReopensOnRepublish is T048 point 6 (analysis
// finding A2, reaching through this package): WP01's UpsertJobByURL
// performs the reopen; this proves Upsert takes that path (not
// MarkJobSeen) for a closed posting and reports it distinctly.
func TestUpsert_ClosedPostingReopensOnRepublish(t *testing.T) {
	ctx := context.Background()
	q, pool := upsertFreshSchema(ctx, t)
	v := upsertValidator(t)
	lim := upsertLoadLimits(t)
	company := upsertSeedCompany(ctx, t, q)

	raw := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/reopen", "QA Engineer")
	if _, err := ingest.Upsert(ctx, pool, v, company, raw, lim, ingest.Parsing{}); err != nil {
		t.Fatalf("Upsert (first): %v", err)
	}
	before := upsertReadJob(ctx, t, pool, raw.URL)

	closeJobViaMissLadder(ctx, t, q, company)
	closedRow := upsertReadJob(ctx, t, pool, raw.URL)
	if closedRow.Status != "closed" {
		t.Fatalf("precondition: posting should be closed, got %q", closedRow.Status)
	}

	result, err := ingest.Upsert(ctx, pool, v, company, raw, lim, ingest.Parsing{})
	if err != nil {
		t.Fatalf("Upsert (reopen): %v", err)
	}
	if result.Outcome != ingest.OutcomeReopened {
		t.Fatalf(
			"republished posting outcome = %q, want %q (not an ordinary update)",
			result.Outcome,
			ingest.OutcomeReopened,
		)
	}
	after := upsertReadJob(ctx, t, pool, raw.URL)
	if after.Status != "open" {
		t.Errorf("reopened posting status = %q, want %q", after.Status, "open")
	}
	if after.ClosedAt.Valid {
		t.Errorf("reopened posting still carries closed_at = %v, want NULL", after.ClosedAt.Time)
	}
	if after.MissedRuns != 0 {
		t.Errorf("reopened posting missed_runs = %d, want 0", after.MissedRuns)
	}
	if !after.FirstSeenAt.Time.Equal(before.FirstSeenAt.Time) {
		t.Errorf("first_seen_at moved on reopen: before=%v after=%v", before.FirstSeenAt.Time, after.FirstSeenAt.Time)
	}
}

// TestUpsert_CrossSourceReplyDoesNotRewriteAttribution is T046 step 2b
// (found during WP01's review): UpsertJobByURL keeps the first-seen
// jobs.source, so writing sources_json for a reply from a DIFFERENT
// source would make the two disagree. The positive control proves the
// job row's other fields (title, content_hash) still move on this same
// reply, so the guard is specific to attribution, not a blanket "ignore
// replies from another source".
func TestUpsert_CrossSourceReplyDoesNotRewriteAttribution(t *testing.T) {
	ctx := context.Background()
	q, pool := upsertFreshSchema(ctx, t)
	v := upsertValidator(t)
	lim := upsertLoadLimits(t)

	greenhouseCompany := upsertSeedCompany(ctx, t, q)
	sharedURL := "https://boards.greenhouse.io/acme/jobs/shared"
	first := upsertGreenhouseJob(sharedURL, "Backend Engineer")
	if _, err := ingest.Upsert(ctx, pool, v, greenhouseCompany, first, lim, ingest.Parsing{}); err != nil {
		t.Fatalf("Upsert (first, greenhouse): %v", err)
	}
	originalSources := upsertReadSourcesJSON(ctx, t, pool, sharedURL)

	boardCompany, err := ingest.RecordBoardEmployer(ctx, q, "getonbrd", "Acme")
	if err != nil {
		t.Fatalf("RecordBoardEmployer: %v", err)
	}
	second := source.RawJob{
		SourceKey:      "getonbrd",
		ExternalID:     "gob-shared",
		URL:            sharedURL,
		Title:          "Backend Engineer (via board)",
		RawDescription: "Seen again on the board.",
		EmployerName:   "Acme",
		Attribution: source.Attribution{
			Name:        "Get on Board",
			URL:         sharedURL,
			RetrievedAt: time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC),
		},
	}
	result, err := ingest.Upsert(ctx, pool, v, boardCompany.ID, second, lim, ingest.Parsing{})
	if err != nil {
		t.Fatalf("Upsert (second, getonbrd): %v", err)
	}
	if result.Outcome != ingest.OutcomeUpdated {
		t.Fatalf("cross-source reply outcome = %q, want %q", result.Outcome, ingest.OutcomeUpdated)
	}

	row := upsertReadJob(ctx, t, pool, sharedURL)
	if row.Source != "greenhouse" {
		t.Errorf("jobs.source = %q, want the first-seen %q to stay put", row.Source, "greenhouse")
	}
	afterSources := upsertReadSourcesJSON(ctx, t, pool, sharedURL)
	if afterSources["name"] != originalSources["name"] ||
		afterSources["attribution"] != originalSources["attribution"] {
		t.Errorf("sources_json was rewritten by a reply from a different source: before=%v after=%v",
			originalSources, afterSources)
	}

	// Positive control: the job row's OTHER fields still moved on this
	// same reply, so the guard above is specific to attribution.
	if row.Title == first.Title {
		t.Error("control: the job row's title did not move on the cross-source reply; " +
			"the guard should only protect attribution, not the whole row")
	}
}

// closeJobViaMissLadder drives WP01's own miss-ladder queries to close
// every open posting for company: two consecutive misses.
func closeJobViaMissLadder(ctx context.Context, t *testing.T, q *store.Queries, company pgtype.UUID) {
	t.Helper()
	for range 2 {
		err := q.BumpMissedRuns(ctx, store.BumpMissedRunsParams{
			Source: "greenhouse", CompanyID: company, SeenUrls: []string{},
		})
		if err != nil {
			t.Fatalf("bump missed runs: %v", err)
		}
	}
	err := q.CloseMissedJobs(ctx, store.CloseMissedJobsParams{
		Source: "greenhouse", CompanyID: company,
		ClosedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	})
	if err != nil {
		t.Fatalf("close missed jobs: %v", err)
	}
}

// TestUpsert_FailureBetweenJobAndFeaturesLeavesNeither is T046 step 3's
// crash case: a forced failure on the features write must roll back the
// job write too, never leaving a posting without attribution (C-007).
// The positive control proves the SAME db stores normally once the forced
// failure is removed, so the first failure is attributable to the
// injected fault, not a pre-existing defect.
func TestUpsert_FailureBetweenJobAndFeaturesLeavesNeither(t *testing.T) {
	ctx := context.Background()
	q, pool := upsertFreshSchema(ctx, t)
	v := upsertValidator(t)
	lim := upsertLoadLimits(t)
	company := upsertSeedCompany(ctx, t, q)
	raw := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/crash", "SRE")

	crashing := &upsertCrashingDB{pool: pool, failOn: "-- name: UpsertJobFeatures"}
	if _, err := ingest.Upsert(ctx, crashing, v, company, raw, lim, ingest.Parsing{}); err == nil {
		t.Fatal("Upsert succeeded despite the forced failure between the job write and the features write")
	}
	if upsertCountJobRows(ctx, t, pool, raw.URL) != 0 {
		t.Error("a failure between the job write and the features write left a posting row behind; " +
			"it must roll back entirely (C-007)")
	}

	plain := &upsertCrashingDB{pool: pool, failOn: "-- name: NothingMatchesThisQuery"}
	result, err := ingest.Upsert(ctx, plain, v, company, raw, lim, ingest.Parsing{})
	if err != nil {
		t.Fatalf("Upsert (control, no forced failure): %v", err)
	}
	if result.Outcome != ingest.OutcomeStored {
		t.Fatalf("control outcome = %q, want %q", result.Outcome, ingest.OutcomeStored)
	}
	if upsertCountJobRows(ctx, t, pool, raw.URL) != 1 {
		t.Error("control: the posting was not stored once the forced failure was removed")
	}
}

// TestUpsert_TwoRunsChangeNothingExceptLastSeen is T050: NFR-009 and
// SC-003 as one decisive test, with a single-change positive control.
func TestUpsert_TwoRunsChangeNothingExceptLastSeen(t *testing.T) {
	ctx := context.Background()
	q, pool := upsertFreshSchema(ctx, t)
	v := upsertValidator(t)
	lim := upsertLoadLimits(t)
	company := upsertSeedCompany(ctx, t, q)

	fixture := []source.RawJob{
		upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/1", "Backend Engineer"),
		upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/2", "Frontend Engineer"),
		upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/3", "Platform Engineer"),
	}
	// A real PostedAt on at least one posting: left zero on every fixture,
	// posted_at would be vacuous across both "runs" in exactly the way the
	// RetrievedAt fixture was before TestUpsert_RetrievedAtNeverAffectsThe-
	// Fingerprint, and it is the one column UpsertJobByURL's ON CONFLICT
	// actually rewrites. Review feedback, cycle 1.
	fixture[2].PostedAt = time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	runAll := func(jobs []source.RawJob) {
		for _, raw := range jobs {
			if _, err := ingest.Upsert(ctx, pool, v, company, raw, lim, ingest.Parsing{}); err != nil {
				t.Fatalf("Upsert %s: %v", raw.URL, err)
			}
		}
	}

	runAll(fixture)
	first := upsertSnapshotAll(ctx, t, pool)
	assertNoInterpretedFieldWritten(t, first)
	runAll(fixture)
	second := upsertSnapshotAll(ctx, t, pool)
	assertOnlyLastSeenAdvanced(t, first, second, len(fixture))

	changed := append([]source.RawJob{}, fixture...)
	changed[1].Title = "Senior Frontend Engineer"
	runAll(changed)
	third := upsertSnapshotAll(ctx, t, pool)
	assertExactlyOneRowMoved(t, second, third, fixture[1].URL)
}

// assertNoInterpretedFieldWritten is this WP's own box -- features_json,
// eligibility_json and rules_version stay untouched, NULL rather than an
// empty "{}" -- which had no test anywhere in the mission (WP12's T070
// does not exist yet). Review feedback, cycle 1.
func assertNoInterpretedFieldWritten(t *testing.T, rows map[string]upsertSnapshotRow) {
	t.Helper()
	for url, row := range rows {
		if row.FeaturesJSON != nil {
			t.Errorf("%s: features_json = %s, want NULL (nothing is parsed here, C-002)", url, row.FeaturesJSON)
		}
		if row.EligibilityJSON != nil {
			t.Errorf("%s: eligibility_json = %s, want NULL", url, row.EligibilityJSON)
		}
		if row.RulesVersion.Valid {
			t.Errorf("%s: rules_version = %q, want NULL", url, row.RulesVersion.String)
		}
	}
}

func assertOnlyLastSeenAdvanced(t *testing.T, first, second map[string]upsertSnapshotRow, wantCount int) {
	t.Helper()
	if len(second) != wantCount {
		t.Fatalf("row count changed across identical runs: %d -> %d", wantCount, len(second))
	}
	for url, before := range first {
		after, ok := second[url]
		if !ok {
			t.Fatalf("%s disappeared on the second run", url)
		}
		assertUnchangedColumns(t, url, before, after)
		if !after.LastSeenAt.Time.After(before.LastSeenAt.Time) {
			t.Errorf("%s: last_seen_at did not advance on the second run", url)
		}
	}
}

// assertUnchangedColumns compares every column T050 claims stays put
// across an identical second run -- everything except last_seen_at.
func assertUnchangedColumns(t *testing.T, url string, before, after upsertSnapshotRow) {
	t.Helper()
	switch {
	case before.ID != after.ID, before.CompanyID != after.CompanyID,
		before.Source != after.Source, before.ExternalID != after.ExternalID,
		before.Title != after.Title, before.Summary != after.Summary,
		before.ContentHash != after.ContentHash, before.Status != after.Status,
		before.MissedRuns != after.MissedRuns,
		before.SourcesJSON != after.SourcesJSON,
		!bytes.Equal(before.FeaturesJSON, after.FeaturesJSON),
		!bytes.Equal(before.EligibilityJSON, after.EligibilityJSON),
		before.RulesVersion != after.RulesVersion,
		before.PostedAt != after.PostedAt,
		before.ClosedAt != after.ClosedAt,
		!before.FirstSeenAt.Time.Equal(after.FirstSeenAt.Time),
		!before.ParsedAt.Time.Equal(after.ParsedAt.Time):
		t.Errorf("%s changed on an identical second run: before=%+v after=%+v", url, before, after)
	}
}

func assertExactlyOneRowMoved(t *testing.T, before, after map[string]upsertSnapshotRow, changedURL string) {
	t.Helper()
	for url, beforeRow := range before {
		afterRow := after[url]
		if url == changedURL {
			if afterRow.Title == beforeRow.Title || afterRow.ContentHash == beforeRow.ContentHash {
				t.Errorf("control: %s's title/content_hash did not move despite a source-side change", url)
			}
			continue
		}
		if beforeRow.Title != afterRow.Title || beforeRow.ContentHash != afterRow.ContentHash {
			t.Errorf("control: %s changed when only a sibling posting's title changed", url)
		}
	}
}

// withCapturedLogs swaps slog's default logger for one writing to a
// buffer for the duration of fn, so a test can assert on log content
// without depending on process-wide logging configuration.
func withCapturedLogs(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	fn()
	return buf.String()
}

// TestUpsert_RejectionIsCountedExplainedAndNeverLogsTheDescription is
// T047: a rejection is never a silent drop (FR-025), never logs the
// posting's full description (C-006), and never blocks a valid sibling
// posting in the same reply from storing.
func TestUpsert_RejectionIsCountedExplainedAndNeverLogsTheDescription(t *testing.T) {
	ctx := context.Background()
	_, pool := upsertFreshSchema(ctx, t)
	v := upsertValidator(t)
	lim := upsertLoadLimits(t)
	company := upsertSeedCompany(ctx, t, store.New(pool))

	const canaryDescription = "UNIQUE_MARKER_full posting body text that must never reach a log line"
	bad := source.RawJob{
		SourceKey:      "greenhouse",
		ExternalID:     "bad-1",
		URL:            "", // missing url: a rejection, never an error for the whole task
		Title:          "Some Role",
		RawDescription: canaryDescription,
	}

	var result ingest.Result
	logs := withCapturedLogs(t, func() {
		var err error
		result, err = ingest.Upsert(ctx, pool, v, company, bad, lim, ingest.Parsing{})
		if err != nil {
			t.Fatalf("Upsert (rejected): %v", err)
		}
	})

	if result.Outcome != ingest.OutcomeRejected {
		t.Fatalf("outcome = %q, want %q", result.Outcome, ingest.OutcomeRejected)
	}
	if result.Rejection == nil || result.Rejection.Reason == "" {
		t.Fatalf("Rejection = %v, want a non-nil rejection carrying a reason", result.Rejection)
	}
	if result.Rejection.Source != "greenhouse" {
		t.Errorf("Rejection.Source = %q, want %q", result.Rejection.Source, "greenhouse")
	}
	if strings.Contains(logs, canaryDescription) {
		t.Error("a rejection's log line contained the posting's full description (C-006)")
	}
	if !strings.Contains(logs, "posting has no url") {
		t.Errorf("log output did not name the reason: %s", logs)
	}

	// Positive control: a valid sibling posting still stores.
	sibling := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/sibling", "Sibling Role")
	siblingResult, err := ingest.Upsert(ctx, pool, v, company, sibling, lim, ingest.Parsing{})
	if err != nil {
		t.Fatalf("Upsert (sibling): %v", err)
	}
	if siblingResult.Outcome != ingest.OutcomeStored {
		t.Errorf("sibling outcome = %q, want %q: a rejection must not block the rest of the reply",
			siblingResult.Outcome, ingest.OutcomeStored)
	}
}

// TestRejectAdapter_ConvertsAndLogsWithoutTheDescription is T047 step 1:
// an adapter's own Rejection (from Source.List) is treated identically to
// one this package raises, and never logs more than the name/url/reason.
func TestRejectAdapter_ConvertsAndLogsWithoutTheDescription(t *testing.T) {
	adapterRejection := source.Rejection{
		ExternalID: "x1",
		URL:        "https://boards.greenhouse.io/acme/jobs/no-link",
		Reason:     "posting has no absolute_url",
	}

	var got ingest.Rejection
	logs := withCapturedLogs(t, func() {
		got = ingest.RejectAdapter("greenhouse", adapterRejection)
	})

	if got.Source != "greenhouse" || got.ExternalID != adapterRejection.ExternalID ||
		got.URL != adapterRejection.URL || got.Reason != adapterRejection.Reason {
		t.Errorf("RejectAdapter = %+v, want fields copied from %+v with Source set to the adapter's key",
			got, adapterRejection)
	}
	if !strings.Contains(logs, adapterRejection.Reason) {
		t.Errorf("RejectAdapter did not log the reason: %s", logs)
	}
}

// TestUpsert_LocationTextIsStoredCleanedCappedAndUpdated: the source's places
// are stored joined and cleaned, a changed place is written even though the
// title is the same, and none gives NULL.
func TestUpsert_LocationTextIsStoredCleanedCappedAndUpdated(t *testing.T) {
	ctx := context.Background()
	_, pool := upsertFreshSchema(ctx, t)
	v := upsertValidator(t)
	lim := upsertLoadLimits(t)
	company := upsertSeedCompany(ctx, t, store.New(pool))
	read := func(url string) string {
		var got *string
		if err := pool.QueryRow(ctx, `SELECT location_text FROM jobs WHERE url = $1`, url).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got == nil {
			return "<null>"
		}
		return *got
	}
	raw := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/loc", "Backend Engineer")
	raw.Facts.Locations = []string{" Santiago, Chile ", "", "Remote\x00", "Santiago, Chile"}
	upsert := func(r source.RawJob) {
		t.Helper()
		if _, err := ingest.Upsert(ctx, &upsertQuerySpy{pool: pool}, v, company, r, lim, ingest.Parsing{}); err != nil {
			t.Fatal(err)
		}
	}

	upsert(raw)
	if got := read(raw.URL); got != "Santiago, Chile; Remote" {
		t.Errorf("location_text = %q", got)
	}
	raw.Facts.Locations = []string{"Bogota, Colombia"}
	upsert(raw)
	if got := read(raw.URL); got != "Bogota, Colombia" {
		t.Errorf("after a changed place, location_text = %q", got)
	}
	raw.Facts.Locations = []string{strings.Repeat("ñ", 300)}
	upsert(raw)
	if got := read(raw.URL); len([]rune(got)) != 200 {
		t.Errorf("location_text has %d runes, want 200", len([]rune(got)))
	}
	raw.Facts.Locations = []string{strings.Repeat("a", 198) + "; b"}
	upsert(raw)
	if got := read(raw.URL); strings.HasSuffix(got, ";") || strings.HasSuffix(got, " ") {
		t.Errorf("a cut at the separator left %q", got[190:])
	}
	raw.Facts.Locations = []string{"Lima, Peru", "Remote"}
	upsert(raw)
	second, err := ingest.Upsert(ctx, &upsertQuerySpy{pool: pool}, v, company, raw, lim, ingest.Parsing{})
	if err != nil || second.Outcome != ingest.OutcomeUnchanged {
		t.Errorf("same posting with a location again = %v, %v; want unchanged", second.Outcome, err)
	}
	raw.Facts.Locations = []string{" ", ""}
	upsert(raw)
	if got := read(raw.URL); got != "<null>" {
		t.Errorf("no places: location_text = %q, want NULL", got)
	}
}
