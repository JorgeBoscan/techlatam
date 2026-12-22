// Helpers shared by the tests of WP06 (storage and the daily run of mission
// v0-03): a fixture world with a Greenhouse and a Lever source behind one
// local server, a day-by-day clock, data directories built from
// /data-sample, fake parsers and evaluators, and fault injection around the
// database. Every job text here is invented.
package ingest_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// parsingSampleDir is /data-sample, seen from internal/ingest.
	parsingSampleDir = "../../data-sample"

	// taskTimeoutPause is a little longer than the task timeout of parsingShortTaskLimitsYAML.
	taskTimeoutPause = 2200 * time.Millisecond

	// parsingCompaniesYAML is one Greenhouse and one Lever company.
	parsingCompaniesYAML = "- name: Acme\n  source: greenhouse\n  board: acme\n" +
		"- name: Lev\n  source: lever\n  board: acme\n"

	// parsingLimitsYAML enables the two ATS sources the fixtures use.
	parsingLimitsYAML = `
run:
  global_concurrency: 4
  per_host_concurrency: 4
  request_timeout: 3s
  task_timeout: 20s
  max_attempts: 1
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
    enabled: true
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
    enabled: false
`
)

var (
	// parsingBoardLimitsYAML is parsingLimitsYAML with Get on Board enabled.
	parsingBoardLimitsYAML = strings.Replace(parsingLimitsYAML,
		"attribution: Get on Board\n    enabled: false", "attribution: Get on Board\n    enabled: true", 1)

	// parsingShortTaskLimitsYAML gives a task two seconds, for tests that let it run out.
	parsingShortTaskLimitsYAML = strings.Replace(
		strings.Replace(
			parsingLimitsYAML,
			"task_timeout: 20s",
			"task_timeout: 2s",
			1,
		),
		"request_timeout: 3s",
		"request_timeout: 2s",
		1,
	)
)

// parsingDataFiles are the files the parser and the gazetteer read.
var parsingDataFiles = []string{
	"geo/aliases.yaml",
	"geo/regions.yaml",
	"parsing/rules.yaml",
	"parsing/red_flags.yaml",
	"taxonomy/role_families.yaml",
}

// parsingSampleOnce loads the real parser and gazetteer over /data-sample once per test binary: loading compiles
// the schemas, the slowest step of a fixture, and both are read-only once loaded (a test that needs another
// evaluator or a nil gazetteer changes its own copy of the returned struct, never the parser or gazetteer).
var parsingSampleOnce = sync.OnceValues(func() (ingest.Parsing, error) {
	p, err := parse.Load(os.DirFS(parsingSampleDir))
	if err != nil {
		return ingest.Parsing{}, fmt.Errorf("parse.Load: %w", err)
	}
	g, err := geo.Load(os.DirFS(parsingSampleDir))
	if err != nil {
		return ingest.Parsing{}, fmt.Errorf("geo.Load: %w", err)
	}
	return ingest.Parsing{Parser: p, Gazetteer: g, Evaluator: geo.Evaluator{}}, nil
})

// parsingEnv is one test's world: a fresh database, a local server that
// answers for both sources, and a clock that moves one day per run.
type parsingEnv struct {
	t     *testing.T
	ctx   context.Context
	pool  *pgxpool.Pool
	db    ingest.DB // what the run writes through; the pool unless a test injects faults
	lim   source.Limits
	set   *settings.Set
	clock *runClock

	mu        sync.Mutex
	bodies    map[string]string // "greenhouse/acme" -> reply body; a missing board answers 500
	requests  int
	onRequest func()
	board     http.HandlerFunc  // answers Get on Board when a test enables it
	failing   map[string]string // "greenhouse/acme" -> body of an HTTP 500 reply for that board
	runCtx    context.Context   // the run's context; e.ctx when nil
}

// parsingRow is one job's stored state, read back directly.
type parsingRow struct {
	Title, Summary, ContentHash, Status string
	MissedRuns                          int32
	PostedAt                            pgtype.Timestamptz
	Features, Eligibility, Sources      []byte
	Version                             pgtype.Text
	ParsedAt                            time.Time
	FeaturesXmin                        string
}

// fakeParser is a Parser whose behaviour a test controls.
type fakeParser struct {
	version string
	parse   func(parse.Input) parse.Features
}

// faultDB wraps a pool and makes chosen statements fail, so a test can
// prove what a failure at that point leaves behind. fail sees the SQL and
// its arguments, and returns the error to inject, or nil.
type faultDB struct {
	pool *pgxpool.Pool
	fail func(sql string, args []any) error // nil: no statement fails
	// commitErr, when set, is asked before every commit; an error stops the commit.
	commitErr func() error
	// afterCommit, when set, runs after every successful commit.
	afterCommit func()
}

type faultTx struct {
	pgx.Tx
	db *faultDB
}

type errRow struct{ err error }

func newParsingEnv(t *testing.T) *parsingEnv { return newParsingEnvFor(t, parsingCompaniesYAML) }

// newParsingEnvFor is newParsingEnv with its own list of companies. Both
// boards the default list names answer with no jobs until a test says more.
func newParsingEnvFor(t *testing.T, companiesYAML string) *parsingEnv {
	t.Helper()
	return newParsingEnvWith(t, companiesYAML, parsingLimitsYAML)
}

// newParsingEnvWith is newParsingEnvFor with its own limits too.
func newParsingEnvWith(t *testing.T, companiesYAML, limitsYAML string) *parsingEnv {
	t.Helper()
	ctx := context.Background()
	e := &parsingEnv{t: t, ctx: ctx, pool: runFreshSchema(ctx, t), bodies: map[string]string{
		"greenhouse/acme": `{"jobs":[],"meta":{"total":0}}`, "lever/acme": `[]`, "ashby/acme": `{"jobs":[]}`,
	}, failing: map[string]string{}}
	e.db = e.pool
	e.set, e.lim = runFixtureSet(t, companiesYAML, limitsYAML)
	e.clock = newRunClock(time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC))
	srv := runServer(t, e.handle)
	addr := srv.Listener.Addr().String()
	runDialRoutes(
		t,
		map[string]string{
			"boards-api.greenhouse.io": addr, "api.lever.co": addr, "api.ashbyhq.com": addr, "www.getonbrd.com": addr,
		},
	)
	return e
}

func (e *parsingEnv) handle(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	e.requests++
	hook, board := e.onRequest, e.board
	key := ""
	switch {
	case strings.HasPrefix(r.URL.Path, "/api/") && board != nil:
		e.mu.Unlock()
		board(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/v1/boards/"):
		key = "greenhouse/" + strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/boards/"), "/jobs")
	case strings.HasPrefix(r.URL.Path, "/v0/postings/"):
		key = "lever/" + strings.TrimPrefix(r.URL.Path, "/v0/postings/")
	case strings.HasPrefix(r.URL.Path, "/posting-api/job-board/"):
		key = "ashby/" + strings.TrimPrefix(r.URL.Path, "/posting-api/job-board/")
	}
	body, ok := e.bodies[key]
	failBody, failed := e.failing[key]
	e.mu.Unlock()
	if failed {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(failBody))
		return
	}
	if hook != nil {
		hook()
	}
	if !ok {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	_, _ = w.Write([]byte(body))
}

// serve sets the reply of one board ("greenhouse/acme", "lever/acme").
func (e *parsingEnv) serve(board, body string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.bodies[board] = body
}

func (e *parsingEnv) requestCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.requests
}

func (e *parsingEnv) nextDay() { e.clock.Advance(24 * time.Hour) }

// run is one daily run with the given parsing.
func (e *parsingEnv) run(parsing ingest.Parsing) (ingest.RunResult, error) {
	e.t.Helper()
	curated, err := ingest.CompaniesFrom(e.ctx, store.New(e.pool), e.set, e.lim)
	if err != nil {
		e.t.Fatalf("CompaniesFrom: %v", err)
	}
	tasks, err := ingest.BuildTasks(curated, e.lim)
	if err != nil {
		e.t.Fatalf("BuildTasks: %v", err)
	}
	deps := runDeps(e.t, e.lim, e.pool, e.clock.Now)
	deps.DB = e.db
	deps.Parser, deps.Gazetteer, deps.Evaluator = parsing.Parser, parsing.Gazetteer, parsing.Evaluator
	deps.Vocabulary = parsing.Vocabulary
	ctx := e.runCtx
	if ctx == nil {
		ctx = e.ctx
	}
	return ingest.RunIngestion(ctx, tasks, deps)
}

// runDay is run on a new day, so a source that finished yesterday runs again.
func (e *parsingEnv) runDay(parsing ingest.Parsing) (ingest.RunResult, error) {
	e.t.Helper()
	e.nextDay()
	return e.run(parsing)
}

func (e *parsingEnv) row(url string) parsingRow {
	e.t.Helper()
	return readParsingRow(e.ctx, e.t, e.pool, url)
}

// readParsingRow reads one job's stored state, failing the test when the job
// or its features row is missing.
func readParsingRow(ctx context.Context, t *testing.T, pool *pgxpool.Pool, url string) parsingRow {
	t.Helper()
	r, ok := tryParsingRow(ctx, t, pool, url)
	if !ok {
		t.Fatalf("no stored job with features at %s", url)
	}
	return r
}

func tryParsingRow(ctx context.Context, t *testing.T, pool *pgxpool.Pool, url string) (parsingRow, bool) {
	t.Helper()
	var r parsingRow
	var title, summary, hash pgtype.Text
	err := pool.QueryRow(ctx, `
		SELECT j.title, j.summary, j.content_hash, j.status, j.missed_runs, j.posted_at,
		       f.features_json, f.eligibility_json, f.sources_json, f.rules_version, f.parsed_at, f.xmin::text
		FROM jobs j JOIN job_features f ON f.job_id = j.id WHERE j.url = $1`, url).Scan(
		&title, &summary, &hash, &r.Status, &r.MissedRuns, &r.PostedAt,
		&r.Features, &r.Eligibility, &r.Sources, &r.Version, &r.ParsedAt, &r.FeaturesXmin)
	if errors.Is(err, pgx.ErrNoRows) {
		return parsingRow{}, false
	}
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}
	r.Title, r.Summary, r.ContentHash = title.String, summary.String, hash.String
	return r, true
}

// regions reads the regions table as name -> countries.
func (e *parsingEnv) regions() map[string][]string {
	e.t.Helper()
	rows, err := e.pool.Query(e.ctx, "SELECT name, countries FROM regions")
	if err != nil {
		e.t.Fatalf("read regions: %v", err)
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var name string
		var countries []string
		if err := rows.Scan(&name, &countries); err != nil {
			e.t.Fatalf("scan region: %v", err)
		}
		out[name] = countries
	}
	return out
}

// regionsQuietly is regions for a goroutine that must not fail the test
// itself (the server's handler): nil when the read fails.
func (e *parsingEnv) regionsQuietly() map[string][]string {
	rows, err := e.pool.Query(e.ctx, "SELECT name, countries FROM regions")
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var name string
		var countries []string
		if rows.Scan(&name, &countries) != nil {
			return nil
		}
		out[name] = countries
	}
	return out
}

// sourceRun reads one source's run record: its outcome and error text.
func (e *parsingEnv) sourceRun(src string) (outcome string, errText pgtype.Text) {
	e.t.Helper()
	if err := e.pool.QueryRow(e.ctx, "SELECT outcome, error FROM source_runs WHERE source = $1", src).
		Scan(&outcome, &errText); err != nil {
		e.t.Fatalf("read source_runs %s: %v", src, err)
	}
	return outcome, errText
}

func (e *parsingEnv) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(e.ctx, query, args...).Scan(&n); err != nil {
		e.t.Fatalf("count: %v", err)
	}
	return n
}

// outcome finds one source's outcome in a run result.
func parsingOutcome(t *testing.T, res ingest.RunResult, src string) ingest.SourceOutcome {
	t.Helper()
	for _, s := range res.Sources {
		if s.Source == src {
			return s
		}
	}
	t.Fatalf("no outcome for source %q in %+v", src, res.Sources)
	return ingest.SourceOutcome{}
}

// parsingSampleFile reads one of the data files of /data-sample.
func parsingSampleFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(parsingSampleDir, name)) //nolint:gosec // fixed sample path
	if err != nil {
		t.Fatalf("read sample %s: %v", name, err)
	}
	return string(b)
}

// parsingData copies the four data files the run reads from /data-sample
// into a temporary directory, replacing those named in edits.
func parsingData(t *testing.T, edits map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range parsingDataFiles {
		content, ok := edits[name]
		if !ok {
			content = parsingSampleFile(t, name)
		}
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatalf("mkdir for %s: %v", name, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

// parsingFrom loads the real parser and gazetteer from dir. The evaluator is
// the zero one (geo.Unknown) unless given.
func parsingFrom(t *testing.T, dir string, evaluator geo.Evaluator) ingest.Parsing {
	t.Helper()
	p, err := parse.Load(os.DirFS(dir))
	if err != nil {
		t.Fatalf("parse.Load: %v", err)
	}
	g, err := geo.Load(os.DirFS(dir))
	if err != nil {
		t.Fatalf("geo.Load: %v", err)
	}
	return ingest.Parsing{Parser: p, Gazetteer: g, Evaluator: evaluator}
}

// parsingSample is the real parsing over /data-sample with the zero evaluator.
func parsingSample(t *testing.T) ingest.Parsing {
	t.Helper()
	p, err := parsingSampleOnce()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f fakeParser) Parse(in parse.Input) parse.Features { return f.parse(in) }
func (f fakeParser) Version() string                     { return f.version }
func (f fakeParser) IgnoresSkillTerm(string) bool        { return false }

// evaluatorFunc builds an evaluator from a function of the input.
func evaluatorFunc(version string, f func(geo.Input) geo.Result) geo.Evaluator {
	return geo.Evaluator{Version: version, Evaluate: func(_ *geo.Gazetteer, in geo.Input) geo.Result { return f(in) }}
}

// everyoneEligible lists Chile and the United States for every job.
func everyoneEligible(version string) geo.Evaluator {
	return evaluatorFunc(version, func(geo.Input) geo.Result {
		return geo.Result{Eligibility: geo.Eligibility{
			Countries: []string{"US", "CL"}, Status: geo.StatusEligible, Reasons: []string{"place"},
		}}
	})
}

// check is the injected error for one statement, or nil.
func (d *faultDB) check(sql string, args []any) error {
	if d.fail == nil {
		return nil
	}
	return d.fail(sql, args)
}

func (d *faultDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if err := d.check(sql, args); err != nil {
		return pgconn.CommandTag{}, err
	}
	return d.pool.Exec(ctx, sql, args...)
}

func (d *faultDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if err := d.check(sql, args); err != nil {
		return nil, err
	}
	return d.pool.Query(ctx, sql, args...)
}

func (d *faultDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if err := d.check(sql, args); err != nil {
		return errRow{err}
	}
	return d.pool.QueryRow(ctx, sql, args...)
}

func (d *faultDB) Begin(ctx context.Context) (pgx.Tx, error) {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &faultTx{Tx: tx, db: d}, nil
}

func (t *faultTx) Commit(ctx context.Context) error {
	if t.db.commitErr != nil {
		if err := t.db.commitErr(); err != nil {
			return err
		}
	}
	err := t.Tx.Commit(ctx)
	if err == nil && t.db.afterCommit != nil {
		t.db.afterCommit()
	}
	return err
}

func (t *faultTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if err := t.db.check(sql, args); err != nil {
		return pgconn.CommandTag{}, err
	}
	return t.Tx.Exec(ctx, sql, args...)
}

func (t *faultTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if err := t.db.check(sql, args); err != nil {
		return nil, err
	}
	return t.Tx.Query(ctx, sql, args...)
}

func (t *faultTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if err := t.db.check(sql, args); err != nil {
		return errRow{err}
	}
	return t.Tx.QueryRow(ctx, sql, args...)
}

func (r errRow) Scan(...any) error { return r.err }

// failJobWrite fails the write of the job row at url, with an error whose text
// quotes quote the way a database error quotes the value that broke it.
func failJobWrite(url, quote string) func(string, []any) error {
	return func(sql string, args []any) error {
		if !strings.Contains(sql, "INTO jobs") {
			return nil
		}
		for _, a := range args {
			if s, ok := a.(string); ok && s == url {
				return fmt.Errorf("ERROR: duplicate key value violates constraint: Key (url)=(%s)", quote)
			}
		}
		return nil
	}
}

// failSQL fails every statement that contains part.
func failSQL(part string) func(string, []any) error {
	return func(sql string, _ []any) error {
		if strings.Contains(sql, part) {
			return errors.New("forced failure")
		}
		return nil
	}
}

func jsonString(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	return string(b)
}

// ghURL is the link of job id of the Greenhouse board "acme".
func ghURL(id int) string {
	return fmt.Sprintf("https://boards.greenhouse.io/acme/jobs/%d", id)
}

// ghJob is one posting of the Greenhouse board "acme"; extra adds or replaces fields.
func ghJob(id int, title, content string, extra map[string]any) map[string]any {
	m := map[string]any{
		"id": id, "title": title, "absolute_url": ghURL(id), "content": content,
		"first_published": "2026-10-01T09:00:00Z",
	}
	maps.Copy(m, extra)
	return m
}

func ghBody(t *testing.T, jobs ...map[string]any) string {
	t.Helper()
	return jsonString(t, map[string]any{"jobs": jobs, "meta": map[string]any{"total": len(jobs)}})
}

// leverURL is the link of a job of the Lever board "acme".
func leverURL(id string) string { return "https://jobs.lever.co/acme/" + id }

// leverJob is one posting of the Lever board "acme"; extra adds or replaces fields.
func leverJob(id, title, description string, extra map[string]any) map[string]any {
	m := map[string]any{
		"id": id, "text": title, "hostedUrl": leverURL(id), "createdAt": 1735700000000,
		"description": description,
	}
	maps.Copy(m, extra)
	return m
}

func leverBody(t *testing.T, jobs ...map[string]any) string {
	t.Helper()
	return jsonString(t, jobs)
}

// checkStoredShape validates what is stored for one job against the three
// schemas it must fit, reading both feature columns back as stored.
func checkStoredShape(t *testing.T, r parsingRow) {
	t.Helper()
	v := runValidator(t)
	for name, doc := range map[string][]byte{
		"job_features.v1": r.Features, "eligibility.v1": r.Eligibility, "source.v1": r.Sources,
	} {
		var payload any
		if err := json.Unmarshal(doc, &payload); err != nil {
			t.Errorf("%s is not JSON: %v", name, err)
			continue
		}
		if err := v.Validate(name, payload); err != nil {
			t.Errorf("stored %s does not fit its schema: %v", name, err)
		}
	}
}

// decodeMap decodes a stored JSON document.
func decodeMap(t *testing.T, doc []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(doc, &m); err != nil {
		t.Fatalf("decode stored document: %v", err)
	}
	return m
}

// unknownTermCounts reads unknown_terms (kind location) as term -> count.
func unknownTermCounts(ctx context.Context, t *testing.T, pool *pgxpool.Pool) map[string]int {
	t.Helper()
	rows, err := pool.Query(ctx, "SELECT term, count FROM unknown_terms WHERE kind = 'location'")
	if err != nil {
		t.Fatalf("read unknown_terms: %v", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var term string
		var n int
		if err := rows.Scan(&term, &n); err != nil {
			t.Fatalf("scan unknown term: %v", err)
		}
		out[term] = n
	}
	return out
}

// boardURL is the link of a Get on Board fixture job.
func boardURL(id string) string { return "https://www.getonbrd.com/jobs/" + id }

// boardPosting is one Get on Board posting by the employer with id 1001.
func boardPosting(id, title string) string {
	return `{"id":"` + id + `","type":"job","attributes":{"title":"` + title + `",` +
		`"company":{"data":{"id":1001,"type":"company"}},"description":"<p>d</p>","published_at":1790000000},` +
		`"links":{"public_url":"` + boardURL(id) + `"}}`
}

// boardHandler answers Get on Board: employer 1001 is named employer (a JSON
// string), and page n+1 lists the postings of pages[n]; a page that is nil
// answers 500.
func boardHandler(employer string, pages [][]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if runGetonbrdIsCompanyRequest(r) {
			_, _ = fmt.Fprintf(w, `{"data":{"id":1001,"type":"company","attributes":{"name":%s}}}`, employer)
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 || page > len(pages) || pages[page-1] == nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = fmt.Fprintf(w, `{"data":[%s],"meta":{"page":%d,"per_page":50,"total_pages":%d},"links":{}}`,
			strings.Join(pages[page-1], ","), page, len(pages))
	}
}

// boardRefusedPosting is a Get on Board posting with no link, which the adapter refuses.
func boardRefusedPosting(id string) string {
	return strings.Replace(boardPosting(id, "Refused"), boardURL(id), "", 1)
}
