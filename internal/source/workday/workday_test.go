package workday_test

import (
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
	"github.com/JorgeBoscan/techlatam/internal/source/workday"
)

// target is the data-sample company's id: host, then site name.
const (
	target   = "arrayan.wd5.myworkdayjobs.com/Careers"
	listURI  = "/wday/cxs/arrayan/Careers/jobs"
	jobsBase = "https://arrayan.wd5.myworkdayjobs.com/Careers/job/"
)

func TestWorkday_ContractTests(t *testing.T) {
	sourcetest.RunContractTests(t, sourcetest.Case{
		SourceKey:          "workday",
		NewAdapter:         func(c *source.Client) source.Source { return workday.New(c) },
		Target:             target,
		FixtureDir:         "testdata",
		DetailFixture:      "detail.json",
		NormalJobCount:     2,
		AttributionType:    "ats",
		AttributionName:    "Workday",
		LinkShape:          func(u string) bool { return strings.HasPrefix(u, jobsBase) },
		WrongLinkFixture:   "wrong_link.json",
		ExpectedRequestURI: listURI,
	})
}

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name) //nolint:gosec // test fixture under this package
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func list(t *testing.T, pages ...string) ([]source.RawJob, *sourcetest.Requests, error) {
	t.Helper()
	bodies := make([][]byte, len(pages))
	for i, p := range pages {
		bodies[i] = read(t, p)
	}
	client, reqs, cleanup := sourcetest.NewClientForPages(t, "workday", bodies...)
	defer cleanup()
	jobs, _, err := workday.New(client).List(t.Context(), target)
	return jobs, reqs, err
}

// The list call is a POST of the documented paging body; each posting's
// detail is a GET of its externalPath under the same site.
func TestWorkday_RequestsAndFields(t *testing.T) {
	jobs, reqs, err := list(t, "normal.json", "detail.json")
	if err != nil || len(jobs) != 2 {
		t.Fatalf("List = %d jobs, %v", len(jobs), err)
	}
	uris, bodies := reqs.URIs(), reqs.Bodies()
	if bodies[0] != `{"appliedFacets":{},"limit":20,"offset":0,"searchText":""}` {
		t.Errorf("list body = %s", bodies[0])
	}
	// Details run concurrently, so their order is not fixed.
	detail := listURI[:len(listURI)-len("/jobs")] + "/job/Bogota/Backend-Engineer_R1001"
	if !slices.Contains(uris[1:], detail) || slices.ContainsFunc(bodies[1:], func(b string) bool { return b != "" }) {
		t.Errorf("detail requests = %q %q, want a GET of %s", uris[1:], bodies[1:], detail)
	}
	j := jobs[0]
	switch {
	case j.URL != jobsBase+"Bogota/Backend-Engineer_R1001" || j.ExternalID != "/job/Bogota/Backend-Engineer_R1001":
		t.Errorf("URL, ExternalID = %q, %q", j.URL, j.ExternalID)
	case j.Title != "Backend Engineer" || !strings.HasPrefix(j.RawDescription, "<p>Build invented things"):
		t.Errorf("Title, RawDescription = %q, %q", j.Title, j.RawDescription)
	case !j.PostedAt.Equal(time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)):
		t.Errorf("PostedAt = %s, want startDate", j.PostedAt)
	case strings.Join(j.Facts.Locations, "|") != "Bogota|Medellin|Cali|Colombia":
		t.Errorf("Locations = %q", j.Facts.Locations)
	case strings.Join(j.Facts.CountryCodes, "|") != "CO":
		t.Errorf("CountryCodes = %q", j.Facts.CountryCodes)
	}
}

// Paging follows the first page's total: 25 postings take a page of 20 and a
// page at offset 20, and later pages' total (Workday sends 0) is ignored.
func TestWorkday_PagesByFirstTotal(t *testing.T) {
	jobs, reqs, err := list(t, "page_full.json", "page_rest.json", "detail.json")
	if err != nil || len(jobs) != 25 {
		t.Fatalf("List = %d jobs, %v; want 25", len(jobs), err)
	}
	if b := reqs.Bodies()[1]; !strings.Contains(b, `"offset":20`) {
		t.Errorf("second list body = %s, want offset 20", b)
	}
}

// An unexpected detail shape fails closed, keeping nothing unverified.
func TestWorkday_DetailOfAnotherShapeIsAnError(t *testing.T) {
	jobs, _, err := list(t, "normal.json", "detail_wrong_shape.json")
	if err == nil || len(jobs) != 0 {
		t.Fatalf("List = %d jobs, %v; want an error", len(jobs), err)
	}
}

// A challenge page served with 200 is not JSON: the task fails.
func TestWorkday_HTMLReplyIsAnError(t *testing.T) {
	if jobs, _, err := list(t, "challenge.html"); err == nil || len(jobs) != 0 {
		t.Fatalf("List = %d jobs, %v; want an error", len(jobs), err)
	}
}

func TestWorkday_TargetOffWorkdayRefusedBeforeAnyRequest(t *testing.T) {
	client, reqs, cleanup := sourcetest.NewClientForFixture(t, "workday", "testdata/normal.json")
	defer cleanup()
	bad := []string{"evil.example/Careers", "arrayan.wd5.myworkdayjobs.com", "a.wd5.myworkdayjobs.com/x/y"}
	for _, bad := range bad {
		if _, _, err := workday.New(client).List(t.Context(), bad); err == nil {
			t.Errorf("List(%q) = nil error, want a refusal", bad)
		}
	}
	if n := len(reqs.URIs()); n != 0 {
		t.Errorf("requests = %d, want 0", n)
	}
}

// A posting whose detail is gone (404) between list and detail is rejected;
// the walk goes on and the run is not failed.
func TestWorkday_DetailGoneRejectsThatPostingOnly(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForReplies(t, "workday",
		sourcetest.Reply{Status: http.StatusOK, Body: read(t, "normal.json")},
		sourcetest.Reply{Status: http.StatusNotFound, Body: []byte(`{}`)},
		sourcetest.Reply{Status: http.StatusOK, Body: read(t, "detail.json")})
	defer cleanup()

	jobs, rejections, err := workday.New(client).List(t.Context(), target)
	if err != nil || len(jobs) != 1 || len(rejections) != 1 {
		t.Fatalf("List = %d jobs, %v rejections, %v; want 1 job, 1 rejection, nil", len(jobs), rejections, err)
	}
	if rejections[0].ExternalID == jobs[0].ExternalID {
		t.Errorf("posting %q both rejected and kept", jobs[0].ExternalID)
	}
}

// A list at Workday's own cap (a total of 2,000) hides postings past it: what
// was read comes back with an error, so the run stores it as partial and
// closes nothing.
func TestWorkday_CappedListIsAPartialResult(t *testing.T) {
	empty := `{"total":0,"jobPostings":[]}`
	client, _, cleanup := sourcetest.NewClientForPages(t, "workday",
		read(t, "list_capped.json"), []byte(empty), read(t, "detail.json"))
	defer cleanup()

	jobs, _, err := workday.New(client).List(t.Context(), target)
	if err == nil || len(jobs) != 2 {
		t.Fatalf("List = %d jobs, %v; want both postings read and an error", len(jobs), err)
	}
}

// Detail calls overlap (up to the per-host cap, still under the shared rate
// limit): five details that each take 1s finish well under the 5s one at a
// time would need.
func TestWorkday_DetailsRunConcurrently(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForReplies(t, "workday",
		sourcetest.Reply{Status: http.StatusOK, Body: read(t, "page_rest.json")},
		sourcetest.Reply{Status: http.StatusOK, Body: read(t, "detail.json"), Delay: time.Second})
	defer cleanup()

	start := time.Now()
	jobs, _, err := workday.New(client).List(t.Context(), target)
	if err != nil || len(jobs) != 5 {
		t.Fatalf("List = %d jobs, %v; want 5", len(jobs), err)
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("five 1s details took %s: they ran one at a time", took)
	}
}

// A challenge on a later list page ends the task at once: no detail call
// follows a challenge, though the first page was read.
func TestWorkday_ChallengedListMakesNoDetailCall(t *testing.T) {
	client, reqs, cleanup := sourcetest.NewClientForReplies(t, "workday",
		sourcetest.Reply{Status: http.StatusOK, Body: read(t, "page_full.json")},
		sourcetest.Reply{Status: http.StatusTooManyRequests, Body: read(t, "challenge.html")})
	defer cleanup()

	jobs, _, err := workday.New(client).List(t.Context(), target)
	if !errors.Is(err, source.ErrChallenge) || len(jobs) != 0 {
		t.Fatalf("List = %d jobs, %v; want a challenge error and no jobs", len(jobs), err)
	}
	if n := len(reqs.URIs()); n != 2 {
		t.Errorf("%d requests, want the 2 list calls only", n)
	}
}

func TestWorkday_EmploymentTypeFromTimeType(t *testing.T) {
	jobs, _, err := list(t, "normal.json", "detail.json")
	if err != nil || len(jobs) == 0 {
		t.Fatalf("List = %d jobs, %v", len(jobs), err)
	}
	if got := jobs[0].Facts.EmploymentType; got != "Full time" {
		t.Errorf("EmploymentType = %q, want timeType as sent", got)
	}
}
