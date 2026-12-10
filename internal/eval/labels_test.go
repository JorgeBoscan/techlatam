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

// An exclusion is labelled as the region minus the excluded countries, so the label follows the region's members
// in the data under test; it never lists them (spec, exclusions, 2026-12-04).
func TestTestSet_ExclusionsAreARegionMinusCountries(t *testing.T) {
	want := map[string]struct{ region, except string }{
		"Platform Engineer": {"LATAM", "BR"},
		"Security Engineer": {"worldwide", "US"},
	}
	for title, w := range want {
		got := byTitle(t, title).Expect
		if !slices.Equal(got.Regions, []string{w.region}) || !slices.Equal(got.Except, []string{w.except}) ||
			len(got.Countries) != 0 {
			t.Errorf("%q: regions %v except %v countries %v, want %s except %s", title, got.Regions, got.Except,
				got.Countries, w.region, w.except)
		}
	}
	for _, j := range testJobs(t) {
		for _, loc := range j.Locations {
			if strings.Contains(loc, " except ") && len(j.Expect.Except) == 0 {
				t.Errorf("%q: an exclusion job labelled without except", j.Title)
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

// A bare LATAM city resolves to its country through a geo alias that points to a country ("Mexico City" is MX;
// maintainer, 2026-12-10). A non-LATAM city names no country, like "San Francisco, CA", and an alias for such a city
// stays unresolved. Only "City, Country" gives the country, and only for the country that is named.
func TestTestSet_ABareCityCountryFollowsTheAlias(t *testing.T) {
	for _, title := range []string{"Support Engineer", "Site Reliability Engineer"} {
		if got := byTitle(t, title).Expect.Countries; len(got) != 0 {
			t.Errorf("%q: a non-LATAM city labelled with countries %v, want none", title, got)
		}
	}
	if got := byTitle(t, "Engineering Manager").Expect.Countries; len(got) != 1 || got[0] != "MX" {
		t.Errorf("bare %q: labelled with countries %v, want [MX]", "Mexico City", got)
	}
}
