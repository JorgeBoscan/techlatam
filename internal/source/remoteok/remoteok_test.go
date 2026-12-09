package remoteok_test

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/remoteok"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

const credit = "Remote OK"

func isJobPage(u string) bool { return source.IsBoardPage(u, "remoteok.com", "/remote-jobs/") }

func TestRemoteOK_ContractTests(t *testing.T) {
	sourcetest.RunContractTests(t, sourcetest.Case{
		SourceKey:          "remoteok",
		NewAdapter:         func(c *source.Client) source.Source { return remoteok.New(c, credit) },
		Target:             source.FirstPage,
		FixtureDir:         "testdata",
		NormalJobCount:     6,
		AttributionType:    "job_board",
		AttributionName:    "Remote OK",
		LinkShape:          isJobPage,
		WrongLinkFixture:   "wrong_host.json",
		ExpectedRequestURI: "/api",
	})
}

func feed(t *testing.T, body []byte) source.Page {
	t.Helper()
	c, _, done := sourcetest.NewClientForBody(t, "remoteok", body)
	defer done()
	p, err := remoteok.New(c, credit).ListPage(context.Background(), source.FirstPage)
	if err != nil {
		t.Fatalf("ListPage: %v", err)
	}
	return p
}

// Each job links back to its Remote OK page with the credit, names its
// employer, keeps its place as sent and is one page with no next.
func TestRemoteOK_LinkCreditPlaces(t *testing.T) {
	c, _, done := sourcetest.NewClientForFixture(t, "remoteok", filepath.Join("testdata", "normal.json"))
	defer done()
	p, err := remoteok.New(c, credit).ListPage(context.Background(), source.FirstPage)
	if err != nil || p.HasNext {
		t.Fatalf("ListPage: %v, HasNext %v; want one page", err, p.HasNext)
	}
	places := map[string][]string{}
	for _, j := range p.Jobs {
		if j.Attribution.Credit != credit || j.Attribution.URL != j.URL || j.EmployerName == "" {
			t.Errorf("job %s: credit %q link %q employer %q", j.ExternalID, j.Attribution.Credit, j.URL, j.EmployerName)
		}
		places[j.ExternalID] = j.Facts.Locations
	}
	if !slices.Equal(places["1138774"], []string{"Worldwide"}) ||
		!slices.Equal(places["1138778"], []string{"US Only"}) {
		t.Errorf("places = %v", places)
	}
	if places["1138780"] != nil {
		t.Errorf("empty location = %v, want no place (unknown)", places["1138780"])
	}
}

// A bare "Remote" is no place; a salary of 0 is not stated; tags pass on.
func TestRemoteOK_RemoteWordZeroSalaryTags(t *testing.T) {
	p := feed(t, []byte(`[{"legal":"notice"},{"id":"1","url":"https://remoteOK.com/remote-jobs/invented-1",
		"position":"Invented","company":"Invented Co","location":" Remote ","salary_min":0,"salary_max":0,
		"tags":["go","aws"]}]`))
	if len(p.Jobs) != 1 {
		t.Fatalf("jobs = %d, want 1 (the legal notice is not a job)", len(p.Jobs))
	}
	f := p.Jobs[0].Facts
	if f.Locations != nil || f.Salary != nil || !slices.Equal(f.Tags, []string{"go", "aws"}) {
		t.Errorf("facts = %+v", f)
	}
}
