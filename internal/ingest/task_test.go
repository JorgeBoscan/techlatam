// Tests for task.go (WP09 T051, T057).
//
// BuildTasks' own unit tests (prefixed TestBuildTasks_) exercise it
// directly, against a hand-built []ingest.Company, with no database and
// no network: building a task must never touch either. The
// TestRunPipeline_ tests drive the full Load -> BuildTasks ->
// RunIngestion chain WP11's `main` will assemble, against
// TEST_DATABASE_URL and real httptest servers (helpers shared with
// run_test.go, same package), proving a configuration mistake fails
// loudly, before any request, and writes no run-record row -- never a
// "successful run that collected nothing" (T057's own purpose).
package ingest_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// keeps the pgtype import honest if a future edit trims runCompany's one
// use of it.
var _ = pgtype.UUID{}

// taskLimitsYAML configures all four sources, every one enabled, for
// BuildTasks' own unit tests (which never load it through
// source.LoadLimits -- the YAML text is unused structurally, this
// package's inline source.Limits literals are built by hand below --
// kept only as documentation of what a matching real file looks like).
//
// TestBuildTasks_OneTaskPerEnabledCompanyNoneForDisabled builds its
// source.Limits directly via runWriteFixture instead, since Limits has
// no public constructor other than LoadLimits.

// runLimitsWithDisabledLever writes a fixture with greenhouse and
// getonbrd enabled, lever disabled, and returns the loaded Limits --
// BuildTasks' own disabled-source validation bullet needs a real,
// schema-validated Limits, not a hand-built struct literal (Limits'
// fields are unexported).
func runLimitsWithDisabledLever(t *testing.T) source.Limits {
	t.Helper()
	const limitsYAML = `
run:
  global_concurrency: 4
  per_host_concurrency: 2
  request_timeout: 3s
  task_timeout: 10s
  max_attempts: 2
  excerpt_max_chars: 1200
  user_agent_contact: hola@techlatam.dev
sources:
  - key: greenhouse
    kind: ats
    host: boards-api.greenhouse.io
    rate: { requests: 1000, per: 1s }
    enabled: true
  - key: lever
    kind: ats
    host: api.lever.co
    rate: { requests: 1000, per: 1s }
    enabled: false
  - key: ashby
    kind: ats
    host: api.ashbyhq.com
    rate: { requests: 1000, per: 1s }
    enabled: false
  - key: getonbrd
    kind: board
    host: www.getonbrd.com
    rate: { requests: 1000, per: 1s }
    attribution: Get on Board
    enabled: true
`
	dir := t.TempDir()
	writeFile(t, dir, "sources/limits.yaml", limitsYAML)
	lim, err := source.LoadLimits(dir)
	if err != nil {
		t.Fatalf("LoadLimits: %v", err)
	}
	return lim
}

// runCompany builds the one curated greenhouse company every test in
// this file needs, the same way ingest.Load would, using the same
// deterministic id (ingest.CompanyID) Load and BuildTasks' real caller
// both rely on. BuildTasks itself is source- and board-agnostic, so a
// second source or board here would prove nothing new; it takes no
// parameters so unparam has nothing to flag.
func runCompany() ingest.Company {
	const src, board = "greenhouse", "acme-gh"
	return ingest.Company{
		ID: ingest.CompanyID(src, board), Name: board, Source: src, Board: board,
		Status: ingest.StatusDiscovered, DiscoveredVia: ingest.DiscoveredViaManual,
	}
}

// TestBuildTasks_OneTaskPerEnabledCompanyNoneForDisabled is T051's core
// positive control: BuildTasks does not re-filter by whether a source is
// enabled (Load already did, companies here is "already filtered"), but
// it DOES build exactly one board-kind task per enabled board source and
// none for a disabled one -- this is the one filtering BuildTasks itself
// performs (buildBoardTasks).
func TestBuildTasks_OneTaskPerEnabledCompanyNoneForDisabled(t *testing.T) {
	lim := runLimitsWithDisabledLever(t)
	companies := []ingest.Company{runCompany()}

	tasks, err := ingest.BuildTasks(companies, lim)
	if err != nil {
		t.Fatalf("BuildTasks() = %v, want nil", err)
	}

	var sawGreenhouse, sawGetonbrd, sawLever bool
	for _, task := range tasks {
		switch task.Source {
		case "greenhouse":
			sawGreenhouse = true
		case "getonbrd":
			sawGetonbrd = true
		case "lever":
			sawLever = true
		}
	}
	if !sawGreenhouse {
		t.Error("no task for the curated greenhouse company")
	}
	if !sawGetonbrd {
		t.Error("no task for the enabled board-kind source getonbrd")
	}
	if sawLever {
		t.Error("a task was built for lever, which is disabled -- a disabled source must produce no tasks")
	}
	if len(tasks) != 2 {
		t.Errorf("BuildTasks() returned %d tasks, want 2 (one curated company, one enabled board)", len(tasks))
	}
}

// TestBuildTasks_BoardSourceGetsOneFirstPageTask asserts a board-kind
// source's task starts at page 1, never pre-building a second page --
// walking happens inside the one task that runs it (run.go's
// walkBoard), never as a separate, pool-scheduled task.
func TestBuildTasks_BoardSourceGetsOneFirstPageTask(t *testing.T) {
	lim := runLimitsWithDisabledLever(t)

	tasks, err := ingest.BuildTasks(nil, lim)
	if err != nil {
		t.Fatalf("BuildTasks(nil companies) = %v, want nil", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("BuildTasks() returned %d tasks, want 1 (the board, no curated companies)", len(tasks))
	}
	if tasks[0].Source != "getonbrd" || tasks[0].Target != "1" {
		t.Errorf("board task = %+v, want source %q target %q", tasks[0], "getonbrd", "1")
	}
}

// TestBuildTasks_DuplicatePairReportedOnce is T051 step 4's own defensive
// guard, exercised directly against a hand-built list -- Load already
// refuses a duplicate curated entry outright (TestLoad_RejectsDuplicatePair),
// but BuildTasks re-checks because it is also called directly, by this
// package's own tests and by any future caller that does not route
// through Load.
func TestBuildTasks_DuplicatePairReportedOnce(t *testing.T) {
	lim := runLimitsWithDisabledLever(t)
	companies := []ingest.Company{
		runCompany(),
		runCompany(),
	}

	tasks, err := ingest.BuildTasks(companies, lim)
	if err == nil {
		t.Fatal("BuildTasks() = nil error for a duplicate source+board pair, want an error")
	}
	if !strings.Contains(err.Error(), "duplicate") || !strings.Contains(err.Error(), "acme-gh") {
		t.Errorf("BuildTasks() error = %q, want it to name the duplicate pair", err)
	}
	if tasks != nil {
		t.Errorf("BuildTasks() tasks = %v, want nil on error", tasks)
	}
}

// TestBuildTasks_NoNetworkActivityDuringBuild asserts the positive half
// of T051 step 5: BuildTasks returns successfully with no client, no
// transport, nothing that could reach a network -- there is no field in
// its signature capable of making a request, which is the whole
// guarantee, made concrete by calling it with a non-trivial list and
// confirming it still just returns, synchronously, with no error.
func TestBuildTasks_NoNetworkActivityDuringBuild(t *testing.T) {
	lim := runLimitsWithDisabledLever(t)
	tasks, err := ingest.BuildTasks([]ingest.Company{runCompany()}, lim)
	if err != nil {
		t.Fatalf("BuildTasks() = %v, want nil", err)
	}
	if len(tasks) == 0 {
		t.Fatal("BuildTasks() returned no tasks, want at least one (the positive control)")
	}
}

// TestRunPipeline_MissingCompaniesFileFailsBeforeAnyRequest is T057
// step 1: a DATA_DIR with no companies/seed.yaml fails Load immediately,
// naming the file, before BuildTasks or RunIngestion ever runs -- so no
// request is made and no run-record row is written.
func TestRunPipeline_MissingCompaniesFileFailsBeforeAnyRequest(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	counter := &runCounter{}
	ghSrv := runServer(t, runGreenhouseHandler(0, counter, nil))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})

	dir := t.TempDir()
	writeFile(t, dir, "sources/limits.yaml", runGreenhouseOnlyLimitsYAML)
	lim, err := source.LoadLimits(dir)
	if err != nil {
		t.Fatalf("LoadLimits: %v", err)
	}

	q := store.New(pool)
	_, loadErr := ingest.Load(ctx, q, dir, lim)
	if loadErr == nil {
		t.Fatal("Load() = nil error for a missing companies/seed.yaml, want an error naming the file")
	}
	if !strings.Contains(loadErr.Error(), "seed.yaml") {
		t.Errorf("Load() error = %q, want it to name companies/seed.yaml", loadErr)
	}

	if got := counter.total.Load(); got != 0 {
		t.Errorf("request count = %d, want 0 -- a missing file must fail before any request", got)
	}
	if _, err := q.GetSourceRun(ctx, "greenhouse"); err == nil {
		t.Error("source_runs has a row for greenhouse, want none: a run that never started collecting must not " +
			"be mistaken for a source failure")
	}
}

// TestRunPipeline_EmptyCompaniesListFailsBeforeAnyRequest is T057 step 2
// (companies half): an empty companies/seed.yaml is refused the same way
// a missing one is.
func TestRunPipeline_EmptyCompaniesListFailsBeforeAnyRequest(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	counter := &runCounter{}
	ghSrv := runServer(t, runGreenhouseHandler(0, counter, nil))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})

	dir, lim := runWriteFixture(t, "[]", runGreenhouseOnlyLimitsYAML)
	q := store.New(pool)
	_, loadErr := ingest.Load(ctx, q, dir, lim)
	if loadErr == nil {
		t.Fatal("Load() = nil error for an empty companies list, want an error")
	}

	if got := counter.total.Load(); got != 0 {
		t.Errorf("request count = %d, want 0 -- an empty curated list must fail before any request", got)
	}
}

// TestRunPipeline_EmptySourcesListFailsBeforeAnyRequest is T057 step 2
// (limits half): sources/limits.yaml with an empty sources list fails
// LoadLimits itself (schemas/data/sources/limits.json's minItems: 1),
// before this package is even reached.
func TestRunPipeline_EmptySourcesListFailsBeforeAnyRequest(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "companies/seed.yaml", "- name: Acme\n  source: greenhouse\n  board: acme-gh\n")
	writeFile(t, dir, "sources/limits.yaml", `
run:
  global_concurrency: 4
  per_host_concurrency: 2
  request_timeout: 3s
  task_timeout: 10s
  max_attempts: 2
  excerpt_max_chars: 1200
  user_agent_contact: hola@techlatam.dev
sources: []
`)

	_, err := source.LoadLimits(dir)
	if err == nil {
		t.Fatal("LoadLimits() = nil error for an empty sources list, want an error")
	}
}

// TestRunPipeline_ValidMinimalListRunsAndStores is T057 step 3's
// positive control, on the exact same pipeline the failure tests above
// exercise: a valid minimal companies list and limits file runs end to
// end and stores its one posting -- so the failure tests above cannot be
// passing merely because the whole pipeline never works at all.
func TestRunPipeline_ValidMinimalListRunsAndStores(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	ghSrv := runServer(t, runGreenhouseHandler(0, nil, nil))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})

	const companiesYAML = "- name: Acme\n  source: greenhouse\n  board: acme-gh\n"
	dir, lim := runWriteFixture(t, companiesYAML, runGreenhouseOnlyLimitsYAML)
	q := store.New(pool)
	curated, err := ingest.Load(ctx, q, dir, lim)
	if err != nil {
		t.Fatalf("Load() = %v, want nil", err)
	}
	tasks, err := ingest.BuildTasks(curated, lim)
	if err != nil {
		t.Fatalf("BuildTasks() = %v, want nil", err)
	}

	deps := runDeps(t, lim, pool, func() time.Time { return time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC) })
	result, err := ingest.RunIngestion(ctx, tasks, deps)
	if err != nil {
		t.Fatalf("RunIngestion() = %v, want nil", err)
	}
	if !runJobExists(ctx, t, pool, "https://boards.greenhouse.io/acme-gh/jobs/1") {
		t.Error("the valid minimal list's posting was not stored")
	}
	gh := runSourceOutcome(t, result, "greenhouse")
	if gh.Outcome != "ok" || gh.Stored != 1 {
		t.Errorf("greenhouse SourceOutcome = %+v, want outcome ok and stored 1", gh)
	}
}
