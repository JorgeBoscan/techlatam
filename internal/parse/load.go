package parse

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/datafile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const (
	// codeVersion changes when the parser's own logic changes, so that jobs
	// are parsed again even when the data files did not change. 6: the role family
	// (v1-51), read from the source's department and the title, so stored jobs are parsed again.
	codeVersion = "6"

	rulesFile     = "parsing/rules.yaml"
	redFlagsFile  = "parsing/red_flags.yaml"
	rulesSchema   = "data/parsing/rules"
	flagsSchema   = "data/parsing/red_flags"
	kindWorkMode  = "work_mode"
	kindSeniority = "seniority"
	idLength      = 12 // hex characters of a rule id

	familiesFile   = "taxonomy/role_families.yaml"
	familiesSchema = "data/taxonomy/role_families"

	skillsFile    = "taxonomy/skills.yaml"
	aliasesFile   = "taxonomy/skill_aliases.yaml"
	skillsSchema  = "data/taxonomy/skills"
	aliasesSchema = "data/taxonomy/skill_aliases"
)

// The rule kinds beyond work_mode and seniority that the parser reads (schemas/data/parsing/rules.json). Any other
// kind is left to the code that reads it (geo) and is ignored here.
const (
	kindLanguage   = "language"
	kindHiring     = "hiring_model"
	kindEOR        = "eor"
	kindCurrency   = "pay_currency"
	kindEmployment = "employment_type"
	kindMarker     = "skills_optional_marker"
	kindTZWindow   = "tz_window"
	kindAuth       = "work_authorization"
	kindYears      = "skill_years"
	kindIgnore     = "skill_term_ignore"
	kindFamily     = "role_family"
)

var readKinds = []string{
	kindWorkMode, kindSeniority, kindLanguage, kindHiring, kindEOR, kindCurrency, kindEmployment, kindMarker,
	kindTZWindow, kindAuth, kindYears, kindIgnore, kindFamily,
}

// ruleEntry and flagEntry are one entry of their data file, as parsed.
type ruleEntry struct {
	Kind    string `yaml:"kind"`
	Lang    string `yaml:"lang"`
	Pattern string `yaml:"pattern"`
	Output  string `yaml:"output"`
	// Kind-specific fields: level and required for language, the offsets for tz_window (the schema says which).
	Level        string   `yaml:"level"`
	Required     *bool    `yaml:"required"`
	MinUTCOffset *float64 `yaml:"min_utc_offset"`
	MaxUTCOffset *float64 `yaml:"max_utc_offset"`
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
	// level and required are a language rule's (required is true unless the entry says false); min and max are a
	// tz_window rule's offsets.
	level    string
	required bool
	min, max float64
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
	kinds          map[string][]rule // the rules of the other kinds in readKinds, in file order
	skills         skillIndex
	flags          []flag // sorted by id, no duplicates
}

// Version fingerprints the parsed content of the rules, red flags and skills vocabulary plus the
// parser's code version: comments and spacing in the files do not change it.
func (p *Parser) Version() string {
	if p == nil {
		return ""
	}
	return p.version
}

// IgnoresSkillTerm is true when a skill_term_ignore rule matches the whole of term, ignoring case: such a term is
// never recorded as an unknown skill. A nil parser ignores nothing.
func (p *Parser) IgnoresSkillTerm(term string) bool {
	return slices.ContainsFunc(p.ruleSet().kinds[kindIgnore], func(r rule) bool { return r.pat.re.MatchString(term) })
}

// ruleSet is the compiled rules; a Parser that was never loaded has none.
func (p *Parser) ruleSet() *compiled {
	if p == nil || p.rules == nil {
		return &compiled{}
	}
	return p.rules()
}

// extras are the kind-specific fields as text, nil when the entry has none, so that the id and the version of a
// rule without them are what they were before the fields existed.
func (e ruleEntry) extras() []string {
	if e.Level == "" && e.Required == nil && e.MinUTCOffset == nil && e.MaxUTCOffset == nil {
		return nil
	}
	num := func(v *float64) string {
		if v == nil {
			return ""
		}
		return strconv.FormatFloat(*v, 'g', -1, 64)
	}
	required := ""
	if e.Required != nil {
		required = strconv.FormatBool(*e.Required)
	}
	return []string{e.Level, required, num(e.MinUTCOffset), num(e.MaxUTCOffset)}
}

// RuleID is the id of a rule: a short hash of its content, so data files need
// no id field. It is what `rule:<id>` origins carry.
// extra are the kind-specific fields (level, offsets...), so two rules that differ only in one get different ids.
func RuleID(kind, lang, pattern, output string, extra ...string) string {
	return shortHash(append([]string{"rule", kind, lang, pattern, output}, extra...)...)
}

// FlagID is the id of a red-flag phrase.
func FlagID(lang, phrase string) string {
	return shortHash("flag", lang, phrase)
}

func shortHash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])[:idLength]
}

// Load reads parsing/rules.yaml, parsing/red_flags.yaml and the skills vocabulary (taxonomy/skills.yaml and
// taxonomy/skill_aliases.yaml, each optional here) from fsys (a settings set's files, or a folder through
// os.DirFS), checks
// them against their schemas, and compiles every rule. Any problem fails the
// load, naming the file and the entry number and never the content. Rules of
// an unknown kind are ignored. A red-flag phrase that does not compile as a
// pattern is matched as plain text, ignoring case.
func Load(fsys fs.FS) (*Parser, error) {
	v, err := schema.New()
	if err != nil {
		return nil, fmt.Errorf("load schemas: %w", err)
	}
	rules, err := readList[ruleEntry](fsys, rulesFile, rulesSchema, v)
	if err != nil {
		return nil, err
	}
	flags, err := readList[flagEntry](fsys, redFlagsFile, flagsSchema, v)
	if err != nil {
		return nil, err
	}
	vocab, err := readVocabulary(fsys, v)
	if err != nil {
		return nil, err
	}
	families, err := readFamilies(fsys, v)
	if err != nil {
		return nil, err
	}
	c := &compiled{kinds: map[string][]rule{}, skills: newSkillIndex(vocab)}
	if err := c.compileRules(rules, families); err != nil {
		return nil, err
	}
	if err := c.compileFlags(flags); err != nil {
		return nil, err
	}
	return &Parser{version: version(rules, flags, vocab), rules: func() *compiled { return c }}, nil
}

// readFamilies reads the keys of the role-family taxonomy, which a role_family rule's output must be one of. The
// file is optional here, like the skills vocabulary: without it only a role_family rule fails the load.
func readFamilies(fsys fs.FS, v *schema.Validator) ([]string, error) {
	if !exists(fsys, familiesFile) {
		return nil, nil
	}
	entries, err := readList[struct {
		Key string `yaml:"key"`
	}](fsys, familiesFile, familiesSchema, v)
	keys := make([]string, 0, len(entries))
	for _, e := range entries {
		keys = append(keys, e.Key)
	}
	return keys, err
}

// readList validates one data file, then reads its first YAML document.
func readList[T any](fsys fs.FS, rel, schemaName string, v *schema.Validator) ([]T, error) {
	if err := datafile.ValidateFile(fsys, rel, schemaName, v); err != nil {
		return nil, err
	}
	raw, err := fs.ReadFile(fsys, rel)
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
func (c *compiled) compileRules(entries []ruleEntry, families []string) error {
	for i, e := range entries {
		if !slices.Contains(readKinds, e.Kind) {
			continue
		}
		r, err := newRule(e)
		if err == nil {
			err = e.checkFamily(families)
		}
		if err != nil {
			return fmt.Errorf("%s: entry %d: %w", rulesFile, i+1, err)
		}
		if out := strings.TrimSpace(e.Output); out == "" || strings.EqualFold(out, unknown) {
			continue
		}
		switch e.Kind {
		case kindWorkMode:
			c.workModeRules = append(c.workModeRules, r)
		case kindSeniority:
			c.seniorityRules = append(c.seniorityRules, r)
		default:
			c.kinds[e.Kind] = append(c.kinds[e.Kind], r)
		}
	}
	return nil
}

// checkFamily refuses a role_family rule whose output is not a key of the role-family taxonomy. The error never holds
// the pattern or the output.
func (e ruleEntry) checkFamily(families []string) error {
	if e.Kind == kindFamily && !slices.Contains(families, e.Output) {
		return errors.New("output is not a key in " + familiesFile)
	}
	return nil
}

// newRule compiles one entry. The error never holds the pattern or any other content of the entry.
func newRule(e ruleEntry) (rule, error) {
	expr := e.Pattern
	if e.Kind == kindIgnore {
		expr = "(?i)^(?:" + expr + ")$" // a whole term, whatever the case: "age" must not hide "agent"
	}
	pat, err := newPattern(expr)
	if err != nil {
		return rule{}, errors.New("no pattern") // never wrap err: it prints the pattern (datafile already refused it)
	}
	r := rule{
		id: RuleID(e.Kind, e.Lang, e.Pattern, e.Output, e.extras()...), pat: pat, output: e.Output,
		level: e.Level, required: e.Required == nil || *e.Required,
	}
	if e.Kind == kindYears && pat.re.NumSubexp() != 1 {
		return rule{}, errors.New("a skill_years pattern needs exactly one capture group")
	}
	if e.Kind == kindTZWindow {
		if e.MinUTCOffset == nil || e.MaxUTCOffset == nil || *e.MinUTCOffset > *e.MaxUTCOffset {
			return rule{}, errors.New(
				"no window",
			) // the schema makes both offsets required; min above max is refused here
		}
		r.min, r.max = *e.MinUTCOffset, *e.MaxUTCOffset
	}
	return r, nil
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
func version(rules []ruleEntry, flags []flagEntry, vocab vocabulary) string {
	content := object(
		"code",
		quote(codeVersion),
		"rules",
		array(rules, func(e ruleEntry) string {
			return object(
				"kind",
				quote(e.Kind),
				"lang",
				quote(e.Lang),
				"pattern",
				quote(e.Pattern),
				"output",
				quote(e.Output),
				"extra",
				array(e.extras(), quote),
			)
		}),
		"flags",
		array(flags, func(e flagEntry) string {
			return object("phrase", quote(e.Phrase), "lang", quote(e.Lang), "reason", quote(e.Reason))
		}),
		"skills",
		array(vocab.skills, quote),
		"aliases",
		array(
			vocab.aliases,
			func(a aliasEntry) string {
				if a.exact { // only when set, so the version of data without the flag stays as it was
					return object("alias", quote(a.alias), "skill", quote(a.target), "case_sensitive", "true")
				}
				return object("alias", quote(a.alias), "skill", quote(a.target))
			},
		),
	)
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
