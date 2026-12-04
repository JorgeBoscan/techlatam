package parse

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// The prefilter may only skip a regexp that cannot match. These tests compare
// it with the plain regexp on generated phrases and texts.

// words mixes the three languages, accents, characters whose case folding is
// unusual (long s, Kelvin sign, dotted and dotless i, sharp s, sigma forms,
// digraph capitals) and invalid UTF-8.
var words = []string{
	"must", "live", "reside", "in", "the", "US", "United States", "customers",
	"debes", "residir", "vivir", "estados unidos", "deve", "morar", "nos", "híbrido", "hibrido", "brido", "é", "É",
	"é", "straße", "STRASSE", "ẞ", "ſ", "K", "k", "K", "s", "S", "İstanbul", "ısı", "istanbul", "I", "i",
	"ΣΑΣ", "σας", "ς", "ǅ", "ǆ", "Ǆ", "\xff", "\xc3", "a\xffb", "�", "remote", "(", "$", "x",
}

var templates = []string{
	"%[1]s", "(?i)%[1]s", "(?-i)%[1]s", "(?i:%[1]s)%[2]s", "(?i)%[1]s (%[2]s|%[3]s) %[4]s", "(?i)(%[1]s|%[2]s)",
	"(?i)%[1]s?%[2]s", "(?i)%[1]s%[2]s?", "(?i)%[1]s[ií]%[2]s", "(?i)[a-z]+ %[1]s", "(?i).*%[1]s", "(?i)\\b%[1]s\\b",
	"(?i)^%[1]s", "(?i)%[1]s$", "(?i)(%[1]s)+", "(?i)(%[1]s){2,3}", "(?i)(%[1]s)*%[2]s", "(?i)(?:%[1]s|)%[2]s",
	"(?i)(%[1]s|%[2]s[0-9]*)%[3]s", "(?i)%[1]s(%[2]s|)", "(?i)(?:%[1]s%[2]s)|(?:%[3]s)", "(?i)%[1]s\\s+%[2]s",
	"(?i)(?-i)%[1]s", "(?is)%[1]s.%[2]s", "(?i)%[1]s{0}%[2]s", "(?i)(%[1]s)?%[2]s(%[3]s)?", "(?i)\\w+%[1]s",
}

var broken = []string{"(%[1]s", "%[1]s)", "[%[1]s", "%[1]s\\", "(US only", "%[1]s(?"}

func randomText(r *rand.Rand) string {
	var b strings.Builder
	for range 1 + r.IntN(10) {
		w := words[r.IntN(len(words))]
		switch r.IntN(4) {
		case 0:
			w = strings.ToUpper(w)
		case 1:
			w = strings.ToLower(w)
		case 2:
			w = strings.Map(func(c rune) rune {
				if r.IntN(2) == 0 {
					return unicode.ToUpper(c)
				}
				return c
			}, w)
		}
		b.WriteString(w)
		b.WriteString([]string{" ", "", "\n", ". ", "-"}[r.IntN(5)])
	}
	return b.String()
}

func randomWord(r *rand.Rand) string {
	w := words[r.IntN(len(words))]
	// Only valid UTF-8 can be part of a pattern; metacharacters are quoted.
	if !utf8.ValidString(w) {
		w = "x"
	}
	return regexp.QuoteMeta(w)
}

func randomPattern(r *rand.Rand) (pattern, string) {
	w := func() any { return randomWord(r) }
	if r.IntN(8) == 0 {
		phrase := fmt.Sprintf(broken[r.IntN(len(broken))], w())
		p, err := newFlagPattern(phrase)
		if err != nil {
			return pattern{}, ""
		}
		return p, "flag:" + phrase
	}
	expr := fmt.Sprintf(templates[r.IntN(len(templates))], w(), w(), w(), w())
	p, err := newPattern(expr)
	if err != nil {
		return pattern{}, ""
	}
	return p, expr
}

func TestPrefilterNeverChangesTheResult(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 11)) //nolint:gosec // deterministic test data, not security
	texts := append(make([]string, 0, 253), "", "\xff\xfe", "ſ K İ ı")
	for range 250 {
		texts = append(texts, randomText(r))
	}
	patterns, matched, total, filtered := 0, 0, 0, 0
	for range 2000 {
		p, expr := randomPattern(r)
		if expr == "" {
			continue
		}
		patterns++
		if len(p.must) > 0 {
			filtered++
		}
		for _, s := range texts {
			want := p.re.MatchString(s)
			if got := p.matches(newHaystack(s)); got != want {
				t.Fatalf("pattern %q on %q: prefilter says %v, regexp says %v", expr, s, got, want)
			}
			total++
			if want {
				matched++
			}
		}
	}
	// A comparison where nothing matches, or nothing is filtered, proves nothing.
	if matched < total/50 || matched > total/2 || filtered < patterns/2 {
		t.Errorf("weak generator: %d matches of %d, %d of %d patterns filtered", matched, total, filtered, patterns)
	}
}

// TestPrefilterSkipsWhatCannotMatch shows the filter does work: a pattern with
// a required literal missing from the text never reaches the regexp.
func TestPrefilterSkipsWhatCannotMatch(t *testing.T) {
	p, err := newPattern("(?i)must (live|reside) in the country")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.must) == 0 {
		t.Fatal("no literal found")
	}
	if p.mayMatch(newHaystack("nothing to see here")) {
		t.Error("the filter let a text without the literals through")
	}
	if !p.mayMatch(newHaystack("MUST RESIDE IN THE COUNTRY")) {
		t.Error("the filter dropped a match")
	}
}

func TestPatternsWithoutALiteralAreNeverFiltered(t *testing.T) {
	for _, expr := range []string{"(?i)[a-z]+", "(?i).*", "(?i)(a|)", "(?i)a*", "(?i)a?b?", "^$", `\bx*\b`} {
		p, err := newPattern(expr)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.must) != 0 {
			t.Errorf("%q: unexpected filter %q", expr, p.must)
		}
	}
}

func TestFoldAgreesWithRegexpCaseFolding(t *testing.T) {
	set := []rune("aAbBiIkKsSzZéÉßẞſıİΣσςǅǆǄKİıµμμΜẞſΩωΩåÅÅ0-")
	for _, a := range set {
		re := regexp.MustCompile("(?i)" + regexp.QuoteMeta(string(a)))
		for _, b := range set {
			if want, got := re.MatchString(string(b)), fold(string(a)) == fold(string(b)); want != got {
				t.Errorf("(?i)%q on %q: regexp %v, fold %v", a, b, want, got)
			}
		}
	}
	// Every rune with an orbit: all members fold together.
	for c := rune(0); c < 0x1F000; c++ {
		for m := unicode.SimpleFold(c); m != c; m = unicode.SimpleFold(m) {
			if fold(string(c)) != fold(string(m)) {
				t.Fatalf("%U and %U are one orbit but fold apart", c, m)
			}
		}
	}
}

func TestFoldKeepsInvalidBytesApart(t *testing.T) {
	// Go's regexp reads each invalid byte as U+FFFD; so must the fold.
	if fold("a\xffb") != fold("A�B") {
		t.Errorf("invalid byte folds to %q", fold("a\xffb"))
	}
}
