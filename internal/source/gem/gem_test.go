package gem_test

import (
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/gem"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

const board = "tucan-works"

func TestGem_ContractTests(t *testing.T) {
	sourcetest.RunContractTests(t, sourcetest.Case{
		SourceKey:          "gem",
		NewAdapter:         func(c *source.Client) source.Source { return gem.New(c) },
		Target:             board,
		FixtureDir:         "testdata",
		NormalJobCount:     2,
		AttributionType:    "ats",
		AttributionName:    "Gem",
		LinkShape:          func(u string) bool { return strings.HasPrefix(u, "https://jobs.gem.com/"+board+"/") },
		WrongLinkFixture:   "no_link.json", // a foreign link is rewritten, not rejected
		ExpectedRequestURI: "/job_board/v0/" + board + "/job_posts/",
	})
}

func list(t *testing.T, fixture string) ([]source.RawJob, []source.Rejection, error) {
	t.Helper()
	client, _, cleanup := sourcetest.NewClientForFixture(t, "gem", "testdata/"+fixture)
	defer cleanup()
	return gem.New(client).List(t.Context(), board)
}

func TestGem_NullReplyIsAnError(t *testing.T) {
	if jobs, _, err := list(t, "null.json"); err == nil || len(jobs) != 0 {
		t.Fatalf("List(null) = %d jobs, %v; want an error", len(jobs), err)
	}
}

func TestGem_ForeignLinkBecomesCanonicalPostingURL(t *testing.T) {
	jobs, rejections, err := list(t, "wrong_host.json")
	if err != nil || len(rejections) != 0 || len(jobs) != 1 {
		t.Fatalf("List = %d jobs, %v rejections, %v; want 1 job", len(jobs), rejections, err)
	}
	const want = "https://jobs.gem.com/tucan-works/aW52ZW50ZWQ4"
	if jobs[0].URL != want || jobs[0].Attribution.URL != want {
		t.Errorf("URL = %q, Attribution.URL = %q; want both %q", jobs[0].URL, jobs[0].Attribution.URL, want)
	}
}

func TestGem_FieldsAndFactsAsSent(t *testing.T) {
	jobs, _, err := list(t, "normal.json")
	if err != nil || len(jobs) == 0 {
		t.Fatalf("List = %d jobs, %v", len(jobs), err)
	}
	j := jobs[0]
	wantDate := time.Date(2026, 10, 2, 9, 30, 0, 0, time.UTC)
	switch {
	case j.ExternalID != "aW52ZW50ZWQ1" || j.Title != "Backend Engineer":
		t.Errorf("ExternalID, Title = %q, %q", j.ExternalID, j.Title)
	case !strings.HasPrefix(j.RawDescription, "<p>Build invented things"):
		t.Errorf("RawDescription = %q, want the HTML content untouched", j.RawDescription)
	case !j.PostedAt.Equal(wantDate):
		t.Errorf("PostedAt = %s, want first_published_at %s", j.PostedAt, wantDate)
	case j.Facts.WorkMode != "remote" || j.Facts.Department != "Engineering":
		t.Errorf("WorkMode, Department = %q, %q", j.Facts.WorkMode, j.Facts.Department)
	case len(j.Facts.Locations) != 2 || j.Facts.Locations[0] != "Bogotá, Colombia":
		t.Errorf("Locations = %q, want location.name then the office's", j.Facts.Locations)
	case j.Attribution.Credit != "":
		t.Errorf("Credit = %q, want none for an ATS", j.Attribution.Credit)
	}
}

func TestGem_EmploymentTypeFromTheFixture(t *testing.T) {
	jobs, _, err := list(t, "normal.json")
	if err != nil || len(jobs) == 0 {
		t.Fatalf("List = %d jobs, %v", len(jobs), err)
	}
	if got := jobs[0].Facts.EmploymentType; got != "full_time" {
		t.Errorf("EmploymentType = %q, want employment_type as sent", got)
	}
}
