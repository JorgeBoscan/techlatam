package himalayas_test

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/himalayas"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

const credit = "Himalayas"

func isJobPage(u string) bool { return source.IsBoardPage(u, "himalayas.app", "/companies/") }

func TestHimalayas_ContractTests(t *testing.T) {
	sourcetest.RunContractTests(t, sourcetest.Case{
		SourceKey:          "himalayas",
		NewAdapter:         func(c *source.Client) source.Source { return himalayas.New(c, credit) },
		Target:             source.FirstPage,
		FixtureDir:         "testdata",
		NormalJobCount:     5,
		AttributionType:    "job_board",
		AttributionName:    "Himalayas",
		LinkShape:          isJobPage,
		WrongLinkFixture:   "wrong_host.json",
		ExpectedRequestURI: "/jobs/api?limit=20",
	})
}

func page(t *testing.T, fixture, target string) (source.Page, []string) {
	t.Helper()
	c, reqs, done := sourcetest.NewClientForFixture(t, "himalayas", filepath.Join("testdata", fixture))
	defer done()
	p, err := himalayas.New(c, credit).ListPage(context.Background(), target)
	if err != nil {
		t.Fatalf("ListPage: %v", err)
	}
	return p, reqs.URIs()
}

// Every job links to its Himalayas applicationLink (the only apply link its
// terms allow), credits Himalayas and names its employer, never Himalayas.
func TestHimalayas_LinkCreditEmployer(t *testing.T) {
	p, _ := page(t, "normal.json", source.FirstPage)
	j := p.Jobs[0]
	want := "https://himalayas.app/companies/axios/jobs/reporter-axios-tallahassee?utm_source=api"
	if j.URL != want || j.Attribution.URL != want {
		t.Errorf("URL = %q, Attribution.URL = %q, want the applicationLink %q", j.URL, j.Attribution.URL, want)
	}
	if j.Attribution.Credit != credit || j.EmployerName != "Axios" || j.EmployerID != "axios" {
		t.Errorf("credit %q employer %q id %q", j.Attribution.Credit, j.EmployerName, j.EmployerID)
	}
	if j.PostedAt.IsZero() || j.Facts.Salary == nil || j.Facts.Salary.Currency != "USD" {
		t.Errorf("PostedAt %v salary %+v, want the sent date and salary", j.PostedAt, j.Facts.Salary)
	}
}

// Countries pass on as sent; an empty list is the API's documented
// "worldwide"; a missing one is no place (unknown).
func TestHimalayas_Places(t *testing.T) {
	p, _ := page(t, "normal.json", source.FirstPage)
	got := map[string][]string{}
	for _, j := range p.Jobs {
		got[j.EmployerID] = j.Facts.Locations
	}
	if !slices.Equal(got["lightfarm-studios"], []string{"Brazil"}) {
		t.Errorf("Brazil job places = %v", got["lightfarm-studios"])
	}
	if !slices.Equal(got["micro1"], []string{"worldwide"}) {
		t.Errorf("empty locationRestrictions = %v, want [worldwide]", got["micro1"])
	}

	c, _, done := sourcetest.NewClientForBody(t, "himalayas", []byte(`{"jobs":[{"title":"Invented",
		"applicationLink":"https://himalayas.app/companies/x/jobs/y","guid":"g"}]}`))
	defer done()
	q, err := himalayas.New(c, credit).ListPage(context.Background(), source.FirstPage)
	if err != nil || len(q.Jobs) != 1 || q.Jobs[0].Facts.Locations != nil {
		t.Fatalf("missing locationRestrictions: %+v, %v; want one job with no place", q.Jobs, err)
	}
}

// The cursor the reply sends is the next target, and a later page asks for it.
func TestHimalayas_CursorPaging(t *testing.T) {
	p, _ := page(t, "normal.json", source.FirstPage)
	if !p.HasNext || p.NextTarget == "" {
		t.Fatalf("first page HasNext=%v NextTarget=%q, want the reply's nextCursor", p.HasNext, p.NextTarget)
	}
	_, uris := page(t, "normal.json", "abc+/=")
	if want := "/jobs/api?limit=20&cursor=abc%2B%2F%3D"; len(uris) != 1 || uris[0] != want {
		t.Errorf("request = %v, want %q", uris, want)
	}
	if e, _ := page(t, "empty.json", source.FirstPage); e.HasNext {
		t.Error("a reply without nextCursor must end the walk")
	}
}
