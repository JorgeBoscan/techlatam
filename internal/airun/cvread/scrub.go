package cvread

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const minPhoneDigits = 8

// The scrubber is deterministic and runs on everything the model returns before it is validated or stored (FR-007).
// It removes what must never be kept: contact details, ID numbers, the person's own name and the sensitive attributes
// the guardrails forbid. It errs on the side of removing too much; a lost word costs less than a stored detail.
// ponytail: regexes, not NER. A detail written in a form none of these match survives; the prompt asks the model to
// leave them out first, and a missed form is added here with a test.
var removals = []*regexp.Regexp{
	regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9\-]+(\.[a-z0-9\-]+)+`),                        // email
	regexp.MustCompile(`(?i)\b(?:https?://|www\.)\S+`),                                           // URL
	regexp.MustCompile(`(?i)\b[a-z0-9\-]+(?:\.[a-z0-9\-]+)*\.(?:com|org|dev|me|app)\b(?:/\S*)?`), // bare domain
	// An ID label and its value: "DNI 45678912".
	regexp.MustCompile(`(?i)\b(?:dni|cpf|rut|curp|cuil|cuit|passport|pasaporte|c[eé]dula|date of birth|dob|` +
		`born on|fecha de nacimiento|data de nascimento)\b[\s:#.ºo\-]*[^\s,;]*`),
	// A sensitive attribute label with a colon and its value: "Marital status: married".
	regexp.MustCompile(`(?i)\b(?:marital status|estado civil|nationality|nacionalidad|nacionalidade|gender|g[eé]nero|` +
		`sexo|religi(?:on|[oó]n|[aã]o)|health|salud|sa[uú]de|photo|foto|disability|discapacidad)\s*:\s*[^\s,;]*`),
	regexp.MustCompile(`(?i)\b(?:photo|foto)\s+(?:attached|adjunta|anexada)\b`),
	regexp.MustCompile(`\b\d{1,2}\.?\d{3}\.?\d{3}-[\dkK]\b`),         // RUT
	regexp.MustCompile(`\b\d{3}\.?\d{3}\.?\d{3}-?\d{2}\b`),           // CPF
	regexp.MustCompile(`(?i)\b[a-z]{4}\d{6}[hm][a-z]{5}[a-z\d]\d\b`), // CURP
	regexp.MustCompile(`\b\d{2}\.?\d{3}\.?\d{3}\b`),                  // DNI, 8 digits
	regexp.MustCompile(
		`\b\d{1,2}[/.\-]\d{1,2}[/.\-](?:19|20)\d{2}\b`,
	), // a full date (birth date)
	regexp.MustCompile(`(?i)\b\d{1,2}\s*(?:years?[\s\-]old|a[nñ]os(?:\s+de\s+edad)?|anos)\b`), // age
	regexp.MustCompile(`(?i)\b(?:married|divorced|widowed|casad[oa]|solter[oa]|divorciad[oa]|viud[oa])\b`),
}

// phone matches a run of digits and separators; only runs with enough digits to be a number are removed.
var phone = regexp.MustCompile(`\+?\(?\d[\d\s().\-]{6,}\d`)

// cvTag is a <cv> or </cv> tag in a CV's text: the prompt's own delimiters, which the text must not hold.
var cvTag = regexp.MustCompile(`(?i)<\s*/?\s*cv\s*>`)

// word is a run of letters; the name tokens are matched against whole words, accents included.
var word = regexp.MustCompile(`[\p{L}']+`)

var yearRange = regexp.MustCompile(`^[\s(]*(?:19|20)\d{2}\s*[-–]\s*(?:19|20)\d{2}[\s)]*$`)

// scrubText removes the contact details, ID numbers, sensitive attributes and name tokens from one string.
func scrubText(s string, names []string) string {
	for _, re := range removals {
		s = re.ReplaceAllString(s, " ")
	}

	s = phone.ReplaceAllStringFunc(s, func(m string) string {
		if countDigits(m) < minPhoneDigits || yearRange.MatchString(m) {
			return m
		}

		return " "
	})

	if len(names) > 0 {
		s = word.ReplaceAllStringFunc(s, func(w string) string {
			if slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, w) }) {
				return " "
			}

			return w
		})
	}

	return strings.Join(strings.Fields(s), " ")
}

func countDigits(s string) int {
	n := 0

	for _, r := range s {
		if unicode.IsDigit(r) {
			n++
		}
	}

	return n
}

// nameTokens splits the contact name into the words to remove: those of at least two letters.
func nameTokens(name string) []string {
	var out []string

	for _, t := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' }) {
		if utf8.RuneCountInString(t) >= 2 {
			out = append(out, t)
		}
	}

	return out
}

// scrubJSON scrubs every string value of a JSON document (keys and numbers stay), dropping strings that end up empty
// from lists. contactName is the name the same call returned; its tokens are removed everywhere, except that a value
// under a key in tags (skill and domain names) that is nothing but one of them stays: a person named Ruby still has
// the skill Ruby.
func scrubJSON(raw []byte, contactName string, tags ...string) ([]byte, error) {
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return nil, err
	}

	return json.Marshal(walk(tree, nameTokens(contactName), tags, false))
}

// scrubValue scrubs one string; a lone word of a tag field is not taken for the person's name.
func scrubValue(s string, names []string, tag bool) string {
	out := scrubText(s, names)
	if out == "" && tag && len(strings.Fields(s)) == 1 {
		return scrubText(s, nil)
	}

	return out
}

func walk(v any, names, tags []string, tag bool) any {
	switch t := v.(type) {
	case string:
		return scrubValue(t, names, tag)
	case []any:
		out := make([]any, 0, len(t))

		for _, e := range t {
			if s, ok := e.(string); ok && scrubValue(s, names, tag) == "" {
				continue
			}

			out = append(out, walk(e, names, tags, tag))
		}

		return out
	case map[string]any:
		for k, e := range t {
			t[k] = walk(e, names, tags, tag || slices.Contains(tags, k))
		}

		return t
	default:
		return v
	}
}
