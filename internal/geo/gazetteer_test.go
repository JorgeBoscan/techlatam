package geo

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// notPattern is how the data writes a whole-word exclusion: RE2 has no lookaround, so the pattern itself takes one
// neighbor character on each side.
const notPattern = "(?i)(?:^|[^\\\\p{L}\\\\p{N}\\\\p{M}])not(?:$|[^\\\\p{L}\\\\p{N}\\\\p{M}])"

const (
	testAliases = "Georgia: Atlanta\nUSA: United States\nLatAm: LATAM\nGlobal: worldwide\n"
	testRegions = "- name: LATAM\n  countries: [MX, CO, AR, BR, CL]\n" +
		"- name: worldwide\n  countries: [US, GB, DE, MX, BR, CO, AR, CL]\n"
	testRules = "- kind: location_exclusion\n  lang: en\n" +
		"  pattern: \"(?i)\\\\b(except|excluding)\\\\b\"\n  output: exclusion\n" +
		"- kind: location_exclusion\n  lang: en\n  pattern: \"" + notPattern + "\"\n  output: exclusion\n" +
		"- kind: location_remote\n  lang: en\n  pattern: \"(?i)remote\"\n  output: remote\n" +
		"- kind: location_separator\n  lang: en\n  pattern: \"(?i)or\"\n  output: or\n" +
		"- kind: location_remote\n  lang: es\n  pattern: \"(?i)remot[oa]\"\n  output: remote\n" +
		"- kind: location_separator\n  lang: es\n  pattern: \"(?i)o\"\n  output: or\n" +
		"- kind: location_separator\n  lang: pt\n  pattern: \"(?i)ou\"\n  output: or\n" +
		"- kind: work_mode\n  lang: en\n  pattern: \"(?i)fully remote\"\n  output: remote\n"
)

// iso3166 is the list of the 249 officially assigned ISO 3166-1 alpha-2 codes, written out here on purpose: the
// gazetteer must not lose one of them while it drops groups and reserved codes.
const iso3166 = "AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ " +
	"BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM " +
	"DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS " +
	"GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN " +
	"KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ " +
	"MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM " +
	"PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV " +
	"SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI " +
	"VN VU WF WS YE YT ZA ZM ZW"

// writeData writes the three files geo.Load reads and returns the folder.
func writeData(t *testing.T, aliases, regions, rules string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range map[string]string{
		"geo/aliases.yaml":     aliases,
		"geo/regions.yaml":     regions,
		"parsing/rules.yaml":   rules,
		"parsing/ignored.yaml": "not read",
	} {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func load(t *testing.T, aliases, regions, rules string) *Gazetteer {
	t.Helper()
	g, err := Load(os.DirFS(writeData(t, aliases, regions, rules)))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return g
}

func defaultGazetteer(t *testing.T) *Gazetteer {
	t.Helper()
	return load(t, testAliases, testRegions, testRules)
}

func wantCountry(t *testing.T, g *Gazetteer, text, code string) {
	t.Helper()
	if p := g.Lookup(text); p.Kind != CountryPlace || p.Country != code {
		t.Errorf("Lookup(%q) = %+v, want country %s", text, p, code)
	}
}

func wantUnresolved(t *testing.T, g *Gazetteer, text string) {
	t.Helper()
	if p := g.Lookup(text); p.Kind != Unresolved {
		t.Errorf("Lookup(%q) = %+v, want unresolved", text, p)
	}
}

func TestNamesInThreeLanguages(t *testing.T) {
	g := defaultGazetteer(t)
	wantCountry(t, g, "Germany", "DE")
	wantCountry(t, g, "Alemania", "DE")
	wantCountry(t, g, "Alemanha", "DE")
	wantCountry(t, g, "Brazil", "BR")
	wantCountry(t, g, "Brasil", "BR")
	wantCountry(t, g, "Japón", "JP")
}

func TestCodesAreCurrent(t *testing.T) {
	g := defaultGazetteer(t)
	for _, code := range []string{"DE", "GB", "FR", "CL", "CA"} {
		if p := g.LookupCode(code); p.Kind != CountryPlace || p.Country != code {
			t.Errorf("LookupCode(%q) = %+v, want that country", code, p)
		}
	}
	// Withdrawn, merged and reserved codes, and things that are not countries.
	for _, code := range []string{"DD", "UK", "FX", "BU", "SU", "EU", "ZZ", "AN", "419", "001", "", "D", "DEU"} {
		if p := g.LookupCode(code); p.Kind != Unresolved {
			t.Errorf("LookupCode(%q) = %+v, want unresolved", code, p)
		}
	}
	wantCountry(t, g, "Germany", "DE")
	wantCountry(t, g, "United Kingdom", "GB")
	wantCountry(t, g, "France", "FR")
	for _, text := range []string{"", "   ", "Latin America and the Caribbean", "European Union", "World"} {
		wantUnresolved(t, g, text)
	}
	for code := range g.codes {
		if len(code) != 2 || strings.ToUpper(code) != code {
			t.Errorf("code %q is not two capital letters", code)
		}
	}
}

func TestDuplicateRegionsMerge(t *testing.T) {
	regions := "- name: LATAM\n  countries: [MX, CO]\n- name: Andes\n  countries: [PE]\n" +
		"- name: LATAM\n  countries: [CO, AR]\n"
	g := load(t, testAliases, regions, testRules)
	want := []Region{{Name: "Andes", Countries: []string{"PE"}}, {Name: "LATAM", Countries: []string{"AR", "CO", "MX"}}}
	if got := g.Regions(); !reflect.DeepEqual(got, want) {
		t.Errorf("Regions() = %+v, want %+v", got, want)
	}
	if p := g.Lookup("latam"); p.Kind != RegionPlace || !reflect.DeepEqual(p.Countries, []string{"AR", "CO", "MX"}) {
		t.Errorf("Lookup(latam) = %+v", p)
	}
}

func TestRegionsSortedAndCopied(t *testing.T) {
	regions := "- name: zeta\n  countries: [MX]\n- name: Beta\n  countries: [CO]\n" +
		"- name: alpha\n  countries: [BR, AR, BR]\n"
	g := load(t, testAliases, regions, testRules)
	got := g.Regions()
	if names := []string{
		got[0].Name,
		got[1].Name,
		got[2].Name,
	}; !reflect.DeepEqual(
		names,
		[]string{"Beta", "alpha", "zeta"},
	) {
		t.Errorf("names = %v, want sorted by name", names)
	}
	if !reflect.DeepEqual(got[1].Countries, []string{"AR", "BR"}) {
		t.Errorf("countries = %v, want sorted without duplicates", got[1].Countries)
	}
	got[1].Countries[0] = "XX"
	got[1].Name = "changed"
	if again := g.Regions(); again[1].Name != "alpha" || again[1].Countries[0] != "AR" {
		t.Error("changing the result of Regions() changed the gazetteer")
	}
}

func TestClashingNamesAreUnresolved(t *testing.T) {
	aliases := "Café: Chile\nCafe: Peru\nSame: Chile\nsame: chile\n"
	regions := "- name: Región A\n  countries: [MX]\n- name: Region A\n  countries: [CO]\n" + testRegions
	g := load(t, aliases, regions, testRules)
	wantUnresolved(t, g, "cafe")
	wantUnresolved(t, g, "CAFÉ")
	wantCountry(t, g, "same", "CL") // equal after case and accents, but the same place
	wantUnresolved(t, g, "region a")
	if len(g.Regions()) != 4 {
		t.Errorf("Regions() = %+v, want both clashing regions kept", g.Regions())
	}
}

func TestAliasChainsStop(t *testing.T) {
	g := load(
		t,
		"Foo: Bar\nBar: Chile\nBaz: DE\nCono: LATAM\nAlemanes: Deutschland\nDeutschland: Germany\n",
		testRegions,
		testRules,
	)
	wantUnresolved(t, g, "foo")
	wantCountry(t, g, "bar", "CL")
	wantUnresolved(t, g, "baz") // a target is never a code
	wantUnresolved(t, g, "alemanes")
	wantCountry(t, g, "Deutschland", "DE")
	if p := g.Lookup("cono"); p.Kind != RegionPlace || p.Region != "LATAM" {
		t.Errorf("Lookup(cono) = %+v, want the LATAM region", p)
	}
}

func TestTargetsAreEnglishNamesOnly(t *testing.T) {
	g := load(t, "Foo: Alemania\nBar: Germany\n", testRegions, testRules)
	wantUnresolved(t, g, "foo")
	wantCountry(t, g, "bar", "DE")
}

func TestAccentsAndCaseDoNotMatter(t *testing.T) {
	g := defaultGazetteer(t)
	for _, text := range []string{"México", "MEXICO", "mexico", "  méxico  ", "MÉXICO"} {
		wantCountry(t, g, text, "MX")
	}
	wantCountry(t, g, "japon", "JP") // the Spanish name is Japón
	wantCountry(t, g, "JAPÃO", "JP")
	wantCountry(t, g, "japao", "JP")
	wantCountry(t, g, "Peru", "PE")
	wantCountry(t, g, "PERÚ", "PE")
	wantCountry(t, g, "united  states", "US")
	if p := g.Lookup("LATAM"); p.Kind != RegionPlace {
		t.Errorf("Lookup(LATAM) = %+v", p)
	}
	if p := g.Lookup("lAtAm"); p.Kind != RegionPlace {
		t.Errorf("Lookup(lAtAm) = %+v", p)
	}
}

func TestAliasesWin(t *testing.T) {
	wantUnresolved(t, defaultGazetteer(t), "Georgia")
	wantCountry(t, load(t, "USA: United States\n", testRegions, testRules), "Georgia", "GE")
}

func TestTwoLetterTextIsNotACountry(t *testing.T) {
	g := defaultGazetteer(t)
	for _, text := range []string{"CA", "ca", "DE", "CO", "US", "UK", "Austin, TX"} {
		wantUnresolved(t, g, text)
	}
	if p := g.LookupCode("CA"); p.Kind != CountryPlace || p.Country != "CA" {
		t.Errorf("LookupCode(CA) = %+v, want Canada", p)
	}
	if p := g.LookupCode(" ca "); p.Country != "CA" {
		t.Errorf("LookupCode(\" ca \") = %+v, want Canada", p)
	}
}

func TestMissingRegionIsReported(t *testing.T) {
	onlyOther := "- name: Andes\n  countries: [PE]\n"
	g := load(t, testAliases, onlyOther, testRules)
	for text, region := range map[string]string{
		"LATAM": "LATAM", "latam": "LATAM", "LatAm": "LATAM", "Worldwide": "worldwide", "Global": "worldwide",
	} {
		if p := g.Lookup(text); p.Kind != MissingRegion || p.Region != region || len(p.Countries) != 0 {
			t.Errorf("Lookup(%q) = %+v, want missing region %s", text, p, region)
		}
	}
	if p := g.Lookup("andes"); p.Kind != RegionPlace {
		t.Errorf("Lookup(andes) = %+v", p)
	}
}

func TestRegionsComeFromData(t *testing.T) {
	g := load(t, testAliases, "- name: LATAM\n  countries: [PE]\n- name: Mercosur\n  countries: [AR, BR]\n", testRules)
	wantUnresolved(t, g, "Latin America") // not an alias in this data
	if p := g.Lookup("LatAm"); p.Kind != RegionPlace || !reflect.DeepEqual(p.Countries, []string{"PE"}) {
		t.Errorf("Lookup(LatAm) = %+v, want LATAM with PE only", p)
	}
	if p := g.Lookup("mercosur"); !reflect.DeepEqual(p.Countries, []string{"AR", "BR"}) {
		t.Errorf("Lookup(mercosur) = %+v", p)
	}
}

func TestVersionCoversEveryFile(t *testing.T) {
	base := defaultGazetteer(t).Version()
	if base == "" || base != defaultGazetteer(t).Version() {
		t.Fatalf("version %q is empty or not stable", base)
	}
	changes := map[string][3]string{
		"aliases": {testAliases + "Foo: Chile\n", testRegions, testRules},
		"regions": {testAliases, testRegions + "- name: Andes\n  countries: [PE]\n", testRules},
		"rules": {
			testAliases,
			testRegions,
			testRules + "- kind: location_exclusion\n  lang: en\n  pattern: barring\n  output: exclusion\n",
		},
		"remote words": {testAliases, testRegions, testRules + oneRule(KindRemote, "(?i)teletrabajo", "remote")},
		"separators":   {testAliases, testRegions, testRules + oneRule(KindSeparator, "(?i)oder", "or")},
	}
	for name, files := range changes {
		if got := load(t, files[0], files[1], files[2]).Version(); got == base {
			t.Errorf("changing %s kept version %s", name, base)
		}
	}
	// A comment or a different layout is not a change in content.
	if got := load(t, "# note\n"+testAliases, testRegions, testRules).Version(); got != base {
		t.Errorf("a comment changed the version: %s != %s", got, base)
	}
	// The work-mode words are read by the rules, so a change in them is a change in content.
	other := strings.Replace(testRules, "fully remote", "totally remote", 1)
	if got := load(t, testAliases, testRegions, other).Version(); got == base {
		t.Errorf("a work mode rule kept the version %s", base)
	}
	// Rules of kinds that the gazetteer does not read do not belong to it.
	unread := testRules + oneRule("seniority", "(?i)senior", "senior")
	if got := load(t, testAliases, testRegions, unread).Version(); got != base {
		t.Errorf("a seniority rule changed the version")
	}
}

func TestBadDataIsRefused(t *testing.T) {
	secret := "SecretWord"
	bad := map[string][3]string{
		"alias is a list":    {"Foo: [Chile]\n", testRegions, testRules},
		"alias is empty":     {"\"\": Chile\n", testRegions, testRules},
		"yaml is broken":     {"Foo: [" + secret + "\n", testRegions, testRules},
		"region code is bad": {testAliases, "- name: A\n  countries: [" + secret + "]\n", testRules},
		"region has no list": {testAliases, "- name: " + secret + "\n", testRules},
		"pattern is bad": {
			testAliases,
			testRegions,
			"- kind: location_exclusion\n  lang: en\n  pattern: \"(" + secret + "\"\n  output: exclusion\n",
		},
		"rules break schema": {
			testAliases,
			testRegions,
			"- kind: location_exclusion\n  lang: " + secret + "\n  pattern: x\n  output: y\n",
		},
		"aliases not a map":    {"- " + secret + "\n", testRegions, testRules},
		"aliases file empty":   {"", testRegions, testRules},
		"regions not a list":   {testAliases, "name: " + secret + "\n", testRules},
		"rules not a list":     {testAliases, testRegions, "kind: " + secret + "\n"},
		"regions file is bare": {testAliases, "", testRules},
	}
	for name, files := range bad {
		g, err := Load(os.DirFS(writeData(t, files[0], files[1], files[2])))
		if err == nil || g != nil {
			t.Errorf("%s: Load accepted the data", name)
			continue
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("%s: error shows file contents: %v", name, err)
		}
	}
	if _, err := Load(os.DirFS(t.TempDir())); err == nil {
		t.Error("Load accepted a folder without files")
	}
}

func TestAliasKeysKeepTheirText(t *testing.T) {
	g := load(t, "007: Chile\nNo: Peru\n", testRegions, testRules)
	wantCountry(t, g, "007", "CL")
	wantCountry(t, g, "No", "PE")
}

func TestOnlyTheFirstDocumentIsRead(t *testing.T) {
	g := load(t, "Foo: Chile\n---\nFoo: Peru\nBar: Brazil\n", testRegions, testRules)
	wantCountry(t, g, "foo", "CL")
	wantUnresolved(t, g, "bar")
}

func TestSampleDataLoads(t *testing.T) {
	g, err := Load(os.DirFS("../../data-sample"))
	if err != nil {
		t.Fatalf("Load(data-sample): %v", err)
	}
	if p := g.Lookup("Latin America"); p.Kind != RegionPlace || len(p.Countries) == 0 {
		t.Errorf("Lookup(Latin America) = %+v", p)
	}
	for _, kind := range []string{KindExclusion, KindRemote, KindSeparator} {
		if len(g.Find(kind, "LATAM except Brazil, not Chile, remoto o ou")) == 0 {
			t.Errorf("the sample has no %s rule", kind)
		}
	}
	wantFound(t, g, KindWorkMode, "Chile (Hybrid)", "Hybrid")
	wantFound(t, g, KindWorkMode, "Chile (Presencial)", "Presencial")
	if g.Version() == "" {
		t.Error("sample version is empty")
	}
}

func TestEveryISOCountryStillResolves(t *testing.T) {
	g := defaultGazetteer(t)
	codes := strings.Fields(iso3166)
	if len(codes) != 249 {
		t.Fatalf("the test list has %d codes, want 249", len(codes))
	}
	for _, code := range codes {
		if p := g.LookupCode(code); p.Kind != CountryPlace || p.Country != code {
			t.Errorf("LookupCode(%q) = %+v, want that country", code, p)
		}
	}
	// Kosovo is not an ISO code but has a UN number, so it resolves as before; no policy is chosen for it here.
	if p := g.LookupCode("XK"); p.Kind != CountryPlace || p.Country != "XK" {
		t.Errorf("LookupCode(XK) = %+v, want it unchanged", p)
	}
	if len(g.codes) != len(codes)+1 {
		t.Errorf("%d codes resolve, want the 249 ISO codes and XK", len(g.codes))
	}
}

// TestGroupsAndReservedCodesAreNotCountries: x/text calls EZ and UN countries, and AC, CP, DG, EA, IC and TA too;
// none is a place a job can be done from. They are the codes without a UN M49 number (Region.M49).
func TestGroupsAndReservedCodesAreNotCountries(t *testing.T) {
	g := defaultGazetteer(t)
	namers := []display.Namer{display.English.Regions(), display.Spanish.Regions(), display.Portuguese.Regions()}
	for _, code := range []string{"EZ", "UN", "AC", "CP", "DG", "EA", "IC", "TA"} {
		if p := g.LookupCode(code); p.Kind != Unresolved {
			t.Errorf("LookupCode(%q) = %+v, want unresolved", code, p)
		}
		for _, namer := range namers {
			if name := namer.Name(language.MustParseRegion(code)); name != "" {
				wantUnresolved(t, g, name)
			}
		}
	}
	for _, text := range []string{"Eurozone", "United Nations", "Zona euro", "Naciones Unidas", "Nações Unidas"} {
		wantUnresolved(t, g, text)
	}
}

func TestBlankNamesAreNeverPlaces(t *testing.T) {
	aliases := "\" \": Chile\n\"\u0301\": Peru\nFoo: \" \"\n"
	regions := "- name: \" \"\n  countries: [MX]\n- name: \"\u0301\"\n  countries: [CO]\n" + testRegions
	g := load(t, aliases, regions, testRules)
	for _, text := range []string{"", " ", "\u0301", "foo", "Foo"} {
		wantUnresolved(t, g, text)
	}
	// An alias alone, without a blank region, and a blank region alone, each must not resolve.
	wantUnresolved(t, load(t, "\" \": Chile\n", testRegions, testRules), "")
	// One blank region and an alias pointing to blank text: the alias must not reach the region.
	one := load(t, "Foo: \" \"\n", "- name: \"\u0301\"\n  countries: [MX]\n"+testRegions, testRules)
	for _, text := range []string{"", "\u0301", "foo"} {
		wantUnresolved(t, one, text)
	}
	if p := g.Lookup("latam"); p.Kind != RegionPlace {
		t.Errorf("a blank name broke Lookup(latam): %+v", p)
	}
}

func TestLookupCodeWantsTwoASCIILetters(t *testing.T) {
	g := defaultGazetteer(t)
	// "ı" (dotless i) and "ſ" (long s) become I and S when upper-cased, so "ıd" would read as Indonesia.
	for _, code := range []string{"\u0131d", "\u017fe", "C\u0301", "\u00c7A", "C A", "C\x00", "\xffA"} {
		if p := g.LookupCode(code); p.Kind != Unresolved {
			t.Errorf("LookupCode(%q) = %+v, want unresolved", code, p)
		}
	}
	if p := g.LookupCode("\tcl\n"); p.Country != "CL" {
		t.Errorf("LookupCode with spaces around: %+v", p)
	}
}

func TestLookupGivesACopy(t *testing.T) {
	g := defaultGazetteer(t)
	p := g.Lookup("LATAM")
	p.Countries[0] = "XX"
	if again := g.Lookup("LATAM"); again.Countries[0] != "AR" {
		t.Errorf("changing a Lookup result changed the gazetteer: %v", again.Countries)
	}
}

func TestVersionCoversTheContentOfExclusionRules(t *testing.T) {
	one := func(pattern string) string {
		return "- kind: location_exclusion\n  lang: en\n  pattern: \"" + pattern + "\"\n  output: exclusion\n"
	}
	a := load(t, testAliases, testRegions, one("(?i)barring")).Version()
	b := load(t, testAliases, testRegions, one("(?i)minus")).Version()
	if a == b {
		t.Error("two different exclusion patterns gave the same version")
	}
}

// oneRule writes one rules.yaml entry.
func oneRule(kind, pattern, output string) string {
	return "- kind: " + kind + "\n  lang: en\n  pattern: \"" + pattern + "\"\n  output: " + output + "\n"
}

// found is the text of each range that Find returns.
func found(g *Gazetteer, kind, text string) []string {
	ranges := g.Find(kind, text)
	out := make([]string, 0, len(ranges))
	for _, r := range ranges {
		out = append(out, text[r[0]:r[1]])
	}
	return out
}

func wantFound(t *testing.T, g *Gazetteer, kind, text string, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := found(g, kind, text); !reflect.DeepEqual(got, want) {
		t.Errorf("Find(%s, %q) = %q, want %q", kind, text, got, want)
	}
}

// TestEveryKindChangesTheVersion: a pattern moved from one kind to another is a change, so the version is keyed
// by kind. The order of the rules is not a change.
func TestEveryKindChangesTheVersion(t *testing.T) {
	version := func(rules string) string { return load(t, testAliases, testRegions, rules).Version() }
	seen := map[string]string{}
	for name, rules := range map[string]string{
		"remote":    oneRule(KindRemote, "(?i)zz", "remote"),
		"separator": oneRule(KindSeparator, "(?i)zz", "or"),
		"exclusion": oneRule(KindExclusion, "(?i)zz", "exclusion"),
		"none":      oneRule("work_mode", "(?i)zz", "remote"),
	} {
		v := version(rules)
		if other, dup := seen[v]; dup {
			t.Errorf("%s and %s gave the same version", name, other)
		}
		seen[v] = name
	}
	two := oneRule(KindRemote, "(?i)aa", "remote") + oneRule(KindSeparator, "(?i)bb", "or")
	swapped := oneRule(KindRemote, "(?i)bb", "remote") + oneRule(KindSeparator, "(?i)aa", "or")
	if version(two) == version(swapped) {
		t.Error("swapping the patterns of two kinds kept the version")
	}
	reordered := oneRule(KindSeparator, "(?i)bb", "or") + oneRule(KindRemote, "(?i)aa", "remote")
	if version(two) != version(reordered) {
		t.Error("the order of the rules changed the version")
	}
	if gazetteerCode != "gazetteer/2" {
		t.Errorf("gazetteerCode = %q, want gazetteer/2", gazetteerCode)
	}
}

// TestFindWordsAreWholeWords: "o" and "ou" are separators and "remoto" and "remota" are remote words. Each counts
// only with no Unicode letter, digit or mark on either side.
func TestFindWordsAreWholeWords(t *testing.T) {
	g := defaultGazetteer(t)
	wantFound(t, g, KindSeparator, "Chile o Argentina", "o")
	wantFound(t, g, KindSeparator, "Chile ou Argentina", "ou")
	wantFound(t, g, KindSeparator, "Chile O Argentina", "O")
	wantFound(t, g, KindSeparator, "Chile / o / Argentina", "o")
	wantFound(t, g, KindSeparator, "Chile,o,Argentina", "o")
	wantFound(t, g, KindSeparator, "o", "o")
	wantFound(t, g, KindSeparator, "Chile ou o Argentina", "ou", "o")
	for _, text := range []string{
		"São Paulo", "Região", "São Paulo", // a letter, and a letter plus a combining mark, on the left
		"Chile 1o 2", "Chile o2", // a digit on either side
		"Chile ouro", "Chile ó Argentina", // a letter, and a mark, on the right
	} {
		wantFound(t, g, KindSeparator, text)
	}
	wantFound(t, g, KindRemote, "Remoto - LATAM", "Remoto")
	wantFound(t, g, KindRemote, "Remota, Chile", "Remota")
	wantFound(t, g, KindRemote, "(remoto)", "remoto")
	for _, text := range []string{"Remotomania", "Teleremoto", "remotas", "Chile", ""} {
		wantFound(t, g, KindRemote, text)
	}
}

// TestFindLongestWins: when two matches overlap, the longer one stays and the other is dropped.
func TestFindLongestWins(t *testing.T) {
	// One rule "o|ou" would give "o" first in RE2 unless the code asks for the longest match; the rules "o" and
	// "ou" as two rules give both, and the longer one has to win in any order.
	for name, rules := range map[string]string{
		"two rules": oneRule(KindSeparator, "(?i)o", "or") + oneRule(KindSeparator, "(?i)ou", "or"),
		"reversed":  oneRule(KindSeparator, "(?i)ou", "or") + oneRule(KindSeparator, "(?i)o", "or"),
		"one rule":  oneRule(KindSeparator, "(?i)o|ou", "or"),
	} {
		g := load(t, testAliases, testRegions, rules)
		if got := found(g, KindSeparator, "a ou b o c"); !reflect.DeepEqual(got, []string{"ou", "o"}) {
			t.Errorf("%s: Find = %q, want ou then o", name, got)
		}
	}
	// Two rules that both fit as whole words, one inside the other.
	g := load(t, testAliases, testRegions,
		oneRule(KindSeparator, "(?i)or", "or")+oneRule(KindSeparator, "(?i)or else", "or"))
	if got, want := g.Find(
		KindSeparator,
		"a or else b or c",
	), [][2]int{
		{2, 9},
		{12, 14},
	}; !reflect.DeepEqual(
		got,
		want,
	) {
		t.Errorf("Find = %v, want %v", got, want)
	}
}

func TestFindRangesAreSorted(t *testing.T) {
	g := defaultGazetteer(t)
	ranges := g.Find(KindSeparator, "Chile o Argentina ou Peru o Brasil")
	if len(ranges) != 3 {
		t.Fatalf("Find = %v, want three matches", ranges)
	}
	for i, r := range ranges {
		if r[0] >= r[1] || (i > 0 && ranges[i-1][1] > r[0]) {
			t.Errorf("ranges %v are not sorted and apart", ranges)
		}
	}
}

// TestFindWorkModeWords: the work-mode entries of rules.yaml, the ones the parser reads, are offered to the rules as
// KindWorkMode with their patterns as they are, so "(Hybrid)" in "Chile (Hybrid)" can be skipped as no place.
func TestFindWorkModeWords(t *testing.T) {
	g := defaultGazetteer(t)
	wantFound(t, g, KindWorkMode, "Chile (fully remote)", "fully remote")
	wantFound(t, g, KindWorkMode, "Chile (hybrid)") // this dataset has no such word
	wantFound(t, g, KindWorkMode, "LATAM except Brazil")
	// The words are data: other words in the file, other words found, and no kind borrows from another.
	data := load(t, testAliases, testRegions, oneRule(KindWorkMode, "(?i)\\\\bhybrid\\\\b", "hybrid")+
		oneRule(KindWorkMode, "(?i)on-?site", "onsite"))
	wantFound(t, data, KindWorkMode, "Chile (Hybrid) or Peru (on-site)", "Hybrid", "on-site")
	wantFound(t, data, KindWorkMode, "Chile (fully remote)")
	wantFound(t, data, KindRemote, "Chile (Hybrid)")
	// Only the patterns are read: a seniority rule is not a work-mode word.
	other := load(t, testAliases, testRegions, oneRule("seniority", "(?i)senior", "senior"))
	wantFound(t, other, KindWorkMode, "Senior hybrid")
}

// TestFindExclusionsAreAsThePatternGives: an exclusion match is the range the pattern matched, with the neighbors
// the pattern takes. The patterns for "not" take one character on each side, so "LATAM, not Brazil" gives " not ".
func TestFindExclusionsAreAsThePatternGives(t *testing.T) {
	g := defaultGazetteer(t)
	wantFound(t, g, KindExclusion, "LATAM except Brazil", "except")
	wantFound(t, g, KindExclusion, "LATAM EXCEPT Brazil", "EXCEPT")
	wantFound(t, g, KindExclusion, "US, excluding Texas", "excluding")
	wantFound(t, g, KindExclusion, "LATAM, not Brazil", " not ")
	wantFound(t, g, KindExclusion, "not in Brazil", "not ")
	wantFound(t, g, KindExclusion, "LATAM, not", " not")
	wantFound(t, g, KindExclusion, "LATAM except B, not C", "except", " not ")
	for _, text := range []string{"LATAM nothing Brazil", "LATAM, notable Brazil", "LATAM exceptional", "LATAM", ""} {
		wantFound(t, g, KindExclusion, text)
	}
}

func TestExclusionWordsAreData(t *testing.T) {
	custom := load(t, testAliases, testRegions, oneRule(KindExclusion, "(?i)barring", "exclusion"))
	wantFound(t, custom, KindExclusion, "LATAM barring Brazil", "barring")
	for _, text := range []string{"LATAM except Brazil", "LATAM, not Brazil", "LATAM, sin Brasil"} {
		wantFound(t, custom, KindExclusion, text)
	}
	// With no rule at all, no word is found in any kind: nothing is hard-coded.
	none := load(t, testAliases, testRegions, "- kind: work_mode\n  lang: en\n  pattern: x\n  output: remote\n")
	for _, kind := range []string{KindExclusion, KindRemote, KindSeparator} {
		for _, text := range []string{"LATAM except not Brazil remoto remota o ou", "Remote or", "except", "not"} {
			wantFound(t, none, kind, text)
		}
	}
	wantFound(t, custom, KindRemote, "LATAM barring Brazil") // a rule of one kind is not found under another
}

// Load reads through an fs.FS, so an in-memory set (a settings set's files) loads without a folder.
func TestLoad_ReadsAnInMemoryFS(t *testing.T) {
	m := fstest.MapFS{}
	for _, rel := range []string{aliasesFile, regionsFile, rulesFile} {
		raw, err := os.ReadFile("../../data-sample/" + rel) //nolint:gosec // a fixed sample path
		if err != nil {
			t.Fatal(err)
		}
		m[rel] = &fstest.MapFile{Data: raw}
	}
	g, err := Load(m)
	if err != nil {
		t.Fatalf("Load(MapFS): %v", err)
	}
	if p := g.Lookup("Latin America"); p.Kind != RegionPlace {
		t.Errorf("Lookup(Latin America) = %+v", p)
	}
	delete(m, regionsFile)
	if _, err := Load(m); err == nil || !strings.Contains(err.Error(), regionsFile) {
		t.Errorf("Load without %s = %v, want an error naming the file", regionsFile, err)
	}
}

func TestKnownCountry(t *testing.T) {
	cases := map[string]bool{
		"CL": true,
		"MX": true,
		"US": true,
		"XX": false,
		"ZZ": false,
		"cl": false,
		"":   false,
		"EU": false,
	}
	for code, want := range cases {
		if got := KnownCountry(code); got != want {
			t.Errorf("KnownCountry(%q) = %v, want %v", code, got, want)
		}
	}
}
