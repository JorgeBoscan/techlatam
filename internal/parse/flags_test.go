package parse_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

func flagIDs(f parse.Features) []string {
	ids := make([]string, 0, len(f.RedFlags))
	for _, rf := range f.RedFlags {
		ids = append(ids, rf.ID)
	}
	return ids
}

func TestRedFlagsFoundInEveryLanguage(t *testing.T) {
	p := testParser(t)
	tests := []struct {
		lang, text, phrase string
	}{
		{"en", "Candidates must reside in the United States.", "(?i)must (live|reside) in the (US|United States)\\b"},
		{"es", "Debes residir en Estados Unidos.", "debes (vivir|residir) en (los )?estados unidos"},
		{"pt", "Você deve morar nos Estados Unidos.", "deve (morar|residir) nos estados unidos"},
	}
	for _, tc := range tests {
		t.Run(tc.lang, func(t *testing.T) {
			got := p.Parse(parse.Input{Text: tc.text}).RedFlags
			want := []parse.RedFlag{{ID: parse.FlagID(tc.lang, tc.phrase), Lang: tc.lang}}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("red flags = %v, want %v", got, want)
			}
		})
	}
}

func TestRedFlagsAllLanguagesOnOneJob(t *testing.T) {
	text := "must live in the US. debes vivir en Estados Unidos. deve morar nos Estados Unidos."
	got := testParser(t).Parse(parse.Input{Text: text}).RedFlags
	langs := map[string]bool{}
	for _, f := range got {
		langs[f.Lang] = true
	}
	if len(got) != 3 || !langs["en"] || !langs["es"] || !langs["pt"] {
		t.Errorf("red flags = %v, want one per language", got)
	}
}

func TestRedFlagsIgnoreCase(t *testing.T) {
	// The es phrase has no (?i) of its own: matching must still ignore case.
	for _, text := range []string{"DEBES RESIDIR EN ESTADOS UNIDOS", "Debes Residir En Estados Unidos"} {
		if got := testParser(t).Parse(parse.Input{Text: text}).RedFlags; len(got) != 1 {
			t.Errorf("%q: red flags = %v", text, got)
		}
	}
}

func TestRedFlagsCoverTheWholeTextAndTheTitle(t *testing.T) {
	p := testParser(t)
	filler := strings.Repeat("lorem ipsum ", 8000) // about 96,000 characters
	cases := map[string]parse.Input{
		"start":       {Text: "must live in the US. " + filler},
		"after 1,200": {Text: strings.Repeat("a", 1300) + " must live in the US"},
		"very end":    {Text: filler + " must live in the US"},
		"title only":  {Title: "Engineer (must live in the US)", Text: "nothing here"},
	}
	for name, in := range cases {
		if got := p.Parse(in).RedFlags; len(got) != 1 {
			t.Errorf("%s: red flags = %v, want 1", name, got)
		}
	}
}

func TestRedFlagLookAlikesDoNotMatch(t *testing.T) {
	p := testParser(t)
	for _, text := range []string{
		"you do not need to live in the US",
		"our US customers are great",
		"we hire people who live in the USA or elsewhere", // "US" must not match the start of "USA"
		"no necesitas vivir en Estados Unidos",
		"nuestros usuarios en Estados Unidos",
		"não precisa morar nos Estados Unidos",
		"nossos usuários nos Estados Unidos",
	} {
		if got := p.Parse(parse.Input{Title: text, Text: text}).RedFlags; len(got) != 0 {
			t.Errorf("look-alike %q matched: %v", text, got)
		}
	}
}

func TestRedFlagThatDoesNotCompileIsPlainText(t *testing.T) {
	p := testParser(t) // holds the phrase "(US only", which is not a valid pattern
	want := parse.FlagID("en", "(US only")
	for _, text := range []string{"Role is (US only)", "ROLE IS (us only)"} {
		got := flagIDs(p.Parse(parse.Input{Text: text}))
		if len(got) != 1 || got[0] != want {
			t.Errorf("%q: red flags = %v, want [%s]", text, got, want)
		}
	}
	if got := p.Parse(parse.Input{Text: "Role is US only"}).RedFlags; len(got) != 0 {
		t.Errorf("wrong match for a plain-text phrase: %v", got)
	}
}

func TestRedFlagsAreSortedAndDeduplicated(t *testing.T) {
	flags := `
- {phrase: "alpha", lang: en, reason: a}
- {phrase: "beta", lang: en, reason: b}
- {phrase: "alpha", lang: en, reason: same phrase again}
- {phrase: "gamma", lang: es, reason: c}
- {phrase: "delta", lang: pt, reason: d}
`
	p := load(t, "[]", flags)
	text := "gamma delta beta alpha alpha beta"
	got := flagIDs(p.Parse(parse.Input{Title: "alpha", Text: text}))
	if len(got) != 4 {
		t.Fatalf("red flags = %v, want 4 without duplicates", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1] >= got[i] {
			t.Errorf("not sorted by id: %v", got)
		}
	}
}

func TestRedFlagsEmptyIsAnEmptyList(t *testing.T) {
	raw := validate(t, testParser(t).Parse(parse.Input{Text: "nothing"}))
	if !strings.Contains(string(raw), `"red_flags":[]`) {
		t.Errorf("want an empty list, not null: %s", raw)
	}
}

func TestOutputIsRepeatable(t *testing.T) {
	var flags strings.Builder
	var text strings.Builder
	for i := range 60 {
		fmt.Fprintf(&flags, "- {phrase: \"word%d\", lang: en, reason: r}\n", i)
		fmt.Fprintf(&text, "word%d ", 59-i)
	}
	dir := writeData(t, testRules, flags.String())
	in := parse.Input{Title: "Lead", Text: text.String(), WorkMode: "hybrid",
		Salary: &parse.SalaryFact{Min: f64(1), Currency: "USD"}}
	var first []byte
	for i := range 100 {
		p, err := parse.Load(os.DirFS(dir)) // a fresh load each time: map order differs between loads
		if err != nil {
			t.Fatal(err)
		}
		again, _ := json.Marshal(p.Parse(in))
		if first == nil {
			first = again
		}
		if string(again) != string(first) {
			t.Fatalf("run %d differs:\n%s\n%s", i, first, again)
		}
	}
}

func TestNoTextLeaks(t *testing.T) {
	const marker = "ZZQMARKERQZZ"
	flags := `- {phrase: "must live in the US ` + marker + `?", lang: en, reason: r}` + "\n"
	rules := `
- {kind: work_mode, lang: en, pattern: "(?i)fully remote \\w+", output: remote}
- {kind: seniority, lang: en, pattern: "(?i)senior \\w+", output: senior}
`
	p := load(t, rules, flags)
	text := "fully remote " + marker + " and must live in the US " + marker
	f := p.Parse(parse.Input{Title: "Senior " + marker, Text: text})
	if len(f.RedFlags) != 1 || f.WorkMode.Value != "remote" || f.Seniority.Value != "senior" {
		t.Fatalf("setup: nothing matched: %+v", f)
	}
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), marker) || strings.Contains(strings.ToLower(string(raw)), "must live") {
		t.Errorf("matched text in the output: %s", raw)
	}
	validate(t, f)
}
