package main

import (
	"slices"
	"strings"
	"testing"
)

func byTitle(t *testing.T, title string) job {
	t.Helper()
	for _, j := range testJobs(t) {
		if j.Title == title {
			return j
		}
	}
	t.Fatalf("no job with the title %q", title)
	return job{}
}

// Labels are what a careful reader says from the spec, not what the program answers. A location that says remote is
// a remote job when nothing else in the job says otherwise.
func TestTestSet_LocationSaysRemote(t *testing.T) {
	for _, title := range []string{"QA Engineer", "Senior Engineer (must reside in the United States)"} {
		if got := byTitle(t, title).Expect.WorkMode; got != "remote" {
			t.Errorf("%q: work mode label %q, want remote", title, got)
		}
	}
}

// An exclusion gives the remaining countries, and stored regions never name a region that lost a country (spec,
// exclusions, 2026-12-04). The sample's LATAM is AR BR CL CO MX; its worldwide adds DE GB US.
func TestTestSet_ExclusionsListTheRemainingCountries(t *testing.T) {
	want := map[string][]string{
		"Platform Engineer": {"AR", "CL", "CO", "MX"},
		"Security Engineer": {"AR", "BR", "CL", "CO", "DE", "GB", "MX"},
	}
	for title, countries := range want {
		got := byTitle(t, title).Expect
		if !slices.Equal(slices.Sorted(slices.Values(got.Countries)), countries) || len(got.Regions) != 0 {
			t.Errorf("%q: countries %v regions %v, want %v and no region", title, got.Countries, got.Regions, countries)
		}
	}
	for _, j := range testJobs(t) {
		for _, loc := range j.Locations {
			if strings.Contains(loc, " except ") && len(j.Expect.Regions) != 0 {
				t.Errorf("%q: an exclusion job labelled with a region", j.Title)
			}
		}
	}
}

// A text that says hybrid or onsite and a location that says remote conflict, and a conflict is unknown (FR-006),
// unless the source's own work mode field settles it (it wins, FR-002).
func TestTestSet_ConflictingModeIsUnknown(t *testing.T) {
	text := []string{"hybrid", "híbrid", "onsite", "on-site", "presencial", "in-office"}
	for _, j := range testJobs(t) {
		if j.WorkMode != "" || !strings.Contains(strings.ToLower(strings.Join(j.Locations, " ")), "remot") {
			continue
		}
		for _, word := range text {
			if strings.Contains(strings.ToLower(j.Text), word) && j.Expect.WorkMode != "unknown" {
				t.Errorf("%q: the text says %q, the location says remote, label %q, want unknown",
					j.Title, word, j.Expect.WorkMode)
			}
		}
	}
}

// A city is not a place in v0 (A-8), and an alias for a city stays unresolved: "Mexico City" names no country, like
// "San Francisco, CA". Only "City, Country" gives the country, and only for the country that is named.
func TestTestSet_ABareCityHasNoCountry(t *testing.T) {
	for _, title := range []string{"Engineering Manager", "Support Engineer", "Site Reliability Engineer"} {
		if got := byTitle(t, title).Expect.Countries; len(got) != 0 {
			t.Errorf("%q: a city labelled with countries %v, want none", title, got)
		}
	}
}
