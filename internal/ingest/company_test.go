// Tests for company.go (WP07 T039-T043, WP04 of v0-09).
//
// The company fixtures are settings sets built from short lists by
// runFixtureSet, never the whole /data-sample. Integration tests run against
// TEST_DATABASE_URL, because "running the load twice changes nothing" and
// "a company's status only moves on a real fetch" are database properties,
// not something a mock could prove.
//
// Every absence assertion here (a duplicate rejected, a disabled source
// producing no company, a discovered employer never promoted, no request
// reaching an employer's ATS host) is paired with a positive control on the
// SAME fixture: a valid entry that IS loaded, a company that IS promoted, a
// curated company that IS fetched. Without the pairing, an implementation
// that rejected or fetched nothing could pass these tests too.
package ingest_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// validLimitsYAML configures all four sources this mission supports,
// every one enabled. The "run" block's values are arbitrary but
// schema-valid; no test here exercises run-wide bounds.
const validLimitsYAML = `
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
  - key: lever
    kind: ats
    host: api.lever.co
    rate: { requests: 10, per: 1s }
    enabled: true
  - key: ashby
    kind: ats
    host: api.ashbyhq.com
    rate: { requests: 10, per: 1s }
    enabled: true
  - key: getonbrd
    kind: board
    host: www.getonbrd.com
    rate: { requests: 20, per: 5s }
    attribution: Get on Board
    enabled: true
`

// ashbyDisabledLimitsYAML is validLimitsYAML with ashby turned off, for
// the "a disabled source's company entries are skipped, not fetched" case:
// a one-flag kill switch, so the entries do not also need removing from the
// company files (docs/DECISIONS.md, 2026-11-30).
const ashbyDisabledLimitsYAML = `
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
  - key: lever
    kind: ats
    host: api.lever.co
    rate: { requests: 10, per: 1s }
    enabled: true
  - key: ashby
    kind: ats
    host: api.ashbyhq.com
    rate: { requests: 10, per: 1s }
    enabled: false
  - key: getonbrd
    kind: board
    host: www.getonbrd.com
    rate: { requests: 20, per: 5s }
    attribution: Get on Board
    enabled: true
`

// twoCompaniesYAML is the baseline fixture: two curated companies on two
// different ATS sources. It uses the old seed-file shape (source + board per
// entry); runFixtureSet turns each entry into a settings company entry. One
// entry carries the old informational fields (discovered_via, note,
// latam_jobs) to prove they are ignored (ARCHITECTURE §15).
const twoCompaniesYAML = `
- name: Northwind Software
  source: greenhouse
  board: northwind-software
  discovered_via: manual
  note: Sample company for local testing.
  latam_jobs: 3
- name: Quetzal Labs
  source: lever
  board: quetzal-labs
`

// oneCompanyYAML is twoCompaniesYAML with Quetzal Labs removed, for the
// "a company removed from the list produces no task" case.
const oneCompanyYAML = `
- name: Northwind Software
  source: greenhouse
  board: northwind-software
`

// threeCompaniesYAML is twoCompaniesYAML with a third company added, for
// the "an added company is picked up with no code change" case.
const threeCompaniesYAML = `
- name: Northwind Software
  source: greenhouse
  board: northwind-software
- name: Quetzal Labs
  source: lever
  board: quetzal-labs
- name: Coral Systems
  source: ashby
  board: coral-systems
`

// duplicatePairYAML repeats greenhouse/northwind-software, for the
// duplicate source+board rejection.
const duplicatePairYAML = `
- name: Northwind Software
  source: greenhouse
  board: northwind-software
- name: Northwind Clone
  source: greenhouse
  board: northwind-software
`

// unknownSourceAndDuplicateYAML carries BOTH an entry whose source this
// mission does not support and a duplicate pair, so the "report every
// problem at once" assertion cannot pass by stopping at the first.
const unknownSourceAndDuplicateYAML = `
- name: Acme Recruiting
  source: recruitee
  board: acme-recruiting
- name: Northwind Software
  source: greenhouse
  board: northwind-software
- name: Northwind Clone
  source: greenhouse
  board: northwind-software
`

// emptyBoardYAML has one entry whose board is empty, which the schema's
// minLength rejects before this package's own code ever sees it.
const emptyBoardYAML = `
- name: Empty Board Co
  source: ashby
  board: ""
`

// companyRow is what a test reads back directly, bypassing the generated
// queries (there is no GetCompany).
type companyRow struct {
	name          string
	status        string
	discoveredVia string
	lastOkAt      pgtype.Timestamptz
}

// requestRecorder tracks every request an httptest.Server receives,
// across every host this test stands up, so "zero requests" is asserted
// against a recorder that is actually watching every host, not just the
// one a naive implementation would hit.
type requestRecorder struct {
	mu   sync.Mutex
	hits []string // "<source> <path>"
}

// companyTestDSN returns the test database URL, or skips the test with a
// clear reason when it is unset. Named distinctly (not "testDSN") because
// internal/ingest is one package shared with WP08, WP09 and WP10's own
// test files, each written in a separate worktree with no shared test
// helper file; a generic name risks a redeclaration once all land here.
func companyTestDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}
	return dsn
}

// companyFreshSchema resets TEST_DATABASE_URL to an empty schema, applies
// every migration, and returns a querier plus the pool the test can read
// raw columns from (no generated query returns a company by key).
func companyFreshSchema(ctx context.Context, t *testing.T) (*store.Queries, *pgxpool.Pool) {
	t.Helper()
	dsn := companyTestDSN(t)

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

func readCompanyRow(ctx context.Context, t *testing.T, pool *pgxpool.Pool, companySource, board string) companyRow {
	t.Helper()
	var row companyRow
	err := pool.QueryRow(ctx,
		"SELECT name, status, discovered_via, last_ok_at FROM companies WHERE source = $1 AND board = $2",
		companySource, board,
	).Scan(&row.name, &row.status, &row.discoveredVia, &row.lastOkAt)
	if err != nil {
		t.Fatalf("read company %s/%s: %v", companySource, board, err)
	}
	return row
}

func countCompanyRows(ctx context.Context, t *testing.T, pool *pgxpool.Pool, companySource, board string) int {
	t.Helper()
	var n int
	err := pool.QueryRow(ctx,
		"SELECT count(*) FROM companies WHERE source = $1 AND board = $2", companySource, board,
	).Scan(&n)
	if err != nil {
		t.Fatalf("count company rows %s/%s: %v", companySource, board, err)
	}
	return n
}

// writeFixture builds the settings set and limits for a company list and the
// all-enabled limits. It stays a thin name for runFixtureSet so these tests read as before.
func writeFixture(t *testing.T, companiesYAML string) (*settings.Set, source.Limits) {
	t.Helper()
	return runFixtureSet(t, companiesYAML, validLimitsYAML)
}

// TestLoad_EveryValidEntryBecomesOneCompany is T039's core positive
// control: every sample-shaped entry becomes one upserted row, and the
// informational snapshot fields on one entry (discovered_via, note,
// latam_jobs) are ignored rather than rejected or stored anywhere.
func TestCompaniesFrom_EveryValidEntryBecomesOneCompany(t *testing.T) {
	ctx := context.Background()
	q, pool := companyFreshSchema(ctx, t)
	set, lim := writeFixture(t, twoCompaniesYAML)

	got, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	if len(got) != 2 {
		t.Fatalf("CompaniesFrom() returned %d companies, want 2", len(got))
	}

	for _, want := range []struct{ source, board, name string }{
		{"greenhouse", "northwind-software", "Northwind Software"},
		{"lever", "quetzal-labs", "Quetzal Labs"},
	} {
		row := readCompanyRow(ctx, t, pool, want.source, want.board)
		wrongShape := row.name != want.name || row.status != ingest.StatusDiscovered ||
			row.discoveredVia != ingest.DiscoveredViaManual
		if wrongShape {
			t.Errorf("company %s/%s = %+v, want name=%s status=%s discovered_via=%s",
				want.source, want.board, row, want.name, ingest.StatusDiscovered, ingest.DiscoveredViaManual)
		}
		if row.lastOkAt.Valid {
			t.Errorf("company %s/%s has last_ok_at set before any fetch", want.source, want.board)
		}
	}
}

// TestLoad_RunningTwiceLeavesRecordsUnchanged is T039's and T042's
// idempotency assertion: loading the same fixture twice, with no fetch in
// between, leaves the companies table identical.
func TestCompaniesFrom_RunningTwiceLeavesRecordsUnchanged(t *testing.T) {
	ctx := context.Background()
	q, pool := companyFreshSchema(ctx, t)
	set, lim := writeFixture(t, twoCompaniesYAML)

	first, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("first CompaniesFrom() = %v, want nil", err)
	}
	before := readCompanyRow(ctx, t, pool, "greenhouse", "northwind-software")

	second, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("second CompaniesFrom() = %v, want nil", err)
	}
	after := readCompanyRow(ctx, t, pool, "greenhouse", "northwind-software")

	if len(first) != len(second) {
		t.Fatalf("CompaniesFrom() returned %d companies first, %d second, want equal", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Errorf("company %d changed between loads: %+v -> %+v", i, first[i], second[i])
		}
	}
	if before != after {
		t.Errorf("company row changed between loads with no fetch: %+v -> %+v", before, after)
	}
}

// TestLoad_PromoteThenReloadLeavesActiveUnchanged is T040's and T042's
// idempotency assertion in the ONE configuration where the status clause
// can actually fail: TestLoad_RunningTwiceLeavesRecordsUnchanged runs
// both loads from "discovered", so the status column never has a chance
// to move backwards. Here the sequence is load, Promote, load again —
// if UpsertCompany ever re-asserted the seed file's "discovered" over an
// already-"active" row, this is the test that would catch the
// self-contradiction (last_ok_at says fetched, status says never
// fetched).
func TestCompaniesFrom_PromoteThenReloadLeavesActiveUnchanged(t *testing.T) {
	ctx := context.Background()
	q, pool := companyFreshSchema(ctx, t)
	set, lim := writeFixture(t, twoCompaniesYAML)

	first, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("first CompaniesFrom() = %v, want nil", err)
	}

	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	if err := ingest.Promote(ctx, q, first[0], now); err != nil {
		t.Fatalf("Promote() = %v, want nil", err)
	}
	afterPromote := readCompanyRow(ctx, t, pool, "greenhouse", "northwind-software")
	if afterPromote.status != ingest.StatusActive {
		t.Fatalf("status after Promote = %q, want %q", afterPromote.status, ingest.StatusActive)
	}

	if _, err := ingest.CompaniesFrom(ctx, q, set, lim); err != nil {
		t.Fatalf("second CompaniesFrom() = %v, want nil", err)
	}
	afterReload := readCompanyRow(ctx, t, pool, "greenhouse", "northwind-software")

	if afterReload.status != ingest.StatusActive {
		t.Errorf("status after reload = %q, want %q (active must not walk backwards to discovered)",
			afterReload.status, ingest.StatusActive)
	}
	if !afterReload.lastOkAt.Valid || !afterReload.lastOkAt.Time.Equal(now) {
		t.Errorf("last_ok_at after reload = %+v, want unchanged at %v", afterReload.lastOkAt, now)
	}
	if afterReload.discoveredVia != ingest.DiscoveredViaManual {
		t.Errorf("discovered_via after reload = %q, want unchanged at %q",
			afterReload.discoveredVia, ingest.DiscoveredViaManual)
	}
}

// TestLoad_RemovedCompanyIsNotReturned is the first half of SC-012 (T042):
// a company absent from the current file is absent from Load's returned
// list, so no task is built for it on the next run. Quetzal Labs is the
// control proving a load genuinely returns what the file has: if Load
// returned nothing for either fixture, this test would not catch it.
func TestCompaniesFrom_RemovedCompanyIsNotReturned(t *testing.T) {
	ctx := context.Background()
	q, pool := companyFreshSchema(ctx, t)
	set, lim := writeFixture(t, twoCompaniesYAML)

	if _, err := ingest.CompaniesFrom(ctx, q, set, lim); err != nil {
		t.Fatalf("first CompaniesFrom() = %v, want nil", err)
	}
	if countCompanyRows(ctx, t, pool, "lever", "quetzal-labs") != 1 {
		t.Fatalf("Quetzal Labs was not stored by the first load")
	}

	set, lim = writeFixture(t, oneCompanyYAML) // the file changes between two runs

	got, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("second CompaniesFrom() = %v, want nil", err)
	}
	if len(got) != 1 {
		t.Fatalf("CompaniesFrom() after removal returned %d companies, want 1", len(got))
	}
	if got[0].Source != "greenhouse" || got[0].Board != "northwind-software" {
		t.Errorf("CompaniesFrom() after removal returned %+v, want Northwind Software only", got[0])
	}
}

// TestLoad_AddedCompanyIsPickedUpWithNoCodeChange is FR-001's positive
// control (T042): adding a third entry to the file is enough for it to
// appear, with nothing in company.go changed.
func TestCompaniesFrom_AddedCompanyIsPickedUpWithNoCodeChange(t *testing.T) {
	ctx := context.Background()
	q, pool := companyFreshSchema(ctx, t)
	set, lim := writeFixture(t, twoCompaniesYAML)

	if _, err := ingest.CompaniesFrom(ctx, q, set, lim); err != nil {
		t.Fatalf("first CompaniesFrom() = %v, want nil", err)
	}

	set, lim = writeFixture(t, threeCompaniesYAML) // the file changes between two runs

	got, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("second CompaniesFrom() = %v, want nil", err)
	}
	if len(got) != 3 {
		t.Fatalf("CompaniesFrom() after addition returned %d companies, want 3", len(got))
	}
	if countCompanyRows(ctx, t, pool, "ashby", "coral-systems") != 1 {
		t.Errorf("the added company was not stored")
	}
}

// A disabled job site makes no company, even for an entry that says enabled:
// true or has no enabled field: the site's enabled: false is final across layers
// (FR-002, the kill switch, spec.md:122), and settings.Load does not refuse such
// a set. A company on a disabled and an enabled site keeps only the enabled one.
func TestCompaniesFrom_DisabledSiteMakesNoCompany(t *testing.T) {
	ctx := context.Background()
	q, pool := companyFreshSchema(ctx, t)
	const entries = `
- name: Northwind Software
  match: [{ site: greenhouse, id: northwind-software }]
- name: Coral Systems
  match: [{ site: ashby, id: coral-systems }]
- name: Quill Co
  match: [{ site: ashby, id: quill-co }]
  enabled: true
- name: Dual Co
  match: [{ site: ashby, id: dual-co }, { site: greenhouse, id: dual-co }]
`
	set, err := runBuildSet(t, entries, ashbyDisabledLimitsYAML)
	if err != nil {
		t.Fatalf("settings.Load: %v (a company on a disabled site is not refused)", err)
	}
	lim, err := source.LimitsFrom(set)
	if err != nil {
		t.Fatal(err)
	}

	got, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	if len(got) != 2 {
		t.Fatalf("CompaniesFrom() returned %+v, want the two greenhouse companies", got)
	}
	for _, want := range []string{"northwind-software", "dual-co"} {
		if countCompanyRows(ctx, t, pool, "greenhouse", want) != 1 {
			t.Errorf("the greenhouse company %s was not stored", want)
		}
	}
	for _, board := range []string{"coral-systems", "quill-co", "dual-co"} {
		if countCompanyRows(ctx, t, pool, "ashby", board) != 0 {
			t.Errorf("a company at the disabled site was stored: ashby/%s", board)
		}
	}
	if l, found := lim.Lookup("ashby"); !found || l.Enabled {
		t.Errorf("ashby = %+v (found=%v), want known and disabled", l, found)
	}
}

// A global defaults.enabled: false is final: with company entries present, nothing is a
// company, nothing is stored, and every job site reports disabled (FR-002).
func TestCompaniesFrom_GlobalDisabledMakesNoCompany(t *testing.T) {
	ctx := context.Background()
	q, pool := companyFreshSchema(ctx, t)
	const entries = `
- name: Northwind Software
  match: [{ site: greenhouse, id: northwind-software }]
- name: Quill Co
  match: [{ site: ashby, id: quill-co }]
  enabled: true
`
	set, err := runBuildSet(t, entries, validLimitsYAML, func(g map[string]any) {
		defaults, _ := g["defaults"].(map[string]any)
		defaults["enabled"] = false
	})
	if err != nil {
		t.Fatalf("settings.Load: %v", err)
	}
	lim, err := source.LimitsFrom(set)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range lim.Sources() {
		if s.Enabled {
			t.Errorf("site %s is enabled under a global enabled: false", s.Key)
		}
	}

	got, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	if len(got) != 0 {
		t.Fatalf("CompaniesFrom() returned %+v, want none", got)
	}
	if countCompanyRows(ctx, t, pool, "greenhouse", "northwind-software") != 0 ||
		countCompanyRows(ctx, t, pool, "ashby", "quill-co") != 0 {
		t.Errorf("a company was stored under a global enabled: false")
	}
}

// A company entry with enabled: false produces no company and no row; its
// sibling on the same site still does (FR-004).
func TestCompaniesFrom_DisabledEntryMakesNoCompany(t *testing.T) {
	ctx := context.Background()
	q, pool := companyFreshSchema(ctx, t)
	const entries = `
- name: Northwind Software
  match: [{ site: greenhouse, id: northwind-software }]
- name: Paused Co
  match: [{ site: greenhouse, id: paused-co }]
  enabled: false
`
	set, err := runBuildSet(t, entries, validLimitsYAML)
	if err != nil {
		t.Fatal(err)
	}
	lim, err := source.LimitsFrom(set)
	if err != nil {
		t.Fatal(err)
	}

	got, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	if len(got) != 1 || got[0].Board != "northwind-software" {
		t.Fatalf("CompaniesFrom() returned %+v, want only the enabled entry", got)
	}
	if countCompanyRows(ctx, t, pool, "greenhouse", "paused-co") != 0 {
		t.Errorf("a disabled entry was stored")
	}
}

// One company found on an ATS and on Get on Board gives one company, on the ATS:
// the board is searched, not fetched per company (FR-004, FR-005), and its
// board task is still built.
func TestCompaniesFrom_BoardMatchMakesNoCompanyAndBoardIsStillSearched(t *testing.T) {
	ctx := context.Background()
	q, _ := companyFreshSchema(ctx, t)
	const entries = `
- name: Example Labs
  match: [{ site: lever, id: examplelabs }, { site: getonbrd, id: "1234" }]
`
	set, err := runBuildSet(t, entries, validLimitsYAML)
	if err != nil {
		t.Fatal(err)
	}
	lim, err := source.LimitsFrom(set)
	if err != nil {
		t.Fatal(err)
	}

	got, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	if len(got) != 1 || got[0].Source != "lever" || got[0].Board != "examplelabs" || got[0].Name != "Example Labs" {
		t.Fatalf("CompaniesFrom() returned %+v, want only the lever company", got)
	}
	tasks, err := ingest.BuildTasks(got, lim)
	if err != nil {
		t.Fatal(err)
	}
	var board, perCompany int
	for _, task := range tasks {
		if task.Source == "getonbrd" {
			board++
			if task.Target != "1" && task.Company.Board != "" {
				t.Errorf("board task %+v carries a company", task)
			}
		} else {
			perCompany++
		}
	}
	if board != 1 || perCompany != 1 {
		t.Errorf("tasks = %+v, want one board task and one company task", tasks)
	}
}

// A set with no company entries is valid: a board still discovers its employers.
// Nothing to collect at all is cmd/ingest's check, made before any request.
func TestCompaniesFrom_NoEntriesIsNotAnError(t *testing.T) {
	ctx := context.Background()
	q, _ := companyFreshSchema(ctx, t)
	set, lim := writeFixture(t, "[]\n")

	got, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	if len(got) != 0 {
		t.Errorf("CompaniesFrom() returned %+v, want none", got)
	}
}

func TestCompaniesFrom_NilSetIsAnError(t *testing.T) {
	ctx := context.Background()
	q, _ := companyFreshSchema(ctx, t)
	_, lim := writeFixture(t, twoCompaniesYAML)
	if _, err := ingest.CompaniesFrom(ctx, q, nil, lim); err == nil {
		t.Fatal("CompaniesFrom(nil) = nil error, want one: a missing set is never read as nothing to collect")
	}
}

// The rules that Load applied to the list now stop the set in settings.Load, with
// the positive control of every other test in this file: a duplicate pair, a
// site outside the known ones, an empty id.
func TestSettingsLoad_RefusesTheBadCompanyLists(t *testing.T) {
	cases := []struct {
		name, seed string
		want       []string
	}{
		{"duplicate pair", duplicatePairYAML, []string{"same job site and id"}},
		{"a site outside the known ones", unknownSourceAndDuplicateYAML, []string{"entry 1", "match.0.site"}},
		{"empty id", emptyBoardYAML, []string{"id"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := runFixtureSetErr(t, twoCompaniesYAML, validLimitsYAML); err != nil {
				t.Fatalf("control: %v", err)
			}
			_, err := runFixtureSetErr(t, tc.seed, validLimitsYAML)
			if err == nil {
				t.Fatal("settings.Load() = nil error, want one")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
		})
	}
}

// TestPromote_SuccessActivatesOnlyTheFetchedCompany is T040's core pair:
// promoting one curated company sets it active with last_ok_at advanced,
// while its sibling — never promoted, standing in for a failed fetch —
// is untouched.
func TestPromote_SuccessActivatesOnlyTheFetchedCompany(t *testing.T) {
	ctx := context.Background()
	q, pool := companyFreshSchema(ctx, t)
	set, lim := writeFixture(t, twoCompaniesYAML)

	companies, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}

	fetched := companies[0] // greenhouse/northwind-software
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	if err := ingest.Promote(ctx, q, fetched, now); err != nil {
		t.Fatalf("Promote(fetched) = %v, want nil", err)
	}

	active := readCompanyRow(ctx, t, pool, fetched.Source, fetched.Board)
	if active.status != ingest.StatusActive {
		t.Errorf("fetched company status = %q, want %q", active.status, ingest.StatusActive)
	}
	if !active.lastOkAt.Valid || !active.lastOkAt.Time.Equal(now) {
		t.Errorf("fetched company last_ok_at = %+v, want %v", active.lastOkAt, now)
	}

	untouched := readCompanyRow(ctx, t, pool, "lever", "quetzal-labs")
	if untouched.status != ingest.StatusDiscovered {
		t.Errorf("never-promoted company status = %q, want %q (a failed fetch changes nothing)",
			untouched.status, ingest.StatusDiscovered)
	}
	if untouched.lastOkAt.Valid {
		t.Errorf("never-promoted company has last_ok_at set, want untouched")
	}
}

// TestPromote_RefusesABoardDerivedEmployer is T040's C-004 guard, with
// the curated promotion above as this test's own positive control on a
// fresh fetch of the same kind.
func TestPromote_RefusesABoardDerivedEmployer(t *testing.T) {
	ctx := context.Background()
	q, pool := companyFreshSchema(ctx, t)

	discovered, err := ingest.RecordBoardEmployer(ctx, q, "getonbrd", "Acme Corp")
	if err != nil {
		t.Fatalf("RecordBoardEmployer() = %v, want nil", err)
	}

	now := time.Now()
	if err := ingest.Promote(ctx, q, discovered, now); err == nil {
		t.Fatal("Promote(discovered) = nil error, want a refusal naming C-004")
	}

	row := readCompanyRow(ctx, t, pool, discovered.Source, discovered.Board)
	if row.status != ingest.StatusDiscovered {
		t.Errorf("discovered employer status = %q after a refused Promote, want %q",
			row.status, ingest.StatusDiscovered)
	}
	if row.lastOkAt.Valid {
		t.Errorf("discovered employer has last_ok_at set after a refused Promote, want untouched")
	}

	// Positive control: a curated company, in the same test, DOES promote.
	set, lim := writeFixture(t, twoCompaniesYAML)
	companies, loadErr := ingest.CompaniesFrom(ctx, q, set, lim)
	if loadErr != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", loadErr)
	}
	if promoteErr := ingest.Promote(ctx, q, companies[0], now); promoteErr != nil {
		t.Fatalf("Promote(curated) = %v, want nil (control)", promoteErr)
	}
	control := readCompanyRow(ctx, t, pool, companies[0].Source, companies[0].Board)
	if control.status != ingest.StatusActive {
		t.Fatalf("control company status = %q, want %q — Promote itself is broken, not just the guard",
			control.status, ingest.StatusActive)
	}
}

// TestRecordBoardEmployer_KnownOfNeverFetched is T041's core assertion:
// the record exists, carries the never-fetched status, names the board
// as discovered_via, and matches on the name as published (no
// canonicalisation, per C-011) so a repeated run upserts one row, not two.
func TestRecordBoardEmployer_KnownOfNeverFetched(t *testing.T) {
	ctx := context.Background()
	q, pool := companyFreshSchema(ctx, t)

	first, err := ingest.RecordBoardEmployer(ctx, q, "getonbrd", "Acme Corp")
	if err != nil {
		t.Fatalf("RecordBoardEmployer() = %v, want nil", err)
	}
	if first.Status != ingest.StatusDiscovered {
		t.Errorf("status = %q, want %q", first.Status, ingest.StatusDiscovered)
	}
	if first.DiscoveredVia != "getonbrd" {
		t.Errorf("discovered_via = %q, want the board's name (getonbrd)", first.DiscoveredVia)
	}
	if first.Board != "Acme Corp" {
		t.Errorf("board = %q, want the employer name as published, unchanged", first.Board)
	}

	second, err := ingest.RecordBoardEmployer(ctx, q, "getonbrd", "Acme Corp")
	if err != nil {
		t.Fatalf("second RecordBoardEmployer() = %v, want nil", err)
	}
	if second.ID != first.ID {
		t.Errorf("re-running produced a different id: %v -> %v, want the same row", first.ID, second.ID)
	}
	if countCompanyRows(ctx, t, pool, "getonbrd", "Acme Corp") != 1 {
		t.Errorf("re-running created a second row for the same employer")
	}
}

// TestRecordBoardEmployer_EmptyNameErrors (T041 step 4): defence in
// depth even though WP05 should never pass one through.
func TestRecordBoardEmployer_EmptyNameErrors(t *testing.T) {
	ctx := context.Background()
	q, _ := companyFreshSchema(ctx, t)

	if _, err := ingest.RecordBoardEmployer(ctx, q, "getonbrd", "   "); err == nil {
		t.Fatal("RecordBoardEmployer() = nil error for an empty employer name, want an error")
	}
}

func (r *requestRecorder) handlerFor(sourceKey string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.hits = append(r.hits, sourceKey+" "+req.URL.Path)
		r.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}
}

func (r *requestRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.hits)
}

// TestCompanyWork_NeverRequestsADiscoveredEmployer is T043, the C-004
// boundary test. The fixture is adversarial on purpose: the discovered
// employer's name ("Acme Corp") and its hypothetical apply link
// (jobs.ashbyhq.com/acme-corp/..., named only in a comment — nowhere does
// this package accept such a value) match the SAME board identifier
// ("acme-corp") a real curated company already uses at ashby. If
// anything here ever derived a board identifier from that shape of URL,
// ashby would receive two requests instead of one.
//
// The "company work" step is simulated here, inline, exactly as a
// minimal task runner would: for each loaded company, route on its
// source's KIND from the site settings (not on its status) — only an
// "ats" kind source is ever a fetch target. A board-derived employer's
// Source is always the board's own key, a "board" kind, so it is
// structurally excluded before any URL is even built — never by trusting
// a status check a caller could skip.
func TestCompanyWork_NeverRequestsADiscoveredEmployer(t *testing.T) {
	ctx := context.Background()
	q, _ := companyFreshSchema(ctx, t)

	rec := &requestRecorder{}
	ashby := httptest.NewServer(rec.handlerFor("ashby"))
	defer ashby.Close()
	greenhouse := httptest.NewServer(rec.handlerFor("greenhouse"))
	defer greenhouse.Close()
	lever := httptest.NewServer(rec.handlerFor("lever"))
	defer lever.Close()
	getonbrd := httptest.NewServer(rec.handlerFor("getonbrd"))
	defer getonbrd.Close()

	fixture := `
- name: Acme Corp
  source: ashby
  board: acme-corp
- name: Other Co
  source: greenhouse
  board: other-co
`
	set, lim := writeFixture(t, fixture)

	curated, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	if len(curated) != 2 {
		t.Fatalf("CompaniesFrom() returned %d companies, want 2", len(curated))
	}

	// A board posting naming the SAME real-world employer, carrying a
	// hypothetical apply link of
	// "https://jobs.ashbyhq.com/acme-corp/11111111-1111-1111-1111-111111111111"
	// -- RecordBoardEmployer has no parameter for it; this is documentation
	// of the temptation, never a value this package accepts.
	discovered, err := ingest.RecordBoardEmployer(ctx, q, "getonbrd", "Acme Corp")
	if err != nil {
		t.Fatalf("RecordBoardEmployer() = %v, want nil", err)
	}

	bases := map[string]string{"ashby": ashby.URL, "greenhouse": greenhouse.URL, "lever": lever.URL}
	all := append(append([]ingest.Company{}, curated...), discovered)
	for _, c := range all {
		fetchCompanyWork(ctx, t, lim, bases, c)
	}

	if got := rec.count(); got != len(curated) {
		t.Fatalf("recorder saw %d requests, want exactly %d (one per curated company, "+
			"none for the discovered employer)", got, len(curated))
	}
	wantHits := map[string]bool{"ashby /acme-corp": false, "greenhouse /other-co": false}
	for _, hit := range rec.hits {
		if _, ok := wantHits[hit]; !ok {
			t.Errorf("unexpected request %q", hit)
			continue
		}
		wantHits[hit] = true
	}
	for hit, seen := range wantHits {
		if !seen {
			t.Errorf("expected request %q never happened — the positive control is broken", hit)
		}
	}

	if lookup, found := lim.Lookup("getonbrd"); !found || lookup.Kind != "board" {
		t.Fatalf("getonbrd kind = %q (found=%v), want %q — the structural guard depends on this",
			lookup.Kind, found, "board")
	}
	if discovered.Board != "Acme Corp" {
		t.Errorf("discovered company's board = %q, want the employer name as published, never an ATS slug",
			discovered.Board)
	}
}

// fetchCompanyWork is the test's minimal stand-in for WP09's task
// runner: it only ever requests a company whose source is an "ats" kind
// source. A company at a "board" kind source (every board-derived
// employer, always) is skipped before any URL is built.
func fetchCompanyWork(
	ctx context.Context, t *testing.T, lim source.Limits, bases map[string]string, c ingest.Company,
) {
	t.Helper()
	limit, found := lim.Lookup(c.Source)
	if !found || limit.Kind != "ats" {
		return
	}
	base, ok := bases[c.Source]
	if !ok {
		t.Fatalf("no test server configured for ats source %q", c.Source)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/"+c.Board, nil)
	if err != nil {
		t.Fatalf("build request for %s/%s: %v", c.Source, c.Board, err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("fetch %s/%s: %v", c.Source, c.Board, err)
	}
	_ = resp.Body.Close()
}
