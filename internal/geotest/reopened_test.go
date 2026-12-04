package geotest

import (
	"slices"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/geo"
)

const (
	srcLine   = "spec edge cases, source country field (maintainer 2026-12-03 and 2026-12-04)"
	exclLine  = "spec edge cases, Exclusions (maintainer 2026-12-04)"
	lettLine  = "spec edge cases, Country then two letters (2026-12-04)"
	anyLine   = "spec edge cases, Anywhere (2026-12-04)"
	wordsLine = "spec edge cases, Words from data (2026-12-04)"
	brackets  = "spec edge cases, Unmatched bracket"

	dashLine    = "spec edge cases, Dash splits (maintainer, 2026-12-04)"
	dashRemote  = `spec edge cases, "X - Remote" (maintainer, 2026-12-04)`
	insideLine  = "spec edge cases, Region inside a longer part (maintainer, 2026-12-04)"
	cityLine    = "spec edge cases, City alias with a country code (maintainer, 2026-12-04)"
	bracketLine = "spec edge cases, Work mode in brackets (maintainer, 2026-12-04); FR-002"
)

// check ties one case to the line of the spec that states its answer, and to the one wrong answer it must catch.
type check struct {
	name   string // the case
	source string // where spec.md states the answer
	change string // the wrong change, in words
	bad    func(geo.Result) geo.Result
}

func init() {
	for _, c := range reopenedChecks() {
		stated[c.name] = c.source
	}
}

func listing(codes ...string) func(geo.Result) geo.Result {
	return func(r geo.Result) geo.Result { r.Status, r.Countries = geo.StatusEligible, codes; return r }
}

func unknownAnswer(r geo.Result) geo.Result { r.Status, r.Countries = geo.StatusUnknown, nil; return r }

func naming(regions ...string) func(geo.Result) geo.Result {
	return func(r geo.Result) geo.Result { r.Regions = regions; return r }
}

func recording(places ...string) func(geo.Result) geo.Result {
	return func(r geo.Result) geo.Result { r.Unresolved = places; return r }
}

func noReason(r geo.Result) geo.Result { r.Reasons = []string{}; return r }

// reopenedChecks lists every case added or changed on 2026-12-04. A case may have several wrong changes.
func reopenedChecks() []check {
	return slices.Concat(
		sourceChecks(), exclusionChecks(), unknownChecks(), letterChecks(), wordChecks(), fixChecks(), decisionChecks(),
	)
}

func decisionChecks() []check {
	return []check{
		{"dash-northeast-us", dashLine + `: "Northeast - United States"`, "does not split at the dash", unknownAnswer},
		{
			"dash-home-based-worldwide",
			dashLine + `: "Home based - Worldwide"`,
			"splits only at a remote word",
			unknownAnswer,
		},
		{
			"dash-without-spaces-stays-whole",
			dashLine + `: only " - " splits`,
			"splits a dash with no spaces",
			unknownAnswer,
		},
		{"dashremote-brazil", dashRemote, "does not read Remote after the dash", unknownAnswer},
		{"dashremote-brazil", dashRemote + ": Remote is not a place", "records Remote", recording("Remote")},
		{"dashremote-sao-paulo-brazil", dashRemote + `: "São Paulo, Brazil - Remote"`, "reads the city", unknownAnswer},
		{"inside-region-namer-latam", insideLine, "finds no region inside a longer part", unknownAnswer},
		{"inside-region-namer-latam", insideLine + ": the rest is recorded", "drops the rest", recording()},
		{
			"inside-region-namer-latam",
			insideLine + ": the rest is recorded",
			"records a text that only holds NAMER inside a longer word",
			recording("NAMERS and"),
		},
		{
			"inside-region-whole-words-only",
			insideLine + ": whole words",
			"finds LATAM inside LATAMX",
			listing(latam...),
		},
		{"inside-region-whole-words-only", insideLine + ": the text is recorded", "does not record it", recording()},
		{
			"inside-region-teams-across-latam",
			insideLine + `: "Teams across LatAm", the rest names no known place`,
			"finds no region inside a longer part",
			unknownAnswer,
		},
		{
			"inside-region-teams-across-latam",
			insideLine + ": the rest is recorded",
			"drops the rest",
			recording(),
		},
		{
			"inside-region-latam-and-chile",
			insideLine + `: "LatAm and Chile", the rest names a known country`,
			"lists the region and ignores the country in the rest",
			listing(latam...),
		},
		{
			"inside-region-latam-and-chile",
			insideLine + `: "LatAm and Chile", the rest names a known country`,
			"lists only the country in the rest",
			listing("CL"),
		},
		{
			"inside-region-latam-and-chile-beside-argentina",
			insideLine + `: "LatAm and Chile" and "Argentina" as two entries, the whole job is unknown`,
			"lists AR",
			listing("AR"),
		},
		{
			"inside-region-latam-and-chile-beside-argentina",
			insideLine + `: "LatAm and Chile" and "Argentina" as two entries, the whole job is unknown`,
			"lists the LATAM countries",
			listing(latam...),
		},
		{
			"inside-region-latam-and-chile-slash-argentina",
			insideLine + `: "LatAm and Chile / Argentina" as one text, the whole job is unknown`,
			"lists AR",
			listing("AR"),
		},
		{
			"inside-region-latam-and-chile-slash-argentina",
			insideLine + `: "LatAm and Chile / Argentina" as one text, the whole job is unknown`,
			"lists the LATAM countries",
			listing(latam...),
		},
		{"citycode-bogota-co", cityLine + `: "Bogota" + CO`, "ignores the code beside a city alias", unknownAnswer},
		{"citycode-bogota-mx-known-gap", cityLine + ": known gap", "checks the city against the code", unknownAnswer},
		{
			"citycode-bogota-and-chile",
			cityLine + ": every place part is a city alias",
			"adds the code beside a country",
			listing("CL", "CO"),
		},
		{"bracket-mode-chile-hybrid", bracketLine, "reads (Hybrid) as part of the place", unknownAnswer},
		{"bracket-mode-chile-hybrid", bracketLine + ": not a place", "records (Hybrid)", recording("(Hybrid)")},
	}
}

func sourceChecks() []check {
	return []check{
		{"src-remote-cl", srcLine + `: "Remote" + CL is Chile`, "ignores the country field", unknownAnswer},
		{"src-remoto-cl", srcLine + ", Words from data", "a remote word from data counts as a place", unknownAnswer},
		{"src-remote-remoto-cl", srcLine, "two remote words count as places", unknownAnswer},
		{
			"src-no-letters-cl",
			srcLine + ": text without letters",
			"text without letters counts as a place",
			unknownAnswer,
		},
		{"src-remoto-no-words-cl", srcLine + ", Words from data", "a hard-coded remote word", listing("CL")},
		{
			"src-atlantis-ca",
			srcLine + ": unknown names also block the code",
			"uses the code beside an unknown place",
			listing("CA"),
		},
		{"src-remote-atlantis-ca", srcLine, "uses the code when Remote hides an unknown place", listing("CA")},
		{
			"src-lebanon-nh-ca",
			srcLine + ", Country then two letters",
			"uses the code beside an unreadable text",
			listing("CA"),
		},
		{"src-except-brazil-cl", srcLine, "uses the code when the only text is an exclusion", listing("CL")},
		{
			"src-latam-us",
			srcLine + `: "LATAM" + US`,
			"adds the code to a named region",
			listing("AR", "BR", "CL", "CO", "MX", "US"),
		},
		{"src-chile-br", srcLine + `: "Chile" + BR`, "adds the code to a named country", listing("BR", "CL")},
		{"src-latam-missing-cl", srcLine + ", FR-021", "falls back to the code when LATAM is missing", listing("CL")},
	}
}

func exclusionChecks() []check {
	return []check{
		{"story1-5-latam-except-brazil", "Story 1 scenario 5", "answers unknown, as before", unknownAnswer},
		{
			"story1-5-latam-except-brazil",
			"Story 1 scenario 5",
			"keeps LATAM in the regions after Brazil left",
			naming("LATAM"),
		},
		{
			"exclusion-es",
			exclLine + ": words come from data",
			"an exclusion in Spanish is unknown, as before",
			unknownAnswer,
		},
		{"exclusion-pt", exclLine, "an exclusion in Portuguese is unknown, as before", unknownAnswer},
		{
			"exclusion-word-from-data",
			exclLine + ": kind location_exclusion",
			"a custom word is unknown, as before",
			unknownAnswer,
		},
		{"exclusion-not", exclLine + `: "LATAM, not Brazil"`, "ignores the word not", listing(latam...)},
		{"exclusion-sin", exclLine + `: "LATAM, sin Brasil"`, "ignores the word sin", listing(latam...)},
		{"exclusion-menos", exclLine + `: "LATAM, menos Brasil"`, "ignores the word menos", listing(latam...)},
		{
			"exclusion-also-listed",
			exclLine + ": an excluded country is in no part",
			"another entry puts Brazil back",
			listing(latam...),
		},
		{
			"exclusion-beside-worldwide",
			exclLine + ": no region that lost a country",
			"keeps worldwide in the regions",
			naming("worldwide"),
		},
		{
			"exclusion-beside-worldwide",
			exclLine + ": no region that lost a country",
			"keeps LATAM in the regions",
			naming("LATAM"),
		},
		{
			"exclusion-two-countries",
			exclLine + ": everything after the first word",
			"excludes only the first country",
			listing(latamNoBR...),
		},
		{
			"exclusion-worldwide-except-latam",
			exclLine + ": an excluded region removes its countries",
			"keeps worldwide in the regions",
			naming("worldwide"),
		},
		{"exclusion-worldwide-except-latam", exclLine, "does not remove the LATAM countries", listing(world...)},
		{
			"words-nothing-is-not-an-exclusion",
			exclLine + `: "nothing" is not "not"; Prefer unknown`,
			`reads "nothing" as "not" (LATAM minus Brazil)`,
			listing(latamNoBR...),
		},
		{
			"words-nothing-is-not-an-exclusion",
			exclLine + `: "nothing" is not "not"; Prefer unknown`,
			"lists every LATAM country for the one unknown part",
			listing(latam...),
		},
		{
			"words-nothing-is-not-an-exclusion",
			exclLine + `: "nothing" is not "not"; Prefer unknown`,
			"names LATAM as a region",
			naming("LATAM"),
		},
	}
}

func unknownChecks() []check {
	return []check{
		{"exclusion-no-base", exclLine + ": there is no base", "lists what is left of nothing", listing(worldNoBR...)},
		{
			"exclusion-unresolved-base",
			exclLine + ": a base part is unresolved",
			"drops the unresolved base",
			listing(worldNoBR...),
		},
		{
			"exclusion-no-base-beside-entry",
			exclLine + `: there is no base, the whole job is unknown (["Chile", "except Brazil"])`,
			"ignores the exclusion entry and lists Chile",
			listing("CL"),
		},
		{
			"exclusion-no-base-beside-entry",
			exclLine + `: there is no base, the whole job is unknown (["Chile", "except Brazil"])`,
			"lists what is left of nothing",
			listing(worldNoBR...),
		},
		{
			"exclusion-unresolved-base-beside-entry",
			exclLine + `: a base part is unresolved, the whole job is unknown (["Atlantis except Brazil", "Chile"])`,
			"ignores the entry with the unresolved base and lists Chile",
			listing("CL"),
		},
		{
			"exclusion-unresolved-base-beside-entry",
			exclLine + `: a base part is unresolved, the whole job is unknown (["Atlantis except Brazil", "Chile"])`,
			"drops the unresolved base",
			listing(worldNoBR...),
		},
		{"exclusion-nothing-left", exclLine + ": nothing is left", "lists the base anyway", listing("BR")},
		{
			"exclusion-nothing-after-word",
			exclLine + `: nothing after the exclusion word ("LATAM except") excludes nothing (maintainer, 2026-12-04)`,
			"reads an empty exclusion as one that cannot be worked out",
			unknownAnswer,
		},
		{
			"exclusion-unresolved-part",
			exclLine + ": an excluded part does not resolve",
			"ignores the unresolved part",
			listing(latam...),
		},
		{
			"exclusion-not-in",
			exclLine + ": an excluded part does not resolve",
			"treats not in Brazil as all but Brazil",
			listing(worldNoBR...),
		},
		{
			"exclusion-second-word",
			exclLine + ": a second exclusion word",
			"applies the first word only",
			listing(latamNoBRCL...),
		},
		{
			"exclusion-city-part",
			exclLine + ": an excluded part does not resolve",
			"drops the city and applies Brazil",
			listing(latamNoBR...),
		},
		{
			"missing-world-except-latam",
			exclLine + ", FR-021",
			"answers eligible although LATAM is missing",
			listing(worldNoLatam...),
		},
		{"missing-world-except-latam", exclLine + ", FR-021", "gives no missing_region reason", noReason},
	}
}

func letterChecks() []check {
	return []check{
		{"letters-comma", lettLine, "lists Lebanon", listing("LB")},
		{"letters-comma", lettLine + ": the text is recorded", "does not record the text", recording()},
		{"letters-slash", lettLine, "lists Lebanon after a slash", listing("LB")},
		{"letters-dots", lettLine, "lists Lebanon for N.H.", listing("LB")},
		{"letters-usa", lettLine, "lists the USA after NH", listing("US")},
		{
			"letters-beside-entry",
			lettLine + ": other entries still count",
			"lists Lebanon beside Chile",
			listing("CL", "LB"),
		},
		{
			"letters-known-place",
			lettLine + ": unless it is itself a known place",
			"reads US as two letters",
			unknownAnswer,
		},
	}
}

func wordChecks() []check {
	return []check{
		{"anywhere-alone", anyLine, `"Anywhere" is not worldwide`, unknownAnswer},
		{"anywhere-missing", anyLine + ", FR-021", "answers eligible with worldwide missing", listing(world...)},
		{"anywhere-comma-chile", anyLine, "lists Chile for Anywhere, Chile", listing("CL")},
		{"anywhere-worldwide-comma-chile", anyLine, "lists worldwide for Worldwide, Chile", listing(world...)},
		{
			"anywhere-comma-chile-beside-entry",
			anyLine + `: the whole job is unknown (["Anywhere, Chile", "Argentina"])`,
			"ignores the Anywhere entry and lists Argentina",
			listing("AR"),
		},
		{
			"anywhere-comma-chile-beside-entry",
			anyLine + `: the whole job is unknown (["Anywhere, Chile", "Argentina"])`,
			"lists Chile beside Argentina",
			listing(argChile...),
		},
		{
			"anywhere-slash-chile",
			anyLine + ": other separators stay",
			"applies the comma rule to a slash",
			unknownAnswer,
		},
		{"words-remoto-latam", wordsLine, "a remote word breaks the place", unknownAnswer},
		{
			"words-remota-chile",
			wordsLine + ": not recorded as unresolved",
			"records the remote word",
			recording("Remota"),
		},
		{"words-remoto-alone", wordsLine + ": not recorded", "records the remote word alone", recording("Remoto")},
		{
			"words-remote-or-trailing",
			wordsLine + `: a trailing separator is ignored, "Remote or" reads as "Remote" (maintainer, 2026-12-04)`,
			`records the trailing "or" as an unresolved place`,
			recording("or"),
		},
		{
			"words-remote-or-trailing",
			wordsLine + `: a trailing separator is ignored, "Remote or" reads as "Remote" (maintainer, 2026-12-04)`,
			"records the whole text as an unresolved place",
			recording("Remote or"),
		},
		{
			"words-remote-or-trailing",
			wordsLine + `: "Remote or" follows the remote-with-no-place rule of "Remote" (story1-4-remote-alone)`,
			"lists every country",
			listing(world...),
		},
		{"words-chile-o-argentina", wordsLine, "o is not a separator", listing("CL")},
		{"words-chile-ou-argentina", wordsLine, "ou is not a separator", listing("CL")},
		{
			"words-no-o-chile-o-argentina",
			wordsLine + ": separators come from the data, and the data has none",
			"hardcodes o as a separator",
			listing(argChile...),
		},
		{
			"words-no-ou-chile-ou-argentina",
			wordsLine + ": separators come from the data, and the data has none",
			"hardcodes ou as a separator",
			listing(argChile...),
		},
		{
			"words-no-o-or-stays-in-code",
			wordsLine + `: English "or" stays in code as the base`,
			`takes "or" from the data only`,
			unknownAnswer,
		},
		{"words-sao-paulo-brasil", wordsLine + ": whole words", "splits São at its o", recording("Sã")},
		{"words-chile-e-argentina", wordsLine + ": never e", "e is a separator", listing(argChile...)},
		{
			"words-alias-with-o",
			wordsLine + ": after a known place's full name",
			"splits an alias at its o",
			unknownAnswer,
		},
	}
}

func fixChecks() []check {
	return []check{
		{
			"fix-remote-between",
			wordsLine + ": Remote is not a place",
			"records Remote between two countries",
			recording("Remote"),
		},
		{"fix-remote-or-latam-missing", "FR-021: a country beside a missing region", "keeps Chile", listing("CL")},
		{
			"fix-myanmar-burma",
			wordsLine + ": a known place's full name first",
			"cuts the bracket as a part",
			recording("Burma"),
		},
		{"fix-remote-dot", wordsLine, "Remote. is an unknown place", recording("Remote.")},
		{"fix-hundred-percent-remote", srcLine + ": text without letters", "records 100%", recording("100%")},
		{
			"fix-atlantis-and-exclusion",
			"spec edge cases, Chile or Atlantis; " + exclLine,
			"forgets Atlantis",
			recording(),
		},
		{"fix-bracket-or", brackets, "does not clean the stray bracket off Chile (Remote", unknownAnswer},
		{"fix-bracket-missing-latam", "FR-021, " + brackets, "keeps Argentina", listing("AR")},
		{
			"fix-empty-brackets",
			brackets + ": the text is not a place",
			"removes the brackets and reads Chile",
			listing("CL"),
		},
		{
			"fix-remote-in-a-name",
			wordsLine + ": whole text first",
			"removes Remote and reads United States",
			listing("US"),
		},
		{"fix-bracket-list-latam", brackets, "reads LATAM before the bracket", listing(latam...)},
		{
			"fix-bracket-list-no-latam",
			brackets + ", with LATAM missing",
			"reads the countries in the bracket",
			listing("BR", "CL"),
		},
		{
			"fix-three-parts",
			"spec edge cases, City, Country: two parts only",
			"forgives the first of three",
			recording(),
		},
	}
}

// TestEveryReopenedCaseHasItsWrongChange: each case added on 2026-12-04 has a source line and at least one
// wrong answer, and giving that answer, with every other answer right, fails that case and no other.
func TestEveryReopenedCaseHasItsWrongChange(t *testing.T) {
	checks := reopenedChecks()
	have := map[string]bool{}
	for _, c := range checks {
		have[c.name] = true
	}
	for _, c := range reopened() {
		if !have[c.Name] {
			t.Errorf("case %s has no wrong change", c.Name)
		}
	}
	for _, name := range []string{
		"story1-5-latam-except-brazil", "exclusion-es", "exclusion-pt", "exclusion-word-from-data",
	} {
		if !have[name] {
			t.Errorf("changed case %s has no wrong change", name)
		}
	}
	names := map[string]bool{}
	for _, c := range Cases() {
		names[c.Name] = true
	}
	for _, c := range checks {
		if !names[c.name] {
			t.Errorf("wrong change %q is for a case that does not exist: %s", c.change, c.name)
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			table := build(t, func(k Case, r geo.Result) geo.Result {
				if k.Name == c.name {
					return c.bad(r)
				}
				return r
			})
			if got := failing(Check(table.evaluator())); got != c.name {
				t.Errorf("%s: failed %q, want only %q", c.change, got, c.name)
			}
		})
	}
}

// TestTheRestOfARegionPartMayBeRecordedWhole: the spec does not say whether "NAMER" or "NAMER and" is recorded, so
// either passes.
func TestTheRestOfARegionPartMayBeRecordedWhole(t *testing.T) {
	for _, text := range []string{"NAMER", "NAMER and"} {
		table := build(t, func(c Case, r geo.Result) geo.Result {
			if c.Name == "inside-region-namer-latam" {
				return recording(text)(r)
			}
			return r
		})
		if got := failing(Check(table.evaluator())); got != "" {
			t.Errorf("recording %q failed %q", text, got)
		}
	}
}

// TestAnEvaluatorThatKnowsNothingFailsEveryDecision: with no rules, each case of the five decisions fails, except
// a guard that asks for unknown and nothing else (such as "LatAm and Chile"): that answer is right for it by
// definition, and its wrong changes (in reopenedChecks) are what it is tested by.
func TestAnEvaluatorThatKnowsNothingFailsEveryDecision(t *testing.T) {
	failed := strings.Split(failing(Check(geo.Unknown)), ",")
	for _, c := range decisions() {
		guard := c.Status == geo.StatusUnknown && len(c.Unresolved)+len(c.Mentioned)+len(c.Reasons) == 0
		if !guard && !slices.Contains(failed, c.Name) {
			t.Errorf("an evaluator that answers unknown for everything passed %s", c.Name)
		}
	}
}

// TestEveryRequiredReasonIsChecked: a case that names a reason code fails when the answer has no reasons.
func TestEveryRequiredReasonIsChecked(t *testing.T) {
	for _, c := range Cases() {
		if len(c.Reasons) == 0 {
			continue
		}
		table := build(t, func(k Case, r geo.Result) geo.Result {
			if k.Name == c.Name {
				return noReason(r)
			}
			return r
		})
		if got := failing(Check(table.evaluator())); got != c.Name {
			t.Errorf("%s: an answer without its reason failed %q, want only %q", c.Name, got, c.Name)
		}
	}
}
