package parse_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// yearsRules: one capture group, the number; the match ends right before the skill the years belong to.
const yearsRules = factRules + `
- kind: skill_years
  lang: en
  pattern: "(?i)(\\d{1,2})\\+?[ \\t]+years?[ \\t]+(?:of[ \\t]+)?(?:experience[ \\t]+)?(?:(?:with|in|using)[ \\t]+)?"
  output: years
- kind: skill_years
  lang: es
  pattern: "(?i)(\\d{1,2})\\+?[ \\t]+a[nñ]os[ \\t]+de[ \\t]+(?:experiencia[ \\t]+(?:en|con)[ \\t]+)?"
  output: years
- kind: skill_years
  lang: pt
  pattern: "(?i)(\\d{1,2})\\+?[ \\t]+anos[ \\t]+de[ \\t]+(?:experi[eê]ncia[ \\t]+(?:em|com)[ \\t]+)?"
  output: years
`

func yearsParser(t *testing.T) *parse.Parser {
	t.Helper()
	p, err := loadData(t, factFiles(yearsRules, factSkills, factAliases))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return p
}

// yearsOf is "skill=years" for every skill with years, required first.
func yearsOf(s parse.Skills) string {
	var out []string
	for _, sk := range append(append([]parse.Field{}, s.Required...), s.NiceToHave...) {
		if sk.Years != 0 {
			out = append(out, fmt.Sprintf("%s=%d", sk.Value, sk.Years))
		}
	}
	return strings.Join(out, ",")
}

func TestSkillYears(t *testing.T) {
	p := yearsParser(t)
	tests := []struct{ name, text, want string }{
		{"en", "You have 5+ years of experience with Go.", "Go=5"},
		{"es", "Tienes 3 años de experiencia en Kubernetes.", "Kubernetes=3"},
		{"pt", "Você tem 5 anos de experiência com Java.", "Java=5"},
		{"short phrase", "3 years of Rust", "Rust=3"},
		{"an alias", "4 years using k8s", "Kubernetes=4"},
		{"two skills, two numbers", "5+ years of Go. 2 years of Rust", "Go=5,Rust=2"},
		{"the first skill after the phrase", "6 years of Go, Rust and Java", "Go=6"},
		{"nice to have", "Rust. Nice to have: 2 years of Terraform", "Terraform=2"},
		{"the same number twice", "5 years of Go. 5 years in Go again", "Go=5"},
		{"two numbers for one skill are unknown", "5 years of Go. 3 years of Go", ""},
		{"zero is ignored", "0 years of Go", ""},
		{"above forty is ignored", "41 years of Go", ""},
		{"a skill in the next sentence is not the one", "5 years of experience. Go is used.", ""},
		{"a skill on the next line is not the one", "5 years of experience\nGo is used", ""},
		{"a dot inside a name is not the end", "5 years of Node.js", "Node.js=5"},
		{"no skill, no years", "5 years of leading teams", ""},
		{"no number, no years", "Go experience", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := yearsOf(p.Parse(parse.Input{Text: tc.text}).Skills); got != tc.want {
				t.Errorf("years = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSkillYears_JSONAndSchema(t *testing.T) {
	p := yearsParser(t)
	raw := string(validate(t, p.Parse(parse.Input{Text: "5 years of Go and Rust"})))
	if !strings.Contains(raw, `"value":"Go"`) || !strings.Contains(raw, `"years":5`) {
		t.Errorf("no years in %s", raw)
	}
	if strings.Count(raw, `"years"`) != 1 {
		t.Errorf("a skill without years carries the field: %s", raw)
	}
}

func TestSkillYears_RuleChecks(t *testing.T) {
	bad := map[string]string{
		"no capture group": `- {kind: skill_years, lang: en, pattern: "(?i)years of", output: years}`,
		"two groups":       `- {kind: skill_years, lang: en, pattern: "(\\d+) (years)", output: years}`,
		"wrong output":     `- {kind: skill_years, lang: en, pattern: "(\\d+) years", output: marker}`,
		"a language field": `- {kind: skill_years, lang: en, pattern: "(\\d+) years", output: years, level: C1}`,
	}
	for name, rule := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := loadData(t, factFiles(rule, factSkills, factAliases)); err == nil {
				t.Error("Load accepted the rule")
			}
		})
	}
}

func TestSkillYears_ChangeTheVersion(t *testing.T) {
	with, without := yearsParser(t), factParser(t)
	if with.Version() == without.Version() {
		t.Error("the years rules did not change the version")
	}
}
