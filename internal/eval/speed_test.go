package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// TestSpeed is NFR-002: under 10 ms per job on average for a 20 KB text and 200 rules. It skips under -race, which
// is several times slower: run it with `go test ./internal/eval -run TestSpeed`.
func TestSpeed(t *testing.T) {
	if raceOn {
		t.Skip("timing is meaningless under -race")
	}
	s, err := measureSpeed(os.DirFS(sampleData), 50)
	if err != nil {
		t.Fatal(err)
	}
	if s.TextBytes < 20*1024-200 || s.ExtraRules < 200 {
		t.Fatalf("the measured job is too small: %+v", s)
	}
	if s.AvgMS >= speedLimitMS {
		t.Errorf("average %.2f ms per job, limit %d ms", s.AvgMS, speedLimitMS)
	}
}

// The measuring itself runs under -race too, so the generated data keeps loading.
func TestSpeed_MeasuresWithGeneratedRules(t *testing.T) {
	s, err := measureSpeed(os.DirFS(sampleData), 2)
	if err != nil {
		t.Fatal(err)
	}
	if s.Jobs != 2 || s.AvgMS <= 0 || s.LimitMS != speedLimitMS || s.ExtraPhrases != speedPhrases {
		t.Errorf("unexpected speed result: %+v", s)
	}
}

func TestSpeed_BadDataIsAnError(t *testing.T) {
	if _, err := measureSpeed(os.DirFS(t.TempDir()), 1); err == nil {
		t.Error("an empty data folder was accepted")
	}
}

// The data comes from an fs.FS and nothing is written to disk: an in-memory set (a settings set's files) measures too.
func TestSpeed_ReadsAnInMemoryFS(t *testing.T) {
	m := fstest.MapFS{}
	files := []string{
		"geo/aliases.yaml", "geo/regions.yaml", "parsing/rules.yaml", "parsing/red_flags.yaml",
		"taxonomy/role_families.yaml",
	}
	for _, rel := range files {
		//nolint:gosec // a fixed sample path
		raw, err := os.ReadFile(sampleData + "/" + rel)
		if err != nil {
			t.Fatal(err)
		}
		m[rel] = &fstest.MapFile{Data: raw}
	}
	s, err := measureSpeed(m, 2)
	if err != nil {
		t.Fatal(err)
	}
	if s.Jobs != 2 || s.AvgMS <= 0 {
		t.Errorf("unexpected speed result: %+v", s)
	}
}

// TestSpeed_ProductionSizeSet is NFR-001 at the size of the real data: about 170 parsing rules across the kinds in
// the sample's proportions, 260 skills, 280 aliases and 20 red flags, all invented and built here. One 20 KB job
// is parsed with it, parsing only, and the average stays under the limit. Skipped under -race like TestSpeed.
func TestSpeed_ProductionSizeSet(t *testing.T) {
	if raceOn {
		t.Skip("timing is meaningless under -race")
	}
	p, err := parse.Load(productionSizeSet())
	if err != nil {
		t.Fatal(err)
	}
	in := parse.Input{
		Title: "Senior Engineer", Locations: []string{"Remote - LATAM"},
		Text: strings.Repeat(sentence, speedTextBytes/len(sentence)+1)[:speedTextBytes-200] +
			" Fully remote. We use skill007, x++, y.js and skill250; 5 years of experience with skill012 is a plus.",
	}
	if got := p.Parse(in).Skills.Required; len(got) < 3 {
		t.Fatalf("the generated vocabulary did not match the text: %+v", got)
	}
	const jobs = 50
	start := time.Now()
	for range jobs {
		p.Parse(in)
	}
	avg := float64(time.Since(start).Microseconds()) / 1000 / jobs
	t.Logf("production-size set: %.2f ms per job", avg)
	if avg >= speedLimitMS {
		t.Errorf("average %.2f ms per job, limit %d ms", avg, speedLimitMS)
	}
}

// productionSizeSet builds the whole data set in memory: no file of data-sample is read.
func productionSizeSet() fstest.MapFS {
	kinds := []struct {
		kind, output, extra string
		n                   int
	}{
		{"work_mode", "remote", "", 34}, {"employment_type", "full_time", "", 16},
		{"language", "en", ", level: C1", 16},
		{"location_exclusion", "exclusion", "", 16}, {"seniority", "senior", "", 14},
		{"hiring_model", "contractor", "", 14}, {"pay_currency", "USD", "", 9},
		{"tz_window", "window", ", min_utc_offset: -5, max_utc_offset: -1", 9}, {"eor", "yes", "", 7},
		{"location_remote", "remote", "", 7}, {"location_separator", "or", "", 7},
		{"work_authorization", "US", "", 7}, {"skills_optional_marker", "marker", "", 7},
	}
	var rules, flags, skills, aliases strings.Builder
	for _, k := range kinds {
		for i := range k.n {
			fmt.Fprintf(&rules, "- {kind: %s, lang: en, pattern: \"(?i)\\\\b(%s|%s) phrase %d\\\\b\", output: %s%s}\n",
				k.kind, "alpha", "beta", i, k.output, k.extra)
		}
	}
	for i := range 7 {
		fmt.Fprintf(&rules, "- {kind: skill_years, lang: en, "+
			"pattern: \"(?i)(?:v%d )?(\\\\d{1,2})\\\\+?[ \\\\t]+years?[ \\\\t]+"+
			"(?:of[ \\\\t]+)?(?:experience[ \\\\t]+)?(?:(?:with|in|using)[ \\\\t]+)?\", output: years}\n", i)
	}
	for i := range 20 {
		fmt.Fprintf(&flags, "- {phrase: \"(?i)must (live|reside) in (the )?zeta%dland\", lang: en, reason: X.}\n", i)
	}
	punctuated := []string{"x++", "y.js", "z#"}
	for i := range 260 {
		name := fmt.Sprintf("skill%03d", i)
		if i < len(punctuated) {
			name = punctuated[i]
		}
		fmt.Fprintf(&skills, "- %s\n", name)
		fmt.Fprintf(&aliases, "%q: %s\n", fmt.Sprintf("alias%03d", i), name)
	}
	for i := range 20 { // 280 aliases: a second spelling for the first 20 skills
		fmt.Fprintf(&aliases, "%q: skill%03d\n", fmt.Sprintf("other%03d", i), i+10)
	}
	return fstest.MapFS{
		"parsing/rules.yaml":          {Data: []byte(rules.String())},
		"parsing/red_flags.yaml":      {Data: []byte(flags.String())},
		"taxonomy/skills.yaml":        {Data: []byte(skills.String())},
		"taxonomy/skill_aliases.yaml": {Data: []byte(aliases.String())},
	}
}
