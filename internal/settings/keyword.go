package settings

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// fold lower-cases s, drops accents and collapses runs of white space.
func fold(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC) // stateful: one per call
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s // cannot happen for these transformers; compare unfolded rather than fail
	}
	return strings.Join(strings.Fields(strings.ToLower(out)), " ")
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// KeywordMatches says whether keyword is in text as a whole word (or several),
// ignoring case, accents and extra white space: "intern" is not in
// "International". A keyword edge that is punctuation needs no boundary on that
// side (maintainer, 2026-12-05): ".net" matches "ASP.NET" but not ".network",
// and "c++" matches "C++ developer" but not "abc++". A blank keyword never
// matches.
func KeywordMatches(keyword, text string) bool {
	return wordIn(fold(keyword), fold(text))
}

// wordIn is KeywordMatches on text already folded.
func wordIn(kw, text string) bool {
	if kw == "" {
		return false
	}
	first, _ := utf8.DecodeRuneInString(kw)
	last, _ := utf8.DecodeLastRuneInString(kw)
	for from := 0; from < len(text); {
		i := strings.Index(text[from:], kw)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(kw)
		if boundary(text[:i], first, utf8.DecodeLastRuneInString) &&
			boundary(text[end:], last, utf8.DecodeRuneInString) {
			return true
		}
		from = i + 1
	}
	return false
}

// boundary is true when the rune next to the keyword (edge is its rune on that
// side) is not a word rune, or the keyword's own edge is not one.
func boundary(rest string, edge rune, decode func(string) (rune, int)) bool {
	if rest == "" || !isWordRune(edge) {
		return true
	}
	r, _ := decode(rest)
	return !isWordRune(r)
}
