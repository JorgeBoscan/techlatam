package parse_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// realisticSet is a parsing set at the size of the real data (about 166 rules, 251 skills, 277 aliases, 20 red
// flags), shaped like data-sample's: its 69 rules plus variants of them that keep their words and add an
// alternative each (case-insensitive alternations, accents, whole words), skills with punctuation and accents, and
// red flags with choices and optional parts. Every value is invented.
func realisticSet(tb testing.TB) fstest.MapFS {
	tb.Helper()
	rules := readSample(tb, "parsing/rules.yaml")
	var extra strings.Builder
	var parsed []map[string]any
	if err := yaml.Unmarshal(rules, &parsed); err != nil {
		tb.Fatal(err)
	}
	words := []string{"térm", "ação", "niño", "über", "plan"}
	for i := 0; len(parsed)+i < 166; i++ {
		r := parsed[i%len(parsed)]
		if r["kind"] == "skill_years" || r["kind"] == "location_separator" {
			continue
		}
		v := map[string]any{}
		for k, val := range r {
			v[k] = val
		}
		v["pattern"] = fmt.Sprintf(`%s|\b%s%d\b`, r["pattern"], words[i%len(words)], i)
		line, err := yaml.Marshal([]any{v})
		if err != nil {
			tb.Fatal(err)
		}
		extra.Write(line)
	}
	var skills, aliases, flags strings.Builder
	for _, s := range sampleList(tb, "taxonomy/skills.yaml") {
		fmt.Fprintf(&skills, "- %q\n", s)
	}
	base := []string{"Kotlin", "Node.js", "C++", "Señal", "Gestão", "Vue.js", "dbt", "Go"}
	for i := 0; i < 251-len(sampleList(tb, "taxonomy/skills.yaml")); i++ {
		fmt.Fprintf(&skills, "- %q\n", fmt.Sprintf("%s %d", base[i%len(base)], i))
	}
	aliases.Write(readSample(tb, "taxonomy/skill_aliases.yaml"))
	for i := range 277 - 8 {
		fmt.Fprintf(&aliases, "%q: %q\n", fmt.Sprintf("alias %s %d", base[i%len(base)], i),
			fmt.Sprintf("%s %d", base[(i%190)%len(base)], i%190))
	}
	for i := range 20 {
		fmt.Fprintf(
			&flags,
			"- {phrase: \"(?i)(must|should) (live|reside) in (the )?zone %d\", lang: en, reason: X.}\n",
			i,
		)
	}
	return fstest.MapFS{
		"parsing/rules.yaml":          {Data: append(rules, extra.String()...)},
		"parsing/red_flags.yaml":      {Data: []byte(flags.String())},
		"taxonomy/skills.yaml":        {Data: []byte(skills.String())},
		"taxonomy/skill_aliases.yaml": {Data: []byte(aliases.String())},
		"taxonomy/role_families.yaml": {Data: readSample(tb, "taxonomy/role_families.yaml")},
	}
}

// realisticText is 20 KB of the eval fixtures' job texts, in the three languages, so the rules' words occur as
// often as they do in real postings.
func realisticText(tb testing.TB) string {
	tb.Helper()
	raw, err := os.ReadFile("../eval/testdata/jobs.yaml")
	if err != nil {
		tb.Fatal(err)
	}
	var jobs []struct{ Title, Text string }
	if err := yaml.Unmarshal(raw, &jobs); err != nil {
		tb.Fatal(err)
	}
	var b strings.Builder
	for b.Len() < 20*1024 {
		for _, j := range jobs {
			b.WriteString(j.Title + ". " + j.Text + "\n")
		}
	}
	return b.String()[:20*1024]
}

func readSample(tb testing.TB, rel string) []byte {
	tb.Helper()
	raw, err := os.ReadFile("../../data-sample/" + rel) //nolint:gosec // a fixed sample file named by the test
	if err != nil {
		tb.Fatal(err)
	}
	return raw
}

func sampleList(tb testing.TB, rel string) []string {
	tb.Helper()
	var out []string
	if err := yaml.Unmarshal(readSample(tb, rel), &out); err != nil {
		tb.Fatal(err)
	}
	return out
}

// BenchmarkParseRealistic is one 20 KB job parsed with the realistic set.
func BenchmarkParseRealistic(b *testing.B) {
	p, err := parse.Load(realisticSet(b))
	if err != nil {
		b.Fatal(err)
	}
	in := parse.Input{Title: "Senior Backend Engineer", Locations: []string{"Remote - LATAM"}, Text: realisticText(b)}
	for b.Loop() {
		p.Parse(in)
	}
}
