package datafile

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/schemas"
)

const (
	rulesFile   = "parsing/rules.yaml"
	regionsFile = "geo/regions.yaml"
	latamRegion = "LATAM"
	worldRegion = "worldwide"

	maxMessages = 20 // errors shown per file, then "and N more"
	maxNameLen  = 40 // characters of a schema field name shown

	maxTypoDistance = 2 // edits between an unknown key and a field name for a suggestion

	// Settings files are private too (admin emails, alias and region names). Their
	// messages carry a path, in which every map key that is not a schema field
	// name is replaced by redactedKey.
	settingsDir      = "settings/"
	settingsSchemas  = "data/settings"
	redactedKey      = "<key>"
	unexpectedPrefix = "unexpected field(s)"
	unexpectedRule   = "unexpected field(s) not allowed: "
)

// privateFiles are the files whose error messages never show what the file
// contains. The curated rules, red flags, aliases and regions may be private
// data, and these messages end up in CI logs. A message gives the file, the
// entry number (list files only) and a fixed description. The one exception is a
// missing required field, named because its name comes from the schema.
//
// So no error from the regexp, schema or YAML libraries is ever wrapped: they
// print patterns, field names and keys.
var privateFiles = map[string]bool{
	"parsing/rules.yaml":     true,
	"parsing/red_flags.yaml": true,
	"geo/aliases.yaml":       true,
	"geo/regions.yaml":       true,
	"taxonomy/skills.yaml":   true,
}

// schemaFieldNames are the property names the settings schemas declare, read
// from the schemas themselves so that no list lives in code.
var schemaFieldNames = sync.OnceValue(func() map[string]bool {
	names := map[string]bool{}
	_ = fs.WalkDir(schemas.FS, settingsSchemas, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil //nolint:nilerr // a schema that cannot be read adds no names; every key is then redacted
		}
		raw, _ := schemas.FS.ReadFile(p)
		var doc any
		if json.Unmarshal(raw, &doc) == nil {
			collectProperties(doc, names)
		}
		return nil
	})
	return names
})

// knownOutputs lists the outputs a rule kind allows. A kind that is not here
// has its pattern compiled and nothing more.
var knownOutputs = map[string][]string{
	"work_mode": {"remote", "hybrid", "onsite"},
}

// kindFields are the optional rule fields that belong to one kind only; every
// other kind refuses them (schemas/data/parsing/rules.json).
var kindFields = map[string][]string{
	"level":          {"language"},
	"required":       {"language"},
	"min_utc_offset": {"tz_window"},
	"max_utc_offset": {"tz_window"},
}

// message is one error and the entry it is about, 0 for none. Messages are
// sorted by entry, then by text, so that the capped list is the same on every run.
type message struct {
	entry int
	text  string
}

// isPrivate says whether rel's messages must never show its contents.
func isPrivate(rel string) bool { return privateFiles[rel] || isSettings(rel) }

func isSettings(rel string) bool { return strings.HasPrefix(rel, settingsDir) }

// collectProperties adds the keys of every "properties" object in a schema.
func collectProperties(node any, names map[string]bool) {
	switch n := node.(type) {
	case map[string]any:
		if props, ok := n["properties"].(map[string]any); ok {
			for name := range props {
				names[name] = true
			}
		}
		for _, child := range n {
			collectProperties(child, names)
		}
	case []any:
		for _, child := range n {
			collectProperties(child, names)
		}
	}
}

// validatePrivate validates one private file; see privateFiles.
func validatePrivate(raw []byte, rel, name string, v *schema.Validator, regionCheck bool) error {
	var value any
	if err := yaml.Unmarshal(raw, &value); err != nil {
		return fmt.Errorf("%s: invalid YAML", rel) // never the parser's message: it names keys and lines
	}
	payload, err := toPayload(value)
	if err != nil {
		return capped(rel, jsonErrors(rel, value))
	}
	if err := v.Validate(name, payload); err != nil {
		return capped(rel, schemaErrors(rel, payload, err))
	}
	return capped(rel, semanticErrors(rel, payload, regionCheck))
}

// capped joins the messages of one file, keeping the first maxMessages and
// counting the rest, so that a file full of mistakes cannot flood a CI log.
func capped(rel string, errs []error) error {
	if len(errs) > maxMessages {
		more := fmt.Errorf("%s: and %d more", rel, len(errs)-maxMessages)
		errs = append(errs[:maxMessages:maxMessages], more)
	}
	return errors.Join(errs...)
}

// jsonErrors points at each entry holding a value that JSON cannot carry, such
// as .nan or a null key. It never wraps the conversion error, which prints the
// value. A file with no entry to point at (a map, or one scalar) gets one
// message for the file.
func jsonErrors(rel string, value any) []error {
	var errs []error
	entries, _ := value.([]any)
	for i, entry := range entries {
		if _, err := toPayload(entry); err != nil {
			errs = append(errs, fmt.Errorf("%s: entry %d: contains a value that cannot be converted to JSON", rel, i+1))
		}
	}
	if len(errs) == 0 {
		return []error{fmt.Errorf("%s: contains values that cannot be converted to JSON", rel)}
	}
	return errs
}

// schemaErrors turns each failed rule into one message: the entry number and
// field for a list file, the file alone for a map file (alias names are the
// file's own data). Messages are sorted and a repeated one is shown once.
func schemaErrors(rel string, payload any, err error) []error {
	var verr *schema.ValidationError
	if !errors.As(err, &verr) {
		return []error{fmt.Errorf("%s: does not match its schema", rel)}
	}
	_, isList := payload.([]any)
	msgs := make([]message, 0, len(verr.Fields))
	for _, f := range verr.Fields {
		rule := f.Rule
		if strings.HasPrefix(rule, unexpectedPrefix) { // names the unknown fields
			rule = unexpectedMessage(rule, isSettings(rel))
		}
		if rel == rulesFile && strings.HasPrefix(rule, "failed rule:") {
			rule = foreignFieldMessage(payload, f.Pointer, rule)
		}
		var m message
		if f.Pointer != "/" {
			tokens := strings.Split(strings.TrimPrefix(f.Pointer, "/"), "/")
			switch {
			case isSettings(rel):
				m.entry, m.text = settingsPrefix(payload, tokens)
			case isList:
				m.entry, m.text = entryPrefix(tokens)
			}
		}
		m.text = rel + ": " + m.text + rule
		msgs = append(msgs, m)
	}
	slices.SortFunc(msgs, func(a, b message) int {
		return cmp.Or(cmp.Compare(a.entry, b.entry), cmp.Compare(a.text, b.text))
	})
	msgs = slices.Compact(msgs)
	errs := make([]error, len(msgs))
	for i, m := range msgs {
		errs[i] = errors.New(m.text)
	}
	return errs
}

// unexpectedMessage is the rule for unknown fields: fixed text for the old
// private files. For settings files an unknown key is never printed (a
// mis-indented map entry is private data); a key within maxTypoDistance edits of
// a declared field name only gets that field's name as a suggestion.
func unexpectedMessage(rule string, named bool) string {
	if !named {
		return "unexpected field not allowed"
	}
	fields := strings.Split(strings.TrimPrefix(rule, unexpectedRule), ", ")
	for i, f := range fields {
		fields[i] = redactedKey + ": unknown field"
		if s := nearestField(f); s != "" {
			fields[i] += " (did you mean '" + s + "'?)"
		}
	}
	return strings.Join(fields, "; ")
}

// nearestField is the declared field name closest to key, "" when none is
// within maxTypoDistance edits. Ties go to the alphabetically first name.
func nearestField(key string) string {
	if len(key) > maxNameLen+maxTypoDistance { // too long to be near any field name
		return ""
	}
	names := slices.Sorted(maps.Keys(schemaFieldNames()))
	best, bestDist := "", maxTypoDistance+1
	for _, n := range names {
		if d := editDistance(key, n); d < bestDist {
			best, bestDist = n, d
		}
	}
	return best
}

// editDistance is the Levenshtein distance between a and b.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// settingsPrefix gives the entry number (0 for a map file) and the dotted path
// of a pointer into a settings file, with map keys redacted.
func settingsPrefix(payload any, tokens []string) (int, string) {
	entry := 0
	if list, ok := payload.([]any); ok {
		idx, err := strconv.Atoi(tokens[0])
		if err != nil || idx < 0 || idx >= len(list) {
			return 0, redactedKey + ": "
		}
		entry, payload, tokens = idx+1, list[idx], tokens[1:]
	}
	text := ""
	if entry > 0 {
		text = fmt.Sprintf("entry %d: ", entry)
	}
	if len(tokens) > 0 {
		text += strings.Join(redactPath(payload, tokens), ".") + ": "
	}
	return entry, text
}

// redactPath follows tokens through node, which tells an array index (kept)
// from a map key (kept only when it is a schema field name).
func redactPath(node any, tokens []string) []string {
	names := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		switch n := node.(type) {
		case []any:
			idx, err := strconv.Atoi(tok)
			if err != nil || idx < 0 || idx >= len(n) {
				return append(names, redactedKey)
			}
			node = n[idx]
			names = append(names, tok)
		case map[string]any:
			key := strings.ReplaceAll(strings.ReplaceAll(tok, "~1", "/"), "~0", "~")
			node = n[key]
			names = append(names, redactedKey)
			if schemaFieldNames()[key] {
				names[len(names)-1] = key
			}
		default:
			return append(names, redactedKey)
		}
	}
	return names
}

// entryPrefix gives the entry number and "entry N: field: " for a pointer into
// a list. The pointer of a list file starts with an index, and the field names
// after it come from the schema; each is length-capped.
func entryPrefix(tokens []string) (int, string) {
	n, _ := strconv.Atoi(tokens[0])
	prefix := fmt.Sprintf("entry %d: ", n+1)
	if len(tokens) > 1 {
		names := make([]string, len(tokens)-1)
		for i, tok := range tokens[1:] {
			names[i] = shorten(tok)
		}
		prefix += strings.Join(names, ".") + ": "
	}
	return n + 1, prefix
}

// shorten cuts a name to maxNameLen characters.
func shorten(name string) string {
	runes := []rune(name)
	if len(runes) <= maxNameLen {
		return name
	}
	return string(runes[:maxNameLen]) + "..."
}

// semanticErrors are the checks a schema cannot express. The payload has
// already passed its schema, so its shape is known.
func semanticErrors(rel string, payload any, regionCheck bool) []error {
	switch {
	case rel == rulesFile:
		return ruleErrors(rel, payload)
	case rel == regionsFile && regionCheck:
		return regionErrors(rel, payload)
	}
	return nil
}

// ruleErrors compiles every pattern and checks the outputs of known kinds.
func ruleErrors(rel string, payload any) []error {
	var errs []error
	entries, _ := payload.([]any)
	for i, item := range entries {
		entry, _ := item.(map[string]any)
		pattern, _ := entry["pattern"].(string)
		kind, _ := entry["kind"].(string)
		output, _ := entry["output"].(string)
		if _, err := regexp.Compile(pattern); err != nil {
			errs = append(errs, fmt.Errorf("%s: entry %d: pattern does not compile", rel, i+1))
		}
		if allowed, ok := knownOutputs[kind]; ok && !slices.Contains(allowed, output) {
			errs = append(errs, fmt.Errorf("%s: entry %d: a %s rule's output must be one of: %s",
				rel, i+1, kind, strings.Join(allowed, ", ")))
		}
	}
	return errs
}

// regionCountries maps each region name to its set of country codes. The
// payload has already passed its schema, so its shape is known.
func regionCountries(payload any) map[string]map[string]bool {
	countries := map[string]map[string]bool{}
	entries, _ := payload.([]any)
	for _, item := range entries {
		entry, _ := item.(map[string]any)
		name, _ := entry["name"].(string)
		if countries[name] == nil {
			countries[name] = map[string]bool{}
		}
		list, _ := entry["countries"].([]any)
		for _, c := range list {
			code, _ := c.(string)
			countries[name][code] = true
		}
	}
	return countries
}

// regionErrors requires the LATAM and worldwide regions, and every LATAM
// country in worldwide. Country codes are safe to name: the schema limits them
// to two capital letters.
func regionErrors(rel string, payload any) []error {
	countries := regionCountries(payload)
	var errs []error
	for _, name := range []string{latamRegion, worldRegion} {
		if countries[name] == nil {
			errs = append(errs, fmt.Errorf("%s: missing region %q; add a region with that name", rel, name))
		}
	}
	if len(errs) > 0 {
		return errs
	}
	var missing []string
	for code := range countries[latamRegion] {
		if !countries[worldRegion][code] {
			missing = append(missing, code)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	sort.Strings(missing)
	return []error{fmt.Errorf("%s: region %q lacks LATAM countries; add to its countries: %s",
		rel, worldRegion, strings.Join(missing, ", "))}
}

// foreignFieldMessage names the field a rule entry carries that its kind does
// not allow. Only field and kind names are printed, never a pattern or output.
func foreignFieldMessage(payload any, pointer, fallback string) string {
	list, _ := payload.([]any)
	tokens := strings.Split(strings.TrimPrefix(pointer, "/"), "/")
	i, err := strconv.Atoi(tokens[0])
	if err != nil || i < 0 || i >= len(list) {
		return fallback
	}
	entry, _ := list[i].(map[string]any)
	kind, _ := entry["kind"].(string)
	for _, field := range slices.Sorted(maps.Keys(kindFields)) {
		if _, has := entry[field]; has && !slices.Contains(kindFields[field], kind) {
			return fmt.Sprintf("field %s is not allowed for kind %s", field, shorten(kind))
		}
	}
	return fallback
}
