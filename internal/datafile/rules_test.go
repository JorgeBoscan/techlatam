package datafile_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/datafile"
)

const (
	rulesRel   = "parsing/rules.yaml"
	flagsRel   = "parsing/red_flags.yaml"
	aliasesRel = "geo/aliases.yaml"
	regionsRel = "geo/regions.yaml"
)

// Pre-mission shapes: the four files as they were before this mission. A new
// required field makes them invalid, which would break every data repository
// written against them. Regions are checked by schema only, because the
// region check is new.
const (
	oldRules   = "- {kind: work_mode, lang: en, pattern: \"(?i)fully remote\", output: remote}\n"
	oldFlags   = "- {phrase: \"(?i)must reside in the United States\", lang: en, reason: Excludes non-residents.}\n"
	oldAliases = "Mexico City: Ciudad de México\nBogota: Bogotá\n"
	oldRegions = "- {name: LATAM, countries: [MX, CO]}\n- {name: worldwide, countries: [US, MX]}\n"
)

const (
	tooLong  = "string too long: want at most 100 character(s)"
	tooShort = "string too short: want at least 1 character(s)"
)

var stateCodes = regexp.MustCompile("(?i)^(A[KLRZ]|C[AOT]|D[CE]|FL|GA|HI|I[ADLN]|K[SY]|LA|M[ADEINOST]|" +
	"N[CDEHJMVY]|O[HKR]|PA|RI|S[CD]|T[NX]|UT|V[AT]|W[AIVY])$")

// exclusionWords are the words whose sample patterns are written to be safe
// by themselves, each in the language it is tested in.
var exclusionWords = []struct{ lang, word string }{
	{"en", "not"}, {"es", "sin"}, {"es", "menos"}, {"pt", "menos"},
}

// separators are neighbors that end a word: the pattern takes one of them
// with the match, and the text after the match starts right after it.
var separators = []string{
	" ", "\u00a0", "\u2009", ",", ".", ";", ":", "-", "/", "(", ")", "[", "]", "{", "}", "\"", "'", "!", "?", "_",
}

// lookAlikes are neighbors that make the word part of another word.
var lookAlikes = map[string][]string{
	"ascii letter":    {"x", "S", "o"},
	"accented letter": {"á", "é", "ñ", "ü", "ø", "ç"},
	"other script":    {"α", "字", "я"},
	"digit":           {"1", "٣", "²", "½"},
	"combining mark":  {"\u0301", "\u0308", "\u0300"},
}

// validateRaw copies the committed samples, replaces one file's text, and
// validates the whole directory.
func validateRaw(t *testing.T, rel, text string) error {
	t.Helper()
	dir := t.TempDir()
	copySampleDir(t, dir)
	if err := os.WriteFile(filepath.Join(dir, rel), []byte(text), 0o600); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
	return datafile.Validate(os.DirFS(dir), newValidator(t))
}

func mustFail(t *testing.T, err error, rel string) string {
	t.Helper()
	if err == nil {
		t.Fatalf("Validate() = nil for a bad %s, want an error", rel)
	}
	if !strings.Contains(err.Error(), rel) {
		t.Errorf("error %q does not name %s", err.Error(), rel)
	}
	return err.Error()
}

func regionsText(latam, worldwide string) string {
	return "- {name: LATAM, countries: [" + latam + "]}\n- {name: worldwide, countries: [" + worldwide + "]}\n"
}

func TestRegionCheck_ValidPasses(t *testing.T) {
	if err := validateRaw(t, regionsRel, regionsText("MX, CO, AR", "US, MX, CO, AR, DE")); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
}

func TestRegionCheck_MissingLATAM(t *testing.T) {
	msg := mustFail(t, validateRaw(t, regionsRel, "- {name: worldwide, countries: [US, MX]}\n"), regionsRel)
	if !strings.Contains(msg, `missing region "LATAM"`) {
		t.Errorf("error %q does not say LATAM is missing", msg)
	}
}

func TestRegionCheck_MissingWorldwide(t *testing.T) {
	msg := mustFail(t, validateRaw(t, regionsRel, "- {name: LATAM, countries: [MX]}\n"), regionsRel)
	if !strings.Contains(msg, `missing region "worldwide"`) {
		t.Errorf("error %q does not say worldwide is missing", msg)
	}
}

func TestRegionCheck_BothMissingAreBothReported(t *testing.T) {
	msg := mustFail(t, validateRaw(t, regionsRel, "- {name: Other, countries: [US]}\n"), regionsRel)
	for _, want := range []string{`missing region "LATAM"`, `missing region "worldwide"`} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q does not contain %q", msg, want)
		}
	}
}

// TestRegionCheck_WorldwideLacksCountry puts the gap in the last country, so
// a comparison of only the first country passes it.
func TestRegionCheck_WorldwideLacksCountry(t *testing.T) {
	msg := mustFail(t, validateRaw(t, regionsRel, regionsText("MX, CO, AR", "US, MX, CO")), regionsRel)
	if !strings.Contains(msg, "AR") || strings.Contains(msg, "CO,") || strings.Contains(msg, "MX,") {
		t.Errorf("error %q must name AR, and only the missing countries", msg)
	}
}

func TestRegionCheck_EveryMissingCountryIsNamed(t *testing.T) {
	msg := mustFail(t, validateRaw(t, regionsRel, regionsText("MX, CO, AR", "US, CO")), regionsRel)
	for _, want := range []string{"AR", "MX"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q does not name %s", msg, want)
		}
	}
}

func TestRulesCheck_BadPattern(t *testing.T) {
	text := "- {kind: work_mode, lang: en, pattern: \"fully remote\", output: remote}\n" +
		"- {kind: work_mode, lang: en, pattern: \"(unclosed\", output: remote}\n"
	msg := mustFail(t, validateRaw(t, rulesRel, text), rulesRel)
	if !strings.Contains(msg, "entry 2") || !strings.Contains(msg, "pattern") {
		t.Errorf("error %q must point at the pattern of entry 2", msg)
	}
}

// TestRulesCheck_UnknownKindIsOnlyCompiled: a kind the check does not know
// keeps any output, but its pattern still has to compile.
func TestRulesCheck_UnknownKindIsOnlyCompiled(t *testing.T) {
	ok := "- {kind: shift, lang: es, pattern: \"nocturno\", output: whatever}\n"
	if err := validateRaw(t, rulesRel, ok); err != nil {
		t.Fatalf("Validate() = %v, want nil for an unknown kind with a good pattern", err)
	}
	bad := "- {kind: shift, lang: es, pattern: \"(nocturno\", output: whatever}\n"
	mustFail(t, validateRaw(t, rulesRel, bad), rulesRel)
}

func TestRulesCheck_WorkModeOutputs(t *testing.T) {
	for _, out := range []string{"remote", "hybrid", "onsite"} {
		text := "- {kind: work_mode, lang: en, pattern: \"x\", output: " + out + "}\n"
		if err := validateRaw(t, rulesRel, text); err != nil {
			t.Errorf("work_mode output %s: Validate() = %v, want nil", out, err)
		}
	}
	for _, out := range []string{"remot", "Remote", "on-site"} {
		text := "- {kind: work_mode, lang: en, pattern: \"x\", output: " + out + "}\n"
		msg := mustFail(t, validateRaw(t, rulesRel, text), rulesRel)
		if !strings.Contains(msg, "entry 1") {
			t.Errorf("work_mode output %s: error %q must point at entry 1", out, msg)
		}
	}
}

func TestRulesCheck_AllProblemsReported(t *testing.T) {
	text := "- {kind: work_mode, lang: en, pattern: \"(a\", output: remote}\n" +
		"- {kind: work_mode, lang: en, pattern: \"b\", output: remot}\n"
	msg := mustFail(t, validateRaw(t, rulesRel, text), rulesRel)
	if !strings.Contains(msg, "entry 1") || !strings.Contains(msg, "entry 2") {
		t.Errorf("error %q must report both entries", msg)
	}
}

func TestValidateFile_OneFile(t *testing.T) {
	v := newValidator(t)
	if err := datafile.ValidateFile(os.DirFS(sampleDir), rulesRel, datafile.SchemaByPath[rulesRel], v); err != nil {
		t.Fatalf("ValidateFile(sample rules) = %v, want nil", err)
	}
	badRules := []byte("- {kind: work_mode, lang: en, pattern: \"(\", output: remote}\n")
	if err := datafile.ValidateFile(
		fstest.MapFS{rulesRel: {Data: badRules}},
		rulesRel,
		datafile.SchemaByPath[rulesRel],
		v,
	); err == nil {
		t.Fatal("ValidateFile(bad rules) = nil, want an error")
	}
}

func TestOldShapesStayValid(t *testing.T) {
	v := newValidator(t)
	for rel, text := range map[string]string{
		rulesRel: oldRules, flagsRel: oldFlags, aliasesRel: oldAliases, regionsRel: oldRegions,
	} {
		payload := decodeYAMLText(t, text)
		if err := v.Validate(datafile.SchemaByPath[rel], payload); err != nil {
			t.Errorf("old %s shape rejected by its schema: %v", rel, err)
		}
	}
	// The three files without the region check also pass the whole check.
	for rel, text := range map[string]string{rulesRel: oldRules, flagsRel: oldFlags, aliasesRel: oldAliases} {
		if err := validateRaw(t, rel, text); err != nil {
			t.Errorf("old %s shape: Validate() = %v, want nil", rel, err)
		}
	}
}

func decodeYAMLText(t *testing.T, text string) any {
	t.Helper()
	path := filepath.Join(t.TempDir(), "x.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return decodeYAML(t, path)
}

// asList and asMap check the decoded shape of a committed sample.
func asList(t *testing.T, v any) []any {
	t.Helper()
	list, ok := v.([]any)
	if !ok {
		t.Fatalf("value is not a list: %#v", v)
	}
	return list
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("value is not a map: %#v", v)
	}
	return m
}

// field reads a string field of one decoded entry.
func field(t *testing.T, entry any, key string) string {
	t.Helper()
	s, ok := asMap(t, entry)[key].(string)
	if !ok {
		t.Fatalf("entry %#v has no string %q", entry, key)
	}
	return s
}

// TestSample_CoversWhatTheParserNeeds pins what the invented sample must
// carry, so later work packages can rely on it.
func TestSample_CoversWhatTheParserNeeds(t *testing.T) {
	have := map[string]bool{}
	for _, r := range asList(t, decodeYAML(t, filepath.Join(sampleDir, rulesRel))) {
		have[field(t, r, "kind")+"/"+field(t, r, "lang")] = true
	}
	for _, r := range asList(t, decodeYAML(t, filepath.Join(sampleDir, flagsRel))) {
		have["red_flag/"+field(t, r, "lang")] = true
	}
	for _, kind := range []string{"work_mode", "seniority", "location_exclusion", "red_flag"} {
		for _, lang := range []string{"en", "es", "pt"} {
			if !have[kind+"/"+lang] {
				t.Errorf("sample has no %s rule in %s", kind, lang)
			}
		}
	}

	aliases := asMap(t, decodeYAML(t, filepath.Join(sampleDir, aliasesRel)))
	if aliases["Georgia"] != "Atlanta" {
		t.Errorf("alias Georgia = %v, want Atlanta", aliases["Georgia"])
	}
	regionNames := map[string]bool{}
	for _, r := range asList(t, decodeYAML(t, filepath.Join(sampleDir, regionsRel))) {
		regionNames[field(t, r, "name")] = true
	}
	toRegion := false
	for _, target := range aliases {
		name, _ := target.(string)
		toRegion = toRegion || regionNames[name]
	}
	if !toRegion {
		t.Error("sample has no alias that points to a region")
	}
	if len(aliases) < 4 {
		t.Errorf("sample has %d aliases, want country, region and city aliases", len(aliases))
	}
}

// longKey is a 101-character key (one too many for an alias name) that holds
// the privacy marker and the number n, so that the keys of one file differ.
func longKey(n int) string {
	return fmt.Sprintf("%s%0*d", marker, 101-len(marker), n)
}

// moreAfterCap is the rules.yaml message of n errors beyond the cap of 20.
func moreAfterCap(lines []string, n int) string {
	lines = append(lines, fmt.Sprintf("%s: and %d more", rulesRel, n))
	return strings.Join(lines, "\n")
}

// TestBadAliases_OneMessagePerRule checks the whole message: an alias file
// gives its name and the broken rule, once however many names break it, and
// never an alias name or a line.
func TestBadAliases_OneMessagePerRule(t *testing.T) {
	r := aliasesRel
	var many strings.Builder
	for i := 1; i <= 1600; i++ {
		many.WriteString(longKey(i) + ": v\n")
	}
	cases := []struct {
		name, text, want string
	}{
		{"long, ok, empty", longKey(1) + ": v\nok: a\n\"\": c\n", r + ": " + tooLong + "\n" + r + ": " + tooShort},
		{
			"long, ok, bad value",
			longKey(1) + ": v\nok: a\nbad: 7\n",
			r + ": " + tooLong + "\n" + r + ": wrong type: want string",
		},
		{"two long keys", longKey(1) + ": v\nok: a\n" + longKey(2) + ": v\n", r + ": " + tooLong},
		{"1600 long keys", many.String(), r + ": " + tooLong},
		{"empty name alone", "A: a\nB: b\n\"\": c\n", r + ": " + tooShort},
		{"a long key from a merge", "ok: a\n<<: {" + longKey(1) + ": v}\n", r + ": " + tooLong},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustFail(t, validateRaw(t, r, tc.text), r); got != tc.want {
				t.Errorf("error =\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}

// TestCap_ListsAndSemanticChecks keeps the cap on every kind of message: the
// first 20, in entry order (entry 10 after entry 9, not after entry 1), then
// the count of the rest.
func TestCap_ListsAndSemanticChecks(t *testing.T) {
	const bad = "- {kind: work_mode, lang: xx, pattern: x, output: remote}\n"
	const good = "- {kind: work_mode, lang: en, pattern: x, output: remote}\n"
	entry := func(i int, what string) string { return fmt.Sprintf("%s: entry %d: %s", rulesRel, i, what) }
	lines := func(from, to int, what string) []string {
		var out []string
		for i := from; i <= to; i++ {
			out = append(out, entry(i, what))
		}
		return out
	}
	repeat := func(text string, n int) string { return strings.Repeat(text, n) }
	// Two problems in each of 12 entries: 24 messages, 4 beyond the cap.
	var two string
	var twoWant []string
	for i := 1; i <= 12; i++ {
		two += "- {kind: work_mode, lang: xx, pattern: x, output: remote, extra: 1}\n"
		twoWant = append(twoWant, entry(i, "lang: value is not one of the schema's allowed options"),
			entry(i, "unexpected field not allowed"))
	}
	cases := []struct{ name, text, want string }{
		{"schema messages of a list", repeat(bad, 25),
			moreAfterCap(lines(1, 20, "lang: value is not one of the schema's allowed options"), 5)},
		{"pattern messages", repeat("- {kind: work_mode, lang: en, pattern: \"(\", output: remote}\n", 25),
			moreAfterCap(lines(1, 20, "pattern does not compile"), 5)},
		{"json messages", repeat("- {kind: work_mode, lang: en, pattern: x, output: .nan}\n", 25),
			moreAfterCap(lines(1, 20, "contains a value that cannot be converted to JSON"), 5)},
		{"exactly 20 have no count", repeat(bad, 20),
			strings.Join(lines(1, 20, "lang: value is not one of the schema's allowed options"), "\n")},
		{"21 are cut to 20 and one more", repeat(bad, 21),
			moreAfterCap(lines(1, 20, "lang: value is not one of the schema's allowed options"), 1)},
		{"entries come in number order", two, moreAfterCap(twoWant[:20], 4)},
		{"a good entry is not counted", good + repeat(bad, 21),
			moreAfterCap(lines(2, 21, "lang: value is not one of the schema's allowed options"), 1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustFail(t, validateRaw(t, rulesRel, tc.text), rulesRel); got != tc.want {
				t.Errorf("error =\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}

// TestSchemaMessagesAreSortedWithinAnEntry: the schema library gives the
// failed fields in its own order, so the messages are sorted to make the capped
// list the same on every run.
func TestSchemaMessagesAreSortedWithinAnEntry(t *testing.T) {
	text := "- {kind: 5, lang: xx, pattern: 7, output: 9, extra: 1}\n"
	want := strings.Join([]string{
		rulesRel + ": entry 1: kind: wrong type: want string",
		rulesRel + ": entry 1: lang: value is not one of the schema's allowed options",
		rulesRel + ": entry 1: output: wrong type: want string",
		rulesRel + ": entry 1: pattern: wrong type: want string",
		rulesRel + ": entry 1: unexpected field not allowed",
	}, "\n")
	for range 30 {
		if got := mustFail(t, validateRaw(t, rulesRel, text), rulesRel); got != want {
			t.Fatalf("error =\n%s\nwant\n%s", got, want)
		}
	}
}

// TestFileHoldingOnlyNaNIsRefused: a file whose only content is a value JSON
// cannot carry has no entry to point at, and is still refused.
func TestFileHoldingOnlyNaNIsRefused(t *testing.T) {
	for _, rel := range []string{rulesRel, flagsRel, aliasesRel, regionsRel} {
		t.Run(rel, func(t *testing.T) {
			got := mustFail(t, validateRaw(t, rel, ".nan\n"), rel)
			if want := rel + ": contains values that cannot be converted to JSON"; got != want {
				t.Errorf("error = %q, want %q", got, want)
			}
		})
	}
}

func regionsFS(text string) fstest.MapFS {
	return fstest.MapFS{regionsRel: {Data: []byte(text)}}
}

// TestRegionCheck_OnlyValidateRunsIt: a loader reads regions that lack LATAM
// or worldwide, or a LATAM country in worldwide (FR-021), so ValidateFile
// accepts them and only Validate, the data check, refuses them.
func TestRegionCheck_OnlyValidateRunsIt(t *testing.T) {
	v := newValidator(t)
	cases := map[string]string{
		"no LATAM":                  "- {name: worldwide, countries: [MX]}\n",
		"no worldwide":              "- {name: LATAM, countries: [MX]}\n",
		"neither":                   "- {name: Other, countries: [MX]}\n",
		"only worldwide lacks some": regionsText("MX, CO", "US, MX"),
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			if err := datafile.ValidateFile(
				regionsFS(text),
				regionsRel,
				datafile.SchemaByPath[regionsRel],
				v,
			); err != nil {
				t.Errorf("ValidateFile() = %v, want nil", err)
			}
			if err := validateRaw(t, regionsRel, text); err == nil {
				t.Error("Validate() = nil, want the region check to refuse it")
			}
		})
	}
}

// TestValidateFile_RefusesWhatBreaksTheSchema: skipping the region check does
// not skip the schema, and the message is the same one Validate gives.
func TestValidateFile_RefusesWhatBreaksTheSchema(t *testing.T) {
	v := newValidator(t)
	err := datafile.ValidateFile(regionsFS("- {name: LATAM}\n"), regionsRel, datafile.SchemaByPath[regionsRel], v)
	want := regionsRel + ": entry 1: missing required field(s): countries"
	if err == nil || err.Error() != want {
		t.Errorf("ValidateFile() = %v, want %q", err, want)
	}
}

// TestRegionCheck_TooManyRegionsBlamesTheList: a list over its item limit is a
// problem with the list, not with the first entry, which is fine.
func TestRegionCheck_TooManyRegionsBlamesTheList(t *testing.T) {
	text := strings.Repeat("- {name: LATAM, countries: [MX]}\n", 1001)
	err := validateRaw(t, regionsRel, text)
	want := regionsRel + ": too many items: want at most 1000"
	if err == nil || err.Error() != want {
		t.Errorf("Validate() = %v, want %q", err, want)
	}
}

// sampleRules compiles the sample rules of one kind and language.
func sampleRules(t *testing.T, kind, lang string) []*regexp.Regexp {
	t.Helper()
	var out []*regexp.Regexp
	for _, r := range asList(t, decodeYAML(t, filepath.Join(sampleDir, rulesRel))) {
		if field(t, r, "kind") == kind && field(t, r, "lang") == lang {
			out = append(out, regexp.MustCompile(field(t, r, "pattern")))
		}
	}
	return out
}

// firstMatch is the leftmost match of any rule in text, or nil.
func firstMatch(rules []*regexp.Regexp, text string) []int {
	var best []int
	for _, re := range rules {
		if loc := re.FindStringIndex(text); loc != nil && (best == nil || loc[0] < best[0]) {
			best = loc
		}
	}
	return best
}

// TestSample_ExclusionWords pins the exclusion words: each one is found, the
// text after the match is exactly the excluded part, and a word inside
// another word is no match, also beside accented letters (Go's \b is ASCII
// only, so the pattern must be safe by itself). The older words (except,
// excepto, exceto) keep their original patterns, so only the ASCII look-alikes
// are checked for them.
func TestSample_ExclusionWords(t *testing.T) {
	cases := []struct {
		lang, word string
		unicode    bool
	}{
		{"en", "not", true}, {"es", "sin", true}, {"es", "menos", true}, {"pt", "menos", true},
		{"en", "except", false}, {"es", "excepto", false}, {"pt", "exceto", false},
	}
	for _, c := range cases {
		rules := sampleRules(t, "location_exclusion", c.lang)
		loc := firstMatch(rules, "LATAM, "+c.word+" Brasil")
		if loc == nil {
			t.Errorf("%s: no location_exclusion rule matches %q", c.lang, c.word)
			continue
		}
		text := "LATAM, " + c.word + " Brasil"
		if got := strings.TrimSpace(text[loc[1]:]); got != "Brasil" {
			t.Errorf("%s %q: text after the match = %q, want Brasil", c.lang, c.word, got)
		}
		if got := strings.Trim(text[loc[0]:loc[1]], " "); got != c.word {
			t.Errorf("%s %q: match = %q, want only the word", c.lang, c.word, got)
		}
		fixes := []string{"x", "s"}
		if c.unicode {
			fixes = append(fixes, "á", "é", "ñ", "ó", "ü")
		}
		for _, f := range fixes {
			for _, bad := range []string{"LATAM " + f + c.word + " Brasil", "LATAM " + c.word + f + " Brasil"} {
				if firstMatch(rules, bad) != nil {
					t.Errorf("%s: a rule matches inside %q", c.lang, bad)
				}
			}
		}
	}
}

// TestSample_RemoteAndSeparatorWords pins the words that come from data:
// remoto/remota, o (es) and ou (pt), and never e.
func TestSample_RemoteAndSeparatorWords(t *testing.T) {
	for _, lang := range []string{"es", "pt"} {
		for _, word := range []string{"remoto", "remota"} {
			if firstMatch(sampleRules(t, "location_remote", lang), word) == nil {
				t.Errorf("%s: no location_remote rule matches %q", lang, word)
			}
		}
	}
	for lang, word := range map[string]string{"es": "o", "pt": "ou"} {
		if firstMatch(sampleRules(t, "location_separator", lang), word) == nil {
			t.Errorf("%s: no location_separator rule matches %q", lang, word)
		}
	}
	for _, lang := range []string{"en", "es", "pt"} {
		if firstMatch(sampleRules(t, "location_separator", lang), "e") != nil {
			t.Errorf("%s: a location_separator rule matches e", lang)
		}
	}
}

// TestSample_AnywhereAlias pins "Anywhere" as worldwide, and that no alias is
// a US state code (an alias must never turn one into a country).
func TestSample_AnywhereAlias(t *testing.T) {
	aliases := asMap(t, decodeYAML(t, filepath.Join(sampleDir, aliasesRel)))
	if aliases["Anywhere"] != "worldwide" {
		t.Errorf("alias Anywhere = %v, want worldwide", aliases["Anywhere"])
	}
	for name := range aliases {
		if isStateCode(name) {
			t.Errorf("alias %q is a US state code", name)
		}
	}
}

// isStateCode reports whether name is a US state code in any letter case.
func isStateCode(name string) bool {
	return stateCodes.MatchString(name)
}

// TestStateCode_AnyCase checks the matcher the alias test relies on.
func TestStateCode_AnyCase(t *testing.T) {
	for name, want := range map[string]bool{
		"CA": true, "ca": true, "Ca": true, "gA": true, "UK": false, "USA": false, "Global": false,
	} {
		if got := isStateCode(name); got != want {
			t.Errorf("isStateCode(%q) = %v, want %v", name, got, want)
		}
	}
}

// caseForms is the word in lower, upper, title and mixed case.
func caseForms(w string) []string {
	return []string{w, strings.ToUpper(w), strings.ToUpper(w[:1]) + w[1:], w[:1] + strings.ToUpper(w[1:])}
}

// TestSample_ExclusionBesideSeparators: not, sin and menos are found in every
// letter case, at the start, in the middle and at the end of the text, beside
// punctuation, brackets and spaces (also non-breaking). The match is the word
// and its neighbors, so the text after it is exactly the excluded part.
func TestSample_ExclusionBesideSeparators(t *testing.T) {
	for _, c := range exclusionWords {
		rules := sampleRules(t, "location_exclusion", c.lang)
		for _, form := range caseForms(c.word) {
			check := func(label, text string, wantStart, wantEnd int, wantAfter string) {
				loc := firstMatch(rules, text)
				if loc == nil || loc[0] != wantStart || loc[1] != wantEnd || text[loc[1]:] != wantAfter {
					t.Errorf(
						"%s %s %q: match %v, want [%d %d] then %q",
						c.lang,
						label,
						text,
						loc,
						wantStart,
						wantEnd,
						wantAfter,
					)
				}
			}
			check("alone", form, 0, len(form), "")
			for _, r := range separators {
				check("start", form+r+"Brasil", 0, len(form+r), "Brasil")
			}
			for _, l := range separators {
				check("end", "LATAM"+l+form, len("LATAM"), len("LATAM"+l+form), "")
				for _, r := range separators {
					check("middle", "LATAM"+l+form+r+"Brasil", len("LATAM"), len("LATAM"+l+form+r), "Brasil")
				}
			}
		}
	}
}

// TestSample_ExclusionInsideWords: the word beside a letter, digit or combining
// mark, on either side, in any case and at the start or end of the text, is no
// match.
func TestSample_ExclusionInsideWords(t *testing.T) {
	for class, neighbors := range lookAlikes {
		t.Run(class, func(t *testing.T) {
			for _, c := range exclusionWords {
				rules := sampleRules(t, "location_exclusion", c.lang)
				for _, form := range caseForms(c.word) {
					for _, n := range neighbors {
						for _, text := range []string{
							"LATAM " + n + form + " Brasil", "LATAM " + form + n + " Brasil", n + form, form + n,
						} {
							if loc := firstMatch(rules, text); loc != nil {
								t.Errorf("%s: a rule matches %v inside %q", c.lang, loc, text)
							}
						}
					}
				}
			}
		})
	}
}

// TestRuleFieldNotAllowedForKind: a field the kind does not allow is named,
// with the kind, and nothing else from the entry.
func TestRuleFieldNotAllowedForKind(t *testing.T) {
	text := "- {kind: hiring_model, lang: en, pattern: SECRETPAT, output: employee, level: C1}\n"
	want := rulesRel + ": entry 1: field level is not allowed for kind hiring_model"
	got := mustFail(t, validateRaw(t, rulesRel, text), rulesRel)
	if got != want {
		t.Errorf("error = %q, want %q", got, want)
	}
}
