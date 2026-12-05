package geo

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
)

// derived caches the gazetteers With builds, by the base version and the
// settings. A site or a company has the same settings for every job.
var derived sync.Map

// Settings are the choices of one job site or company that reach the places
// logic (mission v0-09, FR-006, FR-008): one value, built by the caller from its
// effective settings, never read by the rules from anywhere else. The zero
// value changes nothing.
//
// Settings choose among behaviors the code has (C-003): words and names are
// matched as plain text, never as patterns.
type Settings struct {
	// RemoteWords and SeparatorWords are the base words, every language
	// together ("remote", "remoto", "or", "o"). When given they replace the
	// words of that kind in the data; when empty the data's stay.
	RemoteWords    []string
	SeparatorWords []string
	// Aliases, Regions and ExclusionWords add to the data's own.
	Aliases        map[string]string
	Regions        map[string][]string
	ExclusionWords []string
	// IgnoreSourceCountryCodes drops the source's own country codes, so places
	// come from the text alone (use_source_country_codes: false).
	IgnoreSourceCountryCodes bool
	// DefaultCountry, RemoteWithoutPlace and RemoteRegion carry the settings of the same names to the rules
	// (US5 #1, #2). RemoteWithoutPlace is used (rules.go, addRemoteWithoutPlace); DefaultCountry is only carried:
	// its rule is the maintainer's, still to be written.
	DefaultCountry     string
	RemoteWithoutPlace string // "", "unknown", "worldwide" or "region"
	RemoteRegion       string // the region RemoteWithoutPlace "region" means
} // string -> *Gazetteer

// With returns g with the settings applied: the words replaced, the aliases,
// regions and exclusion words added. It is safe for concurrent use and gives the
// same gazetteer for the same settings; g itself is not changed. Its version
// differs from g's whenever the settings change a lookup.
func (g *Gazetteer) With(s Settings) *Gazetteer {
	s.IgnoreSourceCountryCodes = false // not a lookup: Decide reads it
	if len(s.RemoteWords)+len(s.SeparatorWords)+len(s.Aliases)+len(s.Regions)+len(s.ExclusionWords) == 0 {
		return g
	}
	key := g.version + "|" + settingsKey(s)
	if cached, ok := derived.Load(key); ok {
		gz, _ := cached.(*Gazetteer) // only *Gazetteer values are ever stored
		return gz
	}
	built, _ := derived.LoadOrStore(key, g.derive(s, key))
	gz, _ := built.(*Gazetteer)
	return gz
}

// settingsKey is a hash of the settings' content (maps in key order).
func settingsKey(s Settings) string {
	doc, _ := json.Marshal(s) // strings and lists: cannot fail; encoding/json sorts map keys
	sum := sha256.Sum256(doc)
	return hex.EncodeToString(sum[:])
}

func (g *Gazetteer) derive(s Settings, key string) *Gazetteer {
	d := *g
	d.version = hashOf(g.version, key)
	d.aliases = maps.Clone(g.aliases)
	for alias, target := range s.Aliases {
		k, tk := normalize(alias), normalize(target)
		if old, ok := d.aliases[k]; ok && old != tk {
			tk = ambiguous
		}
		d.aliases[k] = tk
	}
	regions := append([]Region{}, g.regions...)
	for _, name := range slices.Sorted(maps.Keys(s.Regions)) {
		regions = append(regions, Region{Name: name, Countries: s.Regions[name]})
	}
	d.regions = nil
	d.mergeRegions(regions)
	d.rules = maps.Clone(g.rules)
	if len(s.RemoteWords) > 0 {
		d.rules[KindRemote] = []*regexp.Regexp{wordsPattern(s.RemoteWords, true)}
	}
	if len(s.SeparatorWords) > 0 {
		d.rules[KindSeparator] = []*regexp.Regexp{wordsPattern(s.SeparatorWords, true)}
	}
	for _, w := range s.ExclusionWords {
		if strings.TrimSpace(w) != "" {
			d.rules[KindExclusion] = append(slices.Clone(d.rules[KindExclusion]), exclusionPattern(w))
		}
	}
	return &d
}

// wordsPattern matches any of the words as plain text, ignoring case, the
// longest first ("o" must not cut "ou"); the caller checks the neighbors (Find).
func wordsPattern(words []string, longest bool) *regexp.Regexp {
	quoted := make([]string, 0, len(words))
	for _, w := range words {
		if w = strings.TrimSpace(w); w != "" {
			quoted = append(quoted, regexp.QuoteMeta(w))
		}
	}
	sort.Slice(quoted, func(i, j int) bool { return len(quoted[i]) > len(quoted[j]) })
	re := regexp.MustCompile("(?i)(?:" + strings.Join(quoted, "|") + ")") // quoted text always compiles
	if longest {
		re.Longest()
	}
	return re
}

// exclusionPattern is one exclusion word, taking one neighbor character on each
// side as the data's own exclusion patterns do (see Find).
func exclusionPattern(word string) *regexp.Regexp {
	const edge = `(?:^|[^\p{L}\p{N}\p{M}])`
	const end = `(?:$|[^\p{L}\p{N}\p{M}])`
	return regexp.MustCompile("(?i)" + edge + regexp.QuoteMeta(strings.TrimSpace(word)) + end)
}

func hashOf(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}
