package geotest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/geo"
)

// stated lists every case, each with where spec.md or plan.md states its answer. A case that is not here states
// something the spec does not: the maintainer decides those in WP05, so adding one needs a line here and a source.
var stated = map[string]string{
	"story1-1-latam":                  "spec Story 1 scenario 1",
	"story1-2-canada-us":              "scenario 2",
	"story1-4-remote-alone":           "scenario 4",
	"story1-5-latam-except-brazil":    "scenario 5",
	"story1-6-san-francisco-ca":       "scenario 6, plan 6: codes never match in free text",
	"story1-7-hybrid-santiago":        "scenario 7; also ARCHITECTURE section 8, Rules: City, Country",
	"story1-7-onsite-santiago":        "scenario 7; ARCHITECTURE section 8, Rules: City, Country",
	"separator-list":                  "ARCHITECTURE section 8, Rules: each entry is a part",
	"separator-slash":                 "ARCHITECTURE section 8, Rules: split on /",
	"separator-semicolon":             "ARCHITECTURE section 8, Rules: split on ;",
	"separator-bar":                   "ARCHITECTURE section 8, Rules: split on |",
	"separator-or":                    "ARCHITECTURE section 8, Rules: split on or",
	"separator-comma":                 "ARCHITECTURE section 8, Rules: split on commas",
	"edge-chile-or-atlantis":          "spec edge cases",
	"edge-georgia-alias":              "spec edge cases, plan 7",
	"edge-georgia-country":            "spec edge cases",
	"edge-accents-es":                 "spec edge cases, FR-008",
	"edge-case-pt":                    "spec edge cases, FR-008",
	"edge-name-pt":                    "FR-008",
	"edge-worldwide":                  "A-7",
	"edge-city-country":               "spec edge cases, City, Country: the city is not recorded as unresolved",
	"edge-city-country-typo":          "spec edge cases, City, Country: the accepted cost of a typo",
	"edge-three-parts":                "spec edge cases, City, Country (two parts only), Chile or Atlantis",
	"edge-city-slash-country":         "spec edge cases, City, Country (comma only), Chile or Atlantis; section 8",
	"missing-latam-then-chile":        "FR-021, spec edge cases, City, Country: LATAM is not a city",
	"edge-no-place":                   "spec edge cases, FR-006: no evidence is unknown",
	"edge-country-code-field":         "spec edge cases, maintainer answer 2026-12-03: the source's country field",
	"edge-code-trap-colorado":         "plan 6: codes never match in free text",
	"edge-code-trap-georgia":          "plan 6",
	"edge-code-trap-delaware":         "plan 6",
	"exclusion-us-except-california":  "plan 9",
	"exclusion-es":                    "plan 4 and 9: the rules are data",
	"exclusion-pt":                    "plan 4 and 9",
	"exclusion-word-from-data":        "plan 9, FR-017",
	"tags-remote-chile":               "FR-022: Remote is not a place; maintainer 2026-12-03",
	"tags-remote-chile-argentina":     "FR-022; maintainer 2026-12-03",
	"tags-region-beside-country":      "FR-022: keep the countries, record the region; maintainer 2026-12-03",
	"tags-region-alone":               "FR-022: an unknown region alone gives unknown and is recorded",
	"tags-missing-latam-beside-chile": "FR-021 and FR-022: LATAM still follows FR-021, as source entries",
	"missing-latam":                   "FR-021",
	"missing-worldwide":               "FR-021",
	"missing-chile-or-latam":          "FR-021, maintainer answer 2026-12-03: unknown even beside a known country",
	"missing-latam-alias":             "FR-021: an alias is that region's name",
	"missing-worldwide-alias":         "FR-021: an alias is that region's name",
}

// table is an evaluator written as data: the answer for each input and gazetteer version. It holds no rules.
type table map[string]geo.Result

func key(version string, in geo.Input) string {
	return fmt.Sprintf("%s|%q|%q|%q", version, in.Locations, in.CountryCodes, in.WorkMode)
}

func (tb table) evaluator() geo.Evaluator {
	return geo.Evaluator{Version: "table", Evaluate: func(g *geo.Gazetteer, in geo.Input) geo.Result {
		return tb[key(g.Version(), in)]
	}}
}

// build makes a table with one answer per case; change picks a different answer for some of them.
func build(t *testing.T, change func(Case, geo.Result) geo.Result) table {
	t.Helper()
	tb, versions := table{}, map[string]string{}
	for _, c := range Cases() {
		if _, ok := versions[c.Dataset]; !ok {
			g, err := dataset(c.Dataset)
			if err != nil {
				t.Fatal(err)
			}
			versions[c.Dataset] = g.Version()
		}
		k := key(versions[c.Dataset], c.Input)
		if _, dup := tb[k]; dup {
			t.Fatalf("case %s has the same dataset and input as another case", c.Name)
		}
		tb[k] = change(c, c.Right())
	}
	return tb
}

func right(_ Case, r geo.Result) geo.Result { return r }

func withStatus(prefix, status string, countries []string) func(Case, geo.Result) geo.Result {
	return func(c Case, r geo.Result) geo.Result {
		if strings.HasPrefix(c.Name, prefix) {
			r.Status, r.Countries = status, countries
		}
		return r
	}
}

func failing(errs []error) string {
	names := make([]string, 0, len(errs))
	for _, err := range errs {
		names = append(names, strings.SplitN(err.Error(), ":", 2)[0])
	}
	slices.Sort(names)
	return strings.Join(slices.Compact(names), ",")
}

func TestARightEvaluatorPasses(t *testing.T) {
	if errs := Check(build(t, right).evaluator()); errs != nil {
		t.Fatalf("a right lookup table failed: %v", errs)
	}
}

func TestEveryWrongEvaluatorFails(t *testing.T) {
	shuffled := shuffledEvaluator(t)
	cases := map[string]struct {
		ev   geo.Evaluator
		want string // a case it must fail
	}{
		"unknown": {geo.Unknown, "story1-1-latam"},
		"everyone eligible": {build(t, func(_ Case, r geo.Result) geo.Result {
			r.Status, r.Countries = geo.StatusEligible, world
			return r
		}).evaluator(), "story1-4-remote-alone"},
		"ignore exclusions": {build(t, withStatus("exclusion-", geo.StatusEligible, latam)).evaluator(),
			"exclusion-us-except-california"},
		"missing region as eligible": {build(t, withStatus("missing-", geo.StatusEligible, []string{"CL"})).evaluator(),
			"missing-latam"},
		"missing region as restricted": {build(t, withStatus("missing-", geo.StatusRestricted, nil)).evaluator(),
			"missing-latam"},
		"random order": {shuffled, "story1-1-latam"},
		"nothing":      {geo.Evaluator{Version: "nothing"}, "nothing"},
	}
	for name, c := range cases {
		errs := Check(c.ev)
		if len(errs) == 0 {
			t.Errorf("%s: the suite found no error", name)
			continue
		}
		names := failing(errs)
		t.Logf("%s: fails %s", name, names)
		if !strings.Contains(names, c.want) && name != "nothing" {
			t.Errorf("%s: failing cases %s, want %s among them", name, names, c.want)
		}
	}
	// Random order must be caught by the repeat check, on the first case, not only by the sorted-list check.
	if errs := Check(shuffledEvaluator(t)); !strings.Contains(fmt.Sprint(errs[0]), "two runs on the same input") {
		t.Errorf("random order was not caught by the repeat check: %v", errs[0])
	}
}

// shuffledEvaluator is a right evaluator that reverses the countries of every other call, as a map-ordered
// evaluator might. On the first case only the repeat check sees it: a single run would get the right answer.
func shuffledEvaluator(t *testing.T) geo.Evaluator {
	flip, correct := 0, build(t, right).evaluator()
	return geo.Evaluator{Version: "shuffled", Evaluate: func(g *geo.Gazetteer, in geo.Input) geo.Result {
		res := correct.Evaluate(g, in)
		if flip++; flip%2 == 0 {
			res.Countries = slices.Clone(res.Countries)
			slices.Reverse(res.Countries)
		}
		return res
	}}
}

// TestEachRestoredCaseHasItsFalsifier gives a right table one wrong answer for one case, and the suite must fail
// that case and no other.
func TestEachRestoredCaseHasItsFalsifier(t *testing.T) {
	eligible := func(codes ...string) func(geo.Result) geo.Result {
		return func(r geo.Result) geo.Result { r.Status, r.Countries = geo.StatusEligible, codes; return r }
	}
	unknown := func(r geo.Result) geo.Result { r.Status, r.Countries = geo.StatusUnknown, nil; return r }
	unresolved := func(places ...string) func(geo.Result) geo.Result {
		return func(r geo.Result) geo.Result { r.Unresolved = places; return r }
	}
	wrong := map[string]struct {
		name string // the case that must fail
		bad  func(geo.Result) geo.Result
	}{
		"every country for no locations":         {"edge-no-place", eligible(world...)},
		"keeps Chile when LATAM is missing":      {"missing-chile-or-latam", eligible("CL")},
		"alias of a missing LATAM is eligible":   {"missing-latam-alias", eligible(latam...)},
		"alias of missing worldwide is eligible": {"missing-worldwide-alias", eligible(world...)},
		"only the first entry":                   {"separator-list", eligible("CL")},
		"ignores slash":                          {"separator-slash", eligible("CL")},
		"ignores semicolon":                      {"separator-semicolon", eligible("CL")},
		"ignores bar":                            {"separator-bar", eligible("CL")},
		"ignores or":                             {"separator-or", eligible("CL")},
		"comma only as City, Country":            {"separator-comma", eligible("AR")},
		"every comma is a list (Santiago)": {"edge-city-country", func(r geo.Result) geo.Result {
			r.Unresolved = []string{"Santiago"}
			return r
		}},
		"every comma is a list (typo)": {"edge-city-country-typo", func(r geo.Result) geo.Result {
			r.Unresolved = []string{"Argentna"}
			return r
		}},
		"three parts: nothing recorded": {
			"edge-three-parts",
			func(r geo.Result) geo.Result { r.Unresolved = nil; return r },
		},
		"three parts: only the last unknown": {
			"edge-three-parts",
			func(r geo.Result) geo.Result { r.Unresolved = []string{"Valparaiso"}; return r },
		},
		"slash: city dropped": {
			"edge-city-slash-country",
			func(r geo.Result) geo.Result { r.Unresolved = nil; return r },
		},
		"LATAM taken for a city":                     {"missing-latam-then-chile", eligible("CL")},
		"ignores the country field":                  {"edge-country-code-field", unknown},
		"CA in text is Canada":                       {"story1-6-san-francisco-ca", eligible("CA")},
		"drops entries after Remote (one country)":   {"tags-remote-chile", unknown},
		"drops entries after Remote (two countries)": {"tags-remote-chile-argentina", unknown},
		"keeps only the first country":               {"tags-remote-chile-argentina", eligible("CL")},
		"missing region beside a country is unknown": {"tags-region-beside-country", unknown},
		"region lost, not recorded (beside country)": {"tags-region-beside-country", unresolved()},
		"region lost, not recorded (alone)":          {"tags-region-alone", unresolved()},
		"Remote recorded (one country)":              {"tags-remote-chile", unresolved("Remote")},
		"Remote recorded (region alone)":             {"tags-region-alone", unresolved("Centroamérica", "Remote")},
		"missing region alone is eligible":           {"tags-region-alone", eligible(world...)},
		"only Remote is worldwide":                   {"story1-4-remote-alone", eligible(world...)},
		"keeps Chile beside missing LATAM (entries)": {"tags-missing-latam-beside-chile", eligible("CL")},
	}
	for _, name := range []string{"missing-latam", "missing-latam-alias", "missing-chile-or-latam",
		"missing-worldwide", "missing-worldwide-alias", "missing-latam-then-chile", "tags-missing-latam-beside-chile"} {
		wrong["unknown without missing_region: "+name] = struct {
			name string
			bad  func(geo.Result) geo.Result
		}{name, func(r geo.Result) geo.Result { r.Reasons = []string{}; return r }}
	}
	for name, w := range wrong {
		tb := build(t, func(c Case, r geo.Result) geo.Result {
			if c.Name == w.name {
				return w.bad(r)
			}
			return r
		})
		if got := failing(Check(tb.evaluator())); got != w.name {
			t.Errorf("%s: failed %q, want only %q", name, got, w.name)
		}
	}
}

func TestSuiteCatchesSmallMistakes(t *testing.T) {
	// A right table with one answer changed must fail exactly that case.
	mistakes := map[string]func(geo.Result) geo.Result{
		"extra country": func(r geo.Result) geo.Result {
			r.Countries = append(slices.Clone(r.Countries), "ZZ")
			return r
		},
		"unsorted":        func(r geo.Result) geo.Result { r.Countries = []string{"US", "CA"}; return r },
		"duplicate":       func(r geo.Result) geo.Result { r.Countries = []string{"CA", "CA", "US"}; return r },
		"missing country": func(r geo.Result) geo.Result { r.Countries = []string{"CA"}; return r },
		"restricted": func(r geo.Result) geo.Result {
			r.Status, r.Countries = geo.StatusRestricted, nil
			return r
		},
		"eligible, no one": func(r geo.Result) geo.Result { r.Status, r.Countries = geo.StatusEligible, nil; return r },
		"status invalid":   func(r geo.Result) geo.Result { r.Status = ""; return r },
		"unresolved lost":  func(r geo.Result) geo.Result { r.Unresolved = nil; return r },
	}
	for name, mistake := range mistakes {
		tb := build(t, func(c Case, r geo.Result) geo.Result {
			if c.Name == "story1-2-canada-us" || (name == "unresolved lost" && c.Name == "edge-chile-or-atlantis") {
				return mistake(r)
			}
			return r
		})
		errs := Check(tb.evaluator())
		if len(errs) == 0 {
			t.Errorf("%s: not caught", name)
		}
	}
	trap := build(t, func(c Case, r geo.Result) geo.Result {
		if c.Name == "story1-6-san-francisco-ca" {
			r.Status, r.Countries = geo.StatusEligible, []string{"CA"}
		}
		return r
	})
	if names := failing(Check(trap.evaluator())); names != "story1-6-san-francisco-ca" {
		t.Errorf("listing Canada for San Francisco failed %q", names)
	}
}

func TestCasesStateOnlyWhatTheSpecStates(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range Cases() {
		seen[c.Name] = true
		if stated[c.Name] == "" {
			t.Errorf("case %s has no source in spec.md or plan.md: leave it to the maintainer (WP05)", c.Name)
		}
	}
	for name := range stated {
		if !seen[name] {
			t.Errorf("stated case %s is not in Cases()", name)
		}
	}
}

func TestCasesCoverTheSpec(t *testing.T) {
	need := []string{
		"story1-1-", "story1-2-", "story1-4-", "story1-5-", "story1-6-", "story1-7-hybrid", "story1-7-onsite",
		"edge-chile-or-atlantis", "edge-georgia", "exclusion-us-except", "missing-latam", "missing-worldwide",
		"edge-code-trap", "edge-no-place", "edge-country-code-field", "separator-list", "separator-slash",
		"separator-semicolon", "separator-bar", "separator-or", "separator-comma", "missing-chile-or-latam",
		"missing-latam-alias", "missing-worldwide-alias", "edge-city-country", "edge-city-country-typo",
		"edge-three-parts", "edge-city-slash-country", "missing-latam-then-chile", "tags-remote-chile-argentina",
		"tags-region-beside-country", "tags-region-alone", "tags-missing-latam-beside-chile",
		"src-", "exclusion-not", "exclusion-sin", "exclusion-menos", "exclusion-also-listed",
		"exclusion-beside-worldwide", "exclusion-two-countries", "exclusion-worldwide-except-latam",
		"exclusion-no-base", "exclusion-unresolved-base", "exclusion-nothing-left", "exclusion-unresolved-part",
		"exclusion-not-in", "exclusion-second-word", "exclusion-city-part", "missing-world-except-latam",
		"letters-", "anywhere-", "words-", "fix-",
		"exclusion-no-base-beside-entry", "exclusion-unresolved-base-beside-entry",
		"anywhere-comma-chile-beside-entry", "words-no-o-chile-o-argentina", "words-no-ou-chile-ou-argentina",
		"words-no-o-or-stays-in-code", "exclusion-nothing-after-word", "words-remote-or-trailing",
		// The five decisions of 2026-12-04, one name each, so removing a case leaves its decision with none.
		"dash-northeast-us", "dash-home-based-worldwide", "dash-without-spaces-stays-whole", "dashremote-brazil",
		"dashremote-sao-paulo-brazil", "inside-region-namer-latam", "inside-region-whole-words-only",
		"inside-region-teams-across-latam", "inside-region-latam-and-chile",
		"inside-region-latam-and-chile-beside-argentina", "inside-region-latam-and-chile-slash-argentina",
		"citycode-bogota-co", "citycode-bogota-mx-known-gap", "citycode-bogota-and-chile", "bracket-mode-chile-hybrid",
	}
	names := make([]string, 0, 64)
	for _, c := range Cases() {
		names = append(names, c.Name)
	}
	for _, prefix := range need {
		if !slices.ContainsFunc(names, func(n string) bool { return strings.HasPrefix(n, prefix) }) {
			t.Errorf("no case named %s*", prefix)
		}
	}
	if _, err := dataset("nope"); err == nil {
		t.Error("an unknown dataset loaded")
	}
}
