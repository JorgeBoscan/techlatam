package greenhouse_test

import (
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/greenhouse"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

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
		WrongLinkFixture:   "wrong_host.json",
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
// (contracts/source-adapter.md obligation 5, T022 step 4).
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
// own first_published_at, not the moment this run collected the posting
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
// first_published_at at all keeps PostedAt at its zero value, mirroring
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
		t.Errorf("PostedAt = %s, want the zero value for a posting with no first_published_at", jobs[0].PostedAt)
	}
}

// TestGreenhouse_AlternateGreenhouseHostAccepted proves the host filter
// does not over-reject: Greenhouse's EU data-residency boards
// (job-boards.eu.greenhouse.io) are a legitimate employer-page host,
// distinct from the primary host asserted elsewhere, and must be
// accepted rather than silently rejected (contracts/source-adapter.md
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
