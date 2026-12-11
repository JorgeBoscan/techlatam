// Package taxonomy is the skills vocabulary the scorer reads: canonical skill names, their aliases, the words
// people see for them in en, es and pt, related-skill weights and the role families (ARCHITECTURE §9, §19).
// It all lives in data files and is loaded into memory; nothing is stored in the database. Every file is optional,
// so an older data folder still loads, with a smaller vocabulary.
package taxonomy

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/datafile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const (
	skillsFile    = "taxonomy/skills.yaml"
	aliasesFile   = "taxonomy/skill_aliases.yaml"
	relationsFile = "taxonomy/skill_relations.yaml"
	labelsFile    = "taxonomy/skill_labels.yaml"
	familiesFile  = "taxonomy/role_families.yaml"
)

// Family is a role family with its name in each language.
type Family struct {
	Key    string            `yaml:"key"`
	Labels map[string]string `yaml:"labels"`
}

// Vocabulary is the loaded taxonomy. It never changes after Load, so it is safe for concurrent use.
type Vocabulary struct {
	canonical map[string]string            // folded name or alias -> canonical name
	labels    map[string]map[string]string // canonical name -> locale -> label
	related   map[pair]float64
	families  []Family
	phrases   map[string]bool // every name and alias as space-joined words, for Mentions
	longest   int             // the most words in one phrase
}

// pair is two folded canonical names in sorted order, so a relation reads the same both ways.
type pair struct{ a, b string }

// aliasTarget is the skill an alias names, written `alias: Skill` or `alias: {skill: Skill, case_sensitive: true}`.
// Names resolve ignoring case here either way: case_sensitive is for matching posting text (internal/parse).
type aliasTarget string

type relation struct {
	A      string  `yaml:"a"`
	B      string  `yaml:"b"`
	Weight float64 `yaml:"weight"`
}

// fold is how names are compared: trimmed and lower-cased.
func fold(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func newPair(a, b string) pair {
	if a > b {
		a, b = b, a
	}

	return pair{a, b}
}

// Load reads the taxonomy files from fsys (a data folder, or a settings set's files). A file that is not there
// is left out; a file that does not match its schema, or an alias of a skill that is not listed, is an error.
func Load(fsys fs.FS, v *schema.Validator) (*Vocabulary, error) {
	voc := &Vocabulary{canonical: map[string]string{}, related: map[pair]float64{}}

	skills, err := readFile[[]string](fsys, v, skillsFile, "data/taxonomy/skills")
	if err != nil {
		return nil, err
	}

	for _, s := range skills {
		voc.canonical[fold(s)] = s
	}

	voc.phrases = map[string]bool{}

	if err = voc.addAliases(fsys, v, skills); err != nil {
		return nil, err
	}

	if err = voc.addRelations(fsys, v, skills); err != nil {
		return nil, err
	}

	for name := range voc.canonical {
		ws := words(name)
		voc.phrases[strings.Join(ws, " ")] = true
		voc.longest = max(voc.longest, len(ws))
	}

	if voc.labels, err = readFile[map[string]map[string]string](
		fsys,
		v,
		labelsFile,
		"data/taxonomy/skill_labels",
	); err != nil {
		return nil, err
	}

	if voc.families, err = readFile[[]Family](fsys, v, familiesFile, "data/taxonomy/role_families"); err != nil {
		return nil, err
	}

	return voc, nil
}

func (voc *Vocabulary) addAliases(fsys fs.FS, v *schema.Validator, skills []string) error {
	aliases, err := readFile[map[string]aliasTarget](fsys, v, aliasesFile, "data/taxonomy/skill_aliases")
	if err != nil {
		return err
	}

	// Sorted, so two aliases that fold alike always resolve alike.
	for _, alias := range slices.Sorted(maps.Keys(aliases)) {
		target := string(aliases[alias])
		if !slices.Contains(skills, target) {
			return fmt.Errorf("%s: an alias names a skill that is not in %s", aliasesFile, skillsFile)
		}

		if _, taken := voc.canonical[fold(alias)]; !taken { // a canonical name is never replaced by an alias
			voc.canonical[fold(alias)] = target
		}
	}

	return nil
}

func (t *aliasTarget) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.MappingNode {
		var long struct {
			Skill string `yaml:"skill"`
		}
		err := n.Decode(&long)
		*t = aliasTarget(long.Skill)

		return err
	}

	var name string
	err := n.Decode(&name)
	*t = aliasTarget(name)

	return err
}

// addRelations reads the relations. Each names two skills of skills.yaml exactly, as an alias's target does: a name
// that is not there (an alias, or a skill since renamed) would relate nothing, so it fails the load. The error gives
// the entry number, not the name.
func (voc *Vocabulary) addRelations(fsys fs.FS, v *schema.Validator, skills []string) error {
	rels, err := readFile[[]relation](fsys, v, relationsFile, "data/taxonomy/skill_relations")
	if err != nil {
		return err
	}

	for i, r := range rels {
		if !slices.Contains(skills, r.A) || !slices.Contains(skills, r.B) {
			return fmt.Errorf(
				"%s: entry %d: a relation names a skill that is not in %s",
				relationsFile,
				i+1,
				skillsFile,
			)
		}
	}

	for _, r := range rels {
		voc.related[newPair(voc.key(r.A), voc.key(r.B))] = r.Weight
	}

	return nil
}

// readFile validates rel against its schema and decodes it into T. A file that is not there gives the zero value.
// Errors name the file, never its contents.
func readFile[T any](fsys fs.FS, v *schema.Validator, rel, schemaName string) (T, error) {
	var out T

	if _, err := fs.Stat(fsys, rel); errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}

	if err := datafile.ValidateFile(fsys, rel, schemaName, v); err != nil {
		return out, err
	}

	raw, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return out, fmt.Errorf("%s: read: %w", rel, err)
	}

	if err = yaml.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("%s: invalid YAML", rel) // never the library's message: it names keys
	}

	return out, nil
}

// key is the folded canonical name of a term: the skill an alias stands for, or the term itself when unknown.
func (voc *Vocabulary) key(term string) string {
	if c, ok := voc.canonical[fold(term)]; ok {
		return fold(c)
	}

	return fold(term)
}

// Canonical is the skill's canonical name for a name or alias, ignoring case and surrounding spaces.
func (voc *Vocabulary) Canonical(term string) (string, bool) {
	c, ok := voc.canonical[fold(term)]

	return c, ok
}

// Related is how close two skills are, 0 to 1, the same both ways; 0 when the data relates them in no way.
// Names and aliases both work.
func (voc *Vocabulary) Related(a, b string) float64 {
	return voc.related[newPair(voc.key(a), voc.key(b))]
}

// Label is the skill's name in the locale; the canonical name when the data has none for that locale.
func (voc *Vocabulary) Label(skill, locale string) string {
	name := skill
	if c, ok := voc.Canonical(skill); ok {
		name = c
	}

	if l := voc.labels[name][locale]; l != "" {
		return l
	}

	return name
}

// Families are the role families in file order.
func (voc *Vocabulary) Families() []Family { return voc.families }

// Mentions says whether text names a known skill or alias as whole words, ignoring case: "Go" is in "We use
// Go." and not in "Google".
func (voc *Vocabulary) Mentions(text string) bool {
	ws := words(text)

	for i := range ws {
		for n := 1; n <= voc.longest && i+n <= len(ws); n++ {
			if voc.phrases[strings.Join(ws[i:i+n], " ")] {
				return true
			}
		}
	}

	return false
}

// words lower-cases s and splits it into words. "+", "#" and "." stay inside a word, so "C++", "C#" and "Node.js"
// survive; dots at the edges are dropped.
func words(s string) []string {
	parts := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '+' && r != '#' && r != '.'
	})
	out := parts[:0]

	for _, w := range parts {
		if w = strings.Trim(w, "."); w != "" {
			out = append(out, w)
		}
	}

	return out
}
