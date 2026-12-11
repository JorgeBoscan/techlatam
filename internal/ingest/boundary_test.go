// Package ingest: this file (boundary_test.go, WP13 T070-T074) guards the
// mission's scope boundaries -- the product guardrails this mission is
// named for, not an ordinary unit test. Every test here runs a real,
// full ingestion pass (Load -> BuildTasks -> RunIngestion, the same
// sequence `cmd/ingest`'s `main` drives) against TEST_DATABASE_URL and a
// local httptest fixture, then inspects what actually reached the
// database and the logs -- never a mock of the boundary itself, since a
// boundary test that only asks the code what it meant to do proves
// nothing.
//
// Every absence assertion here (nothing interpreted, no private row
// touched, no full description stored) is paired with a positive control
// on the SAME fixture: the posting itself must be shown to have been
// stored, or the run's own postings alongside an untouched private row,
// or the excerpt's own beginning. "Nothing was written" passes trivially
// against code that writes nothing at all; the control is what makes
// that assertion mean something (the project's non-vacuity rule).
//
// Each test below was written by introducing its own violation once,
// confirming the test failed for the right reason, and then removing
// the violation -- never typed and trusted. Every one of those
// mutations was made on a throwaway copy of this module outside this
// worktree (never on any file in this repository's write scope), run
// there, and discarded; the finding is recorded in the comment directly
// above the test it belongs to.
package ingest_test

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// boundaryModule is this repository's module path, used to build the
// explicit import paths boundaryMissionPackages and the control target
// below name.
const boundaryModule = "github.com/JorgeBoscan/techlatam"

// boundaryLongTitleMarker and boundaryLongDescriptionMarker are
// distinctive strings placed near the END of an over-long title and
// description -- past where the title cap (source.MaxTitleChars) and the
// excerpt cap (run.excerpt_max_chars) must cut -- so their absence from
// storage proves the cap actually ran, rather than merely not having
// anything long enough to need it.
const boundaryLongTitleMarker = "DISTINCTIVE_TITLE_TAIL_MARKER_7f3c"
const boundaryLongDescriptionMarker = "DISTINCTIVE_DESCRIPTION_TAIL_MARKER_9a1d_should_never_be_stored_or_logged"

// boundaryExcerptMaxChars is runGreenhouseOnlyLimitsYAML's own
// run.excerpt_max_chars (run_test.go), named here once rather than
// repeated as a bare literal everywhere this file needs the cap.
const boundaryExcerptMaxChars = 1200

// boundaryMissionPackages names, explicitly rather than as a "..."
// wildcard (T072 step 4), every package this mission adds: a package
// added here later is a deliberate addition to this list, never silently
// swept in or left out.
var boundaryMissionPackages = []string{
	boundaryModule + "/internal/ingest",
	boundaryModule + "/internal/source",
	boundaryModule + "/internal/source/ashby",
	boundaryModule + "/internal/source/getonbrd",
	boundaryModule + "/internal/source/greenhouse",
	boundaryModule + "/internal/source/lever",
	boundaryModule + "/internal/normalize",
	boundaryModule + "/internal/parse",
	boundaryModule + "/internal/geo",
}

// boundaryMissionDirs mirrors boundaryMissionPackages as filesystem
// paths relative to this package's own directory (internal/ingest, the
// working directory `go test` runs from). The AI_PROVIDER_API_KEY check
// is plain file content, not an import, so it walks these directly.
var boundaryMissionDirs = []string{
	".",
	"../source",
	"../source/ashby",
	"../source/getonbrd",
	"../source/greenhouse",
	"../source/lever",
	"../normalize",
	"../parse",
	"../geo",
}

// boundaryForbiddenImportPrefixes names every import path prefix that
// would mean an AI provider client or a cloud-provider SDK reached one
// of boundaryMissionPackages (C-012, C-015, NFR-013): this mission makes
// no AI call anywhere and adds no /internal/platform adapter, so neither
// family belongs here at all.
var boundaryForbiddenImportPrefixes = []string{
	"github.com/sashabaranov/go-openai",
	"github.com/anthropics",
	"github.com/aws/aws-sdk-go",
	"cloud.google.com/go",
	"google.golang.org/api",
	"github.com/Azure/azure-sdk-for-go",
	// The monthly AI run's own packages (v0-42): the ranking and its guards, the OpenRouter client and the Lambda
	// invoke
	// adapter. cmd/airank is gone (the api binary's ranking mode replaced it), so these packages are the whole of the
	// AI entrypoint's reach, and ingestion must never import any of them.
	boundaryModule + "/internal/airun",
	boundaryModule + "/internal/platform/openrouter",
	boundaryModule + "/internal/platform/invoke",
}

// boundaryAddedJobSnapshot is a comparable snapshot of the fields a
// write anywhere in this mission could plausibly disturb -- comparable
// with `!=` because every field here is itself a plain, comparable
// pgtype value (T071's own "byte-identical" assertion).
type boundaryAddedJobSnapshot struct {
	title     pgtype.Text
	company   pgtype.Text
	notes     pgtype.Text
	updatedAt pgtype.Timestamptz
}

// boundaryGreenhouseJobHandler answers Greenhouse's reply shape for
// exactly one posting, with a caller-controlled title and description.
// Unlike run_test.go's runGreenhouseHandler (always "Role" / "<p>d</p>"),
// every test below needs to control what the fixture's posting actually
// says, since each one is about what the pipeline does -- or must never
// do -- with that content.
func boundaryGreenhouseJobHandler(absoluteURL, title, description string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		body := fmt.Sprintf(
			`{"jobs":[{"id":1,"title":%q,"absolute_url":%q,"content":%q,"first_published":"2026-10-01T09:00:00Z"}],`+
				`"meta":{"total":1}}`,
			title, absoluteURL, description,
		)
		_, _ = w.Write([]byte(body))
	}
}

// boundaryRunFullCollection loads companiesYAML, with every boundary
// test's own greenhouse-only limits, into a fresh settings set, builds the
// day's tasks and runs RunIngestion against pool -- the same Load ->
// BuildTasks -> RunIngestion sequence `main` and task_test.go's
// TestRunPipeline_ tests both drive, reused here so every boundary test
// exercises the real production path end to end, never one of its
// pieces in isolation.
func boundaryRunFullCollection(
	ctx context.Context,
	t *testing.T,
	pool *pgxpool.Pool,
	companiesYAML string,
	parsing ingest.Parsing,
) ingest.RunResult {
	t.Helper()
	set, lim := runFixtureSet(t, companiesYAML, runGreenhouseOnlyLimitsYAML)
	q := store.New(pool)
	curated, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	tasks, err := ingest.BuildTasks(curated, lim)
	if err != nil {
		t.Fatalf("BuildTasks() = %v, want nil", err)
	}
	deps := runDeps(t, lim, pool, func() time.Time { return time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC) })
	deps.Parser, deps.Gazetteer, deps.Evaluator = parsing.Parser, parsing.Gazetteer, parsing.Evaluator
	result, err := ingest.RunIngestion(ctx, tasks, deps)
	if err != nil {
		t.Fatalf("RunIngestion() = %v, want nil", err)
	}
	return result
}

// boundaryReadJobTitle and boundaryReadJobSummary read one stored
// column by URL, failing the test if the row is absent -- the
// positive-control half of several assertions below.
func boundaryReadJobTitle(ctx context.Context, t *testing.T, pool *pgxpool.Pool, url string) string {
	t.Helper()
	var title pgtype.Text
	if err := pool.QueryRow(ctx, "SELECT title FROM jobs WHERE url = $1", url).Scan(&title); err != nil {
		t.Fatalf("read job title %s: %v", url, err)
	}
	return title.String
}

func boundaryReadJobSummary(ctx context.Context, t *testing.T, pool *pgxpool.Pool, url string) string {
	t.Helper()
	var summary pgtype.Text
	if err := pool.QueryRow(ctx, "SELECT summary FROM jobs WHERE url = $1", url).Scan(&summary); err != nil {
		t.Fatalf("read job summary %s: %v", url, err)
	}
	return summary.String
}

// boundaryFeaturesNull reports, for the job stored at url, whether each
// of job_features' three interpreted columns is SQL NULL -- never "is it
// an empty object", which `{}` would also satisfy and which FR-027
// explicitly rejects (empty must mean NULL, not an interpreted-and-empty
// result).
func boundaryFeaturesNull(
	ctx context.Context, t *testing.T, pool *pgxpool.Pool, url string,
) (featuresNull, eligibilityNull, rulesVersionNull bool) {
	t.Helper()
	var features, eligibility, rulesVersion *string
	err := pool.QueryRow(ctx, `
		SELECT f.features_json::text, f.eligibility_json::text, f.rules_version
		FROM job_features f JOIN jobs j ON j.id = f.job_id
		WHERE j.url = $1`, url,
	).Scan(&features, &eligibility, &rulesVersion)
	if err != nil {
		t.Fatalf("read job_features for %s: %v", url, err)
	}
	return features == nil, eligibility == nil, rulesVersion == nil
}

func boundaryCountRowsFxRates(ctx context.Context, t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM fx_rates").Scan(&n); err != nil {
		t.Fatalf("count fx_rates: %v", err)
	}
	return n
}

// TestBoundary_NoParserInterpretsNothingAndConvertsNoCurrency is T070
// (FR-027, C-002, C-003) for a run with no parser, which behaves as in v0-02:
// a posting whose text carries everything tempting -- seniority, a salary
// range with a currency, a work-mode phrase, a country restriction -- must
// leave job_features' interpreted columns NULL and fx_rates untouched
// after a real run. (Mission v0-03 adds the filled-in version below.)
//
// Verified by introducing the violation once, on a disposable copy of
// this module outside the worktree: internal/store's generated
// UpsertJobFeatures query (04_companies_and_jobs.sql.go) was edited to
// also INSERT a literal, non-null features_json value. With that
// mutation in place this test failed exactly on the features_json
// assertion below, for exactly the stated reason; the mutation was then
// discarded (the copy itself was deleted, nothing in this repository was
// touched). That query has no parameter for features_json at all in the
// unmutated code -- confirming structurally, not just by this one
// observed run, that nothing in this mission's write path can set it.
func TestBoundary_NoParserInterpretsNothingAndConvertsNoCurrency(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	const postingURL = "https://boards.greenhouse.io/acme/jobs/1"
	const title = "Senior Backend Engineer"
	const description = `<p>We need a <strong>Senior</strong> Backend Engineer.</p>` +
		`<p>Salary: $120,000 - $150,000 USD per year.</p>` +
		`<p>Remote work only. Must be authorized to work in the United States.</p>`

	srv := runServer(t, boundaryGreenhouseJobHandler(postingURL, title, description))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": srv.Listener.Addr().String()})

	const companiesYAML = "- name: Acme\n  source: greenhouse\n  board: acme\n"
	boundaryRunFullCollection(ctx, t, pool, companiesYAML, ingest.Parsing{})

	// Positive control: the posting itself was stored, with its title --
	// an implementation that stores nothing cannot pass this test.
	if !runJobExists(ctx, t, pool, postingURL) {
		t.Fatal("control failed: the posting itself was never stored")
	}
	if got := boundaryReadJobTitle(ctx, t, pool, postingURL); got != title {
		t.Errorf("jobs.title = %q, want %q (control)", got, title)
	}

	featuresNull, eligibilityNull, rulesVersionNull := boundaryFeaturesNull(ctx, t, pool, postingURL)
	if !featuresNull {
		t.Error("job_features.features_json is not NULL: something was interpreted from this posting (FR-027)")
	}
	if !eligibilityNull {
		t.Error("job_features.eligibility_json is not NULL: something was interpreted from this posting (FR-027)")
	}
	if !rulesVersionNull {
		t.Error("job_features.rules_version is not NULL: this mission applies no parsing rules (FR-027)")
	}
	if n := boundaryCountRowsFxRates(ctx, t, pool); n != 0 {
		t.Errorf("fx_rates has %d row(s), want 0: no currency is ever converted (C-002, C-003)", n)
	}
}

// TestBoundary_FilledInRowsConvertNoCurrency is the same posting with a
// parser configured: the columns are now filled in, but the salary text is
// still not read (Greenhouse sends no salary field, A-4), nothing is
// converted, and no country is listed without rules.
func TestBoundary_FilledInRowsConvertNoCurrency(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	const postingURL = "https://boards.greenhouse.io/acme/jobs/7"
	const description = `<p>We need a <strong>Senior</strong> Backend Engineer.</p>` +
		`<p>Salary: $120,000 - $150,000 USD per year.</p><p>Remote work only.</p>`
	srv := runServer(t, boundaryGreenhouseJobHandler(postingURL, "Senior Backend Engineer", description))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": srv.Listener.Addr().String()})
	boundaryRunFullCollection(ctx, t, pool, "- name: Acme\n  source: greenhouse\n  board: acme\n", parsingSample(t))

	r := readParsingRow(ctx, t, pool, postingURL)
	checkStoredShape(t, r)
	if !r.Version.Valid {
		t.Error("control failed: the posting was stored without a rule set version")
	}
	feats := decodeMap(t, r.Features)
	salary, _ := feats["salary"].(map[string]any)
	if salary["min"] != nil || salary["max"] != nil || salary["currency"] != "unknown" {
		t.Errorf("salary = %v, want nothing read from the text", salary)
	}
	if el := decodeEligibility(t, r); el.Status != "unknown" || len(el.Countries) != 0 {
		t.Errorf("eligibility = %+v, want unknown with no countries (no rules, no flag)", el)
	}
	if n := boundaryCountRowsFxRates(ctx, t, pool); n != 0 {
		t.Errorf("fx_rates has %d row(s), want 0: no currency is ever converted", n)
	}
}

func boundarySeedUser(ctx context.Context, t *testing.T, pool *pgxpool.Pool) pgtype.UUID {
	t.Helper()
	id := closeNewJobID()
	if _, err := pool.Exec(
		ctx,
		"INSERT INTO users (id, email) VALUES ($1, $2)",
		id,
		"private@example.test",
	); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return id
}

func boundarySeedProfile(ctx context.Context, t *testing.T, pool *pgxpool.Pool, userID pgtype.UUID) {
	t.Helper()
	_, err := pool.Exec(ctx,
		"INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version) VALUES ($1, '{}', '{}', 'profile.v1')",
		userID,
	)
	if err != nil {
		t.Fatalf("seed profile: %v", err)
	}
}

func boundarySeedAddedJob(
	ctx context.Context,
	t *testing.T,
	pool *pgxpool.Pool,
	userID pgtype.UUID,
	url string,
) pgtype.UUID {
	t.Helper()
	id := closeNewJobID()
	_, err := pool.Exec(ctx,
		`INSERT INTO added_jobs (id, user_id, url, title, company, notes)
		 VALUES ($1, $2, $3, 'My Private Add', 'PrivateCo', 'do not touch')`,
		id, userID, url,
	)
	if err != nil {
		t.Fatalf("seed added_jobs: %v", err)
	}
	return id
}

func boundaryReadAddedJob(
	ctx context.Context,
	t *testing.T,
	pool *pgxpool.Pool,
	id pgtype.UUID,
) boundaryAddedJobSnapshot {
	t.Helper()
	var s boundaryAddedJobSnapshot
	err := pool.QueryRow(ctx,
		"SELECT title, company, notes, updated_at FROM added_jobs WHERE id = $1", id,
	).Scan(&s.title, &s.company, &s.notes, &s.updatedAt)
	if err != nil {
		t.Fatalf("read added_jobs %v: %v", id, err)
	}
	return s
}

func boundaryCountRowsAddedJobs(ctx context.Context, t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM added_jobs").Scan(&n); err != nil {
		t.Fatalf("count added_jobs: %v", err)
	}
	return n
}

func boundaryCountRowsProfiles(ctx context.Context, t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM profiles").Scan(&n); err != nil {
		t.Fatalf("count profiles: %v", err)
	}
	return n
}

// TestBoundary_PrivateAndUserOwnedTablesUntouched is T071 (C-013): a
// seeded added_jobs row and its owner's profile must be byte-identical
// after a real run, including when the run's own fixture deliberately
// collects a posting at the EXACT SAME url the private row already uses
// -- the hardest case C-013 has to hold against, since a careless shared
// query keyed on url alone would find both rows.
//
// Verified by introducing the violation once, on a disposable copy of
// this module outside the worktree: run.go's storeJobs was edited to
// execute one extra statement, `INSERT INTO added_jobs (id, user_id,
// url) SELECT '...'::uuid, id, 'http://mutation.example/leak' FROM users
// LIMIT 1`, right after a successful Upsert. With that mutation in place
// this test failed on the added_jobs row-count assertion below, for
// exactly the stated reason; the mutation was then discarded (the copy
// itself was deleted, nothing in this repository was touched).
func TestBoundary_PrivateAndUserOwnedTablesUntouched(t *testing.T) {
	boundaryPrivateTablesUntouched(t, ingest.Parsing{})
}

// TestBoundary_PrivateAndUserOwnedTablesUntouchedWhenParsing is the same run
// with a parser: reading and writing jobs never reaches added_jobs, and
// nothing read from it is copied into a shared table.
func TestBoundary_PrivateAndUserOwnedTablesUntouchedWhenParsing(t *testing.T) {
	boundaryPrivateTablesUntouched(t, parsingSample(t))
}

func boundaryPrivateTablesUntouched(t *testing.T, parsing ingest.Parsing) {
	t.Helper()
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	const sharedURL = "https://boards.greenhouse.io/acme/jobs/1"

	userID := boundarySeedUser(ctx, t, pool)
	boundarySeedProfile(ctx, t, pool, userID)
	addedID := boundarySeedAddedJob(ctx, t, pool, userID, sharedURL)
	before := boundaryReadAddedJob(ctx, t, pool, addedID)
	beforeAdded := boundaryCountRowsAddedJobs(ctx, t, pool)
	beforeProfiles := boundaryCountRowsProfiles(ctx, t, pool)

	srv := runServer(t, boundaryGreenhouseJobHandler(sharedURL, "Backend Engineer", "<p>A real job.</p>"))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": srv.Listener.Addr().String()})

	const companiesYAML = "- name: Acme\n  source: greenhouse\n  board: acme\n"
	boundaryRunFullCollection(ctx, t, pool, companiesYAML, parsing)

	// Positive control: the run's own posting -- at the identical URL the
	// private row already used -- was stored anyway, with the REAL
	// fixture's title, never the private row's fabricated one. A shared
	// query confusing the two tables would show up here as a wrong title,
	// not just as a changed row count.
	if !runJobExists(ctx, t, pool, sharedURL) {
		t.Fatal("control failed: the run's own posting, sharing the private job's URL, was never stored")
	}
	if got := boundaryReadJobTitle(ctx, t, pool, sharedURL); got != "Backend Engineer" {
		t.Errorf("jobs.title for the shared URL = %q, want the real posting's title, not the private row's", got)
	}

	if n := boundaryCountRowsAddedJobs(ctx, t, pool); n != beforeAdded {
		t.Errorf("added_jobs now has %d row(s), want unchanged at %d (C-013)", n, beforeAdded)
	}
	if n := boundaryCountRowsProfiles(ctx, t, pool); n != beforeProfiles {
		t.Errorf("profiles now has %d row(s), want unchanged at %d: no user-owned row was created", n, beforeProfiles)
	}
	if after := boundaryReadAddedJob(ctx, t, pool, addedID); after != before {
		t.Errorf("added_jobs row changed: before=%+v after=%+v, want byte-identical (C-013)", before, after)
	}
	// Nothing read from the private row was copied into any other table.
	for _, private := range []string{"My Private Add", "PrivateCo", "do not touch"} {
		boundaryScanAllColumnsForMarker(ctx, t, pool, private, "added_jobs")
	}
}

// boundaryGoListDeps shells out to `go list -deps` -- the stdlib's own
// dependency walk, the same one `go build` trusts -- for every package
// in pkgs, returning the union of their full transitive import graphs.
// Never a grep of file text (T072 step 2): an import reached only
// indirectly, through a function this mission calls, is caught too.
func boundaryGoListDeps(ctx context.Context, t *testing.T, pkgs ...string) []string {
	t.Helper()
	args := append([]string{"list", "-deps"}, pkgs...)
	out, err := exec.CommandContext(ctx, "go", args...).Output()
	if err != nil {
		t.Fatalf("go list -deps %v: %v", pkgs, err)
	}
	return strings.Fields(string(out))
}

// boundaryMatchingPrefixes returns every entry of deps that starts with
// one of prefixes.
func boundaryMatchingPrefixes(deps, prefixes []string) []string {
	var hits []string
	for _, d := range deps {
		for _, p := range prefixes {
			if strings.HasPrefix(d, p) {
				hits = append(hits, d)
				break
			}
		}
	}
	return hits
}

// boundaryGrepForbiddenEnvKey reports every mission source file whose
// content contains the literal string AI_PROVIDER_API_KEY -- the half of
// T072 step 1 an import graph cannot see, since reading an environment
// key is a function call, not an import.
func boundaryGrepForbiddenEnvKey(t *testing.T) []string {
	t.Helper()
	var hits []string
	for _, dir := range boundaryMissionDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read dir %s: %v", dir, err)
		}
		for _, e := range entries {
			name := e.Name()
			// _test.go files (this file among them, which must be free to
			// name the key in a comment) are excluded: the assertion is
			// about what a SHIPPED package reads at runtime, not about
			// what its own tests are allowed to mention.
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(dir, name)
			b, readErr := os.ReadFile(path) //nolint:gosec // fixed, repo-relative test paths, not user input
			if readErr != nil {
				t.Fatalf("read %s: %v", path, readErr)
			}
			if strings.Contains(string(b), "AI_PROVIDER_API_KEY") {
				hits = append(hits, path)
			}
		}
	}
	return hits
}

// TestBoundary_NoLanguageModelOrCloudSDKPath is T072 (C-012, C-015,
// NFR-013): no package this mission adds may import an AI provider
// client or a cloud-provider SDK, directly or indirectly, or read
// AI_PROVIDER_API_KEY itself -- that check belongs to the website's AI
// features (F12, F22) alone, never to ingestion.
//
// The positive control below (T072 step 3; post-fold analysis finding
// A7) stands in for a mutate-then-revert cycle here on purpose: rather
// than adding a throwaway AI-importing package to this repository just
// to prove the checker can detect something, the exact same mechanism
// is pointed at internal/store, which genuinely imports
// github.com/jackc/pgx/v5, and asserted to find it. That proves
// boundaryGoListDeps and boundaryMatchingPrefixes do not vacuously
// report "no match" regardless of what they are given.
func TestBoundary_NoLanguageModelOrCloudSDKPath(t *testing.T) {
	ctx := context.Background()
	// One package at a time, so a failure names the package (internal/parse
	// and internal/geo are on the list since mission v0-03).
	for _, pkg := range boundaryMissionPackages {
		deps := boundaryGoListDeps(ctx, t, pkg)
		if hits := boundaryMatchingPrefixes(deps, boundaryForbiddenImportPrefixes); len(hits) > 0 {
			t.Errorf("%s imports a forbidden AI/cloud SDK path: %v (C-012, C-015, NFR-013)", pkg, hits)
		}
	}
	if hits := boundaryGrepForbiddenEnvKey(t); len(hits) > 0 {
		t.Errorf("mission packages read AI_PROVIDER_API_KEY directly: %v (C-012)", hits)
	}

	// Positive control for the AI packages: the api binary (the one place the AI run is wired) does reach them.
	apiDeps := boundaryGoListDeps(ctx, t, boundaryModule+"/cmd/api")
	for _, ai := range []string{"/internal/airun", "/internal/platform/openrouter", "/internal/platform/invoke"} {
		if hits := boundaryMatchingPrefixes(apiDeps, []string{boundaryModule + ai}); len(hits) == 0 {
			t.Errorf("control failed: cmd/api imports %s, but the checker found no match", ai)
		}
	}

	storeDeps := boundaryGoListDeps(ctx, t, boundaryModule+"/internal/store")
	if hits := boundaryMatchingPrefixes(storeDeps, []string{"github.com/jackc/pgx"}); len(hits) == 0 {
		t.Error(
			"control failed: internal/store genuinely imports github.com/jackc/pgx/v5, but the checker found no match",
		)
	}
}

// boundaryInstallOfflineGuard installs an http.DefaultTransport whose
// DialContext allows ONLY a loopback address -- after first resolving
// any host in routes to its (always loopback) local fixture address --
// for the lifetime of the calling test, restored via t.Cleanup. It
// mirrors run_test.go's own runDialRoutes, with one further layer
// underneath it: even a correctly named route could never point
// anywhere but loopback and still pass this guard.
func boundaryInstallOfflineGuard(t *testing.T, routes map[string]string) {
	t.Helper()
	original := http.DefaultTransport
	http.DefaultTransport = &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // test-only, local loopback servers
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if real, ok := routes[host]; ok {
				addr = real
				host, _, _ = net.SplitHostPort(addr)
			}
			ip := net.ParseIP(host)
			if ip == nil || !ip.IsLoopback() {
				return nil, fmt.Errorf(
					"boundary: refusing a non-loopback dial to %q; outbound network is blocked (NFR-010)", addr,
				)
			}
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}
	t.Cleanup(func() { http.DefaultTransport = original })
}

// TestBoundary_SuitePassesOffline is T073 (NFR-010): fixtures, not the
// internet. It installs a loopback-only dial guard, confirms a
// non-loopback dial is refused (so the guard is not simply allowing
// everything through) and that a loopback fixture still works (the
// positive control), then runs a full, real collection pass entirely
// behind that same guard -- proving the mission's most network-heavy
// path needs no outbound access at all.
//
// To run the wider suite offline by hand: block outbound access at the
// OS or firewall level (or simply disconnect) and run `go tool gotestsum
// -- -race ./internal/ingest/... ./internal/source/...`; every one of
// those packages' own tests already redirects http.DefaultTransport to
// a local httptest server before making any request (this file's
// runDialRoutes, and internal/source/sourcetest's own equivalent), so
// none of them dial anything but loopback even without this guard.
func TestBoundary_SuitePassesOffline(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	srv := runServer(t, runGreenhouseHandler(0, nil, nil))
	boundaryInstallOfflineGuard(t, map[string]string{"boards-api.greenhouse.io": srv.Listener.Addr().String()})

	tr, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Fatal("boundary: http.DefaultTransport is not *http.Transport after installing the offline guard")
	}
	if _, err := tr.DialContext(ctx, "tcp", "8.8.8.8:53"); err == nil {
		t.Error("a dial to a non-loopback address must fail while the offline guard is installed (NFR-010)")
	}
	if _, err := tr.DialContext(ctx, "tcp", srv.Listener.Addr().String()); err != nil {
		t.Errorf("a loopback dial to the local fixture server must still succeed (control): %v", err)
	}

	const companiesYAML = "- name: Acme\n  source: greenhouse\n  board: acme-offline\n"
	boundaryRunFullCollection(ctx, t, pool, companiesYAML, parsingSample(t))
	if !runJobExists(ctx, t, pool, "https://boards.greenhouse.io/acme-offline/jobs/1") {
		t.Error("the fixture's posting was not stored even though the run reported success, under the offline guard")
	}
}

// boundaryLongTitle is longer than source.MaxTitleChars (300 runes).
func boundaryLongTitle() string {
	return strings.Repeat("Alpha ", 60) + boundaryLongTitleMarker
}

// boundaryLongDescription's filler alone already exceeds
// boundaryExcerptMaxChars, before the marker is even appended.
func boundaryLongDescription() string {
	return strings.Repeat("Lorem ipsum dolor sit amet consectetur. ", 40) + boundaryLongDescriptionMarker
}

// boundaryScanAllColumnsForMarker builds its target list from
// information_schema.columns itself -- every text, varchar or jsonb
// column of the public schema, across every table -- rather than naming
// tables or columns by hand, and fails for each one that contains marker
// anywhere. (review-cycle-1 finding: a scan limited to the two columns
// the author already suspected is a spot check, not a guardrail; the
// surviving mutant that motivated this, `ExternalID:
// raw.ExternalID+raw.RawDescription` in upsert.go, lands the marker in
// jobs.external_id, a column neither of this test's prior assertions
// ever looked at.) jsonb columns are cast to text (:: text) so the
// marker is found regardless of quoting; system schemas are excluded by
// the table_schema = 'public' filter.
func boundaryScanAllColumnsForMarker(
	ctx context.Context, t *testing.T, pool *pgxpool.Pool, marker string, skipTables ...string,
) {
	t.Helper()
	rows, err := pool.Query(ctx, `
		SELECT table_name, column_name
		FROM information_schema.columns
		WHERE table_schema = 'public'
		  AND data_type IN ('text', 'character varying', 'jsonb')
	`)
	if err != nil {
		t.Fatalf("list text/varchar/jsonb columns from information_schema: %v", err)
	}
	type boundaryColumn struct{ table, column string }
	var cols []boundaryColumn
	for rows.Next() {
		var c boundaryColumn
		if err := rows.Scan(&c.table, &c.column); err != nil {
			rows.Close()
			t.Fatalf("scan information_schema.columns row: %v", err)
		}
		cols = append(cols, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate information_schema.columns: %v", err)
	}
	// Positive control: information_schema actually reported columns to
	// scan -- a query that silently returned nothing would make every
	// loop below pass vacuously.
	if len(cols) == 0 {
		t.Fatal("control failed: information_schema reported no text/varchar/jsonb columns in the public schema")
	}

	for _, c := range cols {
		if slices.Contains(skipTables, c.table) {
			continue
		}
		column := pgx.Identifier{c.column}.Sanitize()
		table := pgx.Identifier{c.table}.Sanitize()
		query := fmt.Sprintf(
			"SELECT %s::text FROM %s WHERE %s::text LIKE '%%' || $1 || '%%' LIMIT 1",
			column, table, column,
		)
		var snippet *string
		switch err := pool.QueryRow(ctx, query, marker).Scan(&snippet); {
		case errors.Is(err, pgx.ErrNoRows):
			continue
		case err != nil:
			t.Fatalf("scan %s.%s for marker: %v", c.table, c.column, err)
		default:
			got := ""
			if snippet != nil {
				got = *snippet
			}
			t.Errorf("%s.%s contains the distinctive marker (C-006): %.80s", c.table, c.column, got)
		}
	}
}

// TestBoundary_NoFullDescriptionOrTitleStored is T074 (C-006, PRD §8.2):
// a description far longer than the configured excerpt cap, carrying a
// distinctive sentence near its end, must never reach any stored column
// or any log line from the run -- and neither must an over-long title.
//
// Verified by introducing the violation once, on a disposable copy of
// this module outside the worktree: internal/ingest/excerpt.go's
// capAtWordBoundary was edited to `return s` unconditionally (skipping
// the cap). With only that mutation in place this test failed on the
// jobs.summary-contains-the-marker and jobs.summary-length assertions
// below -- but NOT the title ones, because the Greenhouse adapter's own
// source.ClipTitle already caps the title before ingest.CapTitle (which
// shares the same capAtWordBoundary) ever runs on it. Adding a second
// mutation, disabling source.ClipTitle as well, made the title
// assertions fail too, for exactly the stated reason. Both mutations
// were then discarded (the copy itself was deleted, nothing in this
// repository was touched).
func TestBoundary_NoFullDescriptionOrTitleStored(t *testing.T) {
	boundaryNoFullDescriptionStored(t, ingest.Parsing{})
}

// TestBoundary_NoFullDescriptionOrTitleStoredWhenParsing is the same run
// with a parser, where the description is read whole: features and
// eligibility are now filled in, and still no stored column or log line
// holds the text past the excerpt.
func TestBoundary_NoFullDescriptionOrTitleStoredWhenParsing(t *testing.T) {
	boundaryNoFullDescriptionStored(t, parsingSample(t))
}

func boundaryNoFullDescriptionStored(t *testing.T, parsing ingest.Parsing) {
	t.Helper()
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	const postingURL = "https://boards.greenhouse.io/acme/jobs/1"
	title := boundaryLongTitle()
	description := boundaryLongDescription()

	srv := runServer(t, boundaryGreenhouseJobHandler(postingURL, title, description))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": srv.Listener.Addr().String()})

	const companiesYAML = "- name: Acme\n  source: greenhouse\n  board: acme\n"
	logs := withCapturedLogs(t, func() {
		boundaryRunFullCollection(ctx, t, pool, companiesYAML, parsing)
	})
	if strings.Contains(logs, boundaryLongDescriptionMarker) {
		t.Error("a log line from the run contains the description's distinctive late sentence (C-006)")
	}

	// Positive control: the posting was stored at all.
	if !runJobExists(ctx, t, pool, postingURL) {
		t.Fatal("control failed: the posting itself was never stored")
	}

	summary := boundaryReadJobSummary(ctx, t, pool, postingURL)
	if strings.Contains(summary, boundaryLongDescriptionMarker) {
		t.Error(
			"jobs.summary contains the description's distinctive late sentence; the excerpt cap did not hold (C-006)",
		)
	}
	if n := len([]rune(summary)); n > boundaryExcerptMaxChars {
		t.Errorf("jobs.summary is %d runes, over the configured cap of %d", n, boundaryExcerptMaxChars)
	}
	// Positive control: the excerpt's own beginning is present, so this
	// test cannot pass by storing nothing at all.
	if !strings.HasPrefix(summary, "Lorem ipsum dolor sit amet") {
		t.Errorf("jobs.summary = %q, want it to start with the excerpt's beginning (control)", summary)
	}

	storedTitle := boundaryReadJobTitle(ctx, t, pool, postingURL)
	if strings.Contains(storedTitle, boundaryLongTitleMarker) {
		t.Error("jobs.title contains the long title's distinctive tail marker; the title was not capped")
	}
	if n := len([]rune(storedTitle)); n > source.MaxTitleChars {
		t.Errorf("jobs.title is %d runes, over MaxTitleChars (%d)", n, source.MaxTitleChars)
	}

	// T074 step 2's first validation checkbox is "no stored column in any
	// table", not just jobs.summary and jobs.title: a generic scan over
	// every text/varchar/jsonb column of the public schema, additive to
	// the cap-length and prefix controls above (which a scan alone cannot
	// replace, since a scan passes if nothing was stored at all).
	boundaryScanAllColumnsForMarker(ctx, t, pool, boundaryLongDescriptionMarker)

	// With a parser the feature columns are filled in, so the scan above has
	// something to find (control).
	featuresNull, eligibilityNull, versionNull := boundaryFeaturesNull(ctx, t, pool, postingURL)
	if filled := !featuresNull && !eligibilityNull && !versionNull; filled != (parsing.Parser != nil) {
		t.Errorf("feature columns filled = %v, want %v", filled, parsing.Parser != nil)
	}
}
