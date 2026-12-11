package parse_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// factRules are invented, one or more per new kind and language (en, es, pt).
const factRules = `
- {kind: skills_optional_marker, lang: en, pattern: "(?i)nice to have|bonus", output: marker}
- {kind: skills_optional_marker, lang: es, pattern: "(?i)deseable", output: marker}
- {kind: skills_optional_marker, lang: pt, pattern: "(?i)diferencial", output: marker}
- {kind: language, lang: en, pattern: "(?i)fluent english", output: en, level: C1}
- {kind: language, lang: en, pattern: "(?i)english", output: en}
- {kind: language, lang: es, pattern: "(?i)ingl[eé]s avanzado", output: en, level: C1}
- {kind: language, lang: pt, pattern: "(?i)ingl[eê]s fluente", output: en, level: C1}
- {kind: language, lang: pt, pattern: "(?i)espanhol desej[aá]vel", output: es, required: false}
- {kind: hiring_model, lang: en, pattern: "(?i)contractor", output: contractor}
- {kind: hiring_model, lang: en, pattern: "(?i)employee", output: employee}
- {kind: hiring_model, lang: es, pattern: "(?i)contratista", output: contractor}
- {kind: hiring_model, lang: pt, pattern: "(?i)pessoa jur[ií]dica", output: contractor}
- {kind: eor, lang: en, pattern: "(?i)\\bdeel\\b|employer of record", output: "yes"}
- {kind: pay_currency, lang: en, pattern: "(?i)paid in usd", output: USD}
- {kind: pay_currency, lang: es, pattern: "(?i)pago en eur", output: EUR}
- {kind: employment_type, lang: en, pattern: "(?i)full-time", output: full_time}
- {kind: employment_type, lang: en, pattern: "(?i)part-time", output: part_time}
- {kind: employment_type, lang: es, pattern: "(?i)tiempo completo", output: full_time}
- {kind: employment_type, lang: pt, pattern: "(?i)tempo integral", output: full_time}
- {kind: tz_window, lang: en, pattern: "(?i)UTC-3 ± 2 ?h", output: window, min_utc_offset: -5, max_utc_offset: -1}
- {kind: tz_window, lang: en, pattern: "(?i)overlap with us eastern", output: window, min_utc_offset: -6,
  max_utc_offset: -3}
- {kind: tz_window, lang: es, pattern: "(?i)zona de Europa", output: window, min_utc_offset: 0, max_utc_offset: 3}
- {kind: work_authorization, lang: en, pattern: "(?i)authorized to work in the (US|United States)", output: US}
- {kind: work_authorization, lang: es, pattern: "(?i)autorizaci[oó]n para trabajar en Canad[aá]", output: CA}
- {kind: work_authorization, lang: pt, pattern: "(?i)autorizado a trabalhar nos EUA", output: US}
`

const factSkills = `
- Go
- PostgreSQL
- Kubernetes
- Terraform
- Java
- JavaScript
- C++
- C#
- Node.js
- Rust
`

const factAliases = `
golang: Go
k8s: Kubernetes
postgres: PostgreSQL
`

// loadData loads a parser from the given files, keyed by their path in the data folder.
func loadData(t testing.TB, files map[string]string) (*parse.Parser, error) {
	t.Helper()
	dir := t.TempDir()
	for rel, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return parse.Load(os.DirFS(dir))
}

// factFiles are the data files; an empty skills or aliases text leaves that file out.
func factFiles(rules, skills, aliases string) map[string]string {
	files := map[string]string{"parsing/rules.yaml": rules, "parsing/red_flags.yaml": "[]"}
	if skills != "" {
		files["taxonomy/skills.yaml"] = skills
	}
	if aliases != "" {
		files["taxonomy/skill_aliases.yaml"] = aliases
	}
	return files
}

func factParser(t *testing.T) *parse.Parser {
	t.Helper()
	p, err := loadData(t, factFiles(factRules, factSkills, factAliases))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return p
}

func values(fields []parse.Field) []string {
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		out = append(out, f.Value)
	}
	return out
}

func TestSkills_RequiredAndNiceToHave(t *testing.T) {
	p := factParser(t)
	tests := []struct {
		name, title, text string
		required, nice    []string
	}{
		{
			"en",
			"Backend",
			"You know Go, PostgreSQL and k8s. Nice to have: Terraform",
			[]string{"Go", "PostgreSQL", "Kubernetes"},
			[]string{"Terraform"},
		},
		{
			"es",
			"Backend",
			"Sabes Go y Rust. Deseable: Terraform y golang",
			[]string{"Go", "Rust"},
			[]string{"Terraform"},
		},
		{"pt", "Backend", "Conhecimento de Java. Diferencial: Kubernetes", []string{"Java"}, []string{"Kubernetes"}},
		{"title counts as required", "Rust Engineer", "Nice to have: Go", []string{"Rust"}, []string{"Go"}},
		{
			"first marker wins, later ones change nothing",
			"x",
			"Rust. Bonus: Go. Nice to have: Java",
			[]string{"Rust"},
			[]string{"Go", "Java"},
		},
		{
			"required both sides counts once",
			"x",
			"Go and Rust. Nice to have: Go, Terraform",
			[]string{"Go", "Rust"},
			[]string{"Terraform"},
		},
		{"order of first appearance", "x", "Terraform, Rust, Go", []string{"Terraform", "Rust", "Go"}, []string{}},
		{"none", "x", "We are a friendly team.", []string{}, []string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Parse(parse.Input{Title: tc.title, Text: tc.text}).Skills
			if !slices.Equal(values(got.Required), tc.required) || !slices.Equal(values(got.NiceToHave), tc.nice) {
				t.Errorf(
					"required %v, nice %v; want %v, %v",
					values(got.Required),
					values(got.NiceToHave),
					tc.required,
					tc.nice,
				)
			}
		})
	}
}

// A case_sensitive alias matches only as written (v1-08): "Go" is the language, the verb "go" is not. It also makes
// a canonical name of the same spelling case-sensitive; other aliases of the skill keep ignoring case.
func TestSkills_CaseSensitiveAlias(t *testing.T) {
	flagged := factAliases + "Go: {skill: Go, case_sensitive: true}\n"
	tests := []struct {
		name, aliases, text string
		want                []string
	}{
		{"verb go is no skill", flagged, "You go to the planning meeting and go on to lead.", []string{}},
		{"Go in a skills list", flagged, "Skills: Go, Rust.", []string{"Go", "Rust"}},
		{"golang ignores case", flagged, "We write GoLang services.", []string{"Go"}},
		{"another spelling is no skill", flagged, "We use GO daily.", []string{}},
		{"known limit: Go starting a sentence", flagged, "Go to the dashboard.", []string{"Go"}},
		{"without the flag the verb still counts", factAliases, "You go to the meeting.", []string{"Go"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := loadData(t, factFiles(factRules, factSkills, tc.aliases))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			got := values(p.Parse(parse.Input{Title: "x", Text: tc.text}).Skills.Required)
			if !slices.Equal(got, tc.want) {
				t.Errorf("required %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSkills_WholeWordsAndSymbols(t *testing.T) {
	p := factParser(t)
	tests := []struct {
		text string
		want []string
	}{
		{"Good teamwork", []string{}},
		{"We use JavaScript daily", []string{"JavaScript"}},
		{"We use javascript and java", []string{"JavaScript", "Java"}},
		{"C++, C# and Node.js", []string{"C++", "C#", "Node.js"}},
		{"go/rust,k8s", []string{"Go", "Rust", "Kubernetes"}},
		{"MyGo and Go2 and Gopher", []string{}},
		{"(Postgres)", []string{"PostgreSQL"}},
	}
	for _, tc := range tests {
		got := values(p.Parse(parse.Input{Text: tc.text}).Skills.Required)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %v, want %v", tc.text, got, tc.want)
		}
	}
}

func TestSkills_OriginIsTheVocabularyRule(t *testing.T) {
	p := factParser(t)
	got := p.Parse(parse.Input{Text: "k8s and Rust"}).Skills.Required
	want := []parse.Field{
		{Value: "Kubernetes", Origin: "rule:" + parse.RuleID("skill", "", "k8s", "Kubernetes")},
		{Value: "Rust", Origin: "rule:" + parse.RuleID("skill", "", "Rust", "Rust")},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestSkills_JSONHasEmptyListsNotNull(t *testing.T) {
	raw := string(validate(t, factParser(t).Parse(parse.Input{Text: "nothing"})))
	for _, want := range []string{`"required":[]`, `"nice_to_have":[]`, `"languages":[]`} {
		if !strings.Contains(raw, want) {
			t.Errorf("%s lacks %s", raw, want)
		}
	}
}

func TestLanguages(t *testing.T) {
	p := factParser(t)
	tests := []struct {
		name, text string
		want       []parse.Language
	}{
		{"level from the rule", "Fluent English", []parse.Language{{Lang: "en", Level: "C1", Required: true}}},
		{"no level word", "English required", []parse.Language{{Lang: "en", Required: true}}},
		{"es", "Inglés avanzado", []parse.Language{{Lang: "en", Level: "C1", Required: true}}},
		{"pt", "Inglês fluente; espanhol desejável", []parse.Language{
			{Lang: "en", Level: "C1", Required: true}, {Lang: "es", Required: false}}},
		{"none", "No language needed", []parse.Language{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Parse(parse.Input{Text: tc.text}).Languages
			for i := range got {
				if got[i].Origin == "" {
					t.Errorf("language %v has no origin", got[i].Lang)
				}
				got[i].Origin = ""
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestLanguages_ConflictingLevelsAreLeftOut(t *testing.T) {
	rules := `
- {kind: language, lang: en, pattern: "(?i)english advanced", output: en, level: C1}
- {kind: language, lang: en, pattern: "(?i)english basic", output: en, level: A2}
- {kind: language, lang: en, pattern: "(?i)english optional", output: en, required: false}
- {kind: language, lang: en, pattern: "(?i)english needed", output: en}
`
	p, err := loadData(t, factFiles(rules, "", ""))
	if err != nil {
		t.Fatal(err)
	}
	got := p.Parse(parse.Input{Text: "English advanced and English basic"}).Languages
	if len(got) != 1 || got[0].Level != "" || !got[0].Required {
		t.Errorf("conflict: %+v, want one language with no level", got)
	}
	// required is true when any rule says so, whatever the others say.
	got = p.Parse(parse.Input{Text: "English optional, English needed"}).Languages
	if len(got) != 1 || !got[0].Required {
		t.Errorf("required: %+v, want true", got)
	}
}

func TestHiringModel(t *testing.T) {
	p := factParser(t)
	tests := []struct {
		name, text           string
		engagement, currency string
		eor                  bool
		wantOrigin           bool
	}{
		{
			"contractor through deel paid in usd",
			"contractor through Deel, paid in USD",
			"contractor",
			"USD",
			true,
			true,
		},
		{"es", "contratista, pago en EUR", "contractor", "EUR", false, true},
		{"pt", "Vaga pessoa jurídica", "contractor", "unknown", false, true},
		{"employee plus contractor is unknown", "employee or contractor", "unknown", "unknown", false, false},
		{"eor only", "Hired via an employer of record", "unknown", "unknown", true, true},
		{"two currencies is unknown", "paid in USD, pago en EUR", "unknown", "unknown", false, false},
		{"nothing", "A job", "unknown", "unknown", false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Parse(parse.Input{Text: tc.text}).HiringModel
			if got.Engagement != tc.engagement || got.PayCurrency != tc.currency || got.EOR != tc.eor ||
				(got.Origin != "") != tc.wantOrigin {
				t.Errorf(
					"got %+v, want engagement %s currency %s eor %v origin %v",
					got,
					tc.engagement,
					tc.currency,
					tc.eor,
					tc.wantOrigin,
				)
			}
		})
	}
}

func TestEmploymentType(t *testing.T) {
	p := factParser(t)
	tests := []struct{ text, want string }{
		{"A full-time position", "full_time"},
		{"Tiempo completo", "full_time"},
		{"Tempo integral", "full_time"},
		{"full-time or part-time", "unknown"},
		{"no word", "unknown"},
	}
	for _, tc := range tests {
		got := p.Parse(parse.Input{Text: tc.text}).EmploymentType
		if got.Value != tc.want || (tc.want == "unknown") != (got.Origin == "") {
			t.Errorf("%q: got %+v, want %s", tc.text, got, tc.want)
		}
	}
}

// A mapped source value wins over the text rules (origin api); an unmapped one falls to the text.
func TestEmploymentTypeFromSource(t *testing.T) {
	p := factParser(t)
	tests := []struct{ sent, text, want, origin string }{
		{"Full-time", "part-time role", "full_time", "api"},
		{" PART TIME ", "", "part_time", "api"},
		{"full_time", "", "full_time", "api"},
		{"Full time", "", "full_time", "api"},
		{"Contractor", "", "contract", "api"},
		{"Intern", "", "internship", "api"},
		{"Temporary", "", "temporary", "api"},
		{"Freelance-ish", "a full-time position", "full_time", ruleOrigin(t, p, "a full-time position")},
		{"", "", "unknown", ""},
	}
	for _, tc := range tests {
		got := p.Parse(parse.Input{Text: tc.text, EmploymentType: tc.sent}).EmploymentType
		if got.Value != tc.want || got.Origin != tc.origin {
			t.Errorf("%q/%q: got %+v, want %s/%s", tc.sent, tc.text, got, tc.want, tc.origin)
		}
	}
}

func ruleOrigin(t *testing.T, p *parse.Parser, text string) string {
	t.Helper()
	return p.Parse(parse.Input{Text: text}).EmploymentType.Origin
}

func TestTZWindowAndAuthorization(t *testing.T) {
	p := factParser(t)
	tests := []struct {
		name, text string
		tz         *parse.TZWindow
		auth       []string
	}{
		{"offset window", "UTC-3 ± 2h", &parse.TZWindow{MinUTCOffset: -5, MaxUTCOffset: -1}, nil},
		{"overlapping windows give the intersection", "UTC-3 ± 2h and overlap with US Eastern",
			&parse.TZWindow{MinUTCOffset: -5, MaxUTCOffset: -3}, nil},
		{"disjoint windows give none", "overlap with US Eastern, zona de Europa", nil, nil},
		{"authorization", "You must be authorized to work in the US", nil, []string{"US"}},
		{
			"authorization sorted and unique",
			"autorización para trabajar en Canadá; autorizado a trabalhar nos EUA; " +
				"authorized to work in the United States",
			nil,
			[]string{"CA", "US"},
		},
		{"nothing", "Anything", nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Parse(parse.Input{Text: tc.text})
			if (got.TZWindow == nil) != (tc.tz == nil) || (tc.tz != nil && *got.TZWindow != *tc.tz) {
				t.Errorf("tz %+v, want %+v", got.TZWindow, tc.tz)
			}
			if !slices.Equal(got.Authorization, tc.auth) {
				t.Errorf("auth %v, want %v", got.Authorization, tc.auth)
			}
		})
	}
}

func TestNewFeaturesValidateAgainstTheSchema(t *testing.T) {
	p := factParser(t)
	for _, text := range []string{
		"Go, PostgreSQL. Nice to have: Terraform. Fluent English. contractor via Deel, paid in USD. full-time. " +
			"UTC-3 ± 2h. authorized to work in the US",
		"",
	} {
		validate(t, p.Parse(parse.Input{Title: "Engineer", Text: text}))
	}
}

func TestLoadRefusesBadNewKinds(t *testing.T) {
	tests := []struct{ name, rule string }{
		{"bad level", `{kind: language, lang: en, pattern: x, output: en, level: D9}`},
		{"bad language code", `{kind: language, lang: en, pattern: x, output: english}`},
		{"lower case currency", `{kind: pay_currency, lang: en, pattern: x, output: usd}`},
		{"bad engagement", `{kind: hiring_model, lang: en, pattern: x, output: boss}`},
		{"bad eor output", `{kind: eor, lang: en, pattern: x, output: maybe}`},
		{"bad employment type", `{kind: employment_type, lang: en, pattern: x, output: forever}`},
		{"bad marker output", `{kind: skills_optional_marker, lang: en, pattern: x, output: other}`},
		{
			"min above max",
			`{kind: tz_window, lang: en, pattern: x, output: window, min_utc_offset: 2, max_utc_offset: -1}`,
		},
		{
			"offset out of range",
			`{kind: tz_window, lang: en, pattern: x, output: window, min_utc_offset: -13, max_utc_offset: 1}`,
		},
		{"missing offsets", `{kind: tz_window, lang: en, pattern: x, output: window}`},
		{"bad authorization country", `{kind: work_authorization, lang: en, pattern: x, output: usa}`},
		{"level on the wrong kind", `{kind: eor, lang: en, pattern: x, output: "yes", level: C1}`},
		{"offset on the wrong kind", `{kind: language, lang: en, pattern: x, output: en, min_utc_offset: 1}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rules := `- {kind: work_mode, lang: en, pattern: "x", output: remote}` + "\n- " + tc.rule
			_, err := loadData(t, factFiles(rules, "", ""))
			if err == nil || !strings.Contains(err.Error(), "parsing/rules.yaml: entry 2") {
				t.Errorf("error = %v, want one naming parsing/rules.yaml: entry 2", err)
			}
		})
	}
}

func TestLoadRefusesAnAliasWithNoSkill(t *testing.T) {
	const secret = "ZZSECRETZZ"
	_, err := loadData(t, factFiles("[]", "[Go]", "golang: Go\nk8s: "+secret+"\n"))
	if err == nil || !strings.Contains(err.Error(), "taxonomy/skill_aliases.yaml: entry 2") {
		t.Fatalf("error = %v, want one naming taxonomy/skill_aliases.yaml: entry 2", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("error shows file content: %v", err)
	}
}

func TestLoadRefusesABadSkillsFile(t *testing.T) {
	for name, skills := range map[string]string{
		"empty name": `[""]`, "blank name": `["   "]`, "duplicate": "[Go, Go]", "not a list": "{a: b}",
	} {
		if _, err := loadData(t, factFiles("[]", skills, "")); err == nil ||
			!strings.Contains(err.Error(), "taxonomy/skills.yaml") {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

func TestVersionCoversTheVocabulary(t *testing.T) {
	version := func(skills, aliases string) string {
		p, err := loadData(t, factFiles(factRules, skills, aliases))
		if err != nil {
			t.Fatal(err)
		}
		return p.Version()
	}
	base := version(factSkills, factAliases)
	if version(factSkills, factAliases+"pg: PostgreSQL\n") == base {
		t.Error("a new alias does not change Version()")
	}
	if version(factSkills+"- Elixir\n", factAliases) == base {
		t.Error("a new skill does not change Version()")
	}
	if version(factSkills, "# a comment\n"+factAliases) != base {
		t.Error("a comment changes Version()")
	}
	// An extra field alone (the level) changes the version and the rule id.
	changed := strings.Replace(
		factRules,
		"output: en, level: C1}\n- {kind: language, lang: en, pattern: \"(?i)english\"",
		"output: en, level: B2}\n- {kind: language, lang: en, pattern: \"(?i)english\"",
		1,
	)
	p, _ := loadData(t, factFiles(changed, factSkills, factAliases))
	if p.Version() == base {
		t.Error("a changed level does not change Version()")
	}
	if parse.RuleID("language", "en", "p", "en", "C1") == parse.RuleID("language", "en", "p", "en", "B2") {
		t.Error("RuleID ignores the extra fields")
	}
}

func TestMissingTaxonomyMeansNoSkills(t *testing.T) {
	p, err := loadData(t, map[string]string{"parsing/rules.yaml": "[]", "parsing/red_flags.yaml": "[]"})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Parse(parse.Input{Text: "Go"}).Skills; len(got.Required) != 0 {
		t.Errorf("skills without a vocabulary: %+v", got)
	}
}

// Skills ignore accents as well as case; the output is the canonical name.
func TestSkills_IgnoreAccents(t *testing.T) {
	for name, tc := range map[string]struct{ skills, text, want string }{
		"accented name, plain text": {"- Pythón\n- Node.js", "we use python and NODE.JS", "Pythón,Node.js"},
		"plain name, accented text": {"- Python\n- Node.js", "usamos PYTHÓN", "Python"},
	} {
		p, err := loadData(t, factFiles("[]", tc.skills, ""))
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Join(values(p.Parse(parse.Input{Text: tc.text}).Skills.Required), ",")
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestFeatures_SeniorityFromTitle(t *testing.T) {
	p := load(t, "- {kind: seniority, lang: en, pattern: \"(?i)senior\", output: senior}\n", "[]")
	if !p.Parse(parse.Input{Title: "Senior Dev"}).SeniorityFromTitle() {
		t.Error("a title rule match: want true")
	}
	if p.Parse(parse.Input{Title: "Dev", Text: "senior"}).SeniorityFromTitle() {
		t.Error("no match: want false")
	}
}
