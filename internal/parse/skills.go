package parse

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/datafile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// maxYears bounds the number a skill_years phrase may state; anything else is ignored.
const maxYears = 40

// sentenceEnd is where the text a years phrase can reach stops: a line end, a semicolon, or a period followed by a
// space or the end (so "Node.js" stays whole).
var sentenceEnd = regexp.MustCompile(`[\n;]|\.(?:\s|$)`)

// latinFolds is foldR for every rune below U+0250 (Latin-1 and Latin Extended-A and B), worked out once: the
// accented letters of Spanish and Portuguese text are all there, and foldR runs on every letter a skill may start.
var latinFolds = func() (t [0x250]rune) {
	for r := range t {
		t[r] = foldSlow(rune(r))
	}
	return t
}()

// aliasEntry is one line of taxonomy/skill_aliases.yaml: a name that stands for a skill, written either as
// `alias: Skill` or as `alias: {skill: Skill, case_sensitive: true}`.
type aliasEntry struct {
	hidden
	alias, target string
	exact         bool
}

// vocabulary is the skills the parser knows: canonical names (taxonomy/skills.yaml) and their aliases
// (taxonomy/skill_aliases.yaml), in file order.
type vocabulary struct {
	hidden
	skills  []string
	aliases []aliasEntry
}

// skillTerm is one name to look for: a canonical skill or an alias, folded rune by rune as the patterns are, or
// as written when exact (a case_sensitive alias).
type skillTerm struct {
	hidden
	runes     []rune
	canonical string
	id        string
	exact     bool
}

// skillHit is a skill found in a text.
type skillHit struct {
	hidden
	canonical, id string
}

// skillIndex finds skills as whole words. Terms are grouped by their first (folded) rune, longest first, so the
// work is a lookup at each word start and a few comparisons, however large the vocabulary. (A regular expression
// of 500 alternatives cost far more than the 10 ms the parse is allowed.)
type skillIndex struct {
	hidden
	byFirst map[rune][]skillTerm
}

// readVocabulary reads both taxonomy files; a file that is not there is an empty list (datafile.Validate is what
// asks a data folder for its files). An alias whose skill is not in skills.yaml fails the load.
func readVocabulary(fsys fs.FS, v *schema.Validator) (vocabulary, error) {
	var voc vocabulary
	if exists(fsys, skillsFile) {
		skills, err := readList[string](fsys, skillsFile, skillsSchema, v)
		if err != nil {
			return voc, err
		}
		voc.skills = skills
	}
	if exists(fsys, aliasesFile) {
		aliases, err := readAliases(fsys, v)
		if err != nil {
			return voc, err
		}
		voc.aliases = aliases
	}
	for i, a := range voc.aliases {
		if !slices.Contains(voc.skills, a.target) {
			return voc, fmt.Errorf("%s: entry %d: the skill is not in %s", aliasesFile, i+1, skillsFile)
		}
	}
	return voc, nil
}

func exists(fsys fs.FS, rel string) bool {
	_, err := fs.Stat(fsys, rel)
	return !errors.Is(err, fs.ErrNotExist)
}

// readAliases reads the alias file in file order, which a Go map would lose (entry numbers name the problem).
func readAliases(fsys fs.FS, v *schema.Validator) ([]aliasEntry, error) {
	if err := datafile.ValidateFile(fsys, aliasesFile, aliasesSchema, v); err != nil {
		return nil, err
	}
	raw, err := fs.ReadFile(fsys, aliasesFile)
	if err != nil {
		return nil, fmt.Errorf("%s: read: %w", aliasesFile, err)
	}
	var doc yaml.Node
	if yaml.Unmarshal(raw, &doc) != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: invalid YAML", aliasesFile)
	}
	pairs := doc.Content[0].Content
	out := make([]aliasEntry, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		e := aliasEntry{alias: pairs[i].Value, target: pairs[i+1].Value}
		if pairs[i+1].Kind == yaml.MappingNode {
			var long struct { // the long form of a value
				Skill         string `yaml:"skill"`
				CaseSensitive bool   `yaml:"case_sensitive"`
			}
			if err := pairs[i+1].Decode(&long); err != nil {
				return nil, fmt.Errorf("%s: entry %d: invalid value", aliasesFile, i/2+1)
			}
			e.target, e.exact = long.Skill, long.CaseSensitive
		}
		out = append(out, e)
	}
	return out, nil
}

func newSkillIndex(voc vocabulary) skillIndex {
	x := skillIndex{byFirst: map[rune][]skillTerm{}}
	seen := map[string]bool{}
	add := func(term, canonical string, exact bool) {
		runes := []rune(term)
		folded := make([]rune, len(runes))
		for i, r := range runes {
			folded[i] = foldR(r)
		}
		if !exact {
			runes = folded
		}
		if key := string(folded); !seen[key] {
			seen[key] = true
			x.byFirst[folded[0]] = append(x.byFirst[folded[0]], skillTerm{
				runes: runes, canonical: canonical, id: RuleID("skill", "", term, canonical), exact: exact,
			})
		}
	}
	// Case-sensitive aliases first: one spelled like a canonical name ("Go") makes that name case-sensitive too.
	// Then canonical names: any other alias that repeats one never replaces it.
	for _, a := range voc.aliases {
		if a.exact {
			add(a.alias, a.target, true)
		}
	}
	for _, s := range voc.skills {
		add(s, s, false)
	}
	for _, a := range voc.aliases {
		add(a.alias, a.target, false)
	}
	for _, terms := range x.byFirst {
		slices.SortStableFunc(terms, func(a, b skillTerm) int { return len(b.runes) - len(a.runes) })
	}
	return x
}

// find lists the skills in the text, in the order they first appear, each once.
func (x skillIndex) find(text string) []skillHit {
	if len(x.byFirst) == 0 {
		return nil
	}
	rs := []rune(text)
	var hits []skillHit
	for i := 0; i < len(rs); {
		t, ok := x.at(rs, i)
		if !ok {
			i++
			continue
		}
		if !slices.ContainsFunc(hits, func(h skillHit) bool { return h.canonical == t.canonical }) {
			hits = append(hits, skillHit{canonical: t.canonical, id: t.id})
		}
		i += len(t.runes)
	}
	return hits
}

// at is the longest term that starts at i, between two word edges.
func (x skillIndex) at(rs []rune, i int) (skillTerm, bool) {
	if i > 0 && wordRune(rs[i-1]) {
		return skillTerm{}, false
	}
	for _, t := range x.byFirst[foldR(rs[i])] {
		end := i + len(t.runes)
		if end > len(rs) || (end < len(rs) && wordRune(rs[end])) {
			continue
		}
		if t.matches(rs[i:end]) {
			return t, true
		}
	}
	return skillTerm{}, false
}

// matches says whether the text is the term: as written for an exact term, folded otherwise.
func (t skillTerm) matches(rs []rune) bool {
	if t.exact {
		return slices.Equal(rs, t.runes)
	}
	return slices.EqualFunc(rs, t.runes, func(a, b rune) bool { return foldR(a) == b })
}

// wordRune is what a term may not touch: a letter, a digit or a mark.
func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) }

// foldR is fold for one rune, with its accent taken off: "Pythón" and "python" are the same skill.
func foldR(r rune) rune {
	if 0 <= r && r < rune(len(latinFolds)) {
		return latinFolds[r]
	}
	return foldSlow(r)
}

func foldSlow(r rune) rune {
	switch {
	case 'a' <= r && r <= 'z':
		return r - 'a' + 'A'
	case r < 0x80:
		return r
	}
	// ponytail: NFC text only; a loose combining mark in the text stays a mark.
	if d := []rune(norm.NFD.String(string(r))); unicode.IsLetter(d[0]) {
		r = d[0]
	}
	return foldRune(r)
}

// skills reads the skills of a job. The text is cut where its first skills_optional_marker rule matches: the skills
// of the title and of the text before the cut are required, those after it are nice to have, unless the job
// already requires them.
func (p *Parser) skills(doc document) Skills {
	set := p.ruleSet()
	cut := len(doc.text.raw)
	for _, r := range set.kinds[kindMarker] {
		if at := r.pat.index(doc.text); at >= 0 {
			cut = min(cut, at)
		}
	}
	required := append(set.skills.find(doc.title.raw), set.skills.find(doc.text.raw[:cut])...)
	out := Skills{Required: []Field{}, NiceToHave: []Field{}}
	years := p.skillYears(doc.text)
	have := map[string]bool{}
	for _, h := range required {
		if !have[h.canonical] {
			have[h.canonical] = true
			out.Required = append(out.Required, skillField(h, years))
		}
	}
	for _, h := range set.skills.find(doc.text.raw[cut:]) {
		if !have[h.canonical] {
			have[h.canonical] = true
			out.NiceToHave = append(out.NiceToHave, skillField(h, years))
		}
	}
	return out
}

func skillField(h skillHit, years map[string]int) Field {
	return Field{Value: h.canonical, Origin: "rule:" + h.id, Years: years[h.canonical]}
}

// skillYears attaches the number of every skill_years phrase to the first skill that follows it in the same
// sentence. A skill two phrases give different numbers is left out (a conflict is unknown). The skill is read after
// the phrase only: "Go: 5+ years" is not read.
func (p *Parser) skillYears(text haystack) map[string]int {
	set := p.ruleSet()
	found := map[string]int{}
	conflict := map[string]bool{}
	for _, r := range set.kinds[kindYears] {
		for _, m := range r.pat.allSubmatches(text) {
			skill, years, ok := set.skills.yearsAt(text.raw, m)
			if !ok {
				continue
			}
			if had, seen := found[skill]; seen && had != years {
				conflict[skill] = true
			}
			found[skill] = years
		}
	}
	for skill := range conflict {
		delete(found, skill)
	}
	return found
}

// yearsAt reads one match of a skill_years pattern (the indexes of the match and of its one group): the number, and
// the first skill after the match in its sentence. ok is false for a number out of range or no skill.
func (x skillIndex) yearsAt(text string, m []int) (skill string, years int, ok bool) {
	years, err := strconv.Atoi(text[m[2]:m[3]])
	if err != nil || years < 1 || years > maxYears {
		return "", 0, false
	}
	rest := text[m[1]:]
	if end := sentenceEnd.FindStringIndex(rest); end != nil {
		rest = rest[:end[0]]
	}
	hits := x.find(rest)
	if len(hits) == 0 {
		return "", 0, false
	}
	return hits[0].canonical, years, true
}
