package parse

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/datafile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const (
	// codeVersion changes when the parser's own logic changes, so that jobs
	// are parsed again even when the data files did not change.
	codeVersion = "2"

	rulesFile     = "parsing/rules.yaml"
	redFlagsFile  = "parsing/red_flags.yaml"
	rulesSchema   = "data/parsing/rules"
	flagsSchema   = "data/parsing/red_flags"
	kindWorkMode  = "work_mode"
	kindSeniority = "seniority"
	idLength      = 12 // hex characters of a rule id
)

// ruleEntry and flagEntry are one entry of their data file, as parsed.
type ruleEntry struct {
	Kind    string `yaml:"kind"`
	Lang    string `yaml:"lang"`
	Pattern string `yaml:"pattern"`
	Output  string `yaml:"output"`
}

type flagEntry struct {
	Phrase string `yaml:"phrase"`
	Lang   string `yaml:"lang"`
	Reason string `yaml:"reason"`
}

type rule struct {
	hidden
	id     string
	pat    pattern
	output string
}

type flag struct {
	hidden
	id   string
	lang string
	pat  pattern
}

// Parser holds the compiled rules. It never changes after Load. It prints only
// its version (redact.go).
type Parser struct {
	version string
	rules   func() *compiled // a func, because fmt prints nothing of one but an address, whatever the verb
}

// compiled is what a Parser must never print.
type compiled struct {
	hidden
	workModeRules  []rule
	seniorityRules []rule
	flags          []flag // sorted by id, no duplicates
}

// Version fingerprints the parsed content of the rules and red flags plus the
// parser's code version: comments and spacing in the files do not change it.
func (p *Parser) Version() string {
	if p == nil {
		return ""
	}
	return p.version
}

// ruleSet is the compiled rules; a Parser that was never loaded has none.
func (p *Parser) ruleSet() *compiled {
	if p == nil || p.rules == nil {
		return &compiled{}
	}
	return p.rules()
}

// RuleID is the id of a rule: a short hash of its content, so data files need
// no id field. It is what `rule:<id>` origins carry.
func RuleID(kind, lang, pattern, output string) string {
	return shortHash("rule", kind, lang, pattern, output)
}

// FlagID is the id of a red-flag phrase.
func FlagID(lang, phrase string) string {
	return shortHash("flag", lang, phrase)
}

func shortHash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])[:idLength]
}

// Load reads parsing/rules.yaml and parsing/red_flags.yaml under dir, checks
// them against their schemas, and compiles every rule. Any problem fails the
// load, naming the file and the entry number and never the content. Rules of
// an unknown kind are ignored. A red-flag phrase that does not compile as a
// pattern is matched as plain text, ignoring case.
func Load(dir string) (*Parser, error) {
	v, err := schema.New()
	if err != nil {
		return nil, fmt.Errorf("load schemas: %w", err)
	}
	rules, err := readList[ruleEntry](dir, rulesFile, rulesSchema, v)
	if err != nil {
		return nil, err
	}
	flags, err := readList[flagEntry](dir, redFlagsFile, flagsSchema, v)
	if err != nil {
		return nil, err
	}
	c := &compiled{}
	if err := c.compileRules(rules); err != nil {
		return nil, err
	}
	if err := c.compileFlags(flags); err != nil {
		return nil, err
	}
	return &Parser{version: version(rules, flags), rules: func() *compiled { return c }}, nil
}

// readList validates one data file, then reads its first YAML document.
func readList[T any](dir, rel, schemaName string, v *schema.Validator) ([]T, error) {
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := datafile.ValidateFile(path, rel, schemaName, v); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path) //nolint:gosec // path is under the caller's data directory, not user input
	if err != nil {
		return nil, fmt.Errorf("%s: read: %w", rel, err)
	}
	var entries []T
	if err := yaml.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("%s: invalid YAML", rel) // never the library's message: it names keys
	}
	return entries, nil
}

// compileRules compiles the rules of the kinds the parser uses. A rule whose
// output is "unknown" or only spaces can never give a value, so it is left out.
func (c *compiled) compileRules(entries []ruleEntry) error {
	for i, e := range entries {
		if e.Kind != kindWorkMode && e.Kind != kindSeniority {
			continue
		}
		pat, err := newPattern(e.Pattern)
		if err != nil {
			// Never wrap err: it prints the pattern. (datafile already refused it; this is a backstop.)
			return fmt.Errorf("%s: entry %d: no pattern", rulesFile, i+1)
		}
		if out := strings.TrimSpace(e.Output); out == "" || strings.EqualFold(out, unknown) {
			continue
		}
		r := rule{id: RuleID(e.Kind, e.Lang, e.Pattern, e.Output), pat: pat, output: e.Output}
		if e.Kind == kindWorkMode {
			c.workModeRules = append(c.workModeRules, r)
		} else {
			c.seniorityRules = append(c.seniorityRules, r)
		}
	}
	return nil
}

// compileFlags compiles each phrase ignoring case. A phrase that is not a valid
// pattern, such as "(US only", is matched as plain text instead.
func (c *compiled) compileFlags(entries []flagEntry) error {
	seen := map[string]bool{}
	for i, e := range entries {
		id := FlagID(e.Lang, e.Phrase)
		if seen[id] {
			continue
		}
		seen[id] = true
		pat, err := newFlagPattern(e.Phrase)
		if err != nil {
			return fmt.Errorf("%s: entry %d: no phrase", redFlagsFile, i+1) // never wrap err: it prints the phrase
		}
		c.flags = append(c.flags, flag{id: id, lang: e.Lang, pat: pat})
	}
	slices.SortFunc(c.flags, func(a, b flag) int { return strings.Compare(a.id, b.id) })
	return nil
}

// version hashes the parsed entries in file order (order decides ties). The
// content is written as JSON, so that the version does not change for valid
// text. A string that is not valid UTF-8 has no JSON form that keeps its bytes
// (they become U+FFFD), so its raw bytes are hashed, in hex.
func version(rules []ruleEntry, flags []flagEntry) string {
	content := object("code", quote(codeVersion),
		"rules", array(rules, func(e ruleEntry) string {
			return object(
				"kind",
				quote(e.Kind),
				"lang",
				quote(e.Lang),
				"pattern",
				quote(e.Pattern),
				"output",
				quote(e.Output),
			)
		}),
		"flags", array(flags, func(e flagEntry) string {
			return object("phrase", quote(e.Phrase), "lang", quote(e.Lang), "reason", quote(e.Reason))
		}))
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// quote is the JSON text of s, or "x" and the hex of its bytes when s is not
// valid UTF-8; valid text always starts with a quote, so the two never collide.
func quote(s string) string {
	if !utf8.ValidString(s) {
		return "x" + hex.EncodeToString([]byte(s))
	}
	b, _ := json.Marshal(s) // cannot fail for a valid string
	return string(b)
}

// object takes keys and JSON values in pairs.
func object(pairs ...string) string {
	parts := make([]string, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		parts = append(parts, `"`+pairs[i]+`":`+pairs[i+1])
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// array is JSON null for a nil slice, as encoding/json writes it.
func array[T any](items []T, encode func(T) string) string {
	if items == nil {
		return "null"
	}
	parts := make([]string, len(items))
	for i, e := range items {
		parts[i] = encode(e)
	}
	return "[" + strings.Join(parts, ",") + "]"
}
