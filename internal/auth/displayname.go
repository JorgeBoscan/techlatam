package auth

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxDisplayNameRunes is the longest display name the service passes on.
const maxDisplayNameRunes = 100

// CleanDisplayName makes a sign-in name safe to show as plain text: invalid UTF-8, control characters and invisible
// format characters (bidi overrides and isolates, zero-width, byte-order mark) are dropped, every other blank
// becomes one space, runs of spaces collapse, and the result is trimmed and cut to 100 characters. An empty result
// means the person has no usable name.
func CleanDisplayName(s string) string {
	var b strings.Builder

	for _, r := range strings.ToValidUTF8(s, "") {
		switch {
		case unicode.In(r, unicode.Cc, unicode.Cf) && !unicode.IsSpace(r):
			continue // tab, newline and NEL are Cc but count as blanks below
		case unicode.IsSpace(r):
			r = ' '
		}

		b.WriteRune(r)
	}

	out := strings.Join(strings.Fields(b.String()), " ")
	if utf8.RuneCountInString(out) > maxDisplayNameRunes {
		out = string([]rune(out)[:maxDisplayNameRunes])
	}

	return strings.TrimSpace(out)
}
