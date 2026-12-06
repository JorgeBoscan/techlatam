package parse

import (
	"regexp/syntax"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// minWindowed is the shortest text worth matching in windows: below it one regexp run costs less.
const minWindowed = 1024

// reach is how far a match can run from one of its literals. bounded is the most runes it takes outside its
// unbounded repeats (each rune of a pattern takes one rune of the text, whatever its case), and free lists, as lo,
// hi pairs, the runes those repeats can match: a match may hold any number of them. ok is false when a repeat with
// no maximum repeats anything but one character.
type reach struct {
	hidden
	bounded int
	free    []rune
	ok      bool
}

func reachOf(expr string) reach {
	tree, err := syntax.Parse(expr, syntax.Perl)
	if err != nil {
		return reach{}
	}
	r := reach{ok: true}
	r.bounded = r.walk(tree)
	return r
}

// walk is the most runes re takes outside unbounded repeats; it adds what those repeats match to free, and clears
// ok for one it cannot bound. Assertions take no rune.
func (r *reach) walk(re *syntax.Regexp) int {
	switch re.Op {
	case syntax.OpLiteral:
		return len(re.Rune)
	case syntax.OpCharClass, syntax.OpAnyCharNotNL, syntax.OpAnyChar:
		return 1
	case syntax.OpCapture, syntax.OpQuest:
		return r.walk(re.Sub[0])
	case syntax.OpRepeat:
		if re.Max >= 0 {
			return r.walk(re.Sub[0]) * re.Max
		}
		r.addFree(re.Sub[0])
	case syntax.OpStar, syntax.OpPlus:
		r.addFree(re.Sub[0])
	case syntax.OpConcat, syntax.OpAlternate:
		return r.walkAll(re)
	}
	return 0 // an assertion, or an empty or impossible match
}

// walkAll is walk for a sequence (the runes add up) or a choice (the longest branch).
func (r *reach) walkAll(re *syntax.Regexp) int {
	total := 0
	for _, sub := range re.Sub {
		if n := r.walk(sub); re.Op == syntax.OpConcat {
			total += n
		} else {
			total = max(total, n)
		}
	}
	return total
}

func (r *reach) addFree(re *syntax.Regexp) {
	switch {
	case re.Op == syntax.OpCharClass:
		r.free = append(r.free, re.Rune...)
	case re.Op == syntax.OpLiteral && len(re.Rune) == 1:
		c := re.Rune[0]
		r.free = append(r.free, c, c)
		for f := unicode.SimpleFold(c); re.Flags&syntax.FoldCase != 0 && f != c; f = unicode.SimpleFold(f) {
			r.free = append(r.free, f, f)
		}
	default:
		r.ok = false
	}
}

func (r reach) isFree(c rune) bool {
	for i := 0; i+1 < len(r.free); i += 2 {
		if r.free[i] <= c && c <= r.free[i+1] {
			return true
		}
	}
	return false
}

// back walks from offset i towards the start of s as far as a match holding the text at i can reach, and one rune
// further: free runes cost nothing, any other one rune of bounded+1.
func (r reach) back(s string, i int) int {
	budget := r.bounded + 1
	for i > 0 {
		c, size := utf8.DecodeLastRuneInString(s[:i])
		if !r.isFree(c) {
			if budget == 0 {
				break
			}
			budget--
		}
		i -= size
	}
	return i
}

// forward is back towards the end of s.
func (r reach) forward(s string, i int) int {
	budget := r.bounded + 1
	for i < len(s) {
		c, size := utf8.DecodeRuneInString(s[i:])
		if !r.isFree(c) {
			if budget == 0 {
				break
			}
			budget--
		}
		i += size
	}
	return i
}

// windows are the parts of the text a match can be in, sorted and apart; ok is false when the whole text must
// be read.
//
// Each occurrence of one of the first condition's literals gets the window a match holding it can reach, one rune
// more on each side, and overlapping windows merge. A match holds an occurrence and takes at most bounded runes
// besides free ones, so it lies inside that window with a rune to spare on each side: what \b, \B, ^ and $ read
// around it is the same in the window as in the text. A match the regexp finds in a window holds an occurrence too
// (the literals are in the pattern), whose own window reaches as far past it, so it never touches the edge of the
// merged window: it is a match of the text. No match crosses from one window into another, and every match holds a
// literal, so none is empty: in order, window by window, they are the matches of the text.
func (p pattern) windows(t haystack) (ws [][2]int, ok bool) {
	if !p.reach.ok || !t.aligned || len(p.must) == 0 || len(t.raw) < minWindowed {
		return nil, false
	}
	merged, covered := merge(p.around(t))
	if covered > len(t.raw)/2 { // most of the text: one run is cheaper
		return nil, false
	}
	return merged, true
}

// around is one window per occurrence of the first condition's literals, unsorted.
func (p pattern) around(t haystack) [][2]int {
	var ws [][2]int
	for _, lit := range p.must[0] {
		for from := 0; ; {
			i := strings.Index(t.folded[from:], lit)
			if i < 0 {
				break
			}
			at := from + i
			ws = append(ws, [2]int{p.reach.back(t.raw, at), p.reach.forward(t.raw, at+len(lit))})
			from = at + len(lit)
		}
	}
	return ws
}

// merge sorts the windows and joins those that overlap or touch; covered is how many bytes the result spans.
func merge(ws [][2]int) (merged [][2]int, covered int) {
	slices.SortFunc(ws, func(a, b [2]int) int { return a[0] - b[0] })
	merged = ws[:0]
	for _, w := range ws {
		if n := len(merged); n > 0 && w[0] <= merged[n-1][1] {
			covered += max(w[1]-merged[n-1][1], 0)
			merged[n-1][1] = max(merged[n-1][1], w[1])
			continue
		}
		merged = append(merged, w)
		covered += w[1] - w[0]
	}
	return merged, covered
}

// spans are the windows of the text, or the whole text when it has none.
func (p pattern) spans(t haystack) [][2]int {
	if ws, ok := p.windows(t); ok {
		return ws
	}
	return [][2]int{{0, len(t.raw)}}
}

// index is where the leftmost match of the text starts, or -1 when there is none.
func (p pattern) index(t haystack) int {
	if !p.mayMatch(t) {
		return -1
	}
	for _, w := range p.spans(t) {
		if loc := p.re.FindStringIndex(t.raw[w[0]:w[1]]); loc != nil {
			return w[0] + loc[0]
		}
	}
	return -1
}

// allSubmatches is FindAllStringSubmatchIndex over the whole text.
func (p pattern) allSubmatches(t haystack) [][]int {
	if !p.mayMatch(t) {
		return nil
	}
	var out [][]int
	for _, w := range p.spans(t) {
		for _, m := range p.re.FindAllStringSubmatchIndex(t.raw[w[0]:w[1]], -1) {
			for i := range m {
				if m[i] >= 0 {
					m[i] += w[0]
				}
			}
			out = append(out, m)
		}
	}
	return out
}
