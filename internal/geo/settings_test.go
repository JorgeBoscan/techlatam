package geo

// Tests for settings.go (WP07 folded T040-T043): the words and the place
// choices of one job site or company reach the evaluator as one value, and no
// word list stays in the rules. Each test judges the same input with and
// without the word or choice, so a rule that ignores the data cannot pass.

import (
	"slices"
	"testing"
)

// rulesWith is the exclusion and work-mode rules of testRules plus the given
// remote and separator words, one entry each.
func rulesWith(remote, separators []string) string {
	rules := "- kind: location_exclusion\n  lang: en\n" +
		"  pattern: \"(?i)\\\\b(except|excluding)\\\\b\"\n  output: exclusion\n" +
		"- kind: work_mode\n  lang: en\n  pattern: \"(?i)fully remote\"\n  output: remote\n"
	for _, w := range remote {
		rules += "- kind: location_remote\n  lang: en\n  pattern: \"(?i)" + w + "\"\n  output: remote\n"
	}
	for _, w := range separators {
		rules += "- kind: location_separator\n  lang: en\n  pattern: \"(?i)" + w + "\"\n  output: or\n"
	}
	return rules
}

func evalLocation(g *Gazetteer, location string) Result {
	return Evaluate.Evaluate(g, Input{Locations: []string{location}, WorkMode: "remote"})
}

// FR-008, the data side: the English remote word is not in the rules. With no
// remote word in the data "Remote" is a place that does not resolve; with the
// word in the data it is wording about remote work.
func TestWords_EnglishRemoteComesFromTheData(t *testing.T) {
	without := load(t, testAliases, testRegions, rulesWith(nil, nil))
	with := load(t, testAliases, testRegions, rulesWith([]string{"remote"}, nil))

	if got := evalLocation(without, "Remote - Chile"); !slices.Contains(got.Unresolved, "Remote") {
		t.Errorf("no remote word in the data: unresolved = %v, want it to hold Remote", got.Unresolved)
	}
	got := evalLocation(with, "Remote - Chile")
	if len(got.Unresolved) != 0 || !slices.Equal(got.Countries, []string{"CL"}) {
		t.Errorf(
			"with the word in the data: unresolved %v, countries %v; want none and [CL]",
			got.Unresolved,
			got.Countries,
		)
	}
}

// FR-008, the data side again, for the English separator "or".
func TestWords_EnglishOrComesFromTheData(t *testing.T) {
	without := load(t, testAliases, testRegions, rulesWith(nil, nil))
	with := load(t, testAliases, testRegions, rulesWith(nil, []string{"or"}))

	if got := evalLocation(without, "Chile or Argentina"); len(got.Countries) != 0 {
		t.Errorf("no separator word in the data: countries = %v, want none", got.Countries)
	}
	if got := evalLocation(with, "Chile or Argentina"); !slices.Equal(got.Countries, []string{"AR", "CL"}) {
		t.Errorf("with the word in the data: countries = %v, want [AR CL]", got.Countries)
	}
}

// US5 #6: the global words are the remote words of a set. Remove "remoto" from
// them and "Remoto" is no longer wording; add it back and it is again. The
// data's own remote words are replaced by the set's, not added to.
func TestSettings_WordsReplaceTheDataWords(t *testing.T) {
	g := load(t, testAliases, testRegions, rulesWith([]string{"remot[oa]"}, []string{"o"}))
	all := Settings{RemoteWords: []string{"remote", "remoto", "remota"}, SeparatorWords: []string{"or", "o"}}
	lacking := Settings{RemoteWords: []string{"remote", "remota"}, SeparatorWords: []string{"or", "o"}}

	if got := evalLocation(g.With(all), "Remoto - Chile"); len(got.Unresolved) != 0 {
		t.Errorf("with remoto among the words: unresolved = %v, want none", got.Unresolved)
	}
	if got := evalLocation(g.With(lacking), "Remoto - Chile"); !slices.Contains(got.Unresolved, "Remoto") {
		t.Errorf("without remoto among the words: unresolved = %v, want it to hold Remoto", got.Unresolved)
	}
	// The set's words, not the data's: "remote" is not in the data above.
	if got := evalLocation(g.With(all), "Remote - Chile"); len(got.Unresolved) != 0 {
		t.Errorf("the set's English word is not used: unresolved = %v", got.Unresolved)
	}
	if got := evalLocation(g.With(all), "Chile or Argentina"); !slices.Equal(got.Countries, []string{"AR", "CL"}) {
		t.Errorf("the set's separator: countries = %v, want [AR CL]", got.Countries)
	}
}

// The words of a set that has none leave the data's alone, and the same
// settings give the same gazetteer every time.
func TestSettings_NoWordsKeepTheDataAndTheDerivationIsStable(t *testing.T) {
	g := load(t, testAliases, testRegions, rulesWith([]string{"remot[oa]"}, nil))
	if got := evalLocation(g.With(Settings{}), "Remoto - Chile"); len(got.Unresolved) != 0 {
		t.Errorf("empty settings changed the data's words: unresolved %v", got.Unresolved)
	}
	s := Settings{Aliases: map[string]string{"Brasilia": "BR"}}
	a, b := g.With(s), g.With(s)
	if a != b || a.Version() != b.Version() || a.Version() == g.Version() {
		t.Errorf(
			"derived gazetteers: same=%v, versions %q %q vs base %q",
			a == b,
			a.Version(),
			b.Version(),
			g.Version(),
		)
	}
}

// US5 (places): aliases, regions and exclusion words of one site apply to its
// jobs only; another site's gazetteer is the base one.
func TestSettings_AliasesRegionsAndExclusionWordsApplyToTheirSiteOnly(t *testing.T) {
	g := load(t, testAliases, testRegions, rulesWith([]string{"remote"}, nil))
	site := Settings{
		Aliases:        map[string]string{"Cono Sur": "Southern Cone"},
		Regions:        map[string][]string{"Southern Cone": {"CL", "AR"}},
		ExclusionWords: []string{"barring"},
	}

	if got := evalLocation(g.With(site), "Cono Sur"); !slices.Equal(got.Countries, []string{"AR", "CL"}) {
		t.Errorf("the site's alias and region: countries = %v, want [AR CL]", got.Countries)
	}
	if got := evalLocation(g, "Cono Sur"); len(got.Countries) != 0 {
		t.Errorf("another site resolved the first site's alias: %v", got.Countries)
	}
	if got := evalLocation(
		g.With(site),
		"LATAM barring Brazil",
	); slices.Contains(got.Countries, "BR") ||
		len(got.Countries) == 0 {
		t.Errorf("the site's exclusion word: countries = %v, want LATAM without BR", got.Countries)
	}
	if got := evalLocation(
		g,
		"LATAM barring Brazil",
	); got.Status == StatusEligible &&
		!slices.Contains(got.Countries, "BR") {
		t.Errorf("another site used the first site's exclusion word: %v", got.Countries)
	}
}

// Decide uses the settings of the input, and a site that does not trust the
// source's country codes ignores them (US5 #5).
func TestDecide_UsesTheInputSettings(t *testing.T) {
	g := load(t, testAliases, testRegions, rulesWith([]string{"remote"}, nil))
	in := Input{Locations: []string{"Remote"}, CountryCodes: []string{"CL"}, WorkMode: "remote"}

	if got := Decide(g, Evaluate, in, nil); !slices.Equal(got.Countries, []string{"CL"}) {
		t.Fatalf("with the source's codes: countries = %v, want [CL] (the control)", got.Countries)
	}
	in.Settings = &Settings{IgnoreSourceCountryCodes: true}
	if got := Decide(g, Evaluate, in, nil); len(got.Countries) != 0 {
		t.Errorf("codes ignored: countries = %v, want none", got.Countries)
	}
	in.Settings = &Settings{Aliases: map[string]string{"Narnia": "CL"}}
	in.Locations = []string{"Narnia"}
	if got := Decide(g, Evaluate, in, nil); !slices.Equal(got.Countries, []string{"CL"}) {
		t.Errorf("an alias of the input's settings: countries = %v, want [CL]", got.Countries)
	}
}

// US5 #1 and #2 need new rule logic in the location rules, which are the
// maintainer's: a place taken from default_country (recorded as coming from the
// setting), and what a remote job with no place means (remote_without_place).
// The tests are written and skipped until the maintainer writes the rule.
func TestSettings_DefaultCountryIsAPlaceFromTheSetting(t *testing.T) {
	t.Skip("[MAINTAINER] default_country: a job that names no place gets the setting's country, recorded as coming " +
		"from the setting; new rule logic in the location rules")
	g := load(t, testAliases, testRegions, rulesWith([]string{"remote"}, nil))
	in := Input{WorkMode: "onsite", Settings: &Settings{DefaultCountry: "CO"}}

	got := Decide(g, Evaluate, in, nil)
	// spec.md US5 #1: its place is Colombia, recorded as coming from the setting. The reason is named
	// default_country here; eligibility.v1's reason pattern must then allow it (the maintainer decides).
	if !slices.Equal(got.Countries, []string{"CO"}) || got.Status != StatusEligible {
		t.Errorf(
			"no place + default_country CO: countries %v, status %q; want [CO], eligible",
			got.Countries,
			got.Status,
		)
	}
	if !slices.Contains(got.Reasons, "default_country") {
		t.Errorf("reasons %v: want default_country, the place coming from the setting", got.Reasons)
	}
	in.Locations = []string{"Chile"}
	if got := Decide(g, Evaluate, in, nil); slices.Contains(got.Countries, "CO") {
		t.Errorf("a job that names a place: countries %v, want the named place only", got.Countries)
	}
}

func TestSettings_RemoteWithoutPlaceChoosesWhatNoPlaceMeans(t *testing.T) {
	t.Skip("[MAINTAINER] remote_without_place (unknown, worldwide, region + remote_region): " +
		"new rule logic in the location rules")
	g := load(t, testAliases, testRegions, rulesWith([]string{"remote"}, nil))
	decide := func(s Settings) Result {
		return Decide(g, Evaluate, Input{Locations: []string{"Remote"}, WorkMode: "remote", Settings: &s}, nil)
	}

	// spec.md US5 #2: worldwide is open worldwide, unknown stays unknown, region is open to that region.
	if got := decide(
		Settings{RemoteWithoutPlace: "worldwide"},
	); got.Status != StatusEligible ||
		len(got.Countries) < 5 {
		t.Errorf(
			"worldwide: status %q, countries %v; want eligible and open to every country",
			got.Status,
			got.Countries,
		)
	}
	if got := decide(Settings{RemoteWithoutPlace: "unknown"}); got.Status != StatusUnknown || len(got.Countries) != 0 {
		t.Errorf("unknown: status %q, countries %v; want unknown and no country", got.Status, got.Countries)
	}
	got := decide(Settings{RemoteWithoutPlace: "region", RemoteRegion: "LATAM"})
	if got.Status != StatusEligible || !slices.Equal(got.Countries, []string{"AR", "BR", "CL", "CO", "MX"}) {
		t.Errorf(
			"region LATAM: status %q, countries %v; want eligible and the LATAM countries",
			got.Status,
			got.Countries,
		)
	}
}
