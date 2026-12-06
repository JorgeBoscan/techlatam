package parse

import (
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestWindows_SameAsTheWholeText checks the window search against one regexp run over the whole text, for every
// pattern of data-sample and a list of hard ones, over texts built to sit words on window edges: next to
// punctuation, at both ends, accented, in cases whose folded form is longer or shorter, with invalid bytes, and
// matches far longer than their literal (many 2- and 4-byte runes, long runs of spaces).
func TestWindows_SameAsTheWholeText(t *testing.T) {
	p, err := Load(os.DirFS("../../data-sample"))
	if err != nil {
		t.Fatal(err)
	}
	pats := samplePatterns(p)
	for _, expr := range []string{
		`(?i)\bremote\b`, `(?i)\Bote\b`, `(?i)h[ií]brid[oa]`, `(?i)fully remote|\bterm1\b`,
		`(?i)on-?site|in[- ]office`, `(?i)(a|b){2,4} remote`, `(?i)remote.{0,10}latam`, `(?i)\bk\b`,
		`(?i)stra(ss|ß)e`, `remote`, `(?i)ä ?x`, `(?i)x[éá]{8}remote`, `(?i)[éá]{2,20}remote`, `(?i)remote +latam`,
		`(?i)(\d{1,2})\+?[ \t]+years?[ \t]+(?:of[ \t]+)?(?:experience[ \t]+)?`, `(?i)x[\t ]*k+\b`,
		`(?i)remote[^a-z]*latam`, `(?i)x(ab)+y`, `(?i)xyzw(ab)+q`, `(?i)\b[😀😁]{3}x\B`, `(?i)remote[éá]{8}y\b`,
		`(?i)\b[éá]?remote[éá]?\b`, `(?i)^remote`, `(?i)remote$`, `(?m)^remote`, `(?i)remote\s+latam`,
		`(?i)(\d{1,2})\+? years`,
	} {
		pat, err := newPattern(expr)
		if err != nil {
			t.Fatal(err)
		}
		pats = append(pats, pat)
	}
	windowed := 0
	for i, text := range windowTexts() {
		h := newHaystack(text)
		for _, pat := range pats {
			want := -1
			if loc := pat.re.FindStringIndex(text); loc != nil {
				want = loc[0]
			}
			if got := pat.index(h); got != want {
				t.Fatalf("text %d, %s: index %d, the whole text gives %d", i, pat.re, got, want)
			}
			if got, all := pat.allSubmatches(
				h,
			), pat.re.FindAllStringSubmatchIndex(
				text,
				-1,
			); !reflect.DeepEqual(
				got,
				all,
			) {
				t.Fatalf("text %d, %s: all matches %v, the whole text gives %v", i, pat.re, got, all)
			}
			if _, ok := pat.windows(h); ok {
				windowed++
			}
		}
	}
	if windowed < windowTextCount*5/2 {
		t.Fatalf("only %d searches used windows: the test does not exercise them", windowed)
	}
}

func samplePatterns(p *Parser) []pattern {
	set := p.ruleSet()
	var out []pattern
	for _, rs := range [][]rule{set.workModeRules, set.seniorityRules} {
		for _, r := range rs {
			out = append(out, r.pat)
		}
	}
	for _, rs := range set.kinds {
		for _, r := range rs {
			out = append(out, r.pat)
		}
	}
	for _, f := range set.flags {
		out = append(out, f.pat)
	}
	return out
}

// windowTexts are windowTextCount texts of 1.5 to 4 KB from a fixed seed: words the patterns look for, mixed
// with filler and joined by separators that are and are not word characters.
func windowTexts() []string {
	words := []string{
		"remote",
		"Remote",
		"REMOTE",
		"remoto",
		"remota",
		"xremote",
		"remotex",
		"fully",
		"hybrid",
		"híbrido",
		"Hibrida",
		"on-site",
		"onsite",
		"in-office",
		"in office",
		"senior",
		"Sénior",
		"semi-senior",
		"junior",
		"Júnior",
		"pleno",
		"english",
		"Inglés",
		"inglês",
		"fluente",
		"contractor",
		"contractors",
		"employee",
		"pj",
		"PJ",
		"clt",
		"deel",
		"remote.com",
		"usd",
		"dólares",
		"full-time",
		"part-time",
		"utc-3 ± 2 h",
		"5 years of experience with Go",
		"10+ years in",
		"3 años de experiencia en",
		"2 anos de",
		"nice to have",
		"a plus",
		"plus",
		"not",
		"sin",
		"menos",
		"except",
		"excluding",
		"o",
		"ou",
		"or",
		"latam",
		"term1",
		"aa",
		"ab",
		"strasse",
		"STRAẞE",
		"ſtrasse",
		"K",
		"k",
		"K",
		"ä",
		"ä",
		"x",
		"authorized to work in the us",
		"overlap with us eastern",
		"\xff",
		"xééééééééremote",
		"éééééééééééééééééééremote",
		"remote" + strings.Repeat(" ", 200) + "latam",
		"12" + strings.Repeat(" \t", 60) + "years of  experience",
		"x" + strings.Repeat(
			"Kk",
			40,
		),
		"x" + strings.Repeat("ab", 40) + "y",
		"xyzw" + strings.Repeat("ab", 40) + "q",
		"remote" + strings.Repeat("-.,ü", 40) + "latam",
		"😀😁😀x",
		"remoteééééééééy",
		"remoteééééééééyz",
		"éremoteé",
		"aremoteé",
		"team",
		"build",
		"tools",
		"people",
		"the",
		"and",
		"ship",
	}
	seps := []string{" ", " ", " ", "  ", ", ", ". ", "(", ")", "-", "", "", "", "\t", "\n", "/", "_", "é", "ü"}
	unaligned := []string{"STRAẞE", "ſtrasse", "\u212a", "\xff"}
	filler := words[len(words)-6:]
	rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // test texts from a fixed seed, not a secret
	out := make([]string, 0, windowTextCount)
	for i := range windowTextCount {
		var b strings.Builder
		size := 1536 + rng.IntN(2560)
		for b.Len() < size {
			w := words[rng.IntN(len(words))]
			if i%2 == 0 && (rng.IntN(10) > 0 || slices.Contains(unaligned, w)) { // half: sparse, folding keeps offsets
				w = filler[rng.IntN(len(filler))]
			}
			b.WriteString(w)
			b.WriteString(seps[rng.IntN(len(seps))])
		}
		out = append(out, b.String())
	}
	return out
}
