package parse_test

import (
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

const ignoreRules = `
- kind: skill_term_ignore
  lang: en
  pattern: "(?i)age|national origin|colou?r"
  output: ignore
- kind: skill_term_ignore
  lang: es
  pattern: "edad"
  output: ignore
- kind: work_mode
  lang: en
  pattern: "(?i)remote"
  output: remote
`

// v1-04 (FR-003): a skill_term_ignore pattern matches a whole cleaned term, ignoring case, so "age" does not hide
// "agent" or "manage"; a parser with no such rule, or no parser at all, ignores nothing.
func TestIgnoresSkillTerm(t *testing.T) {
	p, err := loadData(t, factFiles(ignoreRules, "", ""))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	for term, want := range map[string]bool{
		"age": true, "AGE": true, "National Origin": true, "color": true, "colour": true, "edad": true,
		"agent": false, "manage": false, "national": false, "temporal": false, "remote": false, "": false,
	} {
		if got := p.IgnoresSkillTerm(term); got != want {
			t.Errorf("IgnoresSkillTerm(%q) = %v, want %v", term, got, want)
		}
	}

	none, err := loadData(t, factFiles("[]", "", ""))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if none.IgnoresSkillTerm("age") {
		t.Error("a parser with no skill_term_ignore rule ignored a term")
	}

	var nilParser *parse.Parser
	if nilParser.IgnoresSkillTerm("age") {
		t.Error("a nil parser ignored a term")
	}
}

// A skill_term_ignore rule joins the parser version, so stored jobs are read again when the list changes.
func TestIgnoresSkillTerm_ChangesTheVersion(t *testing.T) {
	a, errA := loadData(t, factFiles(ignoreRules, "", ""))
	b, errB := loadData(t, factFiles(strings.Replace(ignoreRules, "edad", "edad|sexo", 1), "", ""))

	if errA != nil || errB != nil {
		t.Fatalf("Load: %v, %v", errA, errB)
	}

	if a.Version() == b.Version() {
		t.Error("a changed ignore list kept the parser version")
	}
}
