package match

import (
	"slices"
	"strings"
	"unicode"
)

// text is a job's title and summary as words. They are searched one at a
// time, so a phrase never matches across the end of the title.
type text struct{ title, summary []string }

// tokens lower-cases s and splits it into words. "+", "#" and "." stay inside
// a word, so "C++", "C#" and "Node.js" survive; dots at the edges are dropped
// ("go." is "go"). Tokens with no letter or digit are dropped.
func tokens(s string) []string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '+' && r != '#' && r != '.'
	})
	out := words[:0]

	for _, w := range words {
		w = strings.Trim(w, ".")
		if strings.IndexFunc(w, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0 {
			out = append(out, w)
		}
	}

	return out
}

// hasSequence reports whether needle appears as consecutive words in hay.
func hasSequence(hay, needle []string) bool {
	if len(needle) == 0 {
		return false
	}

	for i := 0; i+len(needle) <= len(hay); i++ {
		if slices.Equal(hay[i:i+len(needle)], needle) {
			return true
		}
	}

	return false
}

func newText(title, summary string) text { return text{tokens(title), tokens(summary)} }

// contains reports whether term, as whole words, appears in the title or the
// summary. An empty term never matches.
func (t text) contains(term string) bool {
	needle := tokens(term)

	return hasSequence(t.title, needle) || hasSequence(t.summary, needle)
}

// ContainsAll reports whether every word of query appears as a whole word in
// the title or the summary. An empty query matches nothing.
func ContainsAll(title, summary, query string) bool {
	words := tokens(query)
	if len(words) == 0 {
		return false
	}

	txt := newText(title, summary)

	return !slices.ContainsFunc(words, func(w string) bool { return !txt.contains(w) })
}
