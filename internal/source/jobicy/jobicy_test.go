package jobicy_test

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/jobicy"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

const credit = "Jobicy"

func isJobPage(u string) bool { return source.IsBoardPage(u, "jobicy.com", "/jobs/") }

func TestJobicy_ContractTests(t *testing.T) {
	sourcetest.RunContractTests(t, sourcetest.Case{
		SourceKey:          "jobicy",
		NewAdapter:         func(c *source.Client) source.Source { return jobicy.New(c, credit) },
		Target:             source.FirstPage,
		FixtureDir:         "testdata",
		NormalJobCount:     6,
		AttributionType:    "job_board",
		AttributionName:    "Jobicy",
		LinkShape:          isJobPage,
		WrongLinkFixture:   "wrong_host.json",
		ExpectedRequestURI: "/api/jobs?count=100&geo=latam",
	})
}

func page(t *testing.T, fixture, target string) (source.Page, []string) {
	t.Helper()
	c, reqs, done := sourcetest.NewClientForFixture(t, "jobicy", filepath.Join("testdata", fixture))
	defer done()
	p, err := jobicy.New(c, credit).ListPage(context.Background(), target)
	if err != nil {
		t.Fatalf("ListPage: %v", err)
	}
	return p, reqs.URIs()
}

// Each job links to its Jobicy page with the credit, names its employer, and
// passes each jobGeo item on as a place.
func TestJobicy_LinkCreditPlaces(t *testing.T) {
	p, _ := page(t, "normal.json", source.FirstPage)
	places := map[string][]string{}
	for _, j := range p.Jobs {
		if j.Attribution.Credit != credit || j.Attribution.URL != j.URL || j.EmployerName == "" || j.PostedAt.IsZero() {
			t.Errorf("job %s: credit %q link %q employer %q posted %v",
				j.ExternalID, j.Attribution.Credit, j.URL, j.EmployerName, j.PostedAt)
		}
		places[j.ExternalID] = j.Facts.Locations
	}
	if !slices.Equal(places["168215"], []string{"LATAM", "Canada", "USA"}) {
		t.Errorf("multi-place jobGeo = %v", places["168215"])
	}
	if !slices.Equal(places["168174"], []string{"Costa Rica"}) {
		t.Errorf("one-place jobGeo = %v", places["168174"])
	}
}

// The reply's cursor is the next target while hasMore; a later page asks for
// it; a last page (hasMore false, nextCursor null) ends the walk.
func TestJobicy_CursorPaging(t *testing.T) {
	p, _ := page(t, "normal.json", source.FirstPage)
	if !p.HasNext || p.NextTarget == "" {
		t.Fatalf("HasNext=%v NextTarget=%q, want the reply's nextCursor", p.HasNext, p.NextTarget)
	}
	_, uris := page(t, "normal.json", "a+b")
	if want := "/api/jobs?count=100&geo=latam&cursor=a%2Bb"; len(uris) != 1 || uris[0] != want {
		t.Errorf("request = %v, want %q", uris, want)
	}
	if e, _ := page(t, "empty.json", source.FirstPage); e.HasNext {
		t.Error("hasMore false must end the walk")
	}
}

// A jobGeo of the wrong type is no usable place: the job is unknown, kept.
func TestJobicy_WrongGeoType(t *testing.T) {
	c, _, done := sourcetest.NewClientForBody(t, "jobicy", []byte(`{"jobs":[{"id":1,
		"url":"https://jobicy.com/jobs/1-invented","jobTitle":"Invented","jobGeo":["Brazil"]}]}`))
	defer done()
	p, err := jobicy.New(c, credit).ListPage(context.Background(), source.FirstPage)
	if err != nil || len(p.Jobs) != 1 || p.Jobs[0].Facts.Locations != nil || p.Jobs[0].ExternalID != "1" {
		t.Fatalf("got %+v, %v", p.Jobs, err)
	}
}
