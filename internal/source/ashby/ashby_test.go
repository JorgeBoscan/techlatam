package ashby_test

import (
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/ashby"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// isEmployerPage mirrors ashby's own employer-page recognition, kept here
// only as the harness's LinkShape check -- the harness never knows this
// is Ashby.
func isEmployerPage(rawURL string) bool {
	return strings.HasPrefix(rawURL, "https://jobs.ashbyhq.com/")
}

func TestAshby_ContractTests(t *testing.T) {
	sourcetest.RunContractTests(t, sourcetest.Case{
		SourceKey:          "ashby",
		NewAdapter:         func(c *source.Client) source.Source { return ashby.New(c) },
		Target:             "invented-zenith",
		FixtureDir:         "testdata",
		NormalJobCount:     2,
		AttributionType:    "ats",
		AttributionName:    "Ashby",
		LinkShape:          isEmployerPage,
		WrongLinkFixture:   "wrong_host.json",
		ExpectedRequestURI: "/posting-api/job-board/invented-zenith?includeCompensation=true",
	})
}

// TestAshby_DescriptionPassesThroughUntouched proves descriptionHtml
// reaches RawDescription byte-for-byte: this adapter's own obligation,
// not something the source-agnostic harness can express (T027 step 3).
func TestAshby_DescriptionPassesThroughUntouched(t *testing.T) {
	const want = "<p>Build invented avionics platforms at Zenith Avionics (a made-up company for tests).</p>"

	jobs := mustListNormal(t)
	found := false
	for _, j := range jobs {
		if j.ExternalID == "job-2001" {
			found = true
			if j.RawDescription != want {
				t.Errorf("RawDescription = %q, want %q (untouched HTML)", j.RawDescription, want)
			}
		}
	}
	if !found {
		t.Fatal("fixture posting job-2001 not found among returned jobs")
	}
}

// TestAshby_NoBoardCreditOnATSAttribution asserts an ATS posting's
// Attribution carries no board credit wording, since none is owed at
// this layer (docs/source-adapter-contract.md obligation 5: "an adapter may
// leave Credit empty... WP08 T044 supplies it when it builds the stored
// object"), mirroring Greenhouse's and Lever's own, reviewed adapters
// (docs/DECISIONS.md records why this adapter does not hardcode
// "via Ashby" here despite an earlier reading suggesting it should).
func TestAshby_NoBoardCreditOnATSAttribution(t *testing.T) {
	for _, j := range mustListNormal(t) {
		if j.Attribution.Credit != "" {
			t.Errorf("Attribution.Credit = %q, want empty: an ATS posting owes no board credit at this layer",
				j.Attribution.Credit)
		}
		if j.Attribution.Type != "ats" {
			t.Errorf("Attribution.Type = %q, want %q", j.Attribution.Type, "ats")
		}
	}
}

// TestAshby_PostedAtFromFixture asserts PostedAt is the fixture's own
// publishedAt, not the moment this run collected the posting: normal.json's
// posting job-2001 states 2026-10-01T09:00:00-05:00.
func TestAshby_PostedAtFromFixture(t *testing.T) {
	want, err := time.Parse(time.RFC3339, "2026-10-01T09:00:00-05:00")
	if err != nil {
		t.Fatalf("parse want: %v", err)
	}
	for _, j := range mustListNormal(t) {
		if j.ExternalID == "job-2001" {
			if !j.PostedAt.Equal(want) {
				t.Errorf("PostedAt = %s, want %s", j.PostedAt, want)
			}
			return
		}
	}
	t.Fatal("fixture posting job-2001 not found among returned jobs")
}

// TestAshby_AbsentPostedAtLeavesZero proves a posting with no
// publishedAt at all keeps PostedAt at its zero value.
func TestAshby_AbsentPostedAtLeavesZero(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "ashby", "testdata/no_date.json")
	defer cleanup()

	jobs, _, err := ashby.New(client).List(t.Context(), "invented-zenith")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("len(jobs) = %d, want 1", len(jobs))
	}
	if !jobs[0].PostedAt.IsZero() {
		t.Errorf("PostedAt = %s, want the zero value for a posting with no publishedAt", jobs[0].PostedAt)
	}
}

// TestAshby_WrongTypedPostedAtLeavesZero: a wrongly typed date drops only the date, never the job or the reply.
func TestAshby_WrongTypedPostedAtLeavesZero(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "ashby", "testdata/wrong_date.json")
	defer cleanup()

	jobs, _, err := ashby.New(client).List(t.Context(), "invented-zenith")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("len(jobs) = %d, want 1", len(jobs))
	}
	if !jobs[0].PostedAt.IsZero() {
		t.Errorf("PostedAt = %s, want the zero value for a posting with no publishedAt", jobs[0].PostedAt)
	}
}

// TestAshby_AlternateAshbyHostAccepted proves the host filter does not
// over-reject: a legitimate ashbyhq.com subdomain other than
// jobs.ashbyhq.com must be accepted rather than silently rejected
// (docs/source-adapter-contract.md obligation 4, FR-007), mirroring
// Greenhouse's and Lever's own EU data-residency host tests.
func TestAshby_AlternateAshbyHostAccepted(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "ashby", "testdata/alt_host.json")
	defer cleanup()

	jobs, rejections, err := ashby.New(client).List(t.Context(), "invented-zenith")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(rejections) != 0 {
		t.Fatalf("rejections = %v, want none: an ashbyhq.com subdomain is a legitimate Ashby host", rejections)
	}
	if len(jobs) != 1 {
		t.Fatalf("len(jobs) = %d, want 1", len(jobs))
	}
}

// TestAshby_CompensationFixturePassesSalaryAsSent is T033: the compensation
// fixture's posting -- Ashby's reply includes a "compensation" object
// because includeCompensation=true is always set -- maps to a RawJob
// with exactly the same mapped fields as any other posting (the positive
// control: the test cannot pass by producing an empty posting) and its
// salary in Facts exactly as sent: no conversion, and the interval as the
// live reply words it ("1 YEAR").
func TestAshby_CompensationFixturePassesSalaryAsSent(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "ashby", "testdata/compensation.json")
	defer cleanup()

	jobs, rejections, err := ashby.New(client).List(t.Context(), "invented-zenith")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(rejections) != 0 {
		t.Fatalf("rejections = %v, want none", rejections)
	}
	if len(jobs) != 1 {
		t.Fatalf("len(jobs) = %d, want 1", len(jobs))
	}

	j := jobs[0]
	wantPostedAt, err := time.Parse(time.RFC3339, "2026-10-07T09:00:00-05:00")
	if err != nil {
		t.Fatalf("parse want: %v", err)
	}
	wantDescription := "<p>Zenith Avionics role with structured compensation in the reply " +
		"(a made-up company for tests).</p>"

	if j.ExternalID != "job-8001" {
		t.Errorf("ExternalID = %q, want %q", j.ExternalID, "job-8001")
	}
	if j.Title != "Compensation Included Role" {
		t.Errorf("Title = %q, want %q", j.Title, "Compensation Included Role")
	}
	if j.URL != "https://jobs.ashbyhq.com/invented-zenith/job-8001" {
		t.Errorf("URL = %q, want the fixture's own jobUrl", j.URL)
	}
	if j.RawDescription != wantDescription {
		t.Errorf("RawDescription = %q, want %q", j.RawDescription, wantDescription)
	}
	if !j.PostedAt.Equal(wantPostedAt) {
		t.Errorf("PostedAt = %s, want %s", j.PostedAt, wantPostedAt)
	}
	if j.EmployerName != "" {
		t.Errorf("EmployerName = %q, want empty: Ashby is an ATS source, never a board", j.EmployerName)
	}
	s := j.Facts.Salary
	if s == nil || s.Min == nil || s.Max == nil || *s.Min != 120000 || *s.Max != 150000 ||
		s.Currency != "USD" || s.Interval != "1 YEAR" {
		t.Errorf("Facts.Salary = %+v, want 120000 to 150000 USD per \"1 YEAR\", as sent", s)
	}
}

// mustListNormal is the normal fixture's fresh, direct Client call every
// test in this file above the shared harness needs; it duplicates none of
// the harness's assertions, only its setup.
func mustListNormal(t *testing.T) []source.RawJob {
	t.Helper()
	client, _, cleanup := sourcetest.NewClientForFixture(t, "ashby", "testdata/normal.json")
	defer cleanup()

	jobs, _, err := ashby.New(client).List(t.Context(), "invented-zenith")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	return jobs
}
