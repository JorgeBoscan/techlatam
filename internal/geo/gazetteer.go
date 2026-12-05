package geo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
	"golang.org/x/text/unicode/norm"
	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/datafile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const (
	// gazetteerCode is the version of the lookup code. Change it when lookups change without the data changing.
	gazetteerCode = "gazetteer/2"

	aliasesFile = "geo/aliases.yaml"
	regionsFile = "geo/regions.yaml"
	rulesFile   = "parsing/rules.yaml"

	// The kinds of rule in parsing/rules.yaml that the gazetteer reads (Find).
	KindExclusion = "location_exclusion" // words that start an excluded part: except, not, sin
	KindRemote    = "location_remote"    // words that say "remote" and name no place: remoto, remota
	KindSeparator = "location_separator" // words that separate places: or, o, ou
	KindWorkMode  = "work_mode"          // words for how the job is done: hybrid, onsite (the parser's own rules)

	ambiguous = "\x00" // stored for a name that stands for more than one place

	// The ways a place can resolve (PlaceKind).
	Unresolved    PlaceKind = "unresolved"
	CountryPlace  PlaceKind = "country"
	RegionPlace   PlaceKind = "region"
	MissingRegion PlaceKind = "missing_region" // names LATAM or worldwide, which the data lacks
)

var twoLetters = regexp.MustCompile(`^[A-Za-z]{2}$`)

// validator compiles the schemas once: it is the slow part of Load.
var validator = sync.OnceValues(schema.New)

// knownRegions are the region names every dataset is expected to hold, by normalized name. They are known even
// when the data lacks them, so that such a place is reported as missing rather than as unresolved (FR-021).
var knownRegions = map[string]string{"latam": "LATAM", "worldwide": "worldwide"}

// readKinds are the kinds of rule the gazetteer reads. KindWorkMode is the parser's own kind: both read the same
// entries, so the words can't drift apart.
var readKinds = map[string]bool{KindExclusion: true, KindRemote: true, KindSeparator: true, KindWorkMode: true}

// wholeWords are the kinds whose matches must not touch a letter, a digit or a mark.
var wholeWords = map[string]bool{KindRemote: true, KindSeparator: true}

// PlaceKind says what a text turned out to be.
// knownCodes is the set of current ISO country codes, built on first use.
var knownCodes = sync.OnceValue(func() map[string]bool {
	codes, _, _ := countryNames()
	return codes
})

type PlaceKind string

// Region is a named set of countries, as stored in the regions table.
type Region struct {
	Name      string
	Countries []string
}

// Place is the answer to a lookup. Country is set for a country, Region and Countries for a region, and
// Region alone for a missing one.
type Place struct {
	Kind      PlaceKind
	Country   string
	Region    string
	Countries []string
}

// Gazetteer resolves place names to countries and regions. It is read-only after Load.
type Gazetteer struct {
	version   string
	codes     map[string]bool             // current ISO country codes
	english   map[string]string           // normalized English name to code
	names     map[string]string           // normalized name in any language to code, or ambiguous
	aliases   map[string]string           // normalized alias to normalized target, or ambiguous
	regions   []Region                    // merged, sorted by name
	regionKey map[string]int              // normalized name to index in regions, or -1 when several regions share it
	rules     map[string][]*regexp.Regexp // compiled patterns by kind
}

// Load reads geo/aliases.yaml, geo/regions.yaml and the location_exclusion, location_remote, location_separator and
// work_mode rules of parsing/rules.yaml from fsys (a settings set's files, or a folder through os.DirFS).
// The files are checked against their schemas first; the region check is not run, so data without LATAM or
// worldwide loads (such a place is then reported as MissingRegion).
func Load(fsys fs.FS) (*Gazetteer, error) {
	v, err := validator()
	if err != nil {
		return nil, fmt.Errorf("geo: schemas: %w", err)
	}
	var aliases map[string]string
	var regions []Region
	var rules []struct{ Kind, Pattern string }
	files := []struct {
		rel string
		out any
	}{{aliasesFile, &aliases}, {regionsFile, &regions}, {rulesFile, &rules}}
	for _, f := range files {
		if err := readFile(fsys, f.rel, v, f.out); err != nil {
			return nil, err
		}
	}
	return build(aliases, regions, rules)
}

// readFile validates one file and decodes its first YAML document into out. Errors never show contents.
func readFile(fsys fs.FS, rel string, v *schema.Validator, out any) error {
	if err := datafile.ValidateFile(fsys, rel, datafile.SchemaByPath[rel], v); err != nil {
		return err
	}
	raw, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return fmt.Errorf("%s: read failed", rel)
	}
	if yaml.Unmarshal(raw, out) != nil { // the error would name keys; ValidateFile already read this file
		return fmt.Errorf("%s: invalid YAML", rel)
	}
	return nil
}

func build(aliases map[string]string, regions []Region, rules []struct{ Kind, Pattern string }) (*Gazetteer, error) {
	g := &Gazetteer{aliases: map[string]string{}, rules: map[string][]*regexp.Regexp{}}
	g.codes, g.english, g.names = countryNames()
	for alias, target := range aliases {
		key, tkey := normalize(alias), normalize(target)
		if old, ok := g.aliases[key]; ok && old != tkey {
			tkey = ambiguous
		}
		g.aliases[key] = tkey
	}
	g.mergeRegions(regions)
	patterns := map[string][]string{} // by kind, for the version
	for _, rule := range rules {
		if !readKinds[rule.Kind] {
			continue
		}
		re, err := regexp.Compile(rule.Pattern)
		if err != nil {
			return nil, errors.New(rulesFile + ": pattern does not compile")
		}
		if wholeWords[rule.Kind] {
			re.Longest() // "o|ou" must give "ou", not "o"
		}
		g.rules[rule.Kind] = append(g.rules[rule.Kind], re)
		patterns[rule.Kind] = append(patterns[rule.Kind], rule.Pattern)
	}
	g.version = fingerprint(aliases, g.regions, patterns)
	return g, nil
}

// mergeRegions merges regions of the same name, sorts them and indexes them by normalized name.
func (g *Gazetteer) mergeRegions(regions []Region) {
	sets := map[string]map[string]bool{}
	for _, r := range regions {
		if sets[r.Name] == nil {
			sets[r.Name] = map[string]bool{}
		}
		for _, c := range r.Countries {
			sets[r.Name][c] = true
		}
	}
	for name, set := range sets {
		g.regions = append(g.regions, Region{Name: name, Countries: sortedKeys(set)})
	}
	sort.Slice(g.regions, func(i, j int) bool { return g.regions[i].Name < g.regions[j].Name })
	g.regionKey = map[string]int{}
	for i, r := range g.regions {
		key := normalize(r.Name)
		if key == "" { // a blank name is not a place; the region stays in Regions()
			continue
		}
		if _, clash := g.regionKey[key]; clash {
			g.regionKey[key] = -1
		} else {
			g.regionKey[key] = i
		}
	}
}

// fingerprint hashes the parsed content (never the file layout) of aliases, regions and the rules it reads, which
// it keys by kind: the same pattern under another kind is another rule.
func fingerprint(aliases map[string]string, regions []Region, patterns map[string][]string) string {
	pairs := make([][2]string, 0, len(aliases))
	for k, v := range aliases {
		pairs = append(pairs, [2]string{k, v})
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i][0] < pairs[j][0] })
	for _, list := range patterns {
		sort.Strings(list)
	}
	out, _ := json.Marshal(map[string]any{
		"code": gazetteerCode, "aliases": pairs, "regions": regions, "rules": patterns,
	})
	sum := sha256.Sum256(out)
	return hex.EncodeToString(sum[:])
}

// Version identifies the gazetteer's content: aliases, regions and the rules of the four kinds it reads (keyed by
// kind), plus the lookup code.
func (g *Gazetteer) Version() string { return g.version }

// Regions returns the merged regions sorted by name. The caller may change the copy.
func (g *Gazetteer) Regions() []Region {
	out := make([]Region, len(g.regions))
	for i, r := range g.regions {
		out[i] = Region{Name: r.Name, Countries: append([]string{}, r.Countries...)}
	}
	return out
}

// Find returns the byte ranges of text where a rule of the given kind (KindExclusion, KindRemote, KindSeparator or
// KindWorkMode) matches, sorted and never overlapping. Where matches overlap the longest wins (the earliest on a
// tie). The rules are read from parsing/rules.yaml by Load; a kind that has none, or is not one of the four, finds
// nothing. Find never changes the case or the accents of text, so the ranges are positions in the text given.
//
// KindWorkMode gives the words for how a job is done ("hybrid", "on-site"), so that the rules can skip "(Hybrid)"
// in "Chile (Hybrid)" as no place. They are the same entries the parser reads, and a range is exactly what the
// pattern matched, with no neighbor check.
//
// For KindRemote and KindSeparator the patterns are plain words ("remot[oa]", "o", "ou") and a match counts only
// as a whole word: neither the character before it nor the one after it may be a Unicode letter, digit or mark.
// So "o" is not found in "São" or "Região", and "remoto" not in "Teleremoto".
//
// For KindExclusion a range is exactly what the pattern matched. RE2 has no lookaround, so a pattern for a short
// word such as "not" takes one neighbor character on each side (a start or end of text, or a character that is
// not a letter, digit or mark), and the range then includes them: in "LATAM, not Brazil" the range is " not ",
// and the text before it is "LATAM," and the text after it is "Brazil". Whoever reads the ranges must expect it.
func (g *Gazetteer) Find(kind, text string) [][2]int {
	var all [][2]int
	for _, re := range g.rules[kind] {
		for _, m := range re.FindAllStringIndex(text, -1) {
			if m[1] > m[0] && (!wholeWords[kind] || bounded(text, m[0], m[1])) {
				all = append(all, [2]int{m[0], m[1]})
			}
		}
	}
	return longestApart(all)
}

// longestApart keeps the longest matches that do not overlap, longest first and the earliest on a tie, and
// returns them in text order.
func longestApart(all [][2]int) [][2]int {
	sort.SliceStable(all, func(i, j int) bool {
		if li, lj := all[i][1]-all[i][0], all[j][1]-all[j][0]; li != lj {
			return li > lj
		}
		return all[i][0] < all[j][0]
	})
	var kept [][2]int
	for _, m := range all {
		if !slices.ContainsFunc(kept, func(k [2]int) bool { return m[0] < k[1] && k[0] < m[1] }) {
			kept = append(kept, m)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i][0] < kept[j][0] })
	return kept
}

// bounded reports whether text[start:end] has no letter, digit or mark right before or right after it.
func bounded(text string, start, end int) bool {
	before, _ := utf8.DecodeLastRuneInString(text[:start])
	after, _ := utf8.DecodeRuneInString(text[end:])
	return !partOfWord(before) && !partOfWord(after)
}

func partOfWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) }

// Lookup resolves free text, ignoring case and accents. Aliases win over region names, and region names over
// country names. A clash, an unknown text and a two-letter code all give Unresolved: a code such as CA is
// only a country in a source's own country field (LookupCode).
func (g *Gazetteer) Lookup(text string) Place {
	key := normalize(text)
	if key == "" { // a blank alias or region name is not a place
		return Place{Kind: Unresolved}
	}
	if target, ok := g.aliases[key]; ok {
		return g.target(target)
	}
	if p, ok := g.region(key); ok {
		return p
	}
	if code, ok := g.names[key]; ok && code != ambiguous {
		return Place{Kind: CountryPlace, Country: code}
	}
	return g.known(key)
}

// LookupCode resolves a country code sent in a source's country field.
func (g *Gazetteer) LookupCode(code string) Place {
	code = strings.TrimSpace(code)
	if !twoLetters.MatchString(code) { // ToUpper would turn "ıd" (dotless i) into Indonesia
		return Place{Kind: Unresolved}
	}
	code = strings.ToUpper(code)
	if g.codes[code] {
		return Place{Kind: CountryPlace, Country: code}
	}
	return Place{Kind: Unresolved}
}

// target resolves what an alias points to: a region or an English country name. It never follows another alias.
func (g *Gazetteer) target(key string) Place {
	if p, ok := g.region(key); ok {
		return p
	}
	if code, ok := g.english[key]; ok && code != ambiguous {
		return Place{Kind: CountryPlace, Country: code}
	}
	return g.known(key)
}

func (g *Gazetteer) region(key string) (Place, bool) {
	i, ok := g.regionKey[key]
	switch {
	case !ok:
		return Place{}, false
	case i < 0:
		return Place{Kind: Unresolved}, true
	}
	r := g.regions[i]
	return Place{Kind: RegionPlace, Region: r.Name, Countries: append([]string{}, r.Countries...)}, true
}

func (g *Gazetteer) known(key string) Place {
	if name, ok := knownRegions[key]; ok {
		return Place{Kind: MissingRegion, Region: name}
	}
	return Place{Kind: Unresolved}
}

// knownCountry says whether code is a current ISO 3166 country, by the same test the gazetteer uses for its
// country names: upper case, two letters, not a withdrawn, merged or reserved code.
func knownCountry(code string) bool { return knownCodes()[code] }

// countryNames lists the current ISO countries, as codes and as names in English, Spanish and Portuguese.
// A code counts only if x/text calls it a country, it is its own canonical form (so not a withdrawn or merged
// code such as DD or UK), it has an English name, and it has a UN M49 number. The last test drops what x/text
// also calls a country but is not one: the groups EZ and UN, and the reserved codes AC, CP, DG, EA, IC and TA.
// XK (Kosovo) has an M49 number and stays.
func countryNames() (codes map[string]bool, english, all map[string]string) {
	codes, english, all = map[string]bool{}, map[string]string{}, map[string]string{}
	namers := []display.Namer{display.English.Regions(), display.Spanish.Regions(), display.Portuguese.Regions()}
	for a := 'A'; a <= 'Z'; a++ {
		for b := 'A'; b <= 'Z'; b++ {
			code := string([]rune{a, b})
			r, err := language.ParseRegion(code)
			if err != nil || !r.IsCountry() || r.Canonicalize() != r || r.M49() == 0 || namers[0].Name(r) == "" {
				continue
			}
			codes[code] = true
			for i, namer := range namers {
				key := normalize(namer.Name(r))
				addName(all, key, code)
				if i == 0 {
					addName(english, key, code)
				}
			}
		}
	}
	return codes, english, all
}

// addName records a name for a code, or marks the name ambiguous when it already stands for another code.
// A name equal to the code itself is skipped, so that two-letter text is never a country.
func addName(names map[string]string, key, code string) {
	if key == "" || key == strings.ToLower(code) {
		return
	}
	if old, ok := names[key]; ok && old != code {
		code = ambiguous
	}
	names[key] = code
}

// normalize lowercases, drops accents and collapses spaces, so that "MÉXICO " and "mexico" are equal.
func normalize(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
