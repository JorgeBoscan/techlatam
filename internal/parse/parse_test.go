package parse_test

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

func TestWorkMode(t *testing.T) {
	p := testParser(t)
	remoteID := ruleID("work_mode", "en", "(?i)fully remote", "remote")
	hybridID := ruleID("work_mode", "en", "(?i)\\bhybrid\\b", "hybrid")
	tests := []struct {
		name         string
		mode         string
		title, text  string
		want, origin string
	}{
		{"source wins over a text rule", "hybrid", "", "we are fully remote", "hybrid", "api"},
		{"remote_local is remote", "remote_local", "", "", "remote", "api"},
		{"source value is case-blind", " Remote ", "", "", "remote", "api"},
		{"fully_remote is remote", "fully_remote", "", "", "remote", "api"},
		{"fully_remote is case-blind", " Fully_Remote ", "", "", "remote", "api"},
		{"fully_remote beats a text rule", "fully_remote", "", "on-site, hybrid", "remote", "api"},
		{"no_remote is onsite", "no_remote", "", "", "onsite", "api"},
		{"no_remote is case-blind", " NO_Remote ", "", "", "onsite", "api"},
		{"no_remote beats a text rule", "no_remote", "", "a fully remote role", "onsite", "api"},
		{"near value falls to text", "fully-remote-ish", "", "a hybrid role", "hybrid", hybridID},
		{"near value with no text is unknown", "fully-remote-ish", "", "", "unknown", ""},
		{"source onsite beats text", "onsite", "", "fully remote", "onsite", "api"},
		{"unspecified does not block text rules", "unspecified", "", "a fully remote role", "remote", remoteID},
		{"unrecognized falls to text", "somewhere", "", "a fully remote role", "remote", remoteID},
		{"empty falls to text", "", "", "a fully remote role", "remote", remoteID},
		{"no evidence is unknown", "unspecified", "Engineer", "an office job", "unknown", ""},
		{"title is searched", "", "Hybrid Engineer", "", "hybrid", hybridID},
		{"conflict is unknown", "", "", "fully remote, or hybrid on request", "unknown", ""},
		{"conflict between title and text", "", "Hybrid Engineer", "fully remote", "unknown", ""},
		{
			"other language rule",
			"",
			"",
			"modelo híbrido",
			"hybrid",
			ruleID("work_mode", "es", "(?i)h[ií]brido", "hybrid"),
		},
		{"same output twice uses the first rule", "", "", "hybrid, modelo híbrido", "hybrid", hybridID},
		{"text far past the excerpt", "", "", strings.Repeat("x ", 50000) + "fully remote", "remote", remoteID},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Parse(parse.Input{Title: tc.title, Text: tc.text, WorkMode: tc.mode}).WorkMode
			if got.Value != tc.want || got.Origin != tc.origin {
				t.Errorf("work mode = %+v, want %s/%s", got, tc.want, tc.origin)
			}
		})
	}
}

// fully_remote and no_remote are only another spelling of remote and onsite:
// nothing else in the features may differ.
func TestSourceWorkModeSpellingsChangeOnlyTheWorkMode(t *testing.T) {
	p := testParser(t)
	lo, hi := 1000.0, 2000.0
	in := parse.Input{
		Title: "Senior Engineer", Text: "must live in the US. Salary to talk about.",
		Salary: &parse.SalaryFact{Min: &lo, Max: &hi, Currency: "USD", Interval: "month"},
	}
	for spelling, plain := range map[string]string{"fully_remote": "remote", "no_remote": "onsite"} {
		a, b := in, in
		a.WorkMode, b.WorkMode = spelling, plain
		if got, want := validate(t, p.Parse(a)), validate(t, p.Parse(b)); string(got) != string(want) {
			t.Errorf("%s gives %s, %s gives %s", spelling, got, plain, want)
		}
	}
}

func TestSeniority(t *testing.T) {
	p := testParser(t)
	id := func(pattern, output string) string { return ruleID("seniority", "en", pattern, output) }
	tests := []struct {
		name, title, text, want, origin string
	}{
		{"plain", "Senior Developer", "", "senior", id("(?i)senior", "senior")},
		{"title only", "Developer", "we want a senior person", "unknown", ""},
		{"earliest wins over the last match", "Lead Senior Developer", "", "lead", id("(?i)lead", "lead")},
		{"earliest wins over the first rule in the file", "Lead Senior Developer", "", "lead", id("(?i)lead", "lead")},
		{"lead before a longer match", "Lead Principal Engineer", "", "lead", id("(?i)lead", "lead")},
		{"longer match is not preferred", "Principal Engineer Lead", "", "principal",
			id("(?i)principal engineer", "principal")},
		{"semi senior beside senior", "Semi Senior Developer", "", "mid", id("(?i)semi[- ]?senior", "mid")},
		{"semi-senior with a hyphen", "Semi-Senior Developer", "", "mid", id("(?i)semi[- ]?senior", "mid")},
		{"same start, different outputs", "Staff Engineer", "", "unknown", ""},
		{"same start, same output uses the first rule", "Sr Engineer", "", "senior", id("(?i)sr", "senior")},
		{"output unknown counts as no match", "Intern", "", "unknown", ""},
		{"output unknown does not hide a later match", "Intern Lead", "", "lead", id("(?i)lead", "lead")},
		{"no seniority word", "Developer", "senior senior", "unknown", ""},
		{"unknown kinds are ignored", "Golang Developer", "", "unknown", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Parse(parse.Input{Title: tc.title, Text: tc.text}).Seniority
			if got.Value != tc.want || got.Origin != tc.origin {
				t.Errorf("seniority = %+v, want %s/%s", got, tc.want, tc.origin)
			}
		})
	}
}

func TestSeniorityTieEqualOutputsUsesFirstRuleInFile(t *testing.T) {
	rules := `
- {kind: seniority, lang: en, pattern: "(?i)sen", output: senior}
- {kind: seniority, lang: en, pattern: "(?i)senior", output: senior}
`
	got := load(t, rules, "[]").Parse(parse.Input{Title: "Senior Dev"}).Seniority
	if want := ruleID("seniority", "en", "(?i)sen", "senior"); got.Origin != want {
		t.Errorf("origin = %q, want %q", got.Origin, want)
	}
}

// The tie at "alpha" is seen first, then a rule finds an earlier match: the
// earlier match wins and the tie no longer counts.
func TestSeniorityEarlierMatchClearsAnEarlierSeenTie(t *testing.T) {
	rules := `
- {kind: seniority, lang: en, pattern: "(?i)alpha", output: a}
- {kind: seniority, lang: en, pattern: "(?i)alpha", output: b}
- {kind: seniority, lang: en, pattern: "(?i)early", output: c}
`
	got := load(t, rules, "[]").Parse(parse.Input{Title: "Early Alpha"}).Seniority
	if want := ruleID("seniority", "en", "(?i)early", "c"); got.Value != "c" || got.Origin != want {
		t.Errorf("seniority = %+v, want c/%s", got, want)
	}
}

func TestRuleOutputOfOnlySpacesIsNoMatch(t *testing.T) {
	rules := `
- {kind: seniority, lang: en, pattern: "(?i)lead", output: "   "}
- {kind: seniority, lang: en, pattern: "(?i)senior", output: senior}
`
	p := load(t, rules, "[]")
	if got := p.Parse(parse.Input{Title: "Lead"}); got.Seniority.Value != "unknown" || got.Seniority.Origin != "" {
		t.Errorf("a blank output counted: %+v", got)
	}
	if got := p.Parse(parse.Input{Title: "Lead Senior"}).Seniority; got.Value != "senior" {
		t.Errorf("a blank output hid a later match: %+v", got)
	}
}

func f64(v float64) *float64 { return &v }

func TestSalary(t *testing.T) {
	p := testParser(t)
	tests := []struct {
		name string
		in   *parse.SalaryFact
		want parse.Salary
	}{
		{"nil is unknown", nil, parse.Salary{Currency: "unknown", Period: "unknown", Basis: "unknown"}},
		{
			"full",
			&parse.SalaryFact{Min: f64(100), Max: f64(200), Currency: "USD", Interval: "per-year-salary"},
			parse.Salary{
				Min:      f64(100),
				Max:      f64(200),
				Currency: "USD",
				Period:   "year",
				Basis:    "unknown",
				Origin:   "api",
			},
		},
		{"ashby interval", &parse.SalaryFact{Min: f64(5), Max: f64(6), Currency: "EUR", Interval: "1 MONTH"},
			parse.Salary{Min: f64(5), Max: f64(6), Currency: "EUR", Period: "month", Basis: "unknown", Origin: "api"}},
		{
			"no currency, no period",
			&parse.SalaryFact{Min: f64(100), Max: f64(200)},
			parse.Salary{
				Min:      f64(100),
				Max:      f64(200),
				Currency: "unknown",
				Period:   "unknown",
				Basis:    "unknown",
				Origin:   "api",
			},
		},
		{"min only", &parse.SalaryFact{Min: f64(100), Currency: "BRL"},
			parse.Salary{Min: f64(100), Currency: "BRL", Period: "unknown", Basis: "unknown", Origin: "api"}},
		{"max only", &parse.SalaryFact{Max: f64(100)},
			parse.Salary{Max: f64(100), Currency: "unknown", Period: "unknown", Basis: "unknown", Origin: "api"}},
		{
			"equal min and max",
			&parse.SalaryFact{Min: f64(100), Max: f64(100)},
			parse.Salary{
				Min:      f64(100),
				Max:      f64(100),
				Currency: "unknown",
				Period:   "unknown",
				Basis:    "unknown",
				Origin:   "api",
			},
		},
		{"lower case currency", &parse.SalaryFact{Min: f64(1), Currency: "usd"},
			parse.Salary{Min: f64(1), Currency: "unknown", Period: "unknown", Basis: "unknown", Origin: "api"}},
		{"symbol currency", &parse.SalaryFact{Min: f64(1), Currency: "US$"},
			parse.Salary{Min: f64(1), Currency: "unknown", Period: "unknown", Basis: "unknown", Origin: "api"}},
		{"four letters", &parse.SalaryFact{Min: f64(1), Currency: "USDX"},
			parse.Salary{Min: f64(1), Currency: "unknown", Period: "unknown", Basis: "unknown", Origin: "api"}},
		{"digits in currency", &parse.SalaryFact{Min: f64(1), Currency: "US1"},
			parse.Salary{Min: f64(1), Currency: "unknown", Period: "unknown", Basis: "unknown", Origin: "api"}},
		{"unknown interval", &parse.SalaryFact{Min: f64(1), Interval: "per-fortnight"},
			parse.Salary{Min: f64(1), Currency: "unknown", Period: "unknown", Basis: "unknown", Origin: "api"}},
		{"min above max", &parse.SalaryFact{Min: f64(300), Max: f64(200), Currency: "USD", Interval: "1 YEAR"},
			parse.Salary{Currency: "unknown", Period: "unknown", Basis: "unknown"}},
		{"zero min", &parse.SalaryFact{Min: f64(0), Max: f64(200), Currency: "USD"},
			parse.Salary{Currency: "unknown", Period: "unknown", Basis: "unknown"}},
		{"negative max", &parse.SalaryFact{Min: f64(1), Max: f64(-5), Currency: "USD"},
			parse.Salary{Currency: "unknown", Period: "unknown", Basis: "unknown"}},
		{"NaN", &parse.SalaryFact{Min: f64(math.NaN())},
			parse.Salary{Currency: "unknown", Period: "unknown", Basis: "unknown"}},
		{"infinite", &parse.SalaryFact{Max: f64(math.Inf(1))},
			parse.Salary{Currency: "unknown", Period: "unknown", Basis: "unknown"}},
		{"currency without amounts", &parse.SalaryFact{Currency: "USD", Interval: "1 YEAR"},
			parse.Salary{Currency: "unknown", Period: "unknown", Basis: "unknown"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Parse(parse.Input{Salary: tc.in}).Salary
			if !equalSalary(got, tc.want) {
				t.Errorf("salary = %s, want %s", showSalary(got), showSalary(tc.want))
			}
			validate(t, p.Parse(parse.Input{Salary: tc.in}))
		})
	}
}

func TestSalaryCopiesItsInput(t *testing.T) {
	in := &parse.SalaryFact{Min: f64(10)}
	got := testParser(t).Parse(parse.Input{Salary: in}).Salary
	*in.Min = 99
	if *got.Min != 10 {
		t.Errorf("salary shares memory with its input: %v", *got.Min)
	}
}

func TestSalaryKeysAreAlwaysThere(t *testing.T) {
	raw := validate(t, testParser(t).Parse(parse.Input{}))
	keys := []string{`"min":null`, `"max":null`, `"currency":"unknown"`, `"period":"unknown"`, `"basis":"unknown"`}
	for _, key := range keys {
		if !strings.Contains(string(raw), key) {
			t.Errorf("%s missing from %s", key, raw)
		}
	}
	if strings.Contains(string(raw), "origin") {
		t.Errorf("unknown features must have no origin: %s", raw)
	}
}

func TestSalaryComesFromSourceFieldsOnly(t *testing.T) {
	text := "Salary: USD 100000 - 150000 per year. Pay is $5,000 per month."
	got := testParser(t).Parse(parse.Input{Title: "Engineer, $90k", Text: text}).Salary
	if got.Min != nil || got.Max != nil || got.Origin != "" || got.Currency != "unknown" {
		t.Errorf("salary read from text: %s", showSalary(got))
	}
}

func equalSalary(a, b parse.Salary) bool {
	eq := func(x, y *float64) bool { return (x == nil && y == nil) || (x != nil && y != nil && *x == *y) }
	return eq(a.Min, b.Min) && eq(a.Max, b.Max) && a.Currency == b.Currency && a.Period == b.Period &&
		a.Basis == b.Basis && a.Origin == b.Origin
}

func showSalary(s parse.Salary) string {
	show := func(x *float64) string {
		if x == nil {
			return "nil"
		}
		return fmt.Sprint(*x)
	}
	return fmt.Sprintf(
		"min=%s max=%s %s %s %s origin=%q",
		show(s.Min),
		show(s.Max),
		s.Currency,
		s.Period,
		s.Basis,
		s.Origin,
	)
}

// US5 #3: a site's work_mode_map says what its own work-type values mean, and
// default_work_mode what any other value means. The same posting gets the mode
// each site's settings select; a value no map names and no default covers falls
// to the text rules as before. Matching is exact after trimming and case-folding.
func TestWorkMode_FromTheSitesSettings(t *testing.T) {
	p := testParser(t)
	flexible := &parse.Settings{WorkModeMap: map[string]string{"Remote OK": "remote", "Flexible": "hybrid"}}
	other := &parse.Settings{WorkModeMap: map[string]string{"Flexible": "onsite"}}
	withDefault := &parse.Settings{WorkModeMap: map[string]string{"Flexible": "hybrid"}, DefaultWorkMode: "onsite"}
	replacing := &parse.Settings{WorkModeMap: map[string]string{"remote": "onsite"}}

	tests := []struct {
		name, mode, want, origin string
		settings                 *parse.Settings
	}{
		{"mapped value", "Flexible", "hybrid", "api", flexible},
		{"another site maps it otherwise", "Flexible", "onsite", "api", other},
		{"case and space are folded", "  remote ok ", "remote", "api", flexible},
		{"the site's map wins over the base words", "remote", "onsite", "api", replacing},
		{"a base value the site does not name keeps its meaning", "hybrid", "hybrid", "api", flexible},
		{"an unmapped value gets the default", "Whatever", "onsite", "rule:default_work_mode", withDefault},
		{"a mapped value beats the default", "Flexible", "hybrid", "api", withDefault},
		{"an unmapped value with no default is unknown", "Whatever", "unknown", "", flexible},
		{"no value at all is not given the default", "", "unknown", "", withDefault},
		{"no settings change nothing", "Flexible", "unknown", "", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Parse(parse.Input{WorkMode: tc.mode, Settings: tc.settings}).WorkMode
			if got.Value != tc.want || got.Origin != tc.origin {
				t.Errorf("work mode = %+v, want %s from %q", got, tc.want, tc.origin)
			}
		})
	}
}

// Regression cases, run on the committed sample rules: a bare "on-site" that is not the work mode, and a
// language that is only the posting's own.
func TestSampleRules_BareOnsiteAndOwnLanguageMentions(t *testing.T) {
	p, err := parse.Load(os.DirFS("../../data-sample"))
	if err != nil {
		t.Fatalf("Load(data-sample): %v", err)
	}
	t.Run("an on-site interview does not make a remote job onsite", func(t *testing.T) {
		got := p.Parse(parse.Input{
			Title: "Backend Engineer", Locations: []string{"Remote - LATAM"},
			Text: "Fully remote role. Our interview process includes an on-site interview at the end.",
		}).WorkMode
		if got.Value != "remote" {
			t.Errorf("work mode = %+v, want remote", got)
		}
	})
	t.Run("the posting's own language is not a requirement", func(t *testing.T) {
		got := p.Parse(parse.Input{
			Title: "Atendente", Text: "Vaga com atendimento em português para a região.",
		}).Languages
		for _, l := range got {
			if l.Lang == "pt" && l.Required {
				t.Errorf("languages = %+v, want no required Portuguese", got)
			}
		}
	})
}
