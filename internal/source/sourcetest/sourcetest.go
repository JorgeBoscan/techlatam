// Package sourcetest is the one place every source.Source adapter --
// Greenhouse and Lever here, Ashby and getonbrd in a later work package --
// is run against the full table of obligations docs/source-adapter-contract.md
// states (T024). It is a regular, importable package rather than a
// `_test.go` file for a mechanical reason: Go never lets one package's
// `_test.go` file export a symbol another package's tests can call, so a
// harness meant to be shared across internal/source/greenhouse,
// internal/source/lever and later sibling packages has to live in a
// normal .go file. No production code imports this package; only adapter
// `_test.go` files do.
//
// It never touches *source.Client's private fields (there is no exported
// way to, by WP03's design) and never widens that type's exported surface
// to let a test reach them either -- doing either would hand every real
// adapter the same back door. Instead it redirects, for the lifetime of
// one test binary, process-wide dials to each source's real, configured
// host (http.DefaultTransport, which *source.Client falls back to because
// it never sets its own Transport) to a local, offline httptest server.
// The client under test is exactly the one production uses, built from
// the committed data-sample limits file, unmodified.
//
// None of this package's state is safe under t.Parallel(): http.DefaultTransport
// and the routes map (below) are process-global and package-global
// respectively, and every function here assumes the test binary's calls
// into this package run one at a time. No caller -- not this package's
// own tests, not Greenhouse's or Lever's, not a later adapter's -- may
// call t.Parallel() anywhere above a call into this package.
package sourcetest

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
)

// allowedRawJobFields is exactly docs/source-adapter-contract.md's RawJob field
// table. assertNothingInterpreted uses it to catch a field added to RawJob
// for anything this mission must never derive (seniority, eligibility, a
// score...): the risk table's mitigation is "RawJob has no field to put it
// in", and this makes that mitigation a test rather than a hope. Facts is
// the one place a source's own places, work mode, salary and extra text go,
// as sent.
var allowedRawJobFields = map[string]bool{
	"SourceKey":      true,
	"ExternalID":     true,
	"URL":            true,
	"Title":          true,
	"RawDescription": true,
	"PostedAt":       true,
	"EmployerName":   true,
	"EmployerID":     true,
	"Attribution":    true,
	"Facts":          true,
}

// routes maps a real source hostname (e.g. "boards-api.greenhouse.io") to
// the "127.0.0.1:port" address of the local httptest server currently
// standing in for it. installInterceptor installs the dialer that reads
// this map exactly once per test binary; every test in this package's
// callers runs sequentially (none calls t.Parallel), so the shared map
// needs no finer-grained synchronization than the mutex below.
var (
	routesMu        sync.Mutex
	routes          = map[string]string{}
	interceptorOnce sync.Once
)

// Case describes one adapter's run through RunContractTests: which
// adapter, against which fixtures, held to which expectations. The
// harness itself branches on none of these fields by source kind -- it
// only reads them.
type Case struct {
	// SourceKey is the adapter's Name() and the data-sample limits key its
	// client is built from.
	SourceKey string

	// NewAdapter builds the source.Source under test from a client
	// already configured for SourceKey.
	NewAdapter func(c *source.Client) source.Source

	// Target is the board/page identifier List is called with.
	Target string

	// FixtureDir holds this source's recorded replies: normal.json,
	// empty.json, malformed.json, wrong_shape.json and missing_link.json
	// (T025's five kinds).
	FixtureDir string

	// DetailFixture, when set, is a file within FixtureDir served to every
	// request after the first, for a source that reads each posting's detail
	// after its list: the normal case then expects one list request plus one
	// detail request per job.
	DetailFixture string

	// FixtureExt replaces the ".json" ending of those five names, for a
	// source whose replies are not JSON (".xml" for an RSS feed).
	FixtureExt string

	// NormalJobCount is how many distinct RawJob values normal.json
	// should produce. By convention every source's normal.json repeats
	// exactly one posting once, so this is (raw entries - 1): an adapter
	// that fails to collapse the repeat is caught by a mismatched count,
	// never a rejection the normal case would otherwise mask.
	NormalJobCount int

	// AttributionType is the source.v1 "type" every RawJob from this
	// adapter must carry (e.g. "ats").
	AttributionType string

	// AttributionName is the source.v1 "name" every RawJob from this
	// adapter must carry: the publisher (e.g. "Greenhouse"), never the
	// employer (schemas/source.v1.json, C-009).
	AttributionName string

	// LinkShape reports whether rawURL is shaped like this source's own
	// posting page -- never a board, a redirect or an aggregator link.
	LinkShape func(rawURL string) bool

	// WrongLinkFixture is a file within FixtureDir whose one posting
	// carries a link shaped like a board's, not the employer's own page
	// -- the control that proves LinkShape rejection discriminates
	// rather than accepting any URL (T026). Required: AssertWrongLinkRejected
	// fails loudly if it is empty, so an adapter cannot pass the harness
	// without supplying it.
	WrongLinkFixture string

	// ExpectedRequestURI is the exact request-URI (path plus query) List
	// must send against Target -- the documented endpoint
	// (docs/source-adapter-contract.md, ARCHITECTURE §6.1) with target
	// substituted. Asserted alongside a request count of exactly one
	// (FR-003, "one request per board"): without a request actually
	// observed, neither the endpoint nor the one-request rule has a test
	// that can fail.
	ExpectedRequestURI string
}

// Requests records every request a fixture server (built by
// NewClientForFixture) received, in arrival order, so a test can assert
// both how many requests List made and what URI each one named --
// proving FR-003 ("one request per board") and the documented endpoint
// are observable, not merely stated in a comment. Safe for concurrent
// writes from the server's handler and concurrent reads from the test
// that holds it, though no caller in this package exercises that
// concurrency (see the package doc on t.Parallel()).
type Requests struct {
	mu     sync.Mutex
	uris   []string
	bodies []string
}

// Reply is one canned reply: its status and body, sent after Delay.
type Reply struct {
	Status int
	Body   []byte
	Delay  time.Duration
}

type robotsTransport struct {
	inner  http.RoundTripper
	bodies map[string]string
}

// RunContractTests runs every obligation docs/source-adapter-contract.md
// states against c, serving each fixture through httptest and the real
// *source.Client c.NewAdapter is given -- never a bare http.Client -- so
// an adapter is exercised across the same allowlist, rate limiter and
// retry policy it runs behind in production.
func RunContractTests(t *testing.T, c Case) {
	t.Helper()
	assertNothingInterpreted(t)
	t.Run("normal_dedupesAndShapesLinks", func(t *testing.T) { runNormal(t, c) })
	t.Run("empty_isNilErrorNoJobs", func(t *testing.T) { runEmpty(t, c) })
	t.Run("malformed_isErrorNeverEmptySlice", func(t *testing.T) { runMalformed(t, c) })
	t.Run("wrongShape_isErrorNeverEmptySlice", func(t *testing.T) { runWrongShape(t, c) })
	t.Run("missingLink_isRejectionNotWholeBoardError", func(t *testing.T) { runMissingLink(t, c) })
	t.Run("wrongLink_isRejectionNotWholeBoardError", func(t *testing.T) { AssertWrongLinkRejected(t, c) })
	t.Run("offAllowlistHostRejected", func(t *testing.T) { runOffAllowlist(t, c) })
}

// assertNothingInterpreted fails t if source.RawJob carries a field this
// contract forbids.
func assertNothingInterpreted(t *testing.T) {
	t.Helper()
	typ := reflect.TypeOf(source.RawJob{})
	for i := range typ.NumField() {
		name := typ.Field(i).Name
		if !allowedRawJobFields[name] {
			t.Fatalf("source.RawJob has field %q, not in docs/source-adapter-contract.md's field table -- "+
				"interpretation may be creeping into the adapter layer", name)
		}
	}
}

func runNormal(t *testing.T, c Case) {
	t.Helper()
	jobs, rejections, reqs, err := list(t, c, "normal.json")
	if err != nil {
		t.Fatalf("List(normal fixture) = %v, want nil", err)
	}
	if len(jobs) != c.NormalJobCount {
		t.Fatalf("List(normal fixture) returned %d jobs, want %d (a repeated posting must collapse to one)",
			len(jobs), c.NormalJobCount)
	}
	assertJobsWellShaped(t, c, jobs)
	assertSingleDocumentedRequest(t, c, reqs)
	if len(rejections) != 0 {
		t.Errorf("List(normal fixture) rejections = %v, want none", rejections)
	}
}

// assertJobsWellShaped asserts, for every job in jobs: no two share a URL
// (the duplicate in normal.json truly collapsed, not merely by count),
// the link matches this source's expected shape, and the attribution
// carries the right source kind, publisher name, the same URL as the
// RawJob, and a non-zero retrieval moment (schemas/source.v1.json's five
// required fields, minus Credit which is source-kind specific and
// checked by each adapter's own test).
func assertJobsWellShaped(t *testing.T, c Case, jobs []source.RawJob) {
	t.Helper()
	seen := make(map[string]bool, len(jobs))
	for _, j := range jobs {
		if seen[j.URL] {
			t.Errorf("duplicate RawJob URL %q: a repeated posting was not collapsed", j.URL)
		}
		seen[j.URL] = true
		if !c.LinkShape(j.URL) {
			t.Errorf("RawJob URL %q does not match this source's expected link shape", j.URL)
		}
		if j.Attribution.Type != c.AttributionType {
			t.Errorf("Attribution.Type = %q, want %q", j.Attribution.Type, c.AttributionType)
		}
		if j.Attribution.Name != c.AttributionName {
			t.Errorf("Attribution.Name = %q, want %q (the publisher, never the employer -- C-009)",
				j.Attribution.Name, c.AttributionName)
		}
		if j.Attribution.URL != j.URL {
			t.Errorf("Attribution.URL = %q, want %q (the same posting link as RawJob.URL)", j.Attribution.URL, j.URL)
		}
		if j.Attribution.RetrievedAt.IsZero() {
			t.Error("Attribution.RetrievedAt is zero, want the moment this posting was fetched")
		}
	}
}

func runEmpty(t *testing.T, c Case) {
	t.Helper()
	jobs, rejections, _, err := list(t, c, "empty.json")
	if err != nil {
		t.Fatalf("List(empty fixture) = %v, want nil -- an empty reply is 'nothing today', not a failure", err)
	}
	if len(jobs) != 0 || len(rejections) != 0 {
		t.Fatalf("List(empty fixture) = %d jobs, %d rejections, want 0 and 0", len(jobs), len(rejections))
	}
}

func runMalformed(t *testing.T, c Case) {
	t.Helper()
	jobs, rejections, _, err := list(t, c, "malformed.json")
	if err == nil {
		t.Fatal("List(malformed fixture) = nil error, want an error -- never an empty slice for a reply " +
			"that could not be parsed (FR-014)")
	}
	if len(jobs) != 0 || len(rejections) != 0 {
		t.Errorf("List(malformed fixture) = %d jobs, %d rejections on error, want 0 and 0", len(jobs), len(rejections))
	}
}

// runWrongShape proves a reply that decodes without a JSON syntax error
// but whose top-level shape is not this source's documented envelope
// (a renamed key, an explicit null, a bare top-level null) is still an
// error, never an empty slice. malformed.json alone cannot prove this:
// truncated JSON is rejected by encoding/json for free, before any
// envelope-shape logic in the adapter ever runs.
func runWrongShape(t *testing.T, c Case) {
	t.Helper()
	jobs, rejections, _, err := list(t, c, "wrong_shape.json")
	if err == nil {
		t.Fatal("List(wrong-shape fixture) = nil error, want an error -- an unexpected top-level shape must not " +
			"read as 'publishes nothing' (FR-014)")
	}
	if len(jobs) != 0 || len(rejections) != 0 {
		t.Errorf(
			"List(wrong-shape fixture) = %d jobs, %d rejections on error, want 0 and 0",
			len(jobs),
			len(rejections),
		)
	}
}

func runMissingLink(t *testing.T, c Case) {
	t.Helper()
	jobs, rejections, _, err := list(t, c, "missing_link.json")
	if err != nil {
		t.Fatalf("List(missing-link fixture) = %v, want nil -- one bad posting is a rejection, not a whole-reply error",
			err)
	}
	if len(jobs) == 0 {
		t.Error("List(missing-link fixture) returned no jobs: the other posting in the same reply must still store")
	}
	if len(rejections) == 0 {
		t.Fatal("List(missing-link fixture) returned no rejections, want one naming the missing link")
	}
	for _, r := range rejections {
		if r.Reason == "" {
			t.Errorf("Rejection %+v has an empty Reason", r)
		}
	}
}

// AssertWrongLinkRejected is T024/T026's control for FR-007: a posting
// whose link does not match this source's own employer-page shape is a
// rejection, never a RawJob and never a whole-reply error -- proving
// LinkShape's acceptance in assertJobsWellShaped actually discriminates,
// rather than passing because an adapter accepts any URL at all.
// Exported so T026's cross-adapter test
// (internal/source/source_test.go), which needs both adapters in one
// table this package cannot own, calls this instead of re-implementing
// it.
func AssertWrongLinkRejected(t *testing.T, c Case) {
	t.Helper()
	if c.WrongLinkFixture == "" {
		t.Fatal("Case.WrongLinkFixture is empty: every adapter run through this harness must supply a fixture " +
			"whose one posting has a wrong-shaped link")
	}
	jobs, rejections, _, err := list(t, c, c.WrongLinkFixture)
	if err != nil {
		t.Fatalf("List(wrong-link fixture) = %v, want nil (a rejection, not a whole-reply error)", err)
	}
	if len(jobs) != 0 {
		t.Errorf("List(wrong-link fixture) returned %d jobs, want 0: a wrong-shaped link must not be accepted "+
			"as the employer's own page", len(jobs))
	}
	if len(rejections) == 0 {
		t.Fatal("List(wrong-link fixture) returned no rejections, want one naming the wrong link")
	}
	for _, r := range rejections {
		if r.Reason == "" {
			t.Errorf("Rejection %+v has an empty Reason", r)
		}
	}
}

// assertSingleDocumentedRequest asserts the fixture server saw exactly
// one request (FR-003: "one request per board") and that its request-URI
// is c.ExpectedRequestURI -- the documented endpoint with Target
// substituted. Without reqs actually recording what the server received,
// a List that requests the wrong URL, or requests twice, passes silently.
func assertSingleDocumentedRequest(t *testing.T, c Case, reqs *Requests) {
	t.Helper()
	uris := reqs.URIs()
	if c.DetailFixture != "" && len(uris) == 1+c.NormalJobCount {
		uris = uris[:1]
	}
	if len(uris) != 1 {
		t.Fatalf("fixture server received %d request(s), want exactly 1 (FR-003, one request per board): %v",
			len(uris), uris)
	}
	if uris[0] != c.ExpectedRequestURI {
		t.Errorf("request URI = %q, want %q (the documented endpoint, FR-003)", uris[0], c.ExpectedRequestURI)
	}
}

// runOffAllowlist proves the client c.NewAdapter was built with still
// enforces its allowlist: a request to a host that is not this source's
// configured host fails before any dial, while the same client's
// configured host (already proven by the other subtests) keeps working.
func runOffAllowlist(t *testing.T, c Case) {
	t.Helper()
	client, _, cleanup := c.client(t, "empty.json")
	defer cleanup()

	if _, err := client.Get(
		context.Background(),
		c.SourceKey,
		"https://attacker-controlled.example.test/evil",
	); err == nil {
		t.Fatal("Get(off-allowlist host) = nil error, want a rejection")
	}
}

// list reads fixture from c.FixtureDir, serves it over a local, offline
// server, and calls c.NewAdapter's List against it through a real
// *source.Client built from the data-sample limits.
func list(t *testing.T, c Case, fixture string) ([]source.RawJob, []source.Rejection, *Requests, error) {
	t.Helper()
	client, reqs, cleanup := c.client(t, fixture)
	defer cleanup()

	adapter := c.NewAdapter(client)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	jobs, rejections, err := adapter.List(ctx, c.Target)
	return jobs, rejections, reqs, err
}

// client serves fixture, then c.DetailFixture (when set) to every later
// request.
func (c Case) client(t *testing.T, fixture string) (*source.Client, *Requests, func()) {
	t.Helper()
	pages := [][]byte{readFixture(t, c.fixture(fixture))}
	if c.DetailFixture != "" {
		pages = append(pages, readFixture(t, filepath.Join(c.FixtureDir, c.DetailFixture)))
	}
	return NewClientForPages(t, c.SourceKey, pages...)
}

func readFixture(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path) //nolint:gosec // test fixture under this repo
	if err != nil {
		t.Fatalf("read fixture %s: %v", path, err)
	}
	return body
}

// fixture is name's path in c.FixtureDir, with its ".json" ending swapped
// for c.FixtureExt when one is set.
func (c Case) fixture(name string) string {
	if base, ok := strings.CutSuffix(name, ".json"); ok && c.FixtureExt != "" {
		name = base + c.FixtureExt
	}
	return filepath.Join(c.FixtureDir, name)
}

// URIs returns every request-URI (path plus query, as the client sent
// it) recorded so far, in arrival order.
func (r *Requests) URIs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.uris...)
}

// record adds uri and returns how many requests came before it.
func (r *Requests) record(uri, body string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.uris = append(r.uris, uri)
	r.bodies = append(r.bodies, body)
	return len(r.uris) - 1
}

// Bodies returns every request body recorded so far, in arrival order (""
// for a request with none).
func (r *Requests) Bodies() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.bodies...)
}

// NewClientForFixture builds the production-shaped *source.Client (from
// the committed data-sample limits) for sourceKey, with that source's
// configured host's dials redirected to a fresh local server answering
// with fixturePath's bytes. The returned *Requests records every request
// that server receives; the returned cleanup closes it. Exported so an
// adapter's own test file can drive a fixture directly for an obligation
// the source-agnostic harness cannot express (e.g. Greenhouse's HTML
// passthrough, Lever's epoch conversion).
func NewClientForFixture(t *testing.T, sourceKey, fixturePath string) (*source.Client, *Requests, func()) {
	t.Helper()
	return NewClientForBody(t, sourceKey, readFixture(t, fixturePath))
}

// NewClientForBody is NewClientForFixture for a reply held in memory, so a
// test can state one posting's exact shape inline instead of adding a file
// per variant.
func NewClientForBody(t *testing.T, sourceKey string, body []byte) (*source.Client, *Requests, func()) {
	t.Helper()
	return NewClientForPages(t, sourceKey, body)
}

// NewClientForPages is NewClientForBody for a paged source: the n-th request
// gets pages[n], and every request past the last gets the last page.
func NewClientForPages(t *testing.T, sourceKey string, pages ...[]byte) (*source.Client, *Requests, func()) {
	t.Helper()
	replies := make([]Reply, len(pages))
	for i, p := range pages {
		replies[i] = Reply{Status: http.StatusOK, Body: p}
	}
	return NewClientForReplies(t, sourceKey, replies...)
}

// NewClientForReplies is NewClientForPages with each reply's status stated.
func NewClientForReplies(t *testing.T, sourceKey string, replies ...Reply) (*source.Client, *Requests, func()) {
	t.Helper()
	limits := LimitsFor(t, nil)
	sl, found := limits.Lookup(sourceKey)
	if !found {
		t.Fatalf("data-sample limits has no source %q", sourceKey)
	}

	reqs := &Requests{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		n := reqs.record(r.URL.RequestURI(), string(body))
		reply := replies[min(n, len(replies)-1)]
		time.Sleep(reply.Delay)
		w.WriteHeader(reply.Status)
		_, _ = w.Write(reply.Body)
	}))
	for _, host := range append([]string{sl.Host}, sl.CompanyHosts...) {
		registerRoute(host, srv.Listener.Addr().String())
	}

	return source.NewClient(limits), reqs, srv.Close
}

// LimitsFor returns the limits of the data-sample settings set after edit changed its files in memory (nil edit
// changes nothing), the way production builds them: settings.Load, then source.LimitsFrom.
func LimitsFor(t *testing.T, edit func(files fstest.MapFS)) source.Limits {
	t.Helper()
	sample := os.DirFS(dataSampleDir())
	files := fstest.MapFS{}
	err := fs.WalkDir(sample, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, readErr := fs.ReadFile(sample, p)
		files[p] = &fstest.MapFile{Data: raw}
		return readErr
	})
	if err != nil {
		t.Fatalf("read data-sample: %v", err)
	}
	if edit != nil {
		edit(files)
	}
	validator, err := schema.New()
	if err != nil {
		t.Fatalf("schemas: %v", err)
	}
	set, err := settings.Load(files, validator)
	if err != nil {
		t.Fatalf("settings.Load(data-sample): %v", err)
	}
	limits, err := source.LimitsFrom(set)
	if err != nil {
		t.Fatalf("LimitsFrom(data-sample): %v", err)
	}
	return limits
}

// registerRoute installs the global dial interceptor (once per test
// binary) and points host at addr.
func registerRoute(host, addr string) {
	interceptorOnce.Do(installInterceptor)
	routesMu.Lock()
	routes[host] = addr
	routesMu.Unlock()
}

// installInterceptor replaces http.DefaultTransport -- the Transport
// *source.Client's http.Client falls back to, since it never sets its
// own -- with one that resolves only hosts registerRoute has mapped,
// refusing (never dialing for real) anything else, so outbound network
// stays blocked (NFR-010) even for a host this test binary never heard
// of.
func installInterceptor() {
	http.DefaultTransport = Robots(&http.Transport{
		//nolint:gosec // test-only dialer against local loopback servers
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		DialContext:     dial,
	}, nil)
}

// Robots wraps rt so every /robots.txt request is answered here, never by a
// server: with bodies[host] when the host has one, else a 404 (no rules).
// The client reads each host's robots.txt before its first request, and a
// test about anything else must see only its own requests.
func Robots(rt http.RoundTripper, bodies map[string]string) http.RoundTripper {
	return robotsTransport{inner: rt, bodies: bodies}
}

// Unwrap returns the transport under the robots.txt layer, for a test that
// needs the real *http.Transport (to watch its dials, say).
func (r robotsTransport) Unwrap() http.RoundTripper { return r.inner }

// CloseIdleConnections passes through, so http.Client.CloseIdleConnections
// and tests that reset connections still reach the real transport.
func (r robotsTransport) CloseIdleConnections() {
	if c, ok := r.inner.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

func (r robotsTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Path != "/robots.txt" {
		return r.inner.RoundTrip(req)
	}
	status := http.StatusOK
	body, ok := r.bodies[req.URL.Hostname()]
	if !ok {
		if _, layered := r.inner.(robotsTransport); layered {
			return r.inner.RoundTrip(req) // a Robots layer below may know this host
		}
		status = http.StatusNotFound
	}
	return &http.Response{
		StatusCode: status, Header: http.Header{}, Request: req,
		Body: io.NopCloser(strings.NewReader(body)),
	}, nil
}

func dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	routesMu.Lock()
	real, ok := routes[host]
	routesMu.Unlock()
	if !ok {
		return nil, fmt.Errorf("sourcetest: no route for %q; outbound network is blocked in tests", host)
	}
	return (&net.Dialer{}).DialContext(ctx, network, real)
}

// dataSampleDir locates the repository's committed data-sample directory
// relative to this source file, not to the calling test's working
// directory -- so this helper behaves the same whether it is called from
// internal/source/greenhouse, internal/source/lever or a later sibling.
func dataSampleDir() string {
	_, thisFile, _, _ := runtime.Caller(0)
	// thisFile: .../internal/source/sourcetest/sourcetest.go
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "data-sample")
}
