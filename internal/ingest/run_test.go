// Tests for run.go (WP09 T052-T056).
//
// Every test here drives the real WP03 *source.Client and the real
// greenhouse/lever/ashby/getonbrd adapters against local httptest
// servers standing in for all four sources: the point of this work
// package is how real components behave together under failure, a
// mocked client would prove none of it. runDialRoutes redirects the
// adapters' hard-coded production hostnames to those local servers for
// the lifetime of one test only (see its own comment); nothing here
// calls t.Parallel(), and nothing may, because that redirect is a
// process-global dial interceptor this package's test binary shares with
// WP06, WP07 and WP08's own test files.
package ingest_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

// runFourSourcesLimitsYAML enables all four sources this mission
// supports, with a small global/per-host concurrency (so
// TestRunIngestion_ConcurrencyNeverExceedsConfiguredCaps can actually
// observe the bound) and a generous per-source rate (so a test driving
// many local, instant requests is never throttled by it -- the rate
// limit itself is WP03's own, already-tested concern, not this file's).
const runFourSourcesLimitsYAML = `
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
    enabled: true
  - key: ashby
    kind: ats
    host: api.ashbyhq.com
    rate: { requests: 1000, per: 1s }
    enabled: true
  - key: getonbrd
    kind: board
    host: www.getonbrd.com
    rate: { requests: 1000, per: 1s }
    attribution: Get on Board
    enabled: true
`

// runGreenhouseAndBoardLimitsYAML enables only greenhouse and getonbrd,
// for tests focused on the board walk alone: one curated company is
// still required (Load refuses an empty list), and keeping it on a
// different source from the board under test keeps the two concerns
// apart.
const runGreenhouseAndBoardLimitsYAML = `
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

// runGreenhouseOnlyLimitsYAML enables only greenhouse, for tests about
// one source's own multiple companies (T053 step 3's "partial" case),
// where a second source would only be noise.
const runGreenhouseOnlyLimitsYAML = `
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
    enabled: false
`

// runCancelProbeLimitsYAML enables only greenhouse, bounded at a small
// worker count (so a handful of its companies are still blocked waiting
// for a pool slot when the test cancels the run's context) with a
// generous task_timeout, so the per-task timeout (T052 step 5, tested
// separately) never interferes with T052 step 4's own cancellation
// probe.
const runCancelProbeLimitsYAML = `
run:
  global_concurrency: 4
  per_host_concurrency: 4
  request_timeout: 5s
  task_timeout: 5s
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
    enabled: false
`

// runShortTaskTimeoutLimitsYAML enables only greenhouse with a short
// task_timeout, a shorter request_timeout (the loader requires
// request_timeout <= task_timeout) and enough max_attempts that a
// handler which never answers would, absent the per-task timeout, retry
// through several request_timeout-bounded attempts plus backoff well
// past task_timeout -- several seconds, not 250ms -- before
// request_timeout alone ever gave up. That gap is what lets a test tell
// the two timeouts apart: on the real code, the per-task deadline cuts
// the run short mid-backoff, at task_timeout, not at some multiple of
// request_timeout.
const runShortTaskTimeoutLimitsYAML = `
run:
  global_concurrency: 4
  per_host_concurrency: 4
  request_timeout: 100ms
  task_timeout: 250ms
  max_attempts: 5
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
    enabled: false
`

// runGreenhouseOnlyFastFailLimitsYAML is runGreenhouseOnlyLimitsYAML with
// max_attempts: 1, so a test driving many failing companies is not
// slowed by this suite's usual retry-plus-backoff on every one of them.
const runGreenhouseOnlyFastFailLimitsYAML = `
run:
  global_concurrency: 10
  per_host_concurrency: 10
  request_timeout: 3s
  task_timeout: 10s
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
    enabled: false
`

// runGetonbrdCompanyReply is the company-endpoint envelope
// (GET /api/v0/companies/<id>) every getonbrd handler below serves for
// company id 1001, in WP14's own verified shape (mirrors
// internal/source/getonbrd/testdata/company_found.json) -- never
// invented, since resolveEmployer makes a real second request for it
// and a job-list body in its place is an observable decode failure
// (WP16, T080).
const runGetonbrdCompanyReply = `{"data":{"id":1001,"type":"company","attributes":{"name":"Acme"}}}`

// runSampleBase is /data-sample (without its settings folder) read from disk once per test binary.
var runSampleBase = sync.OnceValues(func() (map[string][]byte, error) {
	files := map[string][]byte{}
	sample := os.DirFS("../../data-sample")
	err := fs.WalkDir(sample, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(p, "settings/") {
			return err
		}
		raw, readErr := fs.ReadFile(sample, p)
		files[p] = raw
		return readErr
	})
	return files, err
})

var (
	runLoaded   = map[[sha256.Size]byte]loadedSet{}
	runLoadedMu sync.Mutex
)

// runSchemas compiles the project's schemas once for the whole test binary: compiling them is the slowest step of a
// fixture, and a compiled validator is read-only.
var runSchemas = sync.OnceValues(schema.New)

// loadedSet is one memoized settings.Load: the set or the error it gave.
type loadedSet struct {
	set *settings.Set
	err error
}

// fixtureSeed is one entry of the old company-list fixtures below (a name, a
// job site and the board id there). Many tests keep that compact shape; the
// helper turns it into a company entry of a settings set.
type fixtureSeed struct {
	Name   string `yaml:"name"`
	Source string `yaml:"source"`
	Board  string `yaml:"board"`
}

// runClock is a mutable, test-controlled clock: Deps.Now must never read
// time.Now() inline, so resume (T055) can be driven deterministically.
type runClock struct {
	mu  sync.Mutex
	now time.Time
}

// runCounter counts requests a handler received and tracks the largest
// number ever in flight at once, so a test can assert a concurrency
// bound was never exceeded without reading the client's own private
// gates.
type runCounter struct {
	total  atomic.Int32
	active atomic.Int32
	max    atomic.Int32
}

// runFreshSchema resets this package's test database (internal/testdb) to an
// empty schema, applies every migration, and returns a pool the test's Deps and raw assertions
// both use. Shared by task_test.go (same package).
func runFreshSchema(ctx context.Context, t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := testdb.Fresh(t)

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)
	return pool
}

// runSampleFS gives a test its own in-memory copy of /data-sample, so it can replace its settings folder or edit
// a file. The other data files stay, because Validate requires them.
func runSampleFS(t *testing.T) fstest.MapFS {
	t.Helper()
	files, err := runSampleBase()
	if err != nil {
		t.Fatal(err)
	}
	m := fstest.MapFS{}
	for p, raw := range files {
		m[p] = &fstest.MapFile{Data: slices.Clone(raw)}
	}
	return m
}

func runPutYAML(t *testing.T, m fstest.MapFS, p string, v any) {
	t.Helper()
	raw, err := yaml.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	m[p] = &fstest.MapFile{Data: raw}
}

// runLoadSet loads m as a settings set with the project's schemas. Loading validates every file, and many tests
// load the same files, so the result is memoized by the files' content. Each caller gets its own copy of the Set
// struct (a test may set a field on it); the maps and slices inside are shared and read-only.
func runLoadSet(t *testing.T, m fstest.MapFS) (*settings.Set, error) {
	t.Helper()
	h := sha256.New()
	for _, p := range slices.Sorted(maps.Keys(m)) {
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00", p, len(m[p].Data))
		_, _ = h.Write(m[p].Data)
	}
	var key [sha256.Size]byte
	h.Sum(key[:0])

	runLoadedMu.Lock()
	defer runLoadedMu.Unlock()
	got, ok := runLoaded[key]
	if !ok {
		got.set, got.err = settings.Load(m, runValidator(t))
		runLoaded[key] = got
	}
	if got.set == nil {
		return nil, got.err
	}
	cp := *got.set
	cp.Companies = slices.Clone(got.set.Companies)

	return &cp, got.err
}

// runBuildSet builds a settings set from a limits file in the old shape (run
// block and a list of sources; each source becomes a job-site entry and the run
// block goes to global.yaml) and a list of company entries in the new shape
// (companiesYAML, empty for none). Everything else comes from /data-sample.
// Each edit may change the global.yaml map before it is written (e.g. enabled).
func runBuildSet(
	t *testing.T,
	companiesYAML, limitsYAML string,
	edits ...func(global map[string]any),
) (*settings.Set, error) {
	t.Helper()
	var old struct {
		Run     map[string]any   `yaml:"run"`
		Sources []map[string]any `yaml:"sources"`
	}
	if err := yaml.Unmarshal([]byte(limitsYAML), &old); err != nil {
		t.Fatalf("limits fixture: %v", err)
	}
	m := runSampleFS(t)
	var global map[string]any
	if err := yaml.Unmarshal(runSampleFile(t, "settings/global.yaml"), &global); err != nil {
		t.Fatal(err)
	}
	global["run"] = old.Run
	for _, edit := range edits {
		edit(global)
	}
	runPutYAML(t, m, "settings/global.yaml", global)
	for _, site := range old.Sources {
		key, _ := site["key"].(string) // an unknown or missing key fails the load below
		runPutYAML(t, m, "settings/sites/"+key+".yaml", site)
	}
	if strings.TrimSpace(companiesYAML) != "" {
		m["settings/companies/fixture.yaml"] = &fstest.MapFile{Data: []byte(companiesYAML)}
	}
	return runLoadSet(t, m)
}

func runSampleFile(t *testing.T, rel string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("../../data-sample", rel)) //nolint:gosec // a fixed sample path
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// runSeedEntries turns the compact company list (name, source, board) into
// company entries (name and match). Every entry is kept, including one on a job
// site that is turned off: the set loads, and the disabled site makes no company.
func runSeedEntries(t *testing.T, seedYAML string) string {
	t.Helper()
	var seeds []fixtureSeed
	if err := yaml.Unmarshal([]byte(seedYAML), &seeds); err != nil {
		t.Fatalf("company fixture: %v", err)
	}
	entries := make([]map[string]any, 0, len(seeds))
	for _, s := range seeds {
		entries = append(entries, map[string]any{
			"name":  s.Name,
			"match": []map[string]string{{"site": s.Source, "id": s.Board}},
		})
	}
	if len(entries) == 0 {
		return ""
	}
	raw, err := yaml.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// runFixtureSetErr is runFixtureSet for a fixture that may be invalid: it returns
// settings.Load's error instead of failing the test.
func runFixtureSetErr(t *testing.T, seedYAML, limitsYAML string) (*settings.Set, error) {
	t.Helper()
	return runBuildSet(t, runSeedEntries(t, seedYAML), limitsYAML)
}

// runFixtureSet builds the settings set for a compact company list and a limits
// file, and the Limits taken from it. Shared by task_test.go and the other test
// files of this package.
func runFixtureSet(t *testing.T, seedYAML, limitsYAML string) (*settings.Set, source.Limits) {
	t.Helper()
	set, err := runFixtureSetErr(t, seedYAML, limitsYAML)
	if err != nil {
		t.Fatalf("settings.Load: %v", err)
	}
	lim, err := source.LimitsFrom(set)
	if err != nil {
		t.Fatalf("LimitsFrom: %v", err)
	}
	return set, lim
}

// runValidator is the shared compiled validator.
func runValidator(t *testing.T) *schema.Validator {
	t.Helper()
	v, err := runSchemas()
	if err != nil {
		t.Fatalf("schema.New: %v", err)
	}
	return v
}

// runDeps assembles RunIngestion's dependencies from lim and pool, with
// now as the injected clock.
func runDeps(t *testing.T, lim source.Limits, pool *pgxpool.Pool, now func() time.Time) ingest.Deps {
	t.Helper()
	return ingest.Deps{
		Client:    source.NewClient(lim),
		DB:        pool,
		Validator: runValidator(t),
		Limits:    lim,
		Now:       now,
	}
}

func newRunClock(start time.Time) *runClock {
	return &runClock{now: start}
}

func (c *runClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *runClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func (c *runCounter) enter() {
	c.total.Add(1)
	n := c.active.Add(1)
	for {
		m := c.max.Load()
		if n <= m {
			return
		}
		if c.max.CompareAndSwap(m, n) {
			return
		}
	}
}

func (c *runCounter) leave() {
	c.active.Add(-1)
}

// runDialRoutes redirects http.DefaultTransport's dials, for the
// hostnames in routes, to the given local address, for the lifetime of
// the calling test only -- restored via t.Cleanup. internal/ingest's
// test binary is shared with WP06-WP08's own test files, some of which
// make real httptest requests through http.DefaultClient
// (company_test.go's fetchCompanyWork); this must never leak past the
// test that installs it, which is why -- unlike
// internal/source/sourcetest's own, deliberately permanent, one-package
// interceptor -- this one always restores the original transport.
func runDialRoutes(t *testing.T, routes map[string]string) {
	t.Helper()
	original := http.DefaultTransport
	http.DefaultTransport = sourcetest.Robots(&http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // test-only, local loopback servers
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			real, ok := routes[host]
			if !ok {
				return nil, fmt.Errorf("runDialRoutes: no route for %q; outbound network is blocked in this test", host)
			}
			return (&net.Dialer{}).DialContext(ctx, network, real)
		},
	}, nil)
	t.Cleanup(func() { http.DefaultTransport = original })
}

// runServer starts a local TLS server running handler, registered under
// addrFor use by runDialRoutes, closed on test cleanup.
func runServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	return srv
}

// runGreenhouseHandler answers Greenhouse's endpoint shape for any
// board, naming the board in the one posting's absolute_url so two
// different companies never collide on the same stored job URL. counter
// and hostCounter may be nil.
func runGreenhouseHandler(delay time.Duration, counter, hostCounter *runCounter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The per-job questions request (v0-22, WP03) is not a board request: these tests
		// count board requests, so it is answered with no questions and not counted.
		if r.URL.Query().Get("questions") == "true" {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		runTrack(counter, hostCounter)()
		if delay > 0 {
			time.Sleep(delay)
		}
		slug := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/boards/"), "/jobs")
		body := fmt.Sprintf(
			`{"jobs":[{"id":1,"title":"Role","absolute_url":"https://boards.greenhouse.io/%s/jobs/1",`+
				`"content":"<p>d</p>","first_published":"2026-10-01T09:00:00Z"}],"meta":{"total":1}}`,
			slug,
		)
		_, _ = w.Write([]byte(body)) //nolint:gosec // test fixture body (JSON), not user-facing HTML; no XSS surface
	}
}

// runLeverHandler answers Lever's endpoint shape for any board.
func runLeverHandler(delay time.Duration, counter, hostCounter *runCounter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		runTrack(counter, hostCounter)()
		if delay > 0 {
			time.Sleep(delay)
		}
		slug := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v0/postings/"), "")
		body := fmt.Sprintf(`[{"id":"%[1]s-1","text":"Role","hostedUrl":"https://jobs.lever.co/%[1]s/1",`+
			`"createdAt":1735700000000,"description":"<div>d</div>"}]`, slug)
		_, _ = w.Write([]byte(body)) //nolint:gosec // test fixture body (JSON), not user-facing HTML; no XSS surface
	}
}

// runAshbyHandler answers Ashby's endpoint shape for any board.
func runAshbyHandler(delay time.Duration, counter, hostCounter *runCounter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		runTrack(counter, hostCounter)()
		if delay > 0 {
			time.Sleep(delay)
		}
		slug := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/posting-api/job-board/"), "")
		body := fmt.Sprintf(`{"jobs":[{"id":"%[1]s-1","title":"Role","jobUrl":"https://jobs.ashbyhq.com/%[1]s/1",`+
			`"descriptionHtml":"<p>d</p>","publishedAt":"2026-10-01T09:00:00Z"}]}`, slug)
		_, _ = w.Write([]byte(body)) //nolint:gosec // test fixture body (JSON), not user-facing HTML; no XSS surface
	}
}

// runAlways500Handler answers every request with a 500, simulating a
// source that is entirely down.
func runAlways500Handler(counter, hostCounter *runCounter) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		runTrack(counter, hostCounter)()
		w.WriteHeader(http.StatusInternalServerError)
	}
}

// runGetonbrdIsCompanyRequest reports whether r targets getonbrd's
// company endpoint rather than its job-list search endpoint -- the two
// share a host, so every getonbrd handler below must branch on the
// path, not serve one body for both (WP16, T080).
func runGetonbrdIsCompanyRequest(r *http.Request) bool {
	return strings.Contains(r.URL.Path, "/companies/")
}

// runGetonbrdOnePageHandler answers getonbrd's endpoint shape with
// exactly one page, nothing further -- the board's ordinary, successful
// case. attributes.company is the JSON:API relationship object the live
// API sends (never a bare string) and published_at is an epoch integer
// (never an RFC 3339 string); resolving the posting's employer name
// makes a second request, to the company endpoint this handler also
// serves (WP16, T080).
func runGetonbrdOnePageHandler(counter, hostCounter *runCounter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		runTrack(counter, hostCounter)()
		if runGetonbrdIsCompanyRequest(r) {
			_, _ = fmt.Fprint(w, runGetonbrdCompanyReply)
			return
		}
		_, _ = fmt.Fprint(w, `{"data":[{"id":"p1","type":"job","attributes":{"title":"Role",`+
			`"company":{"data":{"id":1001,"type":"company"}},"description":"<p>d</p>","published_at":1790000000},`+
			`"links":{"public_url":"https://www.getonbrd.com/jobs/p1"}}],`+
			`"meta":{"page":1,"per_page":50,"total_pages":1},"links":{}}`)
	}
}

// runGetonbrdPartialHandler answers page 1 normally, stating a second
// page exists, and 500s page 2 -- T053 step 3's board-page partial case.
// Page 1's company id resolves against the company endpoint this
// handler also serves (WP16, T080), so page 1 is a genuine success and
// page 2's failure is a real HTTP 500, never a decode error.
func runGetonbrdPartialHandler(counter, hostCounter *runCounter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		runTrack(counter, hostCounter)()
		if runGetonbrdIsCompanyRequest(r) {
			_, _ = fmt.Fprint(w, runGetonbrdCompanyReply)
			return
		}
		if r.URL.Query().Get("page") == "2" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = fmt.Fprint(w, `{"data":[{"id":"p1","type":"job","attributes":{"title":"Role",`+
			`"company":{"data":{"id":1001,"type":"company"}},"description":"<p>d</p>","published_at":1790000000},`+
			`"links":{"public_url":"https://www.getonbrd.com/jobs/p1"}}],`+
			`"meta":{"page":1,"per_page":50,"total_pages":2},"links":{}}`)
	}
}

// runGetonbrdStuckHandler always answers "page 1 of 999", regardless of
// the page actually requested -- the adversarial reply WP05's reviewer
// found: a board that never advances, which would spin a naive walk
// forever (FR-014's bounded-walk finding).
func runGetonbrdStuckHandler(counter *runCounter) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if counter != nil {
			counter.enter()
			defer counter.leave()
		}
		_, _ = fmt.Fprint(w, `{"data":[],"meta":{"page":1,"per_page":50,"total_pages":999},"links":{}}`)
	}
}

// runTrack returns a func that, when called, enters and schedules
// leaving both counters (either may be nil). It exists so every handler
// above can track in one line without repeating the nil-check pair.
func runTrack(counter, hostCounter *runCounter) func() {
	if counter != nil {
		counter.enter()
	}
	if hostCounter != nil {
		hostCounter.enter()
	}
	return func() {
		if counter != nil {
			counter.leave()
		}
		if hostCounter != nil {
			hostCounter.leave()
		}
	}
}

// runAwaitThenServe wraps inner so it answers only after signal closes,
// and only once r's own context survives a short, bounded fuse -- a
// deterministic way to put a healthy request in the exact window an
// error-cancelling group would cancel it in, with no sleep-based timing
// luck (review cycle 1 finding 1). A request whose context is cancelled
// before the fuse elapses counts against cancelled and answers nothing
// further; one that survives the fuse is served normally by inner.
func runAwaitThenServe(signal <-chan struct{}, cancelled *atomic.Int32, inner http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		<-signal
		select {
		case <-r.Context().Done():
			cancelled.Add(1)
			return
		case <-time.After(1500 * time.Millisecond):
		}
		inner(w, r)
	}
}

// runFailTwiceThenSignal answers every request with a 500 and closes
// signal once it has served its second response -- getonbrd's own final
// attempt under this suite's max_attempts: 2, so every healthy handler
// waiting on signal is only released once getonbrd has well and truly
// failed (review cycle 1 finding 1).
func runFailTwiceThenSignal(signal chan struct{}) http.HandlerFunc {
	var n atomic.Int32
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		if n.Add(1) == 2 {
			close(signal)
		}
	}
}

// runCompanyRow reads one stored job's title and company by URL, failing
// the test if it is absent -- the positive-control half of an isolation
// or partial assertion.
func runJobExists(ctx context.Context, t *testing.T, pool *pgxpool.Pool, url string) bool {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM jobs WHERE url = $1", url).Scan(&n); err != nil {
		t.Fatalf("count jobs %s: %v", url, err)
	}
	return n > 0
}

// runCountJobs counts every row in jobs, for an isolation assertion that
// nothing from the failing source landed alongside the others.
func runCountJobs(ctx context.Context, t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM jobs").Scan(&n); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	return n
}

// runSourceOutcome finds src's SourceOutcome in result, failing the test
// if it is missing -- every assertion against a run's per-source record
// goes through this, so a typo'd source key fails loudly rather than
// silently skipping an assertion.
func runSourceOutcome(t *testing.T, result ingest.RunResult, src string) ingest.SourceOutcome {
	t.Helper()
	for _, s := range result.Sources {
		if s.Source == src {
			return s
		}
	}
	t.Fatalf("RunResult has no SourceOutcome for %q (have %d sources)", src, len(result.Sources))
	return ingest.SourceOutcome{}
}

// runAssertSourceRunUnchanged fails the test if before and after differ
// in any field a skip must never touch (T055 step 4): skipping a source
// must leave its record exactly as the previous run left it, never
// reopening it as in-flight -- StartSourceRun clears finished_at and
// zeroes every count, so calling it ahead of a skip would silently wipe
// the day's record and leave the source reading "in flight" with zero
// counts (NFR-014).
func runAssertSourceRunUnchanged(t *testing.T, before, after store.SourceRun) {
	t.Helper()
	if before.Outcome != after.Outcome {
		t.Errorf("a skip changed outcome: %q -> %q, want unchanged", before.Outcome, after.Outcome)
	}
	if before.StartedAt.Valid != after.StartedAt.Valid || !before.StartedAt.Time.Equal(after.StartedAt.Time) {
		t.Errorf("a skip changed started_at: %+v -> %+v, want unchanged", before.StartedAt, after.StartedAt)
	}
	if before.FinishedAt.Valid != after.FinishedAt.Valid || !before.FinishedAt.Time.Equal(after.FinishedAt.Time) {
		t.Errorf("a skip changed finished_at: %+v -> %+v, want unchanged", before.FinishedAt, after.FinishedAt)
	}
	if before.Returned != after.Returned || before.Stored != after.Stored ||
		before.Updated != after.Updated || before.Rejected != after.Rejected {
		t.Errorf(
			"a skip changed the counts: returned %d->%d stored %d->%d updated %d->%d rejected %d->%d, want unchanged",
			before.Returned, after.Returned, before.Stored, after.Stored,
			before.Updated, after.Updated, before.Rejected, after.Rejected,
		)
	}
}

// TestRunIngestion_IsolatesOneFailingSourceFromTheOthers is T052/T054's
// core property: a source entirely down costs that source's postings,
// never the other three's (FR-017, NFR-007).
func TestRunIngestion_IsolatesOneFailingSourceFromTheOthers(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	// gobDone and the await-then-serve wrapper put each healthy source's
	// request in flight at the exact moment getonbrd's task has just
	// failed for the last time -- the one window an error-cancelling
	// group would actually cancel it in. Without this, a test built from
	// instant handlers passes even when a task's error wrongly cancels
	// the whole group, because getonbrd (burning max_attempts: 2 plus
	// backoff) is the slowest task in the fixture and the healthy ones
	// have already finished before any cancellation could reach them
	// (review cycle 1 finding 1).
	gobDone := make(chan struct{})
	var cancelled atomic.Int32
	ghSrv := runServer(t, runAwaitThenServe(gobDone, &cancelled, runGreenhouseHandler(0, nil, nil)))
	lvSrv := runServer(t, runAwaitThenServe(gobDone, &cancelled, runLeverHandler(0, nil, nil)))
	asSrv := runServer(t, runAwaitThenServe(gobDone, &cancelled, runAshbyHandler(0, nil, nil)))
	gobSrv := runServer(t, runFailTwiceThenSignal(gobDone))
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

	result, runErr := ingest.RunIngestion(ctx, tasks, deps)
	if runErr == nil {
		t.Fatal("RunIngestion() = nil error, want one naming getonbrd")
	}
	if !strings.Contains(runErr.Error(), "getonbrd") {
		t.Errorf("RunIngestion() error = %q, want it to name getonbrd", runErr)
	}

	if got := runCountJobs(ctx, t, pool); got != 3 {
		t.Errorf("stored job count = %d, want 3 (one per healthy source, none from getonbrd)", got)
	}
	for _, url := range []string{
		"https://boards.greenhouse.io/acme-gh/jobs/1",
		"https://jobs.lever.co/acme-lv/1",
		"https://jobs.ashbyhq.com/acme-as/1",
	} {
		if !runJobExists(ctx, t, pool, url) {
			t.Errorf(
				"job %s was not stored -- a healthy source's postings must not be affected by getonbrd's failure",
				url,
			)
		}
	}

	if got := cancelled.Load(); got != 0 {
		t.Errorf("cancelled = %d, want 0 -- a failing source's task must never cancel a healthy source's "+
			"in-flight request (an error-cancelling errgroup would do exactly this)", got)
	}

	gh := runSourceOutcome(t, result, "greenhouse")
	if gh.Outcome != "ok" {
		t.Errorf("greenhouse outcome = %q, want %q", gh.Outcome, "ok")
	}
	gob := runSourceOutcome(t, result, "getonbrd")
	if gob.Outcome != "failed" {
		t.Errorf("getonbrd outcome = %q, want %q", gob.Outcome, "failed")
	}
	if gob.Error == "" {
		t.Error("getonbrd's SourceOutcome.Error is empty, want a non-empty failure text")
	}

	row, err := q.GetSourceRun(ctx, "getonbrd")
	if err != nil {
		t.Fatalf("GetSourceRun(getonbrd) = %v, want nil", err)
	}
	if row.Outcome != "failed" || !row.Error.Valid || row.Error.String == "" {
		t.Errorf("source_runs row for getonbrd = outcome %q error %+v, want failed with a non-empty error",
			row.Outcome, row.Error)
	}
}

// TestRunIngestion_ResumeSkipsASourceThatFinishedOkToday is T055: a
// second run on the same day makes zero requests, and a run the next
// day resumes (FR-018). Zero requests is observed directly from the
// servers, never inferred from a flag, per the prompt's own validation
// bullet.
func TestRunIngestion_ResumeSkipsASourceThatFinishedOkToday(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	counter := &runCounter{}
	ghSrv := runServer(t, runGreenhouseHandler(0, counter, nil))
	lvSrv := runServer(t, runLeverHandler(0, counter, nil))
	asSrv := runServer(t, runAshbyHandler(0, counter, nil))
	gobSrv := runServer(t, runGetonbrdOnePageHandler(counter, nil))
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
		t.Fatalf("first RunIngestion() = %v, want nil", runErr)
	}
	firstTotal := counter.total.Load()
	// 5, not 4: greenhouse, lever and ashby make one request each, but
	// getonbrd's one board task makes two -- the job-list page and the
	// second request that resolves its one posting's employer name
	// against the company endpoint (WP16, T080).
	if firstTotal != 5 {
		t.Fatalf("after the first run, request count = %d, want 5 (one per ATS source, two for getonbrd)", firstTotal)
	}

	// beforeSkip is read before the same-day re-run, so it can be
	// compared against the row a skip leaves behind (T055 step 4):
	// StartSourceRun clears finished_at and zeroes every count, so
	// calling it for a source this run is about to skip would silently
	// wipe the day's record. runCountJobs's own request-count assertion
	// below cannot catch that regression -- a skip and an un-skipped
	// StartSourceRun both make zero further requests.
	beforeSkip, err := q.GetSourceRun(ctx, "greenhouse")
	if err != nil {
		t.Fatalf("GetSourceRun(greenhouse) before the same-day re-run = %v, want nil", err)
	}

	if _, runErr := ingest.RunIngestion(ctx, tasks, deps); runErr != nil {
		t.Fatalf("second RunIngestion() (same day) = %v, want nil", runErr)
	}
	if got := counter.total.Load(); got != firstTotal {
		t.Errorf("after the same-day re-run, request count = %d, want unchanged at %d (every source skipped)",
			got, firstTotal)
	}

	afterSkip, err := q.GetSourceRun(ctx, "greenhouse")
	if err != nil {
		t.Fatalf("GetSourceRun(greenhouse) after the same-day re-run = %v, want nil", err)
	}
	runAssertSourceRunUnchanged(t, beforeSkip, afterSkip)

	clock.Advance(25 * time.Hour)
	if _, runErr := ingest.RunIngestion(ctx, tasks, deps); runErr != nil {
		t.Fatalf("third RunIngestion() (next day) = %v, want nil", runErr)
	}
	if got := counter.total.Load(); got != firstTotal*2 {
		t.Errorf("after the next-day re-run, request count = %d, want %d (every source re-requested)",
			got, firstTotal*2)
	}
}

// TestRunIngestion_CrashedRunIsReRequested is T055 step 1b's paired
// control: a row left at outcome 'ok' with a null finished_at -- a
// crashed run -- must be re-requested, never skipped, even though its
// outcome alone reads 'ok'.
func TestRunIngestion_CrashedRunIsReRequested(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	counter := &runCounter{}
	ghSrv := runServer(t, runGreenhouseHandler(0, counter, nil))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})

	companies := `
- name: Acme GH
  source: greenhouse
  board: acme-gh
`
	set, lim := runFixtureSet(t, companies, runGreenhouseOnlyLimitsYAML)
	q := store.New(pool)
	curated, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	tasks, err := ingest.BuildTasks(curated, lim)
	if err != nil {
		t.Fatalf("BuildTasks() = %v, want nil", err)
	}

	now := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	if seedErr := q.StartSourceRun(ctx, store.StartSourceRunParams{
		Source: "greenhouse", StartedAt: pgtype.Timestamptz{Time: now, Valid: true},
	}); seedErr != nil {
		t.Fatalf("seed crashed StartSourceRun: %v", seedErr)
	}
	row, err := q.GetSourceRun(ctx, "greenhouse")
	if err != nil || row.Outcome != "ok" || row.FinishedAt.Valid {
		t.Fatalf(
			"seeded row = outcome %q finished_at valid=%v err=%v, want ok with a NULL finished_at (the crash shape)",
			row.Outcome,
			row.FinishedAt.Valid,
			err,
		)
	}

	clock := newRunClock(now)
	deps := runDeps(t, lim, pool, clock.Now)
	if _, err := ingest.RunIngestion(ctx, tasks, deps); err != nil {
		t.Fatalf("RunIngestion() = %v, want nil", err)
	}

	if got := counter.total.Load(); got != 1 {
		t.Errorf(
			"request count = %d, want 1 -- a crashed-run row (ok, null finished_at) must still be re-requested",
			got,
		)
	}
}

// TestRunIngestion_PartialBoardSecondPageFails is T053 step 3's
// board-page case: a board's first page succeeds and a later page
// fails. The first page's postings are stored, the source's outcome is
// 'partial', and the error names the page.
func TestRunIngestion_PartialBoardSecondPageFails(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	ghSrv := runServer(t, runGreenhouseHandler(0, nil, nil))
	gobSrv := runServer(t, runGetonbrdPartialHandler(nil, nil))
	runDialRoutes(t, map[string]string{
		"boards-api.greenhouse.io": ghSrv.Listener.Addr().String(),
		"www.getonbrd.com":         gobSrv.Listener.Addr().String(),
	})

	companies := `
- name: Acme GH
  source: greenhouse
  board: acme-gh
`
	set, lim := runFixtureSet(t, companies, runGreenhouseAndBoardLimitsYAML)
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

	result, runErr := ingest.RunIngestion(ctx, tasks, deps)
	if runErr == nil || !strings.Contains(runErr.Error(), "getonbrd") {
		t.Fatalf("RunIngestion() = %v, want an error naming getonbrd", runErr)
	}

	if !runJobExists(ctx, t, pool, "https://www.getonbrd.com/jobs/p1") {
		t.Error("page 1's posting was not stored -- a later page's failure must not discard an earlier one's results")
	}

	gob := runSourceOutcome(t, result, "getonbrd")
	if gob.Outcome != "partial" {
		t.Errorf("getonbrd outcome = %q, want %q", gob.Outcome, "partial")
	}
	// The error text is the safe form: the task and an error type, never the failing page's own error.
	if !strings.Contains(gob.Error, `getonbrd board, starting at page "1": error type `) {
		t.Errorf("getonbrd error = %q, want the task and an error type", gob.Error)
	}
}

// TestRunIngestion_PartialMultiCompanySourceTrustsTheCompanyThatAnswered
// is T053 step 3's ATS case and finding A1's own control: one company
// among several fails, the source's outcome is 'partial', and --
// crucially -- the per-target trust verdict still trusts the company
// that answered, so WP10 can still close its postings on a future miss
// (T053 step 6).
func TestRunIngestion_PartialMultiCompanySourceTrustsTheCompanyThatAnswered(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	okSrv := runServer(t, runGreenhouseHandler(0, nil, nil))
	downSrv := runServer(t, runAlways500Handler(nil, nil))

	// Both companies are greenhouse, so they must share one host (the
	// adapter hard-codes it); route per request path, not per host.
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/boards/acme-ok/jobs", runGreenhouseHandler(0, nil, nil))
	mux.HandleFunc("/v1/boards/acme-down/jobs", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	ghSrv := runServer(t, mux.ServeHTTP)
	_ = okSrv
	_ = downSrv
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})

	companies := `
- name: Acme OK
  source: greenhouse
  board: acme-ok
- name: Acme Down
  source: greenhouse
  board: acme-down
`
	set, lim := runFixtureSet(t, companies, runGreenhouseOnlyLimitsYAML)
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

	result, runErr := ingest.RunIngestion(ctx, tasks, deps)
	if runErr == nil || !strings.Contains(runErr.Error(), "greenhouse") {
		t.Fatalf("RunIngestion() = %v, want an error naming greenhouse", runErr)
	}

	gh := runSourceOutcome(t, result, "greenhouse")
	if gh.Outcome != "partial" {
		t.Errorf("greenhouse outcome = %q, want %q", gh.Outcome, "partial")
	}
	if !strings.Contains(gh.Error, "acme-down") {
		t.Errorf("greenhouse error = %q, want it to name the failing company", gh.Error)
	}

	if !runJobExists(ctx, t, pool, "https://boards.greenhouse.io/acme-ok/jobs/1") {
		t.Error("the answering company's posting was not stored")
	}

	var trustedOK, trustedDown bool
	var foundOK, foundDown bool
	for _, target := range result.Targets {
		switch target.Target {
		case "acme-ok":
			foundOK = true
			trustedOK = target.Trusted
			if trustedOK && len(target.URLs) != 1 {
				t.Errorf("acme-ok trust URLs = %v, want exactly 1", target.URLs)
			}
		case "acme-down":
			foundDown = true
			trustedDown = target.Trusted
		}
	}
	if !foundOK || !foundDown {
		t.Fatalf("RunResult.Targets is missing one of the two companies' verdicts: %+v", result.Targets)
	}
	if !trustedOK {
		t.Error("acme-ok's trust verdict is false, want true -- it answered, and must still be usable for closure " +
			"(finding A1): a partial SOURCE outcome must not suppress a healthy TARGET's trust")
	}
	if trustedDown {
		t.Error("acme-down's trust verdict is true, want false -- its reply failed and must establish no absence")
	}
}

// TestRunIngestion_RobotsSkipIsNotAFailure: a company whose board path the
// host's robots.txt disallows is never requested, is counted as skipped and
// logged at INFO, stays untrusted for closure, and leaves the source 'ok'
// with no run error (so the ingest error alarm does not fire).
func TestRunIngestion_RobotsSkipIsNotAFailure(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	var blockedHits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/boards/acme-ok/jobs", runGreenhouseHandler(0, nil, nil))
	mux.HandleFunc("/v1/boards/acme-blocked/jobs", func(w http.ResponseWriter, _ *http.Request) {
		blockedHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	})
	ghSrv := runServer(t, mux.ServeHTTP)
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})
	inner := http.DefaultTransport
	http.DefaultTransport = sourcetest.Robots(inner, map[string]string{
		"boards-api.greenhouse.io": "User-agent: TechLatam\nDisallow: /v1/boards/acme-blocked/\n",
	})
	t.Cleanup(func() { http.DefaultTransport = inner })

	set, lim := runFixtureSet(t, `
- name: Acme OK
  source: greenhouse
  board: acme-ok
- name: Acme Blocked
  source: greenhouse
  board: acme-blocked
`, runGreenhouseOnlyLimitsYAML)
	curated, err := ingest.CompaniesFrom(ctx, store.New(pool), set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	tasks, err := ingest.BuildTasks(curated, lim)
	if err != nil {
		t.Fatalf("BuildTasks() = %v, want nil", err)
	}
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	result, runErr := ingest.RunIngestion(ctx, tasks, runDeps(t, lim, pool, time.Now))
	if runErr != nil {
		t.Fatalf("RunIngestion() = %v, want nil: a robots skip is not a failure", runErr)
	}
	gh := runSourceOutcome(t, result, "greenhouse")
	if gh.Outcome != "ok" || gh.Skipped != 1 || gh.Error != "" {
		t.Errorf("greenhouse = outcome %q, skipped %d, error %q; want ok, 1, none", gh.Outcome, gh.Skipped, gh.Error)
	}
	if blockedHits.Load() != 0 {
		t.Errorf("the disallowed board was requested %d time(s), want 0", blockedHits.Load())
	}
	for _, target := range result.Targets {
		if target.Target == "acme-blocked" && target.Trusted {
			t.Error("a skipped target must stay untrusted, or its jobs would close as missing")
		}
	}
	out := logs.String()
	if !strings.Contains(out, `"level":"INFO","msg":"ingest: run: task skipped by robots.txt"`) ||
		!strings.Contains(
			out,
			`"target":"acme-blocked"`,
		) || !strings.Contains(out, `"path":"/v1/boards/acme-blocked/jobs`) {
		t.Errorf("want an INFO line naming the source, target and path; logs:\n%s", out)
	}
}

// TestRunIngestion_DuplicatePairFailsBeforeAnyRequest is T056 step 5:
// a curated list with the same job site and id twice is refused by
// settings.Load with a message naming it, before CompaniesFrom, BuildTasks or
// RunIngestion ever runs -- so zero requests are made and no run-record row is
// written.
func TestRunIngestion_DuplicatePairFailsBeforeAnyRequest(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	counter := &runCounter{}
	ghSrv := runServer(t, runGreenhouseHandler(0, counter, nil))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})

	companies := `
- name: Acme One
  source: greenhouse
  board: acme-gh
- name: Acme Two
  source: greenhouse
  board: acme-gh
`
	q := store.New(pool)
	_, err := runFixtureSetErr(t, companies, runGreenhouseOnlyLimitsYAML)
	if err == nil {
		t.Fatal("settings.Load() = nil error for a duplicate site and id, want an error")
	}
	if !strings.Contains(err.Error(), "same job site and id") || !strings.Contains(err.Error(), "entry 2") {
		t.Errorf("settings.Load() error = %q, want it to name the duplicate entry", err)
	}

	if got := counter.total.Load(); got != 0 {
		t.Errorf("request count = %d, want 0 -- a configuration failure must happen before any request", got)
	}
	if _, err := q.GetSourceRun(ctx, "greenhouse"); err == nil {
		t.Error("source_runs has a row for greenhouse, want none: a configuration failure must write no run record")
	}
}

// TestRunIngestion_ConcurrencyNeverExceedsConfiguredCaps is T052's
// validation bullet, and the review's own top concern inverted: this
// proves no SECOND limiter was needed and none was accidentally
// bypassed either, by observing the client's real gates from outside it.
func TestRunIngestion_ConcurrencyNeverExceedsConfiguredCaps(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	global := &runCounter{}
	ghHost := &runCounter{}
	lvHost := &runCounter{}
	asHost := &runCounter{}
	delay := 30 * time.Millisecond

	ghSrv := runServer(t, runGreenhouseHandler(delay, global, ghHost))
	lvSrv := runServer(t, runLeverHandler(delay, global, lvHost))
	asSrv := runServer(t, runAshbyHandler(delay, global, asHost))
	gobSrv := runServer(t, runGetonbrdOnePageHandler(global, nil))
	runDialRoutes(t, map[string]string{
		"boards-api.greenhouse.io": ghSrv.Listener.Addr().String(),
		"api.lever.co":             lvSrv.Listener.Addr().String(),
		"api.ashbyhq.com":          asSrv.Listener.Addr().String(),
		"www.getonbrd.com":         gobSrv.Listener.Addr().String(),
	})

	companies := `
- name: GH One
  source: greenhouse
  board: gh-1
- name: GH Two
  source: greenhouse
  board: gh-2
- name: GH Three
  source: greenhouse
  board: gh-3
- name: GH Four
  source: greenhouse
  board: gh-4
- name: LV One
  source: lever
  board: lv-1
- name: LV Two
  source: lever
  board: lv-2
- name: AS One
  source: ashby
  board: as-1
- name: AS Two
  source: ashby
  board: as-2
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
	wantTasks := 9 // 8 companies + 1 board
	if len(tasks) != wantTasks {
		t.Fatalf("BuildTasks() returned %d tasks, want %d", len(tasks), wantTasks)
	}

	clock := newRunClock(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC))
	deps := runDeps(t, lim, pool, clock.Now)

	result, err := ingest.RunIngestion(ctx, tasks, deps)
	if err != nil {
		t.Fatalf("RunIngestion() = %v, want nil (every task here succeeds)", err)
	}
	for _, s := range result.Sources {
		if s.Outcome != "ok" {
			t.Errorf("source %q outcome = %q, want %q (%s)", s.Source, s.Outcome, "ok", s.Error)
		}
	}

	// wantTasks + 1, not wantTasks: every ATS company task makes exactly
	// one request, but getonbrd's one board task makes two -- the
	// job-list page and the second request that resolves its one
	// posting's employer name against the company endpoint (WP16,
	// T080).
	wantRequests := wantTasks + 1
	if got := int(global.total.Load()); got != wantRequests {
		t.Errorf(
			"global request count = %d, want %d (one request per task, plus getonbrd's company lookup)",
			got,
			wantRequests,
		)
	}
	if got := int(global.max.Load()); got > lim.Run.GlobalConcurrency {
		t.Errorf("global in-flight max = %d, want <= %d (run.global_concurrency)", got, lim.Run.GlobalConcurrency)
	}
	for name, hc := range map[string]*runCounter{"greenhouse": ghHost, "lever": lvHost, "ashby": asHost} {
		if got := int(hc.max.Load()); got > lim.Run.PerHostConcurrency {
			t.Errorf(
				"%s in-flight max = %d, want <= %d (run.per_host_concurrency)",
				name,
				got,
				lim.Run.PerHostConcurrency,
			)
		}
	}
}

// TestRunIngestion_BoardWalkStopsAtTheBoundInsteadOfLoopingForever is
// this work package's own FR-014 finding: a board whose reply never
// advances past page 1, however many further pages it claims, must not
// spin the run forever. The walk fails fast, well inside the task
// timeout, rather than running until that timeout -- proving the
// explicit bound (not the timeout) is what stopped it.
func TestRunIngestion_BoardWalkStopsAtTheBoundInsteadOfLoopingForever(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	ghSrv := runServer(t, runGreenhouseHandler(0, nil, nil))
	counter := &runCounter{}
	gobSrv := runServer(t, runGetonbrdStuckHandler(counter))
	runDialRoutes(t, map[string]string{
		"boards-api.greenhouse.io": ghSrv.Listener.Addr().String(),
		"www.getonbrd.com":         gobSrv.Listener.Addr().String(),
	})

	companies := `
- name: Acme GH
  source: greenhouse
  board: acme-gh
`
	set, lim := runFixtureSet(t, companies, runGreenhouseAndBoardLimitsYAML)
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

	start := time.Now()
	result, runErr := ingest.RunIngestion(ctx, tasks, deps)
	elapsed := time.Since(start)
	if runErr == nil || !strings.Contains(runErr.Error(), "getonbrd") {
		t.Fatalf("RunIngestion() = %v, want an error naming getonbrd", runErr)
	}
	if elapsed > 5*time.Second {
		t.Errorf("RunIngestion() took %s, want well under the 10s task timeout -- "+
			"the explicit page bound, not the timeout, must be what stops the walk", elapsed)
	}

	gob := runSourceOutcome(t, result, "getonbrd")
	if gob.Outcome != "failed" {
		t.Errorf("getonbrd outcome = %q, want %q", gob.Outcome, "failed")
	}
	if !strings.Contains(strings.ToLower(gob.Error), "page") {
		t.Errorf("getonbrd error = %q, want it to mention the page bound", gob.Error)
	}
	if got := counter.total.Load(); int(got) < 10 || int(got) > 201 {
		t.Errorf("getonbrd request count = %d, want it bounded (between a handful and ~200), never unbounded", got)
	}
}

// TestRunIngestion_CancellationStopsNewWorkPromptly is T052 step 4:
// once ctx is cancelled, the run must stop STARTING new tasks -- an
// already-dispatched one may still finish or fail on its own, but a task
// never begun before cancellation must never begin after it (review
// cycle 1 finding 2: nothing in this suite exercised a cancellable
// context before this test).
//
// The signal is the number of tasks that ever ran at all (every one
// that does records a TargetTrust verdict, win or lose), not the number
// of HTTP requests the server saw: a task started after cancellation
// still gets dispatched into its own goroutine by the mutant this test
// is written to catch (removing runTasks' "if ctx.Err() != nil { break
// }" guard), but its own per-task context is also derived from the same
// cancelled ctx, so the WP03 client's gates refuse it before any byte
// reaches the wire -- an HTTP-request count alone cannot tell the two
// apart, len(result.Targets) can.
func TestRunIngestion_CancellationStopsNewWorkPromptly(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	counter := &runCounter{}
	delay := 300 * time.Millisecond
	ghSrv := runServer(t, runGreenhouseHandler(delay, counter, nil))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})

	const wantTasks = 10
	var companies strings.Builder
	for i := 1; i <= wantTasks; i++ {
		fmt.Fprintf(&companies, "- name: GH %02d\n  source: greenhouse\n  board: gh-%02d\n", i, i)
	}
	set, lim := runFixtureSet(t, companies.String(), runCancelProbeLimitsYAML)
	q := store.New(pool)
	curated, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	tasks, err := ingest.BuildTasks(curated, lim)
	if err != nil {
		t.Fatalf("BuildTasks() = %v, want nil", err)
	}
	if len(tasks) != wantTasks {
		t.Fatalf("BuildTasks() returned %d tasks, want %d", len(tasks), wantTasks)
	}

	clock := newRunClock(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC))
	deps := runDeps(t, lim, pool, clock.Now)

	// lim.Run.GlobalConcurrency's own first batch of tasks is already
	// dispatched (and in flight against the 300ms-delayed handler) well
	// before this fires; cancelling here lands squarely in the window
	// where every further task is still waiting for a pool slot.
	runCtx, cancel := context.WithCancel(ctx)
	time.AfterFunc(100*time.Millisecond, cancel)

	start := time.Now()
	result, _ := ingest.RunIngestion(runCtx, tasks, deps)
	elapsed := time.Since(start)

	if elapsed > 2*time.Second {
		t.Errorf("RunIngestion() took %s after cancellation, want it to return promptly rather than running "+
			"every task to completion", elapsed)
	}
	if got := len(result.Targets); got == 0 {
		t.Error("RunResult.Targets is empty, want at least one task to have started before cancellation " +
			"(positive control)")
	} else if got >= wantTasks {
		t.Errorf("%d of %d tasks ran, want materially fewer -- cancellation must stop the run from starting "+
			"every task not yet begun", got, wantTasks)
	}
	if got := counter.total.Load(); got == 0 {
		t.Error("request count = 0, want at least one request before cancellation took effect (positive control)")
	}
}

// TestRunIngestion_PerTaskTimeoutBoundsAHangingTask is T052 step 5
// (NFR-008): one stuck task must not hold up the run past its own
// per-task timeout. The handler blocks until the test's own cleanup
// closes block, or until the client gives up and the server notices the
// connection drop -- whichever comes first -- so the only thing able to
// end the request before the test does is the timeout under test
// (review cycle 1 finding 3: nothing in this suite exercised
// deps.Limits.Run.TaskTimeout before this test).
func TestRunIngestion_PerTaskTimeoutBoundsAHangingTask(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	ghSrv := runServer(t, func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	})
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})

	companies := `
- name: Acme GH
  source: greenhouse
  board: acme-gh
`
	set, lim := runFixtureSet(t, companies, runShortTaskTimeoutLimitsYAML)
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

	start := time.Now()
	result, runErr := ingest.RunIngestion(ctx, tasks, deps)
	elapsed := time.Since(start)

	if runErr == nil || !strings.Contains(runErr.Error(), "greenhouse") {
		t.Fatalf("RunIngestion() = %v, want an error naming greenhouse", runErr)
	}
	if elapsed > 2*time.Second {
		t.Errorf("RunIngestion() took %s, want it bounded by the 250ms task timeout, not by several "+
			"request_timeout-bounded attempts plus backoff (which would run several seconds)", elapsed)
	}

	gh := runSourceOutcome(t, result, "greenhouse")
	if gh.Outcome != "failed" {
		t.Errorf("greenhouse outcome = %q, want %q", gh.Outcome, "failed")
	}
	if !strings.Contains(strings.ToLower(gh.Error), "deadline") {
		t.Errorf("greenhouse error = %q, want it to mention the deadline that bounded the hanging task", gh.Error)
	}

	row, err := q.GetSourceRun(ctx, "greenhouse")
	if err != nil {
		t.Fatalf("GetSourceRun(greenhouse) = %v, want nil", err)
	}
	if row.Outcome != "failed" || !row.Error.Valid || row.Error.String == "" {
		t.Errorf("source_runs row for greenhouse = outcome %q error %+v, want failed with a non-empty error",
			row.Outcome, row.Error)
	}
}

// TestRunIngestion_ErrorTextIsBoundedToMaxErrorChars is T053 step 5
// (C-006): source_runs.error must never carry unbounded,
// third-party-influenced text. classify joins every failing task's text
// with "; ", so one source with enough failing companies overflows the
// 500-rune bound in practice (review cycle 1 finding 4: nothing in this
// suite exercised truncateError before this test).
func TestRunIngestion_ErrorTextIsBoundedToMaxErrorChars(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	downSrv := runServer(t, runAlways500Handler(nil, nil))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": downSrv.Listener.Addr().String()})

	const failingCompanies = 10
	var companies strings.Builder
	for i := 1; i <= failingCompanies; i++ {
		fmt.Fprintf(&companies, "- name: Acme %02d\n  source: greenhouse\n  board: acme-%02d\n", i, i)
	}
	set, lim := runFixtureSet(t, companies.String(), runGreenhouseOnlyFastFailLimitsYAML)
	q := store.New(pool)
	curated, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	tasks, err := ingest.BuildTasks(curated, lim)
	if err != nil {
		t.Fatalf("BuildTasks() = %v, want nil", err)
	}
	if len(tasks) != failingCompanies {
		t.Fatalf("BuildTasks() returned %d tasks, want %d", len(tasks), failingCompanies)
	}

	clock := newRunClock(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC))
	deps := runDeps(t, lim, pool, clock.Now)

	result, runErr := ingest.RunIngestion(ctx, tasks, deps)
	if runErr == nil {
		t.Fatal("RunIngestion() = nil error, want one naming greenhouse")
	}

	gh := runSourceOutcome(t, result, "greenhouse")
	if gh.Outcome != "failed" {
		t.Errorf("greenhouse outcome = %q, want %q", gh.Outcome, "failed")
	}
	if n := len([]rune(gh.Error)); n == 0 || n > 500 {
		t.Errorf("SourceOutcome.Error length = %d runes, want > 0 and <= 500", n)
	}

	row, err := q.GetSourceRun(ctx, "greenhouse")
	if err != nil {
		t.Fatalf("GetSourceRun(greenhouse) = %v, want nil", err)
	}
	if !row.Error.Valid || row.Error.String == "" {
		t.Fatal("source_runs.error is empty, want a non-empty, bounded failure text")
	}
	if n := len([]rune(row.Error.String)); n > 500 {
		t.Errorf("source_runs.error length = %d runes, want <= 500 (C-006: it must never carry unbounded "+
			"third-party-influenced text)", n)
	}
}

// runFailureRows runs one greenhouse-only ingestion over boards (curated companies) and returns the stored failure
// list of the greenhouse source_runs row, with the time the run's clock said.
func runFailureRows(
	t *testing.T, boards []string, limitsYAML string, handler http.HandlerFunc,
) (store.GetSourceRunFailuresRow, time.Time) {
	t.Helper()

	ctx := context.Background()
	pool := runFreshSchema(ctx, t)
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": runServer(t, handler).Listener.Addr().String()})

	var companies strings.Builder
	for _, b := range boards {
		fmt.Fprintf(&companies, "- name: %s\n  source: greenhouse\n  board: %s\n", b, b)
	}

	set, lim := runFixtureSet(t, companies.String(), limitsYAML)
	curated, err := ingest.CompaniesFrom(ctx, store.New(pool), set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}

	tasks, err := ingest.BuildTasks(curated, lim)
	if err != nil {
		t.Fatalf("BuildTasks() = %v, want nil", err)
	}

	clock := newRunClock(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC))
	_, _ = ingest.RunIngestion(ctx, tasks, runDeps(t, lim, pool, clock.Now)) // a failed source is the point here

	row, err := store.New(pool).GetSourceRunFailures(ctx, "greenhouse")
	if err != nil {
		t.Fatalf("GetSourceRunFailures(greenhouse) = %v, want nil", err)
	}

	return row, clock.Now()
}

func runDecodeFailures(t *testing.T, raw []byte) []map[string]any {
	t.Helper()

	var out []map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("target_failures = %q, want a JSON array: %v", raw, err)
	}

	for _, f := range out {
		for k := range f {
			if k != "target" && k != "kind" && k != "status" && k != "at" {
				t.Errorf(
					"target_failures entry %v has key %q, want only target, kind, status and at (never text)",
					f,
					k,
				)
			}
		}
	}

	return out
}

// FR-004: a run with two failing targets stores exactly those two, with the fixed kind and the status apart, and the
// target that worked is not listed.
func TestRunIngestion_StoresTheFailedTargetsOfARun(t *testing.T) {
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/boards/acme-ok/jobs", runGreenhouseHandler(0, nil, nil))
	mux.HandleFunc("/v1/boards/acme-gone/jobs", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("/v1/boards/acme-slow/jobs", func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	})

	boards := []string{"acme-ok", "acme-gone", "acme-slow"}
	row, now := runFailureRows(t, boards, runShortTaskTimeoutLimitsYAML, mux.ServeHTTP)

	got := runDecodeFailures(t, row.TargetFailures)
	if len(got) != 2 || row.TargetFailuresMore != 0 {
		t.Fatalf(
			"stored %d failures (+%d more) = %v, want exactly 2 and none more",
			len(got),
			row.TargetFailuresMore,
			got,
		)
	}

	byTarget := map[string]map[string]any{}
	for _, f := range got {
		byTarget[fmt.Sprint(f["target"])] = f
	}

	gone, slow := byTarget["acme-gone"], byTarget["acme-slow"]
	if gone["kind"] != "http_status" || gone["status"] != float64(404) {
		t.Errorf("acme-gone = %v, want kind http_status and status 404 (kind and status apart)", gone)
	}

	if slow["kind"] != "timeout" || slow["status"] != nil {
		t.Errorf("acme-slow = %v, want kind timeout and no status", slow)
	}

	if want := now.UTC().Format(time.RFC3339Nano); gone["at"] != want {
		t.Errorf("acme-gone at = %v, want the run clock's time %s", gone["at"], want)
	}
}

// FR-004: at most 50 failed targets are kept, the rest are counted, and each one is the fixed words only.
func TestRunIngestion_KeepsAtMostFiftyFailedTargets(t *testing.T) {
	boards := make([]string, 60)
	for i := range boards {
		boards[i] = fmt.Sprintf("acme-%02d", i)
	}

	row, _ := runFailureRows(t, boards, runGreenhouseOnlyFastFailLimitsYAML, runAlways500Handler(nil, nil))

	got := runDecodeFailures(t, row.TargetFailures)
	if len(got) != 50 || row.TargetFailuresMore != 10 {
		t.Fatalf("stored %d failures (+%d more), want 50 and 10 more", len(got), row.TargetFailuresMore)
	}

	for _, f := range got {
		if f["kind"] != "http_status" || f["status"] != float64(500) {
			t.Errorf("entry %v, want kind http_status and status 500", f)
		}
	}
}

// FR-004: a run with no failed target stores an empty list, not null (null means "recorded before v1-25").
func TestRunIngestion_ACleanRunStoresAnEmptyFailureList(t *testing.T) {
	row, _ := runFailureRows(t, []string{"acme-ok"}, runGreenhouseOnlyLimitsYAML, runGreenhouseHandler(0, nil, nil))

	if string(row.TargetFailures) != "[]" || row.TargetFailuresMore != 0 {
		t.Errorf("target_failures = %q (+%d more), want [] and 0", row.TargetFailures, row.TargetFailuresMore)
	}
}
