package getonbrd_test

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/getonbrd"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// minPaceInterval is the custom, fast rate fastRateClient configures for
// "getonbrd" in these tests -- small on purpose, per T031's own guidance
// ("using a small fixture rate so the test is fast"), so this test suite
// stays sub-second while still proving the rate limiter paces requests
// rather than letting them burst.
const minPaceInterval = 150 * time.Millisecond

// testCompanyID and testCompanyName are the company id and resolved
// name every "Meridian Freight Collective" fixture in testdata/ shares
// (its employer field is a JSON:API relationship object naming only
// this id -- Cycle 2, T077 -- not a name). Every test below that needs
// such a fixture's posting to actually resolve primes this pair through
// Adapter.PrimeCompanyName rather than letting a real request reach
// this test's one-fixture-body mock server, which cannot shape a
// different reply for the company endpoint than for the job list.
const (
	testCompanyID   = 1001
	testCompanyName = "Meridian Freight Collective"
)

// isOwnPage mirrors getonbrd's own posting-page recognition, kept here
// only as the harness's LinkShape check -- the harness never knows this
// is Get on Board.
func isOwnPage(rawURL string) bool {
	return strings.HasPrefix(rawURL, "https://www.getonbrd.com/jobs/")
}

func TestGetOnBrd_ContractTests(t *testing.T) {
	sourcetest.RunContractTests(t, sourcetest.Case{
		SourceKey: "getonbrd",
		NewAdapter: func(c *source.Client) source.Source {
			a := getonbrd.New(c, "Get on Board")
			a.PrimeCompanyName(testCompanyID, testCompanyName)
			return a
		},
		Target:           "1",
		FixtureDir:       "testdata",
		NormalJobCount:   2,
		AttributionType:  "job_board",
		AttributionName:  "Get on Board",
		LinkShape:        isOwnPage,
		WrongLinkFixture: "wrong_host.json",
		ExpectedRequestURI: "/api/v0/search/jobs?query=&page=1&per_page=50" +
			"&expand=%5B%22location_tenants%22%2C%22location_regions%22%2C%22location_cities%22%5D",
	})
}

// TestGetOnBrd_EmployerNameFromFixture is T029's positive control: every
// RawJob from a board fixture carries the posting's own employer,
// never "Get on Board".
func TestGetOnBrd_EmployerNameFromFixture(t *testing.T) {
	for _, j := range mustListNormal(t) {
		if j.EmployerName != "Meridian Freight Collective" {
			t.Errorf("EmployerName = %q, want %q (the employer, never the board)",
				j.EmployerName, "Meridian Freight Collective")
		}
	}
}

// TestGetOnBrd_EmployerIDFromFixture: the employer's id is attributes.company.data.id
// (testdata/normal.json:8 and :21, id 1001), kept as the opaque string a company entry
// matches (`getonbrd: 1001`), never derived from the name.
func TestGetOnBrd_EmployerIDFromFixture(t *testing.T) {
	jobs := mustListNormal(t)
	if len(jobs) == 0 {
		t.Fatal("the fixture gave no job")
	}
	for _, j := range jobs {
		if j.EmployerID != "1001" {
			t.Errorf("EmployerID = %q, want %q", j.EmployerID, "1001")
		}
	}
}

// TestGetOnBrd_PostedAtFromFixture is T075: the live endpoint's
// published_at is a Unix epoch integer, not a quoted RFC 3339 string
// (confirmed directly against the live endpoint, 2026-12-02:
// published_at: 1796069238, JSON type number). normal.json's posting
// logistics-coordinator-meridian-remote carries that exact value, so
// this asserts PostedAt decodes to the instant that epoch denotes --
// never the moment this run collected the posting, and never a decode
// error on a JSON number where a string was once expected.
func TestGetOnBrd_PostedAtFromFixture(t *testing.T) {
	want := time.Unix(1796069238, 0).UTC()
	for _, j := range mustListNormal(t) {
		if j.ExternalID == "logistics-coordinator-meridian-remote" {
			if !j.PostedAt.Equal(want) {
				t.Errorf("PostedAt = %s, want %s", j.PostedAt, want)
			}
			return
		}
	}
	t.Fatal("fixture posting logistics-coordinator-meridian-remote not found among returned jobs")
}

// TestGetOnBrd_AbsentPublishedAtLeavesZero proves a posting with no
// published_at at all keeps PostedAt at its zero value, mirroring
// Ashby's and Greenhouse's own no_date.json controls.
func TestGetOnBrd_AbsentPublishedAtLeavesZero(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/no_date.json")
	defer cleanup()

	adapter := getonbrd.New(client, "Get on Board")
	adapter.PrimeCompanyName(testCompanyID, testCompanyName)
	jobs, _, err := adapter.List(t.Context(), "1")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("len(jobs) = %d, want 1", len(jobs))
	}
	if !jobs[0].PostedAt.IsZero() {
		t.Errorf("PostedAt = %s, want the zero value for a posting with no published_at", jobs[0].PostedAt)
	}
}

// TestGetOnBrd_WrongTypedPublishedAtLeavesZero: a wrongly typed date drops only the date, never the job or the reply.
func TestGetOnBrd_WrongTypedPublishedAtLeavesZero(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/wrong_date.json")
	defer cleanup()

	adapter := getonbrd.New(client, "Get on Board")
	adapter.PrimeCompanyName(testCompanyID, testCompanyName)
	jobs, _, err := adapter.List(t.Context(), "1")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("len(jobs) = %d, want 1", len(jobs))
	}
	if !jobs[0].PostedAt.IsZero() {
		t.Errorf("PostedAt = %s, want the zero value for a posting with no published_at", jobs[0].PostedAt)
	}
}

// TestGetOnBrd_ZeroOrNegativePublishedAtLeavesZero proves a posting
// stating published_at: 0 or a negative integer leaves PostedAt at its
// zero value -- "the source states no date" -- rather than the
// year-1970 instant a literal epoch-zero would otherwise produce
// (mirrors Lever's TestLever_AbsentCreatedAtLeavesPostedAtZero, one step
// removed: there the zero case is an absent field, here it is a present
// but non-positive one).
func TestGetOnBrd_ZeroOrNegativePublishedAtLeavesZero(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/zero_published_at.json")
	defer cleanup()

	adapter := getonbrd.New(client, "Get on Board")
	adapter.PrimeCompanyName(testCompanyID, testCompanyName)
	jobs, _, err := adapter.List(t.Context(), "1")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(jobs) != 2 {
		t.Fatalf("len(jobs) = %d, want 2", len(jobs))
	}
	for _, j := range jobs {
		if !j.PostedAt.IsZero() {
			t.Errorf("ExternalID %q: PostedAt = %s, want the zero value for a non-positive published_at",
				j.ExternalID, j.PostedAt)
		}
	}
}

// TestGetOnBrd_MissingEmployerIsRejection is T029's original control,
// restored (maintainer's cycle-3 finding 3): a posting that names no
// company id at all -- the direct modern equivalent of the pre-Cycle-2
// fixture's inline `"company": ""` under the JSON:API relationship
// schema a live reply actually sends -- is a rejection, never a posting
// silently attributed to the board, and never a whole-page error. The
// other posting in the same reply, whose company id this test primes,
// must still store (the positive control in the same fixture). Cycle 2
// repurposed this fixture for the *failed-fetch* case instead, which
// deleted this control; TestGetOnBrd_CompanyFetchFailsIsRejection below
// now carries that case on its own fixture, since "no company id at
// all" and "a company id whose fetch fails" are genuinely different
// failure modes.
func TestGetOnBrd_MissingEmployerIsRejection(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/missing_employer.json")
	defer cleanup()

	adapter := getonbrd.New(client, "Get on Board")
	adapter.PrimeCompanyName(testCompanyID, testCompanyName)
	jobs, rejections, err := adapter.List(t.Context(), "1")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("len(jobs) = %d, want 1: the other posting in the same reply must still store", len(jobs))
	}
	if len(rejections) != 1 {
		t.Fatalf("len(rejections) = %d, want 1 naming the missing company id", len(rejections))
	}
	if rejections[0].Reason == "" {
		t.Error("Rejection has an empty Reason")
	}
	if !strings.Contains(rejections[0].Reason, "no company id") {
		t.Errorf("Rejection.Reason = %q, want it to say the posting has no company id", rejections[0].Reason)
	}
}

// TestGetOnBrd_CompanyFetchFailsIsRejection is Cycle 2's T077 negative
// case: a posting whose company id is present but whose fetch fails is
// a rejection naming the company id, never a posting silently
// attributed to the board, and never a whole-page error -- the other
// posting in the same reply, whose company id this test primes, must
// still store (the positive control in the same fixture). This is a
// separate fixture and failure mode from
// TestGetOnBrd_MissingEmployerIsRejection above: there the posting
// names no company id at all, so no request is ever made; here the
// posting names one, and that request's reply cannot be decoded.
func TestGetOnBrd_CompanyFetchFailsIsRejection(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/company_fetch_fails.json")
	defer cleanup()

	adapter := getonbrd.New(client, "Get on Board")
	adapter.PrimeCompanyName(testCompanyID, testCompanyName)
	jobs, rejections, err := adapter.List(t.Context(), "1")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("len(jobs) = %d, want 1: the other posting in the same reply must still store", len(jobs))
	}
	if len(rejections) != 1 {
		t.Fatalf("len(rejections) = %d, want 1 naming the failed company id", len(rejections))
	}
	if rejections[0].Reason == "" {
		t.Error("Rejection has an empty Reason")
	}
	if !strings.Contains(rejections[0].Reason, "9999") {
		t.Errorf("Rejection.Reason = %q, want it to name company id 9999", rejections[0].Reason)
	}
}

// TestGetOnBrd_MissingMetaIsError proves a reply whose "meta" key is
// absent, null or renamed (here, renamed to "pagination") is an error
// from ListPage, never a successful page with HasNext: false. The value-
// typed Meta this guards against decodes an absent key to its zero
// value {0, 0}, so 0 >= 0 would silently end a multi-page walk at page
// 1 and present a truncated reply as the board's complete output
// (FR-014) -- the same failure mode WP04's cycle-1 fix closed for the
// "data" array, one step removed.
func TestGetOnBrd_MissingMetaIsError(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/missing_meta.json")
	defer cleanup()

	page, err := getonbrd.New(client, "Get on Board").ListPage(t.Context(), "1")
	if err == nil {
		t.Fatalf("ListPage() = %+v, nil error, want an error: a renamed \"meta\" key must never read as "+
			"\"no further page\"", page)
	}
}

// TestGetOnBrd_NonPositivePageIsError proves a reply stating meta.page
// 0 alongside a total_pages greater than 1 is an error, never a page
// whose NextTarget a caller would compute as page 0 + 1 = "1" --
// re-requesting the very page that produced the reply, forever.
func TestGetOnBrd_NonPositivePageIsError(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/zero_page.json")
	defer cleanup()

	page, err := getonbrd.New(client, "Get on Board").ListPage(t.Context(), "1")
	if err == nil {
		t.Fatalf("ListPage() = %+v, nil error, want an error: meta.page 0 must never produce NextTarget \"1\"", page)
	}
}

// TestGetOnBrd_EmptyReplyStillHasNoNextPage proves an empty board
// (total_pages: 0, the real shape testdata/empty.json carries, still
// stating page: 1) is a legitimate, successful "no results" page, never
// rejected by the meta.page >= 1 guard the two tests above require.
func TestGetOnBrd_EmptyReplyStillHasNoNextPage(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/empty.json")
	defer cleanup()

	page, err := getonbrd.New(client, "Get on Board").ListPage(t.Context(), "1")
	if err != nil {
		t.Fatalf("ListPage() = %v, want nil: an empty board is not a decode error", err)
	}
	if page.HasNext {
		t.Error("page.HasNext = true, want false: total_pages 0 has no further page")
	}
	if len(page.Jobs) != 0 {
		t.Errorf("page.Jobs = %+v, want empty", page.Jobs)
	}
}

// TestGetOnBrd_LinkAndCreditFromConfig is T030: every posting links to
// Get on Board's own page, and Attribution.Credit is exactly the
// wording sources/limits.yaml's data-sample configures for this source
// -- loaded here through source.LoadLimits, never a literal matched by
// coincidence, so a future edit that hardcodes the wording in the
// adapter (drifting from the curated file) fails this test.
//
// The data-sample case alone cannot prove that: its wording, "Get on
// Board", is byte-identical to this adapter's own publisherName
// constant, so a hardcoded literal would pass it by coincidence. The
// second case below loads a temporary limits file carrying a sentinel
// wording the adapter could not have produced any other way than by
// reading a.credit, so a hardcoded literal fails it.
func TestGetOnBrd_LinkAndCreditFromConfig(t *testing.T) {
	limits := sourcetest.LimitsFor(t, nil)
	sl, ok := limits.Lookup("getonbrd")
	if !ok {
		t.Fatal(`data-sample limits has no source "getonbrd"`)
	}

	client, _, cleanup := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/normal.json")
	defer cleanup()

	adapter := getonbrd.New(client, sl.Attribution)
	adapter.PrimeCompanyName(testCompanyID, testCompanyName)
	jobs, _, err := adapter.List(t.Context(), "1")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(jobs) == 0 {
		t.Fatal("List() returned no jobs")
	}
	for _, j := range jobs {
		if !isOwnPage(j.URL) {
			t.Errorf("RawJob.URL = %q, want it on Get on Board's own page", j.URL)
		}
		if j.Attribution.Credit != sl.Attribution {
			t.Errorf("Attribution.Credit = %q, want %q, read from sources/limits.yaml -- never a literal here",
				j.Attribution.Credit, sl.Attribution)
		}
	}

	sentinelClient, sentinelCredit := sentinelConfigClient(t)
	sentinelAdapter := getonbrd.New(sentinelClient, sentinelCredit)
	sentinelAdapter.PrimeCompanyName(testCompanyID, testCompanyName)
	sentinelJobs, _, err := sentinelAdapter.List(t.Context(), "1")
	if err != nil {
		t.Fatalf("List() [sentinel config] = %v, want nil", err)
	}
	if len(sentinelJobs) == 0 {
		t.Fatal("List() [sentinel config] returned no jobs")
	}
	for _, j := range sentinelJobs {
		if j.Attribution.Credit != sentinelCredit {
			t.Errorf(
				"Attribution.Credit = %q, want %q (the sentinel from a temporary limits file, "+
					"which the adapter's own publisherName constant could never produce)",
				j.Attribution.Credit, sentinelCredit)
		}
	}
}

// sentinelConfigClient builds a *source.Client from a settings set whose
// getonbrd entry carries a sentinel attribution wording --
// deliberately not "Get on Board", the data-sample wording and this
// adapter's own publisherName constant -- so a test asserting
// Attribution.Credit equals it can only pass by reading a.credit, never
// by coincidence with a hardcoded literal (T030). Mirrors
// fastRateClient's shape; relies on a prior call in this test binary
// having already routed "www.getonbrd.com" to a running fixture server.
func sentinelConfigClient(t *testing.T) (*source.Client, string) {
	t.Helper()
	const sentinelAttribution = "Get on Board (config sentinel)"
	limits := sourcetest.LimitsFor(t, func(files fstest.MapFS) {
		const site = "settings/sites/getonbrd.yaml"
		text := string(files[site].Data)
		text = strings.Replace(text, "attribution: Get on Board", "attribution: "+sentinelAttribution, 1)
		text = strings.Replace(text, "rate: { requests: 20, per: 5s }", "rate: { requests: 5, per: 10ms }", 1)
		files[site] = &fstest.MapFile{Data: []byte(text)}
	})
	sl, ok := limits.Lookup("getonbrd")
	if !ok {
		t.Fatal(`sentinel fixture limits has no source "getonbrd"`)
	}
	if sl.Attribution != sentinelAttribution {
		t.Fatalf("sentinel fixture Attribution = %q, want %q", sl.Attribution, sentinelAttribution)
	}
	return source.NewClient(limits), sl.Attribution
}

// TestGetOnBrd_NoRequestToEmployerApplyLink is T032, the C-004 boundary.
// The verified real envelope's attributes object carries no apply link
// at all (just title, company, description, published_at and the
// fields C-002 forbids interpreting), so this adapter's job struct has
// no field to decode one into even if a future reply grew one. The
// positive control -- the board's own single request against the
// normal fixture still succeeds -- proves this test cannot pass by
// making no requests at all; the loop below proves the shared client,
// scoped to sourceKey "getonbrd", structurally cannot reach a real ATS
// host under this adapter's source key either, so an apply link could
// never be followed even by a future edit that tried to read one off a
// posting.
func TestGetOnBrd_NoRequestToEmployerApplyLink(t *testing.T) {
	client, reqs, cleanup := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/normal.json")
	defer cleanup()

	adapter := getonbrd.New(client, "Get on Board")
	adapter.PrimeCompanyName(testCompanyID, testCompanyName)
	jobs, rejections, err := adapter.List(t.Context(), "1")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(rejections) != 0 {
		t.Fatalf("rejections = %v, want none", rejections)
	}
	if len(jobs) == 0 {
		t.Fatal("len(jobs) = 0, want at least 1: the positive control -- the board's own request must still succeed")
	}
	if len(reqs.URIs()) != 1 {
		t.Fatalf("board fixture server saw %d request(s), want exactly 1", len(reqs.URIs()))
	}

	for _, employerURL := range []string{
		"https://boards-api.greenhouse.io/v1/boards/invented-meridian/jobs/999",
		"https://api.lever.co/v0/postings/invented-meridian",
		"https://api.ashbyhq.com/posting-api/job-board/invented-meridian",
	} {
		if _, getErr := client.Get(t.Context(), "getonbrd", employerURL); getErr == nil {
			t.Errorf("client.Get(getonbrd, %q) = nil error, want a rejection: an apply link must never be reachable",
				employerURL)
		}
	}
}

// TestGetOnBrd_MultiPageWalk_SequentialWithinRate is T031: three pages,
// walked one at a time through ListPage, each returning the next page's
// target and each page's own fixture server receiving exactly one
// request -- proving every posting across all three pages is returned
// exactly once, in ascending page order, and that the shared rate
// limiter paces every call rather than letting them burst.
func TestGetOnBrd_MultiPageWalk_SequentialWithinRate(t *testing.T) {
	_, reqs1, cleanup1 := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/page1.json")
	defer cleanup1()

	client := fastRateClient(t)
	adapter := getonbrd.New(client, "Get on Board")
	adapter.PrimeCompanyName(testCompanyID, testCompanyName)
	ctx := t.Context()

	start := time.Now()
	page1, err := adapter.ListPage(ctx, "1")
	t1 := time.Now()
	if err != nil {
		t.Fatalf("ListPage(page 1) = %v, want nil", err)
	}
	if !page1.HasNext || page1.NextTarget != "2" {
		t.Fatalf("page1: HasNext=%v NextTarget=%q, want true, \"2\"", page1.HasNext, page1.NextTarget)
	}
	if len(page1.Jobs) != 1 || page1.Jobs[0].ExternalID != "page-one-posting" {
		t.Fatalf("page1 jobs = %+v, want exactly page-one-posting", page1.Jobs)
	}
	if len(reqs1.URIs()) != 1 {
		t.Fatalf("page1 server saw %d request(s), want 1", len(reqs1.URIs()))
	}

	_, reqs2, cleanup2 := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/page2.json")
	defer cleanup2()
	closeIdleConnections(t)

	page2, err := adapter.ListPage(ctx, page1.NextTarget)
	t2 := time.Now()
	if err != nil {
		t.Fatalf("ListPage(page 2) = %v, want nil", err)
	}
	if !page2.HasNext || page2.NextTarget != "3" {
		t.Fatalf("page2: HasNext=%v NextTarget=%q, want true, \"3\"", page2.HasNext, page2.NextTarget)
	}
	if len(page2.Jobs) != 1 || page2.Jobs[0].ExternalID != "page-two-posting" {
		t.Fatalf("page2 jobs = %+v, want exactly page-two-posting", page2.Jobs)
	}
	if len(reqs1.URIs()) != 1 {
		t.Fatalf("page1 server saw a request after page1's own, want exactly 1 total: %v", reqs1.URIs())
	}
	if len(reqs2.URIs()) != 1 {
		t.Fatalf("page2 server saw %d request(s), want 1", len(reqs2.URIs()))
	}

	_, reqs3, cleanup3 := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/page3.json")
	defer cleanup3()
	closeIdleConnections(t)

	page3, err := adapter.ListPage(ctx, page2.NextTarget)
	t3 := time.Now()
	if err != nil {
		t.Fatalf("ListPage(page 3) = %v, want nil", err)
	}
	if page3.HasNext {
		t.Fatal("page3: HasNext = true, want false (the last page)")
	}
	if len(page3.Jobs) != 1 || page3.Jobs[0].ExternalID != "page-three-posting" {
		t.Fatalf("page3 jobs = %+v, want exactly page-three-posting", page3.Jobs)
	}
	if len(reqs2.URIs()) != 1 {
		t.Fatalf("page2 server saw a request after page2's own, want exactly 1 total: %v", reqs2.URIs())
	}
	if len(reqs3.URIs()) != 1 {
		t.Fatalf("page3 server saw %d request(s), want 1", len(reqs3.URIs()))
	}

	// Every page request ran through the one shared client and its one
	// rate limiter for "getonbrd" (burst 1, drained immediately at
	// construction): a walk that fanned requests out concurrently, or
	// paced them faster than the configured rate, would make at least
	// one of these gaps far shorter than minPaceInterval; a hang would
	// make one far longer.
	assertPaced(t, start, t1)
	assertPaced(t, t1, t2)
	assertPaced(t, t2, t3)
}

// TestGetOnBrd_CompanyFetch_GoesThroughSharedClient is the maintainer's
// cycle-3 finding 1: T077's own checkbox, "the name comes from
// /api/v0/companies/<id>, through *source.Client", was met in
// fetchCompanyName but asserted nowhere -- a swap for a bare
// http.NewRequestWithContext + http.DefaultClient.Do left the package
// 23/23 green, because the suite's one pacing assertion
// (TestGetOnBrd_MultiPageWalk_SequentialWithinRate, above) primes its
// one company id so no company request ever reaches the client.
//
// This fixture carries two *distinct* company ids, so one List() call
// makes three requests -- the job list plus one per company -- all
// through the one Adapter's client. Under fastRateClient's burst-1,
// 150ms rate (already drained at construction, so even the first
// request waits its turn), the shared limiter forces each request to
// wait for its own token: three sequential waits, at least two full
// intervals. A fetchCompanyName that bypassed the client straight to
// http.DefaultClient would only ever pay the one wait the job-list
// request takes -- about one interval, not two -- so the threshold
// below sits squarely between the two and catches the swap.
func TestGetOnBrd_CompanyFetch_GoesThroughSharedClient(t *testing.T) {
	_, reqs, cleanup := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/distinct_companies.json")
	defer cleanup()

	client := fastRateClient(t)
	adapter := getonbrd.New(client, "Get on Board")

	start := time.Now()
	jobs, rejections, err := adapter.List(t.Context(), "1")
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(jobs) != 0 || len(rejections) != 2 {
		t.Fatalf("jobs=%d rejections=%d, want 0 and 2: this fixture's one-body mock cannot shape a valid "+
			"company reply for either distinct id", len(jobs), len(rejections))
	}

	if uris := reqs.URIs(); len(uris) != 3 {
		t.Fatalf("fixture server saw %d request(s), want exactly 3: the job list plus one request per "+
			"distinct company id: %v", len(uris), uris)
	}

	const minThroughClientElapsed = 2 * minPaceInterval
	if elapsed < minThroughClientElapsed {
		t.Errorf("List() took %s for 3 requests under a burst-1, %s rate, want at least %s: every company "+
			"fetch must be paced by the same rate limiter as the job-list request, never a client of its own",
			elapsed, minPaceInterval, minThroughClientElapsed)
	}
	if elapsed > 5*time.Second {
		t.Errorf("List() took %s, want well under a second: a hang or runaway wait", elapsed)
	}
}

// closeIdleConnections evicts every pooled, idle connection from the
// shared http.DefaultTransport that sourcetest's dial interceptor
// installs process-wide (see its package doc). It exists for one
// mechanical reason: once this test's first page request opens a
// keep-alive connection to "www.getonbrd.com", Go's transport will reuse
// that live connection for the next request to the same apparent
// host:port rather than dialing again -- so swapping, via a second
// sourcetest.NewClientForFixture call, which local fixture server that
// hostname's dials resolve to has no effect until the stale connection
// is dropped and a fresh dial (and so a fresh lookup) happens. This
// calls only exported net/http API (http.DefaultTransport,
// (*http.Transport).CloseIdleConnections) and does not read or modify
// anything in package sourcetest.
func closeIdleConnections(t *testing.T) {
	t.Helper()
	tr, ok := http.DefaultTransport.(interface{ CloseIdleConnections() })
	if !ok {
		t.Fatalf("http.DefaultTransport is a %T, want one that closes idle connections (sourcetest's interceptor)",
			http.DefaultTransport)
	}
	tr.CloseIdleConnections()
}

func assertPaced(t *testing.T, from, to time.Time) {
	t.Helper()
	elapsed := to.Sub(from)
	if elapsed < minPaceInterval/2 {
		t.Errorf("elapsed %s between consecutive pages, want at least ~%s: the rate limiter must pace requests",
			elapsed, minPaceInterval)
	}
	if elapsed > 5*time.Second {
		t.Errorf("elapsed %s between consecutive pages, want well under a second: a hang or runaway wait", elapsed)
	}
}

// fastRateClient builds a *source.Client from the data-sample settings with
// "getonbrd" given a small, fast rate (T031: "using a small fixture rate so the
// test is fast") instead of the data-sample's real published rate, which would
// make this test correct but slow, and a single attempt per request. It
// shares the data-sample's host and relies on a prior call in this test
// binary (fastRateClient's caller) having already installed
// sourcetest's dial interceptor and routed that host to a fixture
// server.
func fastRateClient(t *testing.T) *source.Client {
	t.Helper()
	return source.NewClient(sourcetest.LimitsFor(t, func(files fstest.MapFS) {
		edit := func(path, old, replacement string) {
			text := string(files[path].Data)
			if !strings.Contains(text, old) {
				t.Fatalf("%s has no %q to change", path, old)
			}
			files[path] = &fstest.MapFile{Data: []byte(strings.Replace(text, old, replacement, 1))}
		}
		edit("settings/sites/getonbrd.yaml", "rate: { requests: 20, per: 5s }", "rate: { requests: 1, per: 150ms }")
		edit("settings/global.yaml", "max_attempts: 3", "max_attempts: 1")
	}))
}

// mustListNormal is the normal fixture's fresh, direct Client call every
// test in this file above the shared harness needs; it duplicates none
// of the harness's assertions, only its setup.
func mustListNormal(t *testing.T) []source.RawJob {
	t.Helper()
	client, _, cleanup := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/normal.json")
	defer cleanup()

	adapter := getonbrd.New(client, "Get on Board")
	adapter.PrimeCompanyName(testCompanyID, testCompanyName)
	jobs, _, err := adapter.List(t.Context(), "1")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	return jobs
}

// TestGetOnBrd_CompanyFetch_SharedAcrossPostings_OneRequest is Cycle 2's
// T077: two postings in the same reply naming the same company id (here
// 2002, deliberately not testCompanyID, so this test's mock is never
// primed and a real request happens) must cause exactly one request to
// the company endpoint, never one per posting. This test's one-fixture-
// body mock cannot shape a valid company reply for that request (it
// answers every request with same_company_twice.json's own job-list
// bytes), so both postings are rejected -- which doubles as the
// "failed company fetch rejects and counts, naming the id" control
// (T078) and proves the request count without needing a second, custom
// mock server.
func TestGetOnBrd_CompanyFetch_SharedAcrossPostings_OneRequest(t *testing.T) {
	client, reqs, cleanup := sourcetest.NewClientForFixture(t, "getonbrd", "testdata/same_company_twice.json")
	defer cleanup()

	jobs, rejections, err := getonbrd.New(client, "Get on Board").List(t.Context(), "1")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(jobs) != 0 {
		t.Fatalf("len(jobs) = %d, want 0: this fixture's shared company id cannot resolve against this mock",
			len(jobs))
	}
	if len(rejections) != 2 {
		t.Fatalf("len(rejections) = %d, want 2: both postings share the one company id that failed to resolve",
			len(rejections))
	}
	for _, r := range rejections {
		if !strings.Contains(r.Reason, "2002") {
			t.Errorf("Rejection.Reason = %q, want it to name company id 2002", r.Reason)
		}
	}

	uris := reqs.URIs()
	if len(uris) != 2 {
		t.Fatalf("fixture server saw %d request(s), want exactly 2: one job-list request and ONE company "+
			"request shared by both postings, never one company request per posting: %v", len(uris), uris)
	}
	if uris[1] != "/api/v0/companies/2002" {
		t.Errorf("second request URI = %q, want %q", uris[1], "/api/v0/companies/2002")
	}
}
