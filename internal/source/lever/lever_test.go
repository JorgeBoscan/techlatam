package lever_test

import (
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/lever"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// isEmployerPage mirrors lever's own employer-page recognition, kept here
// only as the harness's LinkShape check -- the harness never knows this
// is Lever.
func isEmployerPage(rawURL string) bool {
	return strings.HasPrefix(rawURL, "https://jobs.lever.co/")
}

func TestLever_ContractTests(t *testing.T) {
	sourcetest.RunContractTests(t, sourcetest.Case{
		SourceKey:          "lever",
		NewAdapter:         func(c *source.Client) source.Source { return lever.New(c) },
		Target:             "invented-atlas",
		FixtureDir:         "testdata",
		NormalJobCount:     2,
		AttributionType:    "ats",
		AttributionName:    "Lever",
		LinkShape:          isEmployerPage,
		WrongLinkFixture:   "wrong_host.json",
		ExpectedRequestURI: "/v0/postings/invented-atlas?mode=json",
	})
}

// TestLever_DescriptionPassesThroughUntouched proves both of Lever's
// description shapes -- HTML and plain text -- reach RawDescription
// byte-for-byte: this adapter's own obligation (T023 step 4), not
// something the source-agnostic harness can express.
func TestLever_DescriptionPassesThroughUntouched(t *testing.T) {
	jobs := mustListNormal(t)
	wantByID := map[string]string{
		"a1": "<div>Atlas Robotics (a made-up company for tests) needs an SRE.</div>",
		"a2": "Atlas Robotics sales role (invented).",
	}
	found := map[string]bool{}
	for _, j := range jobs {
		want, ok := wantByID[j.ExternalID]
		if !ok {
			continue
		}
		found[j.ExternalID] = true
		if j.RawDescription != want {
			t.Errorf("job %s RawDescription = %q, want %q", j.ExternalID, j.RawDescription, want)
		}
	}
	for id := range wantByID {
		if !found[id] {
			t.Errorf("fixture posting %s not found among returned jobs", id)
		}
	}
}

// TestLever_EpochMillisecondsConvertCorrectly proves createdAt's
// epoch-millisecond date converts to the right wall-clock time (T023
// step 3), using the normal fixture's first posting.
func TestLever_EpochMillisecondsConvertCorrectly(t *testing.T) {
	want := time.UnixMilli(1735700000000).UTC()
	for _, j := range mustListNormal(t) {
		if j.ExternalID == "a1" {
			if !j.PostedAt.Equal(want) {
				t.Errorf("PostedAt = %s, want %s", j.PostedAt, want)
			}
			return
		}
	}
	t.Fatal("fixture posting a1 not found among returned jobs")
}

// TestLever_AbsentCreatedAtLeavesPostedAtZero proves a posting with no
// createdAt at all keeps PostedAt at its zero value rather than the
// 1970-01-01 a literal epoch-zero would otherwise produce (T023 step 3).
func TestLever_AbsentCreatedAtLeavesPostedAtZero(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "lever", "testdata/epoch_zero.json")
	defer cleanup()

	jobs, _, err := lever.New(client).List(t.Context(), "invented-atlas")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("len(jobs) = %d, want 1", len(jobs))
	}
	if !jobs[0].PostedAt.IsZero() {
		t.Errorf("PostedAt = %s, want the zero value for a posting with no createdAt", jobs[0].PostedAt)
	}
}

// TestLever_WrongTypedCreatedAtLeavesZero: a wrongly typed date drops only the date, never the job or the reply.
func TestLever_WrongTypedCreatedAtLeavesZero(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "lever", "testdata/wrong_date.json")
	defer cleanup()

	jobs, _, err := lever.New(client).List(t.Context(), "invented-atlas")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("len(jobs) = %d, want 1", len(jobs))
	}
	if !jobs[0].PostedAt.IsZero() {
		t.Errorf("PostedAt = %s, want the zero value for a posting with no createdAt", jobs[0].PostedAt)
	}
}

// TestLever_NoBoardCreditOnATSAttribution asserts an ATS posting's
// Attribution carries no board credit wording, since none is owed
// (docs/source-adapter-contract.md obligation 5).
func TestLever_NoBoardCreditOnATSAttribution(t *testing.T) {
	for _, j := range mustListNormal(t) {
		if j.Attribution.Credit != "" {
			t.Errorf("Attribution.Credit = %q, want empty: an ATS posting owes no board credit", j.Attribution.Credit)
		}
		if j.Attribution.Type != "ats" {
			t.Errorf("Attribution.Type = %q, want %q", j.Attribution.Type, "ats")
		}
	}
}

// TestLever_AlternateLeverHostAccepted proves the host filter does not
// over-reject: Lever's EU data-residency boards (jobs.eu.lever.co) are a
// legitimate employer-page host, distinct from the primary host asserted
// elsewhere, and must be accepted rather than silently rejected
// (docs/source-adapter-contract.md obligation 4, FR-007).
func TestLever_AlternateLeverHostAccepted(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "lever", "testdata/alt_host.json")
	defer cleanup()

	jobs, rejections, err := lever.New(client).List(t.Context(), "invented-atlas")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	if len(rejections) != 0 {
		t.Fatalf("rejections = %v, want none: jobs.eu.lever.co is a legitimate Lever host", rejections)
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
	client, _, cleanup := sourcetest.NewClientForFixture(t, "lever", "testdata/normal.json")
	defer cleanup()

	jobs, _, err := lever.New(client).List(t.Context(), "invented-atlas")
	if err != nil {
		t.Fatalf("List() = %v, want nil", err)
	}
	return jobs
}
