package teamtailor_test

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
	"github.com/JorgeBoscan/techlatam/internal/source/teamtailor"
)

// site is the data-sample company's career-site host: the configured,
// trusted host this adapter calls and keeps links on.
const site = "careers.ceiba-studio.example"

func TestTeamtailor_ContractTests(t *testing.T) {
	sourcetest.RunContractTests(t, sourcetest.Case{
		SourceKey:          "teamtailor",
		NewAdapter:         func(c *source.Client) source.Source { return teamtailor.New(c, nil) },
		Target:             site,
		FixtureDir:         "testdata",
		FixtureExt:         ".xml",
		NormalJobCount:     2,
		AttributionType:    "ats",
		AttributionName:    "Teamtailor",
		LinkShape:          func(u string) bool { return strings.HasPrefix(u, "https://"+site+"/jobs/") },
		WrongLinkFixture:   "wrong_host.xml",
		ExpectedRequestURI: "/jobs.rss?per_page=100",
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

// TestTeamtailor_PagesUntilAShortPage: a full page of 100 asks for the next
// one at offset 100, and the short page after it ends the walk.
func TestTeamtailor_PagesUntilAShortPage(t *testing.T) {
	client, reqs, cleanup := sourcetest.NewClientForPages(t, "teamtailor",
		read(t, "full_page.xml"), read(t, "normal.xml"))
	defer cleanup()

	jobs, rejections, err := teamtailor.New(client, nil).List(t.Context(), site)
	if err != nil || len(rejections) != 0 {
		t.Fatalf("List = %v, rejections %v", err, rejections)
	}
	if len(jobs) != 102 {
		t.Errorf("len(jobs) = %d, want 100 from page 1 and 2 from page 2", len(jobs))
	}
	want := []string{"/jobs.rss?per_page=100", "/jobs.rss?per_page=100&offset=100"}
	if got := reqs.URIs(); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("requests = %v, want %v", got, want)
	}
}

// TestTeamtailor_LaterPageFailureKeepsEarlierJobs: a broken second page is an
// error that still returns page one's postings, so the run stores them as a
// partial result instead of losing them.
func TestTeamtailor_LaterPageFailureKeepsEarlierJobs(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForPages(t, "teamtailor",
		read(t, "full_page.xml"), read(t, "malformed.xml"))
	defer cleanup()

	jobs, _, err := teamtailor.New(client, nil).List(t.Context(), site)
	if err == nil || len(jobs) != 100 {
		t.Fatalf("List = %d jobs, %v; want page one's 100 and an error", len(jobs), err)
	}
}

func TestTeamtailor_FieldsAndFactsAsSent(t *testing.T) {
	client, _, cleanup := sourcetest.NewClientForFixture(t, "teamtailor", "testdata/normal.xml")
	defer cleanup()

	jobs, _, err := teamtailor.New(client, nil).List(t.Context(), site)
	if err != nil || len(jobs) == 0 {
		t.Fatalf("List = %d jobs, %v", len(jobs), err)
	}
	j := jobs[0]
	wantDate := time.Date(2026, 10, 2, 7, 30, 0, 0, time.UTC)
	switch {
	case j.ExternalID != "00000000-0000-4000-8000-000000000001" || j.Title != "Backend Engineer":
		t.Errorf("ExternalID, Title = %q, %q", j.ExternalID, j.Title)
	case j.RawDescription != "<p>Build invented things at Ceiba Studio (a made-up company for tests), posting 1.</p>":
		t.Errorf("RawDescription = %q, want the feed's HTML, unescaped once by XML", j.RawDescription)
	case !j.PostedAt.Equal(wantDate):
		t.Errorf("PostedAt = %s, want pubDate %s", j.PostedAt, wantDate)
	case j.Facts.WorkMode != "fully" || j.Facts.Department != "Engineering":
		t.Errorf("WorkMode, Department = %q, %q", j.Facts.WorkMode, j.Facts.Department)
	case strings.Join(j.Facts.Locations, "|") != "Medellín|Colombia" || len(j.Facts.CountryCodes) != 0:
		t.Errorf("Locations, CountryCodes = %q, %q; want name and country as names", j.Facts.Locations,
			j.Facts.CountryCodes)
	case j.Attribution.Credit != "":
		t.Errorf("Credit = %q, want none for an ATS", j.Attribution.Credit)
	}
}

// TestTeamtailor_OnlyEnabledCompanyHostsAllowed: the allowlist gets the
// career-site host of an enabled company, and loses it once that company is
// disabled.
func TestTeamtailor_OnlyEnabledCompanyHostsAllowed(t *testing.T) {
	hosts := func(edit func(fstest.MapFS)) []string {
		sl, _ := sourcetest.LimitsFor(t, edit).Lookup("teamtailor")
		return sl.CompanyHosts
	}
	if got := hosts(nil); len(got) != 1 || got[0] != site {
		t.Errorf("CompanyHosts = %q, want [%q]", got, site)
	}
	disable := func(files fstest.MapFS) {
		f := files["settings/companies/career-sites.yaml"]
		f.Data = []byte(strings.Replace(string(f.Data), "id: "+site+" }]", "id: "+site+" }]\n  enabled: false", 1))
	}
	if got := hosts(disable); len(got) != 0 {
		t.Errorf("CompanyHosts with the company disabled = %q, want none", got)
	}
}

// TestTeamtailor_OtherCompanyHostRefused:the client calls only configured
// career-site hosts, so a target that is not one fails before any request.
func TestTeamtailor_OtherCompanyHostRefused(t *testing.T) {
	client, reqs, cleanup := sourcetest.NewClientForFixture(t, "teamtailor", "testdata/normal.xml")
	defer cleanup()

	if _, _, err := teamtailor.New(client, nil).List(t.Context(), "careers.not-configured.example"); err == nil {
		t.Fatal("List(unconfigured host) = nil error, want the allowlist to refuse it")
	}
	if n := len(reqs.URIs()); n != 0 {
		t.Errorf("requests = %d, want 0", n)
	}
}

// location_country: by default each location lists its name and its country;
// with fallback, a location's country counts only when it has no name, so a
// company that puts its HQ country on every remote job doesn't list it.
func TestTeamtailor_LocationCountryPrecedence(t *testing.T) {
	cases := map[string]struct {
		fallback func(string) bool
		want     string
	}{
		"with name (default)": {nil, "Latin America|United States|Brazil|United States|Peru"},
		"fallback for this site": {
			func(target string) bool { return target == site }, "Latin America|Brazil|Peru",
		},
		"fallback for another site only": {
			func(target string) bool { return target != site }, "Latin America|United States|Brazil|United States|Peru",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			client, _, cleanup := sourcetest.NewClientForFixture(t, "teamtailor", "testdata/location_fallback.xml")
			defer cleanup()
			jobs, _, err := teamtailor.New(client, tc.fallback).List(t.Context(), site)
			if err != nil || len(jobs) != 1 {
				t.Fatalf("List = %d jobs, %v", len(jobs), err)
			}
			if got := strings.Join(jobs[0].Facts.Locations, "|"); got != tc.want {
				t.Errorf("Locations = %s, want %s", got, tc.want)
			}
		})
	}
}
