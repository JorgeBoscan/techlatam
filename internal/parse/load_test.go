package parse_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

func TestOriginsAreCompleteAndShaped(t *testing.T) {
	p := testParser(t)
	idShape := regexp.MustCompile(`^(api|rule:[a-z0-9_-]{1,64})$`)
	cases := map[string]parse.Features{
		"all known": p.Parse(
			parse.Input{Title: "Senior", Text: "fully remote", Salary: &parse.SalaryFact{Min: f64(1)}},
		),
		"api mode": p.Parse(parse.Input{WorkMode: "hybrid"}),
	}
	for name, f := range cases {
		validate(t, f)
		for _, o := range []string{f.WorkMode.Origin, f.Seniority.Origin, f.Salary.Origin} {
			if o != "" && !idShape.MatchString(o) {
				t.Errorf("%s: odd origin %q", name, o)
			}
		}
	}
	all := cases["all known"]
	if all.WorkMode.Origin == "" || all.Seniority.Origin == "" || all.Salary.Origin == "" {
		t.Errorf("a known field has no origin: %+v", all)
	}
	empty := p.Parse(parse.Input{})
	if empty.WorkMode.Origin != "" || empty.Seniority.Origin != "" || empty.Salary.Origin != "" {
		t.Errorf("an unknown field has an origin: %+v", empty)
	}
}

func TestRulesAreData(t *testing.T) {
	in := parse.Input{Title: "Senior Developer", Text: "fully remote, must live in the US"}
	full := testParser(t).Parse(in)
	if full.WorkMode.Value != "remote" || full.Seniority.Value != "senior" || len(full.RedFlags) != 1 {
		t.Fatalf("setup: %+v", full)
	}
	empty := load(t, "[]", "[]").Parse(in)
	if empty.WorkMode.Value != "unknown" || empty.Seniority.Value != "unknown" || len(empty.RedFlags) != 0 {
		t.Errorf("a pattern is hard-coded: %+v", empty)
	}
}

func TestLoadRefusesBadDataWithoutShowingIt(t *testing.T) {
	const secret = "ZZSECRETZZ"
	good := `- {kind: work_mode, lang: en, pattern: "x", output: remote}` + "\n"
	tests := []struct {
		name, rules, flags, want string
	}{
		{"bad pattern", good + `- {kind: seniority, lang: en, pattern: "(` + secret + `", output: o}`, "[]",
			"parsing/rules.yaml: entry 2"},
		{
			"bad pattern in an unknown kind",
			good + `- {kind: other, lang: en, pattern: "(` + secret + `", output: x}`,
			"[]",
			"parsing/rules.yaml: entry 2",
		},
		{"work_mode output remot", `- {kind: work_mode, lang: en, pattern: "x", output: remot}`, "[]",
			"parsing/rules.yaml: entry 1"},
		{"work_mode output with a secret", `- {kind: work_mode, lang: en, pattern: "x", output: ` + secret + `}`, "[]",
			"parsing/rules.yaml: entry 1"},
		{"rule missing a field", good + `- {kind: seniority, lang: en, pattern: ` + secret + `}`, "[]",
			"parsing/rules.yaml: entry 2"},
		{"extra field", good + `- {kind: seniority, lang: en, pattern: p, output: o, ` + secret + `: 1}`, "[]",
			"parsing/rules.yaml: entry 2"},
		{
			"flag with a bad language",
			"[]",
			`- {phrase: ` + secret + `, lang: fr, reason: r}`,
			"parsing/red_flags.yaml: entry 1",
		},
		{"flag missing a reason", "[]", `- {phrase: ` + secret + `, lang: en}`, "parsing/red_flags.yaml: entry 1"},
		{"broken yaml", `- [` + secret, "[]", "parsing/rules.yaml"},
		{"not a list", `{` + secret + `: 1}`, "[]", "parsing/rules.yaml"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parse.Load(os.DirFS(writeData(t, tc.rules, tc.flags)))
			if err == nil {
				t.Fatal("Load accepted bad data")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q lacks %q", err, tc.want)
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("error shows file content: %v", err)
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	dir := writeData(t, "[]", "[]")
	if err := os.Remove(filepath.Join(dir, "parsing", "red_flags.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := parse.Load(os.DirFS(dir)); err == nil || !strings.Contains(err.Error(), "parsing/red_flags.yaml") {
		t.Errorf("error = %v", err)
	}
}

func TestOnlyTheFirstYAMLDocumentIsRead(t *testing.T) {
	rules := `- {kind: work_mode, lang: en, pattern: "remote", output: remote}
---
- {kind: work_mode, lang: en, pattern: "(", output: remote}
`
	p := load(t, rules, "[]")
	if got := p.Parse(parse.Input{Text: "remote"}).WorkMode.Value; got != "remote" {
		t.Errorf("work mode = %q", got)
	}
}

func TestVersionFollowsContent(t *testing.T) {
	base := load(t, testRules, testFlags).Version()
	if base == "" || base != load(t, testRules, testFlags).Version() {
		t.Fatalf("version is empty or not stable: %q", base)
	}
	commented := "# a comment\n" + strings.ReplaceAll(testRules, "{kind", "{  kind") + "\n\n# end\n"
	flagsCommented := "# another comment\n" + testFlags
	if got := load(t, commented, flagsCommented).Version(); got != base {
		t.Error("version changed when only comments and spacing changed")
	}
	changes := map[string][2]string{
		"a rule pattern":    {strings.Replace(testRules, "fully remote", "fully remoto", 1), testFlags},
		"a rule output":     {strings.Replace(testRules, "output: lead", "output: leader", 1), testFlags},
		"an unknown kind":   {strings.Replace(testRules, "golang", "gopher", 1), testFlags},
		"a red-flag phrase": {testRules, strings.Replace(testFlags, "(US only", "(UK only", 1)},
		"a red-flag reason": {testRules, strings.Replace(testFlags, "Needs US residence.", "Other.", 1)},
		"a new red flag":    {testRules, testFlags + `- {phrase: "new", lang: en, reason: r}` + "\n"},
		"red flags removed": {testRules, "[]"},
	}
	for name, data := range changes {
		if load(t, data[0], data[1]).Version() == base {
			t.Errorf("version did not change with %s", name)
		}
	}
}

func TestIDsFitTheSchema(t *testing.T) {
	re := regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)
	for _, id := range []string{parse.RuleID("a", "en", "p", "o"), parse.FlagID("en", "p")} {
		if !re.MatchString(id) {
			t.Errorf("id %q does not fit [a-z0-9_-]{1,64}", id)
		}
	}
	if parse.RuleID("a", "en", "p", "o") == parse.RuleID("a", "es", "p", "o") {
		t.Error("ids ignore the language")
	}
}

func TestSampleData(t *testing.T) {
	p, err := parse.Load(os.DirFS("../../data-sample"))
	if err != nil {
		t.Fatalf("Load(data-sample): %v", err)
	}
	f := p.Parse(parse.Input{
		Title: "Senior Engineer", Text: "A fully remote job. You must reside in the United States.",
	})
	validate(t, f)
	if f.WorkMode.Value != "remote" || f.Seniority.Value != "senior" || len(f.RedFlags) != 1 {
		t.Errorf("sample data: %+v", f)
	}
	for _, text := range []string{
		"you do not need to live in the US", "our US customers",
		"no es necesario residir en Estados Unidos", "nuestros usuarios en Estados Unidos",
		"não é necessário residir nos Estados Unidos", "nossos usuários nos Estados Unidos",
	} {
		if got := p.Parse(parse.Input{Text: text}).RedFlags; len(got) != 0 {
			t.Errorf("sample red flags match the look-alike %q: %v", text, got)
		}
	}
}

// Load reads through an fs.FS, so an in-memory set (a settings set's files) loads without a folder.
func TestLoad_ReadsAnInMemoryFS(t *testing.T) {
	m := fstest.MapFS{}
	for _, rel := range []string{"parsing/rules.yaml", "parsing/red_flags.yaml", "taxonomy/role_families.yaml"} {
		raw, err := os.ReadFile("../../data-sample/" + rel) //nolint:gosec // a fixed sample path
		if err != nil {
			t.Fatal(err)
		}
		m[rel] = &fstest.MapFile{Data: raw}
	}
	p, err := parse.Load(m)
	if err != nil {
		t.Fatalf("Load(MapFS): %v", err)
	}
	if f := p.Parse(parse.Input{Title: "Senior Engineer", Text: "A fully remote job."}); f.WorkMode.Value != "remote" {
		t.Errorf("work mode %q, want remote", f.WorkMode.Value)
	}
	delete(m, "parsing/red_flags.yaml")
	if _, err := parse.Load(m); err == nil || !strings.Contains(err.Error(), "parsing/red_flags.yaml") {
		t.Errorf("Load without red_flags.yaml = %v, want an error naming the file", err)
	}
}
