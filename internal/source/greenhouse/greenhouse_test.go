package greenhouse_test

import (
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/greenhouse"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// liveShapedReply is one posting shaped like Greenhouse's live reply
// (research.md): first_published is present, first_published_at is absent,
// and updated_at holds a different instant. Invented values.
const liveShapedReply = `{"jobs":[{
  "id": 7001,
  "title": "Data Engineer",
  "absolute_url": "https://job-boards.greenhouse.io/invented-nebula/jobs/7001",
  "content": "<p>Invented posting.</p>",
  "first_published": "2026-09-15T08:30:00-04:00",
  "updated_at": "2026-11-20T10:00:00-05:00",
  "location": { "name": "Remote, Canada; Remote, United States" }
}]}`

// isEmployerPage mirrors greenhouse's own employer-page recognition, kept
// here only as the harness's LinkShape check -- the harness never knows
// this is Greenhouse.
func isEmployerPage(rawURL string) bool {
	return strings.HasPrefix(rawURL, "https://job-boards.greenhouse.io/")
}

func TestGreenhouse_ContractTests(t *testing.T) {
	sourcetest.RunContractTests(t, sourcetest.Case{
		SourceKey:          "greenhouse",
		NewAdapter:         func(c *source.Client) source.Source { return greenhouse.New(c) },
		Target:             "invented-nebula",
		FixtureDir:         "testdata",
		NormalJobCount:     2,
		AttributionType:    "ats",
		AttributionName:    "Greenhouse",
		LinkShape:          isEmployerPage,
		WrongLinkFixture:   "no_link.json", // a foreign link is rewritten, not rejected
		ExpectedRequestURI: "/v1/boards/invented-nebula/jobs?content=true",
	})
}

// TestGreenhouse_HTMLDescriptionPassesThroughUntouched proves content=true's
// HTML reaches RawDescription byte-for-byte: this adapter's own obligation,
// not something the source-agnostic harness can express (T025).
func TestGreenhouse_HTMLDescriptionPassesThroughUntouched(t *testing.T) {
	const want = "<p>Build invented things at Nebula Labs (a made-up company for tests).</p>"

	jobs := mustListNormal(t)
	found := false
	for _, j := range jobs {
		if j.ExternalID == "1001" {
			found = true
			if j.RawDescription != want {
				t.Errorf("RawDescription = %q, want %q (untouched HTML)", j.RawDescription, want)
			}
		}
	}
	if !found {
		t.Fatal("fixture posting 1001 not found among returned jobs")
	}
}

// TestGreenhouse_NoBoardCreditOnATSAttribution asserts an ATS posting's
// Attribution carries no board credit wording, since none is owed
// (docs/source-adapter-contract.md obligation 5, T022 step 4).
func TestGreenhouse_NoBoardCreditOnATSAttribution(t *testing.T) {
	for _, j := range mustListNormal(t) {
		if j.Attribution.Credit != "" {
			t.Errorf("Attribution.Credit = %q, want empty: an ATS posting owes no board credit", j.Attribution.Credit)
		}
		if j.Attribution.Type != "ats" {
			t.Errorf("Attribution.Type = %q, want %q", j.Attribution.Type, "ats")
		}
	}
}

// TestGreenhouse_PostedAtFromFixture asserts PostedAt is the fixture's
// own first_published, not the moment this run collected the posting
// (T022 step 3, Review Guidance): normal.json's posting 1001 states
// 2026-10-01T09:00:00-05:00.
func TestGreenhouse_PostedAtFromFixture(t *testing.T) {
	want, err := time.Parse(time.RFC3339, "2026-10-01T09:00:00-05:00")
	if err != nil {
		t.Fatalf("parse want: %v", err)
	}
	for _, j := range mustListNormal(t) {
		if j.ExternalID == "1001" {
			if !j.PostedAt.Equal(want) {
				t.Errorf("PostedAt = %s, want %s", j.PostedAt, want)
			}
			return
		}
	}
	t.Fatal("fixture posting 1001 not found among returned jobs")
}

// TestGreenhouse_AbsentPostedAtLeavesZero proves a posting with no
// first_published at all keeps PostedAt at its zero value, mirroring
// Lever's TestLever_AbsentCreatedAtLeavesPostedAtZero, so the same
// substitution (parseDate returning time.Now()) that passes on Lever's
// side cannot pass on Greenhouse's.
func TestGreenhouse_AbsentPostedAtLeavesZero(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "greenhouse", "testdata/no_date.json")
	defer cleanup()

	jobs, _, err := greenhouse.New(client).List(t.Context(), "invented-nebula")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("len(jobs) = %d, want 1", len(jobs))
	}
	if !jobs[0].PostedAt.IsZero() {
		t.Errorf("PostedAt = %s, want the zero value for a posting with no first_published", jobs[0].PostedAt)
	}
}

// TestGreenhouse_AlternateGreenhouseHostAccepted proves the host filter
// does not over-reject: Greenhouse's EU data-residency boards
// (job-boards.eu.greenhouse.io) are a legitimate employer-page host,
// distinct from the primary host asserted elsewhere, and must be
// accepted rather than silently rejected (docs/source-adapter-contract.md
// obligation 4, FR-007).
func TestGreenhouse_AlternateGreenhouseHostAccepted(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "greenhouse", "testdata/alt_host.json")
	defer cleanup()

	jobs, rejections, err := greenhouse.New(client).List(t.Context(), "invented-nebula")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(rejections) != 0 {
		t.Fatalf("rejections = %v, want none: job-boards.eu.greenhouse.io is a legitimate Greenhouse host", rejections)
	}
	if len(jobs) != 1 {
		t.Fatalf("len(jobs) = %d, want 1", len(jobs))
	}
}

// TestGreenhouse_ForeignLinkBecomesCanonicalBoardURL: a posting whose
// absolute_url is the company's own careers site is kept, linked through
// Greenhouse's canonical board URL built from the trusted host, the board
// token and the posting id -- never the host the reply chose (maintainer,
// 2026-12-05; supersedes the 2026-11-30 rejection).
func TestGreenhouse_ForeignLinkBecomesCanonicalBoardURL(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "greenhouse", "testdata/wrong_host.json")
	defer cleanup()

	jobs, rejections, err := greenhouse.New(client).List(t.Context(), "invented-nebula")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(rejections) != 0 || len(jobs) != 1 {
		t.Fatalf("got %d jobs, rejections %v; want 1 job and no rejections", len(jobs), rejections)
	}
	const want = "https://job-boards.greenhouse.io/invented-nebula/jobs/3001"
	if jobs[0].URL != want || jobs[0].Attribution.URL != want {
		t.Errorf("URL = %q, Attribution.URL = %q; want both %q", jobs[0].URL, jobs[0].Attribution.URL, want)
	}
}

// mustListNormal is the normal fixture's fresh, direct Client call every
// test in this file above the shared harness needs; it duplicates none of
// the harness's assertions, only its setup.
func mustListNormal(t *testing.T) []source.RawJob {
	t.Helper()
	client, _, cleanup := sourcetest.NewClientForFixture(t, "greenhouse", "testdata/normal.json")
	defer cleanup()

	jobs, _, err := greenhouse.New(client).List(t.Context(), "invented-nebula")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	return jobs
}

// TestGreenhouse_PostedAtIsFirstPublished is the live-shaped control:
// PostedAt is first_published, never first_published_at (which the live
// reply does not carry) and never updated_at (a different instant).
func TestGreenhouse_PostedAtIsFirstPublished(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForBody(t, "greenhouse", []byte(liveShapedReply))
	defer cleanup()

	jobs, _, err := greenhouse.New(client).List(t.Context(), "invented-nebula")
	if err != nil || len(jobs) != 1 {
		t.Fatalf("List() = %d jobs, %v, want 1 job and nil", len(jobs), err)
	}
	want, _ := time.Parse(time.RFC3339, "2026-09-15T08:30:00-04:00")
	if !jobs[0].PostedAt.Equal(want) {
		t.Errorf("PostedAt = %s, want first_published %s", jobs[0].PostedAt, want)
	}
}

// TestGreenhouse_EscapedContentPassesThroughUntouched: Greenhouse's boards API sends content entity-escaped
// (&lt;h2&gt;...). The adapter keeps it byte-for-byte; turning it into readable text is internal/ingest's job.
func TestGreenhouse_EscapedContentPassesThroughUntouched(t *testing.T) {
	const wantPrefix = "&lt;h2&gt;&lt;strong&gt;Who we are&lt;/strong&gt;&lt;/h2&gt;"

	client, _, cleanup := sourcetest.NewClientForFixture(t, "greenhouse", "testdata/escaped_content.json")
	defer cleanup()

	jobs, _, err := greenhouse.New(client).List(t.Context(), "invented-nebula")
	if err != nil || len(jobs) != 1 {
		t.Fatalf("List() = %d jobs, %v; want 1, nil", len(jobs), err)
	}

	got := jobs[0].RawDescription
	if !strings.HasPrefix(got, wantPrefix) || !strings.Contains(got, "&amp;nbsp;") ||
		!strings.Contains(got, "&amp;amp;") {
		t.Errorf("RawDescription = %q, want the escaped content untouched", got)
	}
}
