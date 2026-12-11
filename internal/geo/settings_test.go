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
func TestSettings_DefaultCountryIsAPlaceFromTheSetting(t *testing.T) {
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

func TestSettings_DefaultCountryComesAfterPlacesCodesAndRemoteWithoutPlace(t *testing.T) {
	g := load(t, testAliases, testRegions, rulesWith([]string{"remote"}, nil))
	decide := func(in Input) Result { return Decide(g, Evaluate, in, nil) }
	set := func(s Settings) *Settings { s.DefaultCountry = "CO"; return &s }

	if got := decide(Input{Locations: []string{"Chile"}, WorkMode: "onsite", Settings: set(Settings{})}); !slices.Equal(
		got.Countries, []string{"CL"}) || slices.Contains(got.Reasons, "default_country") {
		t.Errorf("a named place: %v %v, want [CL] without default_country", got.Countries, got.Reasons)
	}
	if got := decide(Input{CountryCodes: []string{"AR"}, WorkMode: "onsite", Settings: set(Settings{})}); !slices.Equal(
		got.Countries, []string{"AR"}) || slices.Contains(got.Reasons, "default_country") {
		t.Errorf("a usable source code: %v %v, want [AR] without default_country", got.Countries, got.Reasons)
	}
	// Remote with the remote_without_place setting: it decides, not default_country.
	got := decide(Input{Locations: []string{"Remote"}, WorkMode: "remote",
		Settings: set(Settings{RemoteWithoutPlace: "worldwide"})})
	if len(got.Countries) < 5 || !slices.Contains(got.Reasons, "remote_without_place") ||
		slices.Contains(got.Reasons, "default_country") {
		t.Errorf(
			"remote_without_place worldwide: %v %v, want every country, no default_country",
			got.Countries,
			got.Reasons,
		)
	}
	// "unknown" or unset remote_without_place leaves the remote job to default_country.
	for _, s := range []Settings{{}, {RemoteWithoutPlace: "unknown"}} {
		got := decide(Input{Locations: []string{"Remote"}, WorkMode: "remote", Settings: set(s)})
		if !slices.Equal(got.Countries, []string{"CO"}) || !slices.Equal(got.Reasons, []string{"default_country"}) {
			t.Errorf("remote, %+v: %v %v, want [CO] with default_country only", s, got.Countries, got.Reasons)
		}
	}
	// A job that names a place nobody knows is not placeless: it stays unknown.
	if got := decide(
		Input{Locations: []string{"Atlantis"}, WorkMode: "onsite", Settings: set(Settings{})},
	); got.Status != StatusUnknown {
		t.Errorf("unresolved place: status %q, want unknown", got.Status)
	}
	// A red flag keeps the job restricted, with no countries.
	red := Decide(g, Evaluate, Input{WorkMode: "onsite", Settings: set(Settings{})}, []string{"us-only"})
	if red.Status != StatusRestricted || len(red.Countries) != 0 {
		t.Errorf("red flag: %q %v, want restricted with no countries", red.Status, red.Countries)
	}
}

func TestDecide_RecordsTZWindowAndAuthorizationWhateverTheStatus(t *testing.T) {
	g := load(t, testAliases, testRegions, rulesWith([]string{"remote"}, nil))
	tz := &TZWindow{MinUTCOffset: -5, MaxUTCOffset: -1}
	in := Input{
		Locations:     []string{"Chile"},
		WorkMode:      "remote",
		TZWindow:      tz,
		Authorization: []string{"US", "CA", "US"},
	}
	for name, got := range map[string]Result{
		"eligible":   Decide(g, Evaluate, in, nil),
		"restricted": Decide(g, Evaluate, in, []string{"us-only"}),
		"unknown": Decide(
			g, Evaluate, Input{WorkMode: "remote", TZWindow: tz, Authorization: []string{"CA"}}, nil),
		"unknown evaluator": Decide(g, Unknown, in, nil),
	} {
		if got.TZWindow == nil || *got.TZWindow != *tz || len(got.AuthorizationRequired) == 0 {
			t.Errorf("%s: tz %v auth %v, want both recorded", name, got.TZWindow, got.AuthorizationRequired)
		}
	}
	if got := Decide(
		g,
		Evaluate,
		in,
		nil,
	); got.Status != StatusEligible ||
		!slices.Equal(got.AuthorizationRequired, []string{"CA", "US"}) {
		t.Errorf("eligible: status %q auth %v, want eligible and [CA US]", got.Status, got.AuthorizationRequired)
	}
	if red := Decide(g, Evaluate, in, []string{"us-only"}); red.Status != StatusRestricted || len(red.Countries) != 0 {
		t.Errorf("red flag with facts: %q %v, want restricted with no countries", red.Status, red.Countries)
	}
	// Facts that do not fit eligibility.v1 are dropped, not stored.
	bad := Decide(g, Evaluate, Input{WorkMode: "remote", TZWindow: &TZWindow{MinUTCOffset: 3, MaxUTCOffset: -3},
		Authorization: []string{"usa"}}, nil)
	if bad.TZWindow != nil || len(bad.AuthorizationRequired) != 0 {
		t.Errorf("bad facts kept: %v %v", bad.TZWindow, bad.AuthorizationRequired)
	}
}

func TestSettings_RemoteWithoutPlaceChoosesWhatNoPlaceMeans(t *testing.T) {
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
	// The answer is recorded as coming from the setting, beside the region it gave.
	if !slices.Equal(got.Reasons, []string{"region", "remote_without_place"}) ||
		!slices.Equal(got.Regions, []string{"LATAM"}) {
		t.Errorf(
			"region LATAM: reasons %v, regions %v; want [region remote_without_place], [LATAM]",
			got.Reasons,
			got.Regions,
		)
	}
	if got := decide(Settings{}); got.Status != StatusUnknown || !slices.Equal(got.Reasons, []string{"no_place"}) {
		t.Errorf("no setting: status %q, reasons %v; want unknown, [no_place]", got.Status, got.Reasons)
	}
}

// remote_without_place speaks only for a remote job that names no place: a place the job names, a source country
// code, or a job that is not remote keeps its own answer.
func TestSettings_RemoteWithoutPlaceOnlyWhenNoPlace(t *testing.T) {
	g := load(t, testAliases, testRegions, rulesWith([]string{"remote"}, nil))
	s := &Settings{RemoteWithoutPlace: "worldwide"}
	cases := []struct {
		name string
		in   Input
		want []string
	}{
		{
			"a named place",
			Input{Locations: []string{"Remote - Chile"}, WorkMode: "remote", Settings: s},
			[]string{"CL"},
		},
		{
			"a source code",
			Input{Locations: []string{"Remote"}, CountryCodes: []string{"CO"}, WorkMode: "remote", Settings: s},
			[]string{"CO"},
		},
		{"onsite", Input{WorkMode: "onsite", Settings: s}, []string{}},
		{"hybrid", Input{Locations: []string{"Remote"}, WorkMode: "hybrid", Settings: s}, []string{}},
		{"an unresolved place", Input{Locations: []string{"Atlantis"}, WorkMode: "remote", Settings: s}, []string{}},
	}
	for _, c := range cases {
		got := Decide(g, Evaluate, c.in, nil)
		if !slices.Equal(got.Countries, c.want) || slices.Contains(got.Reasons, "remote_without_place") {
			t.Errorf(
				"%s: countries %v, reasons %v; want %v and not from the setting",
				c.name,
				got.Countries,
				got.Reasons,
				c.want,
			)
		}
	}
}

// v1-04 (FR-007): a part that is only a work-mode word ("Hybrid") is wording about the job, not a place, so it is
// not unresolved and the remote_without_place setting speaks for the job, as it does for "Remote".
func TestSettings_WorkModeOnlyPartIsNoPlace(t *testing.T) {
	g := load(
		t,
		testAliases,
		testRegions,
		rulesWith(
			[]string{"remote"},
			nil,
		)+"- kind: work_mode\n  lang: en\n  pattern: \"(?i)hybrid\"\n  output: hybrid\n",
	)
	s := &Settings{RemoteWithoutPlace: "region", RemoteRegion: "LATAM"}
	latam := []string{"AR", "BR", "CL", "CO", "MX"}

	for _, location := range []string{"Hybrid", "Hybrid; Remote", "Remote | Hybrid"} {
		got := Decide(g, Evaluate, Input{Locations: []string{location}, WorkMode: "remote", Settings: s}, nil)
		if !slices.Equal(got.Countries, latam) || slices.Contains(got.Unresolved, "Hybrid") {
			t.Errorf("%q: countries %v, unresolved %v; want the LATAM countries and no Hybrid", location,
				got.Countries, got.Unresolved)
		}
	}

	// A work-mode word beside a place was already dropped, and still is.
	got := Decide(g, Evaluate, Input{Locations: []string{"Chile (Hybrid)"}, WorkMode: "hybrid", Settings: s}, nil)
	if !slices.Equal(got.Countries, []string{"CL"}) || len(got.Unresolved) != 0 {
		t.Errorf("Chile (Hybrid): countries %v, unresolved %v; want [CL] and nothing unresolved",
			got.Countries, got.Unresolved)
	}
}
