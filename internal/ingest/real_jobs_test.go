package ingest

// Real job locations (maintainer decision, 2026-12-04; a C-002 exception for location data only). Each row of
// testdata/real_jobs.json holds the place and work-mode fields one source sent, cut down to what the rules read,
// and the answer the spec gives. A row is run along the real path: the source's adapter List() against a local
// server, then ingestion's own interpret (the parser and the reduction exactly as the run uses them), which calls
// geo.Decide. Nothing of interpret is copied here.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/ashby"
	"github.com/JorgeBoscan/techlatam/internal/source/getonbrd"
	"github.com/JorgeBoscan/techlatam/internal/source/greenhouse"
	"github.com/JorgeBoscan/techlatam/internal/source/lever"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

const (
	realJobsFile = "testdata/real_jobs.json"
	realDataDir  = "../../data-sample"
	realLoopback = "127.0.0.1"
	realTitle    = "Role" // the title the test gives every job; the rows hold no title
	realTarget   = "acme"

	// The file's counts, fixed here so that blanking or dropping a row fails: 40 rows (10 per source), of which
	// 31 are answered eligible and 9 unknown. realStatusBySource has the same counts per source.
	realRows     = 40
	realEligible = 31
	realUnknown  = 9

	// realShapeTemplate is a one-row file; %s are raw's value, the expected answer, the rule text and extra row
	// members.
	realShapeTemplate = `{"fetched":"x","rows":[{"id":"a","source_type":"b","raw":{"k":%s},"expected":%s,` +
		`"rule":%s,"silent":false%s}]}`
	realCleanAnswer = `{"status":"unknown","countries":[],"work_mode":"unknown"}`
)

var (
	// realDials records where every connection the sources' client opens really goes.
	realTransport struct {
		sync.Once
		installed http.RoundTripper
	}

	realDials struct {
		sync.Mutex
		addrs   []string
		wrapped bool
	}

	// realCache holds the one reading of the rows every test shares: each row goes through a local server and the
	// client's rate limit, so reading them twice would double the time.
	realCache struct {
		sync.Once
		loaded []realLoaded
		addrs  []string
	}

	// realReserved are the keys the test adds to a posting; a row must not hold one.
	realReserved = []string{
		"id", "title", "absolute_url", "content", "text", "hostedUrl", "description", "jobUrl", "descriptionHtml",
		"published_at", "company",
	}

	realRowFields      = []string{"expected", "id", "raw", "rule", "silent", "source_type"}
	realAnswerFields   = []string{"countries", "status", "work_mode"}
	realStatusBySource = map[string]int{
		"greenhouse/eligible": 8, "greenhouse/unknown": 2, "lever/eligible": 5, "lever/unknown": 5,
		"ashby/eligible": 9, "ashby/unknown": 1, "getonbrd/eligible": 9, "getonbrd/unknown": 1,
	}

	realTextTraps = []struct {
		kind string
		re   *regexp.Regexp
	}{
		{"a URL", regexp.MustCompile(`(?i)https?://|www\.`)},
		{"an email", regexp.MustCompile(`[^\s@]+@[^\s@]+\.[^\s@]+`)},
		{"a date", regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b|\b\d{1,2}/\d{1,2}/\d{2,4}\b`)},
	}
)

type realFile struct {
	Fetched string    `json:"fetched"`
	Rows    []realRow `json:"rows"`
}

type realRow struct {
	ID         string          `json:"id"`
	SourceType string          `json:"source_type"`
	Raw        json.RawMessage `json:"raw"`
	Expected   realAnswer      `json:"expected"`
	Rule       string          `json:"rule"`
	Silent     bool            `json:"silent"`
}

type realAnswer struct {
	Status    string   `json:"status"`
	Countries []string `json:"countries"`
	WorkMode  string   `json:"work_mode"`
}

// realLoaded is one row and the job its adapter returned.
type realLoaded struct {
	row realRow
	job source.RawJob
}

// realResult is one row after ingestion's interpret: what would be stored for it.
type realResult struct {
	row realRow
	got geo.Eligibility
}

func realSorted(items []string) []string { return slices.Sorted(slices.Values(items)) }

func readRealBytes(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(realJobsFile)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func readRealRows(t *testing.T) []realRow {
	t.Helper()
	var doc realFile
	if err := json.Unmarshal(readRealBytes(t), &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Rows
}

// useSourcetestTransport makes http.DefaultTransport the one sourcetest installs (a dialer that reaches only the
// local servers), with the dial watch on it, for the rest of the test. sourcetest replaces the transport for the
// whole test binary; putting the old one back at the end keeps other tests of this package, which dial local
// servers of their own, as they were.
func useSourcetestTransport(t *testing.T) {
	t.Helper()
	realTransport.Do(func() {
		before := http.DefaultTransport
		_, _, closeServer := sourcetest.NewClientForBody(t, "greenhouse", []byte(`{"jobs":[]}`))
		closeServer()
		realTransport.installed = http.DefaultTransport
		http.DefaultTransport = before
	})
	before := http.DefaultTransport
	http.DefaultTransport = realTransport.installed
	t.Cleanup(func() { http.DefaultTransport = before })
	watchRealDials(t)
}

// watchRealDials wraps the dialer sourcetest installed on http.DefaultTransport (once), so each connection's real
// address is recorded; a dial that is refused records the address asked for. useSourcetestTransport calls it.
func watchRealDials(t *testing.T) {
	t.Helper()
	realDials.Lock()
	defer realDials.Unlock()
	if realDials.wrapped {
		return
	}
	tr, ok := baseTransport()
	if !ok || tr.DialContext == nil {
		t.Fatal("http.DefaultTransport has no dialer to watch")
	}
	inner := tr.DialContext
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := inner(ctx, network, addr)
		seen := addr
		if err == nil {
			seen = conn.RemoteAddr().String()
		}
		realDials.Lock()
		realDials.addrs = append(realDials.addrs, seen)
		realDials.Unlock()
		return conn, err
	}
	realDials.wrapped = true
}

// baseTransport is the *http.Transport under http.DefaultTransport's wrapping
// layers (sourcetest answers /robots.txt in one).
func baseTransport() (*http.Transport, bool) {
	rt := http.DefaultTransport
	for {
		u, layered := rt.(interface{ Unwrap() http.RoundTripper })
		if !layered {
			break
		}
		rt = u.Unwrap()
	}
	tr, ok := rt.(*http.Transport)
	return tr, ok
}

// takeRealDials returns the addresses recorded so far and forgets them.
func takeRealDials() []string {
	realDials.Lock()
	defer realDials.Unlock()
	out := realDials.addrs
	realDials.addrs = nil
	return out
}

// offRealLoopback lists the addresses whose host is not 127.0.0.1.
func offRealLoopback(addrs []string) []string {
	var out []string
	for _, a := range addrs {
		if host, _, err := net.SplitHostPort(a); err != nil || host != realLoopback {
			out = append(out, a)
		}
	}
	return out
}

// assertRealLoopbackOnly fails when no dial was seen (the watch is not wired) or any went to another host.
func assertRealLoopbackOnly(t *testing.T, addrs []string) {
	t.Helper()
	if len(addrs) == 0 {
		t.Fatal("no connection was recorded: the dial watch is not wired")
	}
	if bad := offRealLoopback(addrs); len(bad) > 0 {
		t.Fatalf("requests went to hosts other than %s: %v", realLoopback, bad)
	}
}

// realReplyFor wraps a row's fields in a reply of its source's API shape, with a link on that source's own host.
func realReplyFor(row realRow, n int) ([]byte, error) {
	var fields map[string]any
	if err := json.Unmarshal(row.Raw, &fields); err != nil {
		return nil, errors.New("raw is not an object")
	}
	for _, k := range realReserved {
		if _, clash := fields[k]; clash {
			return nil, fmt.Errorf("raw holds the key %q, which the test adds itself", k)
		}
	}
	id := strconv.Itoa(n)
	var out any
	switch row.SourceType {
	case "greenhouse":
		maps.Copy(fields, map[string]any{
			"id": n, "title": realTitle, "content": "",
			"absolute_url": "https://job-boards.greenhouse.io/acme/jobs/" + id,
		})
		out = map[string]any{"jobs": []any{fields}}
	case "lever":
		maps.Copy(fields, map[string]any{
			"id": "lv" + id, "text": realTitle, "description": "", "hostedUrl": "https://jobs.lever.co/acme/" + id,
		})
		out = []any{fields}
	case "ashby":
		maps.Copy(fields, map[string]any{
			"id": "ab" + id, "title": realTitle, "descriptionHtml": "", "jobUrl": "https://jobs.ashbyhq.com/acme/" + id,
		})
		out = map[string]any{"jobs": []any{fields}}
	case "getonbrd":
		maps.Copy(fields, map[string]any{
			"title": realTitle, "description": "", "published_at": 0,
			"company": map[string]any{"data": map[string]any{"id": 1, "type": "company"}},
		})
		posting := map[string]any{
			"id": "role-" + id, "attributes": fields,
			"links": map[string]any{"public_url": "https://www.getonbrd.com/jobs/role-" + id},
		}
		out = map[string]any{"data": []any{posting}, "meta": map[string]any{"page": 1, "total_pages": 1}}
	default:
		return nil, fmt.Errorf("unknown source type %q", row.SourceType)
	}
	return json.Marshal(out)
}

func realAdapterFor(sourceType string, c *source.Client) (source.Source, error) {
	switch sourceType {
	case "greenhouse":
		return greenhouse.New(c), nil
	case "lever":
		return lever.New(c), nil
	case "ashby":
		return ashby.New(c), nil
	case "getonbrd":
		a := getonbrd.New(c, "Get on Board")
		a.PrimeCompanyName(1, "Acme") // the company lookup is a second request the fixture server cannot answer
		return a, nil
	}
	return nil, fmt.Errorf("unknown source type %q", sourceType)
}

// listRealOne runs the row's adapter against a local server that answers with the wrapped row, and returns the one
// job it translated.
func listRealOne(t *testing.T, row realRow, n int) source.RawJob {
	t.Helper()
	body, err := realReplyFor(row, n)
	if err != nil {
		t.Fatalf("%s: %v", row.ID, err)
	}
	client, _, closeServer := sourcetest.NewClientForBody(t, row.SourceType, body)
	defer closeServer()
	ad, err := realAdapterFor(row.SourceType, client)
	if err != nil {
		t.Fatalf("%s: %v", row.ID, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	jobs, rejections, err := ad.List(ctx, realTarget)
	if err != nil || len(jobs) != 1 || len(rejections) != 0 {
		t.Fatalf(
			"%s: List gave %d jobs, %d rejections, error %v; want one job",
			row.ID,
			len(jobs),
			len(rejections),
			err,
		)
	}
	f := jobs[0].Facts
	if jobs[0].RawDescription != "" || len(f.ExtraText) != 0 ||
		len(f.Locations)+len(f.CountryCodes)+len(f.WorkMode) == 0 {
		t.Fatalf("%s: the adapter returned text, or no place at all", row.ID)
	}
	return jobs[0]
}

// sharedRealJobs runs every row through its adapter once, and fails the caller when any request went to a host
// other than 127.0.0.1.
func sharedRealJobs(t *testing.T) []realLoaded {
	t.Helper()
	realCache.Do(func() {
		useSourcetestTransport(t)
		takeRealDials()
		for i, row := range readRealRows(t) {
			realCache.loaded = append(realCache.loaded, realLoaded{row: row, job: listRealOne(t, row, i+1)})
		}
		realCache.addrs = takeRealDials()
	})
	if realCache.loaded == nil {
		t.Fatal("the rows were not read")
	}
	assertRealLoopbackOnly(t, realCache.addrs)
	return realCache.loaded
}

// interpretRealJobs gives every job to ingestion's own interpret, with the data-sample rules and places and the
// given evaluator, and reads back the eligibility it would store.
func interpretRealJobs(t *testing.T, ev geo.Evaluator) []realResult {
	t.Helper()
	jobs := sharedRealJobs(t)
	out := make([]realResult, 0, len(jobs))
	for _, l := range jobs {
		out = append(out, interpretRealOne(t, ev, l))
	}
	return out
}

// interpretRealOne gives one job to ingestion's own interpret and reads back the eligibility it would store.
func interpretRealOne(t *testing.T, ev geo.Evaluator, l realLoaded) realResult {
	t.Helper()
	p, err := parse.Load(os.DirFS(realDataDir))
	if err != nil {
		t.Fatalf("parse.Load: %v", err)
	}
	g, err := geo.Load(os.DirFS(realDataDir))
	if err != nil {
		t.Fatalf("geo.Load: %v", err)
	}
	v, err := schema.New()
	if err != nil {
		t.Fatalf("schema.New: %v", err)
	}
	got := Parsing{Parser: p, Gazetteer: g, Evaluator: ev}.interpret(v, l.job.Title, fullText(l.job), "", l.job.Facts)
	var el geo.Eligibility
	if got.crashed || json.Unmarshal(got.eligibility, &el) != nil {
		t.Fatalf("%s: interpret fell back to unknown", l.row.ID)
	}
	return realResult{row: l.row, got: el}
}

// wrong says whether the answer differs from the spec's in status, countries or work mode.
func (r realResult) wrong() bool {
	want := r.row.Expected
	return r.got.Status != want.Status || r.got.WorkMode != want.WorkMode ||
		!slices.Equal(realSorted(r.got.Countries), realSorted(want.Countries))
}

func (r realResult) line() string {
	want := r.row.Expected
	return fmt.Sprintf("%s expected %s %v %s got %s %v %s", r.row.ID, want.Status, realSorted(want.Countries),
		want.WorkMode, r.got.Status, realSorted(r.got.Countries), r.got.WorkMode)
}

// checkRealJobs gives every row to ingestion's interpret with ev, logs one line per row (id, expected, got) and
// returns one problem for each row whose answer differs from the spec's. TestRealJobs and the stand-in test
// both go through it, so the stand-in test checks the very loop the real one runs.
func checkRealJobs(t *testing.T, ev geo.Evaluator) []string {
	t.Helper()
	var problems []string
	for _, r := range interpretRealJobs(t, ev) {
		t.Log(r.line())
		if r.wrong() {
			problems = append(problems, fmt.Sprintf("%s: wrong answer; rule: %s", r.row.ID, r.row.Rule))
		}
	}
	return problems
}

func TestRealJobs(t *testing.T) {
	ev := geo.Current()
	if ev.Version == geo.Unknown.Version {
		t.Skip("geo.Current() is still Unknown: rules.go is not in this lane")
	}
	for _, problem := range checkRealJobs(t, ev) {
		t.Error(problem)
	}
}

// TestRealJobsAreChecked proves the comparison is not vacuous, without the real rules: an evaluator that answers
// unknown for everything must be wrong on exactly the rows the spec answers, and one that answers eligible with
// a country no row expects must be wrong on every row.
func TestRealJobsAreChecked(t *testing.T) {
	everywhere := geo.Evaluator{Version: "standin/zz", Evaluate: func(*geo.Gazetteer, geo.Input) geo.Result {
		return geo.Result{Eligibility: geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"ZZ"}}}
	}}
	for name, tc := range map[string]struct {
		ev   geo.Evaluator
		want int
	}{"unknown for everything": {geo.Unknown, realEligible}, "ZZ for everything": {everywhere, realRows}} {
		if got := len(checkRealJobs(t, tc.ev)); got != tc.want {
			t.Errorf("evaluator answering %s: %d rows wrong, want %d", name, got, tc.want)
		}
	}
}

// TestRealJobsReachTheRules checks a few rows by hand: what each adapter hands the rules from the wrapped row.
func TestRealJobsReachTheRules(t *testing.T) {
	byID := map[string]source.Facts{}
	for _, l := range sharedRealJobs(t) {
		byID[l.row.ID] = l.job.Facts
	}
	checks := []struct {
		id        string
		locations []string
		codes     []string
	}{
		{"gh-04", []string{"Shanghai, China"}, nil},
		{"lv-01", []string{"Canada, Central America, South America", "Canada, Central America, South America"},
			[]string{"CA"}},
		{"ab-02", []string{"San Francisco", "New York City", "Mountain View", "United States"}, nil},
		{"gb-02", []string{"Costa Rica"}, nil},
	}
	for _, c := range checks {
		got := byID[c.id]
		if !slices.Equal(got.Locations, c.locations) || !slices.Equal(got.CountryCodes, c.codes) {
			t.Errorf("%s: the adapter gives locations %v, codes %v; want %v, %v", c.id, got.Locations, got.CountryCodes,
				c.locations, c.codes)
		}
	}
}

// TestRealLocationsReachTheParser runs a Greenhouse-shaped row with no source work mode and a mode in brackets in
// its place through the adapter and interpret: the parser can only know the mode if interpret passes it the
// job's locations.
func TestRealLocationsReachTheParser(t *testing.T) {
	useSourcetestTransport(t)
	row := realRow{
		ID: "bracket", SourceType: "greenhouse", Raw: json.RawMessage(`{"location":{"name":"Chile (Hybrid)"}}`),
	}
	takeRealDials()
	l := realLoaded{row: row, job: listRealOne(t, row, 1)}
	assertRealLoopbackOnly(t, takeRealDials())
	if got := interpretRealOne(t, geo.Unknown, l).got.WorkMode; got != "hybrid" {
		t.Errorf("work mode of %v = %q, want hybrid", l.job.Facts.Locations, got)
	}
}

func TestOffRealLoopbackFlagsOtherHosts(t *testing.T) {
	got := offRealLoopback([]string{"127.0.0.1:5000", "93.184.216.34:443", "boards-api.greenhouse.io:443", "garbage"})
	want := []string{"93.184.216.34:443", "boards-api.greenhouse.io:443", "garbage"}
	if !slices.Equal(got, want) {
		t.Errorf("offRealLoopback = %v, want %v", got, want)
	}
}

// TestRealDialWatchSeesAnOffLoopbackDial asks the watched dialer for an address that is not a local one. The
// sourcetest dialer refuses it with no network use; the watch must still record the address asked for.
func TestRealDialWatchSeesAnOffLoopbackDial(t *testing.T) {
	useSourcetestTransport(t)
	takeRealDials()
	tr, ok := baseTransport()
	if !ok {
		t.Fatal("http.DefaultTransport is not an *http.Transport")
	}
	if conn, err := tr.DialContext(context.Background(), "tcp", "93.184.216.34:443"); err == nil {
		_ = conn.Close()
		t.Fatal("a dial to a non-local address was not refused")
	}
	if bad := offRealLoopback(takeRealDials()); !slices.Equal(bad, []string{"93.184.216.34:443"}) {
		t.Errorf("the watch recorded %v for a dial to 93.184.216.34:443", bad)
	}
}

// realTextsIn lists every string in v, keys included.
func realTextsIn(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, item := range x {
			out = append(out, realTextsIn(item)...)
		}
		return out
	case map[string]any:
		var out []string
		for k, item := range x {
			out = append(out, k)
			out = append(out, realTextsIn(item)...)
		}
		return out
	}
	return nil
}

// realShapeProblems names what is wrong with the file, never what it holds.
func realShapeProblems(data []byte) []string {
	var top map[string]json.RawMessage
	var rows []map[string]any
	if json.Unmarshal(data, &top) != nil || json.Unmarshal(top["rows"], &rows) != nil {
		return []string{"the file is not an object with a rows list"}
	}
	var out []string
	if len(top) != 2 || top["fetched"] == nil {
		out = append(out, "the header is not exactly fetched and rows")
	}
	for i, row := range rows {
		if keys := slices.Sorted(maps.Keys(row)); !slices.Equal(keys, realRowFields) {
			out = append(out, fmt.Sprintf("row %d: fields are %v, want %v", i+1, keys, realRowFields))
		}
		answer, _ := row["expected"].(map[string]any)
		if keys := slices.Sorted(maps.Keys(answer)); !slices.Equal(keys, realAnswerFields) {
			out = append(out, fmt.Sprintf("row %d: expected holds %v, want %v", i+1, keys, realAnswerFields))
		}
		texts := realTextsIn(row)
		for _, trap := range realTextTraps {
			if slices.ContainsFunc(texts, trap.re.MatchString) {
				out = append(out, fmt.Sprintf("row %d holds %s", i+1, trap.kind))
			}
		}
	}
	return out
}

func TestRealJobsHoldNothingElse(t *testing.T) {
	if problems := realShapeProblems(readRealBytes(t)); len(problems) > 0 {
		t.Fatalf("%s: %v", realJobsFile, problems)
	}
	perSource, perStatus, ids := map[string]int{}, map[string]int{}, map[string]bool{}
	perSourceStatus := map[string]int{}
	for _, r := range readRealRows(t) {
		perSource[r.SourceType]++
		perStatus[r.Expected.Status]++
		perSourceStatus[r.SourceType+"/"+r.Expected.Status]++
		ids[r.ID] = true
	}
	if !maps.Equal(perSourceStatus, realStatusBySource) {
		t.Errorf("rows per source and expected status %v, want %v", perSourceStatus, realStatusBySource)
	}
	want := map[string]int{"greenhouse": 10, "lever": 10, "ashby": 10, "getonbrd": 10}
	if !maps.Equal(perSource, want) || len(ids) != realRows {
		t.Errorf("rows per source %v with %d ids, want %v with %d", perSource, len(ids), want, realRows)
	}
	wantStatus := map[string]int{geo.StatusEligible: realEligible, geo.StatusUnknown: realUnknown}
	if !maps.Equal(perStatus, wantStatus) {
		t.Errorf("rows per expected status %v, want %v", perStatus, wantStatus)
	}
}

// TestRealShapeCheckBites feeds the check files that break each rule; every one must be reported.
func TestRealShapeCheckBites(t *testing.T) {
	cases := map[string]string{
		"an extra field": fmt.Sprintf(realShapeTemplate, `"v"`, realCleanAnswer, `"r"`, `,"group":"g"`),
		"an extra answer field": fmt.Sprintf(
			realShapeTemplate,
			`"v"`,
			`{"status":"x","countries":[],"work_mode":"x","a":1}`,
			`"r"`,
			``,
		),
		"no work mode": fmt.Sprintf(realShapeTemplate, `"v"`, `{"status":"x","countries":[]}`, `"r"`, ``),
		"a URL in rule": fmt.Sprintf(
			realShapeTemplate,
			`"v"`,
			realCleanAnswer,
			`"see https://example.test/x"`,
			``,
		),
		"a URL in raw": fmt.Sprintf(realShapeTemplate, `"www.example.test"`, realCleanAnswer, `"r"`, ``),
		"an email":     fmt.Sprintf(realShapeTemplate, `"v"`, realCleanAnswer, `"write a@b.example"`, ``),
		"an ISO date":  fmt.Sprintf(realShapeTemplate, `"v"`, realCleanAnswer, `"on 2026-12-04"`, ``),
		"a slash date": fmt.Sprintf(realShapeTemplate, `"v"`, realCleanAnswer, `"on 4/12/2026"`, ``),
		"no header":    `{"rows":[]}`,
	}
	if problems := realShapeProblems(
		[]byte(fmt.Sprintf(realShapeTemplate, `"v"`, realCleanAnswer, `"r"`, ``)),
	); len(
		problems,
	) > 0 {
		t.Fatalf("a clean file is reported: %v", problems)
	}
	for name, data := range cases {
		if len(realShapeProblems([]byte(data))) == 0 {
			t.Errorf("%s is not reported", name)
		}
	}
}
