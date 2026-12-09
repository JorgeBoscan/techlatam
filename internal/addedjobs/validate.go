package addedjobs

import (
	"net"
	"net/url"
	"slices"
	"strings"
	"unicode"
)

// Field limits, in characters (the contract's maxLength, api/openapi.yaml AddJobRequest). A longer value is refused,
// never cut.
const (
	maxURLRunes   = 2000 // the stored source's limit (schemas/source.v1.json)
	maxShortRunes = 200  // company, title, location, salary
	maxNotesRunes = 2000
)

// internalSuffixes are names that cannot be public sites. The check is by name only: resolving a name would be a
// request to a host the user chose.
var internalSuffixes = []string{".localhost", ".local", ".internal", ".lan", ".home.arpa"}

// validate cleans every field and checks the link by its shape alone: it never resolves a name or opens a
// connection. It returns the cleaned input and the link's site domain. The first problem found, in field order,
// is an *InvalidError naming the field and the reason, never the value.
func validate(in Input) (Input, string, error) {
	out := Input{
		URL: clean(in.URL), Company: clean(in.Company), Title: clean(in.Title),
		Location: clean(in.Location), Salary: clean(in.Salary), Notes: clean(in.Notes),
	}

	for _, f := range []struct {
		name, value string
		max         int
		required    bool
	}{
		{"url", out.URL, maxURLRunes, true}, {"company", out.Company, maxShortRunes, true},
		{"title", out.Title, maxShortRunes, true}, {"location", out.Location, maxShortRunes, false},
		{"salary", out.Salary, maxShortRunes, false}, {"notes", out.Notes, maxNotesRunes, false},
	} {
		if f.required && f.value == "" {
			return Input{}, "", &InvalidError{Field: f.name, Code: CodeRequired}
		}

		if len([]rune(f.value)) > f.max {
			return Input{}, "", &InvalidError{Field: f.name, Code: CodeTooLong}
		}

		if f.name == "url" {
			// the link's shape is checked right after its length, so a bad link is reported before later fields
			if _, ok := siteDomain(f.value); !ok {
				return Input{}, "", &InvalidError{Field: f.name, Code: CodeInvalidURL}
			}
		}
	}

	domain, _ := siteDomain(out.URL)

	return out, domain, nil
}

// clean removes control characters and trims. Line breaks and tabs become spaces, so words around them stay apart.
func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}

		return r
	}, s))
}

// siteDomain returns the link's host without a leading "www.", lowercase and without a trailing dot, when the link
// is an https address with a public-looking name: no credentials, no port but 443, no IP address, no single-label or
// internal name.
func siteDomain(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" {
		return "", false
	}

	if p := u.Port(); p != "" && p != "443" {
		return "", false
	}

	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if !publicName(host) {
		return "", false
	}

	return strings.TrimPrefix(host, "www."), true
}

// publicName says whether host looks like a public DNS name: at least two labels, none empty, no space, not an IP
// address (net.ParseIP only reads the text, and only full dotted quads: 127.1, 0x7f.0.0.1 and 2130706433 are also
// refused, by their all-digit last label or a label starting with 0x), not localhost and not under an internal suffix.
func publicName(host string) bool {
	if host == "" || !strings.Contains(host, ".") || net.ParseIP(host) != nil || host == "localhost" {
		return false
	}

	if slices.ContainsFunc(internalSuffixes, func(suffix string) bool { return strings.HasSuffix(host, suffix) }) {
		return false
	}

	labels := strings.Split(host, ".")

	last := labels[len(labels)-1]

	// No real top-level domain is all digits, so such a host is a short IPv4 spelling (127.1); a label starting with
	// "0x" is a hexadecimal one.
	return !slices.ContainsFunc(labels, badLabel) && strings.Trim(last, "0123456789") != "" &&
		!slices.ContainsFunc(labels, func(label string) bool { return strings.HasPrefix(label, "0x") })
}

// badLabel is an empty label, or one with a space or control character.
func badLabel(label string) bool {
	return label == "" ||
		strings.ContainsFunc(label, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}
