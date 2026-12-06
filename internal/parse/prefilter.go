package parse

import (
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxMust caps the checks per pattern: the longest ones filter best.
const maxMust = 8

// maxAlternatives caps the literals of one condition: past it the checks cost
// more than they save.
const maxAlternatives = 32

// pattern is a compiled expression plus a cheap test that rules out most texts
// before the regexp runs. Go's regexp has no literal-prefix search for
// case-insensitive patterns, so 200 phrases over a 20 KB text cost about 25 ms
// without it.
//
// must lists conditions that every match satisfies. Each condition is a set of
// case-folded literals, and a match contains at least one of them. A text that
// breaks any condition cannot match, so the regexp is skipped; a text that
// meets them all is still checked by the regexp, so results never change. A
// pattern with no required literal always runs the regexp.
//
// A text that passes the test is usually a long one that contains the words (real postings do), and the regexp
// over 20 KB is what costs. So when a match cannot run on for ever (reach), the regexp runs only on windows around
// each place the first condition's literals occur, and finds exactly the matches of the whole text (windows.go).
type pattern struct {
	hidden
	re    *regexp.Regexp
	must  [][]string
	reach reach
}

// haystack is a string and its case-folded copy, made once per job and field. aligned is true when every rune
// folded to as many bytes as it had, so an offset in folded is the same offset in raw.
type haystack struct {
	hidden
	raw, folded string
	aligned     bool
}

func newHaystack(s string) haystack {
	folded, aligned := foldAligned(s)
	return haystack{raw: s, folded: folded, aligned: aligned}
}

func newPattern(expr string) (pattern, error) {
	re, err := regexp.Compile(expr)
	if err != nil {
		return pattern{}, err
	}
	return pattern{re: re, must: requiredLiterals(expr), reach: reachOf(expr)}, nil
}

// newFlagPattern compiles a red-flag phrase ignoring case. A phrase that is
// not a valid pattern, such as "(US only", is matched as plain text instead.
// An invalid UTF-8 byte in the phrase stands for U+FFFD, which is how the
// regexp reads the same byte in a text.
func newFlagPattern(phrase string) (pattern, error) {
	if p, err := newPattern("(?i)" + phrase); err == nil {
		return p, nil
	}
	valid := strings.Map(func(r rune) rune { return r }, phrase) // each invalid byte becomes U+FFFD
	return newPattern("(?i)" + regexp.QuoteMeta(valid))
}

// mayMatch is false only when the text cannot match.
func (p pattern) mayMatch(t haystack) bool {
	for _, set := range p.must {
		if !slices.ContainsFunc(set, func(lit string) bool { return strings.Contains(t.folded, lit) }) {
			return false
		}
	}
	return true
}

func (p pattern) matches(t haystack) bool {
	return p.index(t) >= 0
}

// fold maps every rune to the smallest member of its case-folding orbit, the
// same equivalence Go's (?i) uses (unicode.SimpleFold), so that a literal and
// the text it matches fold to the same string. That includes long s, the
// Kelvin sign and their ASCII forms. An invalid byte becomes U+FFFD, which is
// how the regexp reads it.
func fold(s string) string {
	folded, _ := foldAligned(s)
	return folded
}

// foldAligned is fold, and whether every rune kept its length in bytes (an invalid byte does not: it becomes
// U+FFFD).
func foldAligned(s string) (string, bool) {
	var b strings.Builder
	b.Grow(len(s))
	aligned := true
	for i, r := range s {
		switch {
		case 'a' <= r && r <= 'z':
			b.WriteRune(r - 'a' + 'A') // the smallest of its orbit: upper case
		case r < utf8.RuneSelf:
			b.WriteRune(r)
		default:
			f := foldRune(r)
			b.WriteRune(f)
			if _, size := utf8.DecodeRuneInString(s[i:]); utf8.RuneLen(f) != size {
				aligned = false // an invalid byte is 1 byte and becomes U+FFFD, 3
			}
		}
	}
	return b.String(), aligned
}

func foldRune(r rune) rune {
	least := r
	for m := unicode.SimpleFold(r); m != r; m = unicode.SimpleFold(m) {
		least = min(least, m)
	}
	return least
}

// requiredLiterals reads the expression's syntax tree and returns conditions
// every match must meet. It returns nothing for an expression it cannot read.
func requiredLiterals(expr string) [][]string {
	tree, err := syntax.Parse(expr, syntax.Perl)
	if err != nil {
		return nil
	}
	must := required(tree)
	slices.SortStableFunc(must, func(a, b []string) int { return shortest(b) - shortest(a) })
	if len(must) > maxMust {
		must = must[:maxMust]
	}
	return must
}

// shortest is the length of the shortest literal of a condition: how much it
// filters.
func shortest(set []string) int {
	n := -1
	for _, lit := range set {
		if n < 0 || len(lit) < n {
			n = len(lit)
		}
	}
	return n
}

// required returns the conditions a match of re must meet. Anything that may
// match without text (star, option, empty branch, class, wildcard) adds none.
func required(re *syntax.Regexp) [][]string {
	switch re.Op {
	case syntax.OpLiteral:
		return [][]string{{fold(string(re.Rune))}}
	case syntax.OpCapture, syntax.OpPlus:
		return required(re.Sub[0])
	case syntax.OpRepeat:
		if re.Min >= 1 {
			return required(re.Sub[0])
		}
	case syntax.OpConcat:
		var all [][]string
		for _, sub := range re.Sub {
			all = append(all, required(sub)...)
		}
		return all
	case syntax.OpAlternate:
		return alternative(re.Sub)
	}
	return nil
}

// alternative needs the best condition of each branch: a match took one branch,
// so it contains one literal of that branch's condition.
func alternative(branches []*syntax.Regexp) [][]string {
	var set []string
	for _, b := range branches {
		conds := required(b)
		if len(conds) == 0 {
			return nil
		}
		best := slices.MaxFunc(conds, func(a, c []string) int { return shortest(a) - shortest(c) })
		set = append(set, best...)
	}
	if len(set) > maxAlternatives {
		return nil
	}
	return [][]string{set}
}
