package geotest

import (
	"slices"

	"github.com/JorgeBoscan/techlatam/internal/geo"
)

const santiago = "Santiago"

var (
	latam        = []string{"AR", "BR", "CL", "CO", "MX"}
	latamNoBR    = []string{"AR", "CL", "CO", "MX"}
	latamNoBRCL  = []string{"AR", "CO", "MX"}
	argChile     = []string{"AR", "CL"}
	world        = []string{"AR", "BR", "CA", "CL", "CO", "DE", "GB", "MX", "US"}
	worldNoBR    = []string{"AR", "CA", "CL", "CO", "DE", "GB", "MX", "US"}
	worldNoLatam = []string{"CA", "DE", "GB", "US"}
)

// Cases returns the suite's cases: Story 1 scenarios 1, 2 and 4 to 7 (3 belongs to geo.Decide) and the place
// edge cases of the spec, the separators of ARCHITECTURE section 8, and the Get on Board tags of FR-022 (source
// entries). Names starting "exclusion-" and "missing-" group cases that wrong evaluators get wrong.
func Cases() []Case {
	return slices.Concat(story1(), edges(), separators(), exclusionCases(), missingRegions(), tags(), reopened())
}

func in(mode string, places ...string) geo.Input { return geo.Input{Locations: places, WorkMode: mode} }

func story1() []Case {
	return []Case{
		{Name: "story1-1-latam", Dataset: full, Input: in("remote", "Remote - LATAM"),
			Status: geo.StatusEligible, Exact: true, Countries: latam},
		{Name: "story1-2-canada-us", Dataset: full, Input: in("remote", "Remote, Canada; Remote, United States"),
			Status: geo.StatusEligible, Exact: true, Countries: []string{"CA", "US"}},
		{Name: "story1-4-remote-alone", Dataset: full, Input: in("remote", "Remote"),
			Status: geo.StatusUnknown, Exact: true},
		yes("story1-5-latam-except-brazil", full, in("remote", "LATAM except Brazil"), latamNoBR...).without("LATAM"),
		{Name: "story1-6-san-francisco-ca", Dataset: full, Input: in("onsite", "San Francisco, CA"),
			Forbid: []string{"CA"}},
		{Name: "story1-7-hybrid-santiago", Dataset: full, Input: in("hybrid", "Santiago, Chile"),
			Status: geo.StatusEligible, Exact: true, Countries: []string{"CL"}},
		{Name: "story1-7-onsite-santiago", Dataset: full, Input: in("onsite", "Santiago, Chile"),
			Status: geo.StatusEligible, Exact: true, Countries: []string{"CL"}},
	}
}

func edges() []Case {
	return []Case{
		{Name: "edge-chile-or-atlantis", Dataset: full, Input: in("remote", "Chile or Atlantis"),
			Status: geo.StatusEligible, Exact: true, Countries: []string{"CL"}, Unresolved: []string{"Atlantis"}},
		{Name: "edge-georgia-alias", Dataset: full, Input: in("remote", "Atlanta, Georgia"),
			Status: geo.StatusUnknown, Exact: true},
		{Name: "edge-georgia-country", Dataset: noAliases, Input: in("remote", "Atlanta, Georgia"),
			Status: geo.StatusEligible, Exact: true, Countries: []string{"GE"}},
		{Name: "edge-accents-es", Dataset: full, Input: in("remote", "MÉXICO"),
			Status: geo.StatusEligible, Exact: true, Countries: []string{"MX"}},
		{Name: "edge-case-pt", Dataset: full, Input: in("remote", "brasil"),
			Status: geo.StatusEligible, Exact: true, Countries: []string{"BR"}},
		{Name: "edge-name-pt", Dataset: full, Input: in("remote", "Alemanha"),
			Status: geo.StatusEligible, Exact: true, Countries: []string{"DE"}},
		{Name: "edge-worldwide", Dataset: full, Input: in("remote", "Worldwide"),
			Status: geo.StatusEligible, Exact: true, Countries: world},
		{Name: "edge-city-country", Dataset: full, Input: in("remote", "Santiago, Chile"),
			Status: geo.StatusEligible, Exact: true, Countries: []string{"CL"}, Unrecorded: []string{santiago}},
		{Name: "edge-city-country-typo", Dataset: full, Input: in("remote", "Argentna, Chile"),
			Status: geo.StatusEligible, Exact: true, Countries: []string{"CL"}, Unrecorded: []string{"Argentna"}},
		{Name: "edge-three-parts", Dataset: full, Input: in("remote", "Santiago, Valparaiso, Chile"),
			Unresolved: []string{santiago, "Valparaiso"}},
		{Name: "edge-city-slash-country", Dataset: full, Input: in("remote", "Santiago / Chile"),
			Unresolved: []string{santiago}},
		{Name: "edge-no-place", Dataset: full, Input: in("remote"),
			Status: geo.StatusUnknown, Exact: true},
		{Name: "edge-country-code-field", Dataset: full,
			Input:  geo.Input{CountryCodes: []string{"CA"}, WorkMode: "remote"},
			Status: geo.StatusEligible, Exact: true, Countries: []string{"CA"}},
		{Name: "edge-code-trap-colorado", Dataset: full, Input: in("onsite", "Denver, CO"), Forbid: []string{"CO"}},
		{Name: "edge-code-trap-georgia", Dataset: full, Input: in("onsite", "Atlanta, GA"), Forbid: []string{"GA"}},
		{Name: "edge-code-trap-delaware", Dataset: full, Input: in("onsite", "Wilmington, DE"), Forbid: []string{"DE"}},
	}
}

// separators: each separator, and each entry of a list, is a part, and each part maps to countries.
func separators() []Case {
	cases := make([]Case, 0, 6)
	cases = append(cases, Case{Name: "separator-list", Dataset: full, Input: in("remote", "Chile", "Argentina")})
	for _, sep := range [][2]string{
		{"slash", "Chile / Argentina"}, {"semicolon", "Chile; Argentina"}, {"bar", "Chile | Argentina"},
		{"or", "Chile or Argentina"}, {"comma", "Chile, Argentina"},
	} {
		cases = append(cases, Case{Name: "separator-" + sep[0], Dataset: full, Input: in("remote", sep[1])})
	}
	for i := range cases {
		cases[i].Status, cases[i].Exact, cases[i].Countries = geo.StatusEligible, true, argChile
	}
	return cases
}

// exclusionCases: an exclusion gives the remaining countries (spec, Exclusions). The words come from the data, so
// each phrasing runs on a dataset that has it. More are in exclusionsMore.
func exclusionCases() []Case {
	return []Case{
		{Name: "exclusion-us-except-california", Dataset: full, Input: in("remote", "US, except California"),
			Status: geo.StatusUnknown, Exact: true},
		yes("exclusion-es", full, in("remote", "LATAM excepto Brasil"), latamNoBR...).without("LATAM"),
		yes("exclusion-pt", full, in("remote", "LATAM exceto Brasil"), latamNoBR...).without("LATAM"),
		yes("exclusion-word-from-data", custom, in("remote", "LATAM barring Brazil"), latamNoBR...).without("LATAM"),
	}
}

func missingRegions() []Case {
	cases := []Case{
		{Name: "missing-latam", Dataset: noLatam, Input: in("remote", "Remote - LATAM")},
		{Name: "missing-latam-alias", Dataset: noLatam, Input: in("remote", "Latin America")},
		{Name: "missing-chile-or-latam", Dataset: noLatam, Input: in("remote", "Chile or LATAM")},
		{Name: "missing-latam-then-chile", Dataset: noLatam, Input: in("remote", "LATAM, Chile")},
		{Name: "missing-worldwide", Dataset: noWorld, Input: in("remote", "Worldwide")},
		{Name: "missing-worldwide-alias", Dataset: noWorld, Input: in("remote", "Global")},
	}
	for i := range cases {
		cases[i].Status, cases[i].Exact = geo.StatusUnknown, true
		cases[i].Reasons = []string{"missing_region"}
	}
	return cases
}

// tags: Get on Board sends Remote, then its country and region tags, as separate entries (FR-022). Remote is not a
// place: it is never unresolved. "Centroamerica" is not in any dataset, so it is a region missing from the data.
// "Remote" alone is story1-4-remote-alone, and a missing LATAM beside Chile is tags-missing-latam-beside-chile.
func tags() []Case {
	const region, remote = "Centroamérica", "Remote"
	return []Case{
		{Name: "tags-remote-chile", Dataset: full, Input: in("remote", remote, "Chile"),
			Status: geo.StatusEligible, Exact: true, Countries: []string{"CL"},
			Unrecorded: []string{remote, "Chile"}},
		{Name: "tags-remote-chile-argentina", Dataset: full, Input: in("remote", remote, "Chile", "Argentina"),
			Status: geo.StatusEligible, Exact: true, Countries: argChile,
			Unrecorded: []string{remote, "Chile", "Argentina"}},
		{Name: "tags-region-beside-country", Dataset: full, Input: in("remote", remote, "Mexico", region),
			Status: geo.StatusEligible, Exact: true, Countries: []string{"MX"}, Unresolved: []string{region},
			Unrecorded: []string{remote, "Mexico"}},
		{Name: "tags-region-alone", Dataset: full, Input: in("remote", remote, region),
			Status: geo.StatusUnknown, Exact: true, Unresolved: []string{region}, Unrecorded: []string{remote}},
		{Name: "tags-missing-latam-beside-chile", Dataset: noLatam, Input: in("remote", remote, "Chile", "LATAM"),
			Status: geo.StatusUnknown, Exact: true, Reasons: []string{"missing_region"},
			Unrecorded: []string{remote}},
	}
}

// FeedUnknowns are the four postings of the v0-33 report. They are not part of Cases (the shared suite checks
// only what the spec states): the feed's own test runs them through the registered rules. Without a city table
// the rules read none of these places as open to any country, so eligibility is unknown, and the feed hides
// unknown eligibility for a user with a country. If a city table later resolves one, its case changes with it.
func FeedUnknowns() []Case {
	unknown := func(name, mode string, places ...string) Case {
		return Case{Name: name, Dataset: full, Input: in(mode, places...), Status: geo.StatusUnknown, Exact: true}
	}

	return []Case{
		unknown("feed-unknown-dublin", "unknown", "Dublin"),
		unknown("feed-unknown-remote-ca-and-us-cities", "remote", "Remote - CA", "Chicago", "DC", "NYC", "SF Bay Area"),
		unknown("feed-unknown-nashville-tn", "unknown", "Nashville, TN"),
		unknown("feed-unknown-remote-nyc-sf", "remote", "Remote - NYC", "SF Bay Area"),
	}
}
