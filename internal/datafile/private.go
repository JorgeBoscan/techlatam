package datafile

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const (
	rulesFile   = "parsing/rules.yaml"
	regionsFile = "geo/regions.yaml"
	latamRegion = "LATAM"
	worldRegion = "worldwide"

	maxMessages = 20 // errors shown per file, then "and N more"
	maxNameLen  = 40 // characters of a schema field name shown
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
}

// knownOutputs lists the outputs a rule kind allows. A kind that is not here
// has its pattern compiled and nothing more.
var knownOutputs = map[string][]string{
	"work_mode": {"remote", "hybrid", "onsite"},
}

// message is one error and the entry it is about, 0 for none. Messages are
// sorted by entry, then by text, so that the capped list is the same on every run.
type message struct {
	entry int
	text  string
}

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
		if strings.HasPrefix(rule, "unexpected field(s)") { // names the unknown fields
			rule = "unexpected field not allowed"
		}
		var m message
		if isList && f.Pointer != "/" {
			m.entry, m.text = entryPrefix(strings.Split(strings.TrimPrefix(f.Pointer, "/"), "/"))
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
