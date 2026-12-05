// Package geotest is the shared test suite for eligibility evaluators (FR-011). Check runs every case against an
// evaluator on small invented datasets and returns what it got wrong, so that the suite itself can be tested
// against wrong evaluators. It lives outside internal/geo, because the CI coverage step expects one result there.
//
// The suite states only what the spec states: statuses, countries, unresolved places and, for a missing region,
// that its reason code is present. It says nothing about the order or the wording of reasons, and it calls the
// evaluator directly, never geo.Decide.
package geotest

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/JorgeBoscan/techlatam/internal/geo"
)

const (
	runs = 3 // each case is evaluated this many times and must give the same answer

	full      = "full"
	noLatam   = "no-latam"
	noWorld   = "no-worldwide"
	noAliases = "no-aliases"
	custom    = "custom-exclusion"
	noRemote  = "no-remote-words"
	orAlias   = "alias-with-or"
	cityAlias = "city-alias"
	noSeps    = "no-o-ou-separators"

	aliases = "Georgia: Atlanta\nUS: United States\nUSA: United States\nLatAm: LATAM\nLatin America: LATAM\n" +
		"Global: worldwide\n" + "Anywhere: worldwide\n"
	latamRegion = "- name: LATAM\n  countries: [MX, CO, AR, BR, CL]\n"
	worldRegion = "- name: worldwide\n  countries: [US, CA, GB, DE, MX, BR, CO, AR, CL]\n"
)

// The words of the datasets come from rules.yaml in a real run, and are written here the same way: whole words
// through the neighbors the pattern takes, since RE2 has no lookaround.
var (
	exclusions = rule(geo.KindExclusion, "en", "(?i)\\\\b(except|excluding)\\\\b", "exclusion") +
		rule(geo.KindExclusion, "es", "(?i)\\\\b(excepto|excluyendo)\\\\b", "exclusion") +
		rule(geo.KindExclusion, "pt", "(?i)\\\\b(exceto|excluindo)\\\\b", "exclusion") +
		rule(
			geo.KindExclusion,
			"en",
			edged("not"),
			"exclusion",
		) + rule(geo.KindExclusion, "es", edged("sin"), "exclusion") +
		rule(geo.KindExclusion, "es", edged("menos"), "exclusion")
	barring = rule(geo.KindExclusion, "en", "(?i)barring", "exclusion")
	// The English words are data too (FR-008): no word list stays in the rules.
	remoteEn   = rule(geo.KindRemote, "en", "(?i)remote", "remote")
	orEn       = rule(geo.KindSeparator, "en", "(?i)or", "or")
	remoteWord = remoteEn + rule(geo.KindRemote, "es", "(?i)remot[oa]", "remote")
	orWords    = orEn + rule(geo.KindSeparator, "es", "(?i)o", "or") + rule(geo.KindSeparator, "pt", "(?i)ou", "or")
	// workModes are the work_mode entries the parser reads too; the rules skip them as no place ("Chile (Hybrid)").
	workModes = rule(geo.KindWorkMode, "en", "(?i)\\\\bhybrid\\\\b", "hybrid") +
		rule(geo.KindWorkMode, "en", "(?i)on-?site|in[- ]office", "onsite") +
		rule(geo.KindWorkMode, "es", "(?i)h[ií]brido", "hybrid") +
		rule(geo.KindWorkMode, "es", "(?i)presencial", "onsite")
)

// datasets are the three files geo.Load reads, by dataset name.
var datasets = map[string][3]string{
	full:      {aliases, latamRegion + worldRegion, exclusions + remoteWord + orWords + workModes},
	noLatam:   {aliases, worldRegion, exclusions + remoteWord + orWords + workModes},
	noWorld:   {aliases, latamRegion, exclusions + remoteWord + orWords + workModes},
	noAliases: {"Home: Chile\n", latamRegion + worldRegion, exclusions + remoteWord + orWords + workModes},
	custom:    {aliases, latamRegion + worldRegion, barring + remoteEn + orEn + workModes},
	noRemote:  {aliases, latamRegion + worldRegion, exclusions + remoteEn + orWords + workModes},
	// The data has no Spanish or Portuguese separator words, so "o" and "ou" split nothing
	// (only the English "or" does).
	noSeps: {aliases, latamRegion + worldRegion, exclusions + remoteWord + orEn + workModes},
	orAlias: {
		aliases + "Uno o Dos: Chile\n", latamRegion + worldRegion, exclusions + remoteWord + orWords + workModes,
	},
	// An alias whose target is not a region or a country name points to a city, as Georgia does to Atlanta.
	cityAlias: {
		aliases + "Bogota: Bogotá D.C.\n", latamRegion + worldRegion, exclusions + remoteWord + orWords + workModes,
	},
}

// Case is one input, the dataset it runs on, and what the spec says about the answer. A status or an exact
// country list that is not set is not checked.
type Case struct {
	Name       string
	Dataset    string
	Input      geo.Input
	Status     string
	Exact      bool     // Countries is the whole list, empty or not
	Countries  []string // sorted
	Forbid     []string // countries that must not be listed
	NoRegions  []string // regions that must not appear in the result's regions (a region that lost a country)
	Unresolved []string // places that must be recorded
	Mentioned  []string // words that some recorded unresolved text must hold, whole, when the spec leaves the text open
	Unrecorded []string // places that must not be recorded as unresolved
	Reasons    []string // reason codes that must be present, in any order and among others
}

// rule writes one entry of parsing/rules.yaml. The pattern is written inside double quotes, so a backslash in it
// must already be doubled.
func rule(kind, lang, pattern, output string) string {
	return "- kind: " + kind + "\n  lang: " + lang + "\n  pattern: \"" + pattern + "\"\n  output: " + output + "\n"
}

// edged is a whole-word pattern that takes one neighbor on each side: the start or end of the text, or a character
// that is not a letter, digit or mark.
func edged(word string) string {
	const edge = "[^\\\\p{L}\\\\p{N}\\\\p{M}]"
	return "(?i)(?:^|" + edge + ")" + word + "(?:$|" + edge + ")"
}

// Right gives an answer that satisfies the case. Tests use it to build lookup tables.
func (c Case) Right() geo.Result {
	status := c.Status
	if status == "" {
		status = geo.StatusUnknown
	}
	var countries []string
	if c.Exact {
		countries = c.Countries
	}
	reasons := append([]string{}, c.Reasons...)
	return geo.Result{
		Eligibility: geo.Eligibility{Status: status, Countries: countries, Reasons: reasons, Regions: []string{}},
		Unresolved:  append(slices.Clone(c.Unresolved), c.Mentioned...),
	}
}

// dataset loads one of the suite's datasets.
func dataset(name string) (*geo.Gazetteer, error) {
	files, ok := datasets[name]
	if !ok {
		return nil, fmt.Errorf("geotest: no dataset %q", name)
	}
	dir, err := os.MkdirTemp("", "geotest")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // a leftover temporary folder is not worth failing the suite
	for rel, content := range map[string]string{
		"geo/aliases.yaml": files[0], "geo/regions.yaml": files[1], "parsing/rules.yaml": files[2],
	} {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			return nil, err
		}
	}
	return geo.Load(os.DirFS(dir))
}

// Check runs the suite against an evaluator and returns every failure; nil means it passed.
func Check(e geo.Evaluator) []error {
	if e.Evaluate == nil {
		return []error{fmt.Errorf("evaluator %q has no Evaluate function", e.Version)}
	}
	var errs []error
	loaded := map[string]*geo.Gazetteer{}
	for _, c := range Cases() {
		g, ok := loaded[c.Dataset]
		if !ok {
			var err error
			if g, err = dataset(c.Dataset); err != nil {
				errs = append(errs, fmt.Errorf("%s: dataset %s: %w", c.Name, c.Dataset, err))
				continue
			}
			loaded[c.Dataset] = g
		}
		errs = append(errs, checkCase(e, g, c)...)
	}
	return errs
}

func checkCase(e geo.Evaluator, g *geo.Gazetteer, c Case) []error {
	first := e.Evaluate(g, c.Input)
	var errs []error
	for range runs - 1 {
		if again := e.Evaluate(g, c.Input); !reflect.DeepEqual(first, again) {
			errs = append(errs, fmt.Errorf("%s: two runs on the same input gave %+v and %+v", c.Name, first, again))
		}
	}
	for _, msg := range problems(c, first) {
		errs = append(errs, fmt.Errorf("%s: %s (input %+v, got %+v)", c.Name, msg, c.Input, first))
	}
	return errs
}

// problems lists what is wrong with res for case c.
func problems(c Case, res geo.Result) []string {
	out := statusProblems(c, res)
	// Exact lists are sorted and have no duplicates, so this also catches an unsorted or repeated answer.
	if c.Exact && !slices.Equal(res.Countries, c.Countries) {
		out = append(out, fmt.Sprintf("countries must be exactly %v", c.Countries))
	}
	for _, code := range c.Forbid {
		if slices.Contains(res.Countries, code) {
			out = append(out, "must not list "+code)
		}
	}
	return append(append(out, placeProblems(c, res)...), mentionProblems(c, res)...)
}

// mentionProblems lists the words that no recorded unresolved text holds as a whole word (letters and digits).
func mentionProblems(c Case, res geo.Result) []string {
	var out []string
	for _, word := range c.Mentioned {
		held := slices.ContainsFunc(res.Unresolved, func(text string) bool {
			return slices.Contains(strings.FieldsFunc(text, func(r rune) bool {
				return !unicode.IsLetter(r) && !unicode.IsDigit(r)
			}), word)
		})
		if !held {
			out = append(out, fmt.Sprintf("must record some unresolved text holding the word %q", word))
		}
	}
	return out
}

// placeProblems lists the unresolved places and reasons that are missing or that must not be there.
func placeProblems(c Case, res geo.Result) []string {
	var out []string
	for _, name := range c.NoRegions {
		if slices.Contains(res.Regions, name) {
			out = append(out, fmt.Sprintf("must not name the region %q: it lost a country", name))
		}
	}
	for _, place := range c.Unresolved {
		if !slices.Contains(res.Unresolved, place) {
			out = append(out, fmt.Sprintf("must record %q as unresolved", place))
		}
	}
	for _, place := range c.Unrecorded {
		if slices.Contains(res.Unresolved, place) {
			out = append(out, fmt.Sprintf("must not record %q as unresolved", place))
		}
	}
	for _, reason := range c.Reasons {
		if !slices.Contains(res.Reasons, reason) {
			out = append(out, fmt.Sprintf("must give the reason %q", reason))
		}
	}
	return out
}

func statusProblems(c Case, res geo.Result) []string {
	switch {
	case res.Status != geo.StatusEligible && res.Status != geo.StatusUnknown:
		return []string{"status must be eligible or unknown, the evaluator is not given red flags"}
	case c.Status != "" && res.Status != c.Status:
		return []string{"wrong status, want " + c.Status}
	case (res.Status == geo.StatusEligible) != (len(res.Countries) > 0):
		return []string{"eligible needs a country, and unknown lists none"}
	}
	return nil
}
