package parse_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

const sentence = "We build tools that help people find work. You will join a small team of engineers, " +
	"talk with customers, and live with the code you ship. Pay is fair; the work is in the open. "

// benchParser holds 200 rules (100 work mode, 100 seniority) and 200 red-flag
// phrases over three languages, shaped like real ones: several words, a choice,
// an optional part.
func benchParser(b *testing.B) *parse.Parser {
	b.Helper()
	var rules, flags strings.Builder
	for i := range 100 {
		fmt.Fprintf(
			&rules,
			"- {kind: work_mode, lang: en, pattern: \"(?i)\\\\bwork mode phrase %d\\\\b\", output: remote}\n",
			i,
		)
		fmt.Fprintf(&rules, "- {kind: seniority, lang: en, pattern: \"(?i)\\\\blevel%d\\\\b\", output: l%d}\n", i, i)
	}
	for i := range 200 {
		var phrase, lang string
		switch i % 3 {
		case 0:
			phrase, lang = fmt.Sprintf("must (live|reside) in (the )?Zeta%dland", i), "en"
		case 1:
			phrase, lang = fmt.Sprintf("debes (vivir|residir) en (el )?Zeta%dlandia", i), "es"
		default:
			phrase, lang = fmt.Sprintf("deve (morar|residir) (no|na) Zeta%dlândia", i), "pt"
		}
		fmt.Fprintf(&flags, "- {phrase: \"%s\", lang: %s, reason: r}\n", phrase, lang)
	}
	p, err := parse.Load(os.DirFS(writeData(b, rules.String(), flags.String())))
	if err != nil {
		b.Fatal(err)
	}
	return p
}

// BenchmarkParse is the parser's share of NFR-002 (under 10 ms per job for a
// 20 KB text and 200 rules, with eligibility): "plain" has no match,
// "matches" has a few, and "worst" meets every required word of every phrase
// without matching any, so each regexp runs over the whole text.
func BenchmarkParse(b *testing.B) {
	plain := strings.Repeat(sentence, 20480/len(sentence)+1)[:20480]
	var worst strings.Builder
	for i := range 200 {
		fmt.Fprintf(&worst, "Zeta%dland Zeta%dlandia Zeta%dlândia ", i, i, i)
	}
	worst.WriteString("must live in the debes vivir en el deve morar no na level1 work mode phrase ")
	inputs := map[string]parse.Input{
		"plain": {Title: "Engineer", Text: plain},
		"matches": {
			Title: "Level3 Engineer",
			Text: plain[:10000] + " must reside in the Zeta0land, work mode phrase 7 " +
				plain[10000:] + " deve morar na Zeta5lândia",
		},
		"worst": {Title: "Engineer", Text: worst.String() + plain[:20480-worst.Len()]},
	}
	p := benchParser(b)
	for _, name := range []string{"plain", "matches", "worst"} {
		in := inputs[name]
		want := map[string]int{"plain": 0, "matches": 2, "worst": 0}[name]
		if got := len(p.Parse(in).RedFlags); got != want {
			b.Fatalf("%s: %d red flags, want %d: the benchmark does not measure what it says", name, got, want)
		}
		b.Run(name, func(b *testing.B) {
			for range b.N {
				p.Parse(in)
			}
		})
	}
}
