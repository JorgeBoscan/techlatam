package parse_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// testRules and testFlags are invented. The order of the seniority rules is
// deliberate: "senior" comes before "semi senior", "principal engineer" before
// "lead", so the first rule in the file is never the right answer.
const testRules = `
- {kind: work_mode, lang: en, pattern: "(?i)fully remote", output: remote}
- {kind: work_mode, lang: en, pattern: "(?i)\\bhybrid\\b", output: hybrid}
- {kind: work_mode, lang: es, pattern: "(?i)h[ií]brido", output: hybrid}
- {kind: work_mode, lang: en, pattern: "(?i)on-?site", output: onsite}
- {kind: seniority, lang: en, pattern: "(?i)senior", output: senior}
- {kind: seniority, lang: en, pattern: "(?i)semi[- ]?senior", output: mid}
- {kind: seniority, lang: en, pattern: "(?i)principal engineer", output: principal}
- {kind: seniority, lang: en, pattern: "(?i)lead", output: lead}
- {kind: seniority, lang: en, pattern: "(?i)staff", output: staff}
- {kind: seniority, lang: en, pattern: "(?i)staff engineer", output: principal}
- {kind: seniority, lang: en, pattern: "(?i)sr", output: senior}
- {kind: seniority, lang: en, pattern: "(?i)intern", output: unknown}
- {kind: skills, lang: en, pattern: "(?i)golang", output: go}
- {kind: location_exclusion, lang: en, pattern: "(?i)except", output: exclusion}
`

const testFlags = `
- {phrase: "(?i)must (live|reside) in the (US|United States)\\b", lang: en, reason: Needs US residence.}
- {phrase: "debes (vivir|residir) en (los )?estados unidos", lang: es, reason: Requiere residir en EEUU.}
- {phrase: "deve (morar|residir) nos estados unidos", lang: pt, reason: Exige residir nos EUA.}
- {phrase: "(US only", lang: en, reason: Broken pattern matched as plain text.}
`

// writeData writes the two files into a temp dir and returns the dir.
func writeData(t testing.TB, rules, flags string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "parsing"), 0o750); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"rules.yaml": rules, "red_flags.yaml": flags} {
		if err := os.WriteFile(filepath.Join(dir, "parsing", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func load(t *testing.T, rules, flags string) *parse.Parser {
	t.Helper()
	p, err := parse.Load(os.DirFS(writeData(t, rules, flags)))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return p
}

func testParser(t *testing.T) *parse.Parser {
	t.Helper()
	return load(t, testRules, testFlags)
}

// validate checks the features against job_features.v1 through JSON, as stored.
func validate(t *testing.T, f parse.Features) []byte {
	t.Helper()
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	var payload any
	if err = json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Validate("job_features.v1", payload); err != nil {
		t.Fatalf("features break job_features.v1: %v\n%s", err, raw)
	}
	return raw
}

func ruleID(kind, lang, pattern, output string) string {
	return "rule:" + parse.RuleID(kind, lang, pattern, output)
}
