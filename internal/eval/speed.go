package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// The speed check of NFR-002: parsing plus eligibility takes under 10 ms on average for a 20 KB text and 200
// rules. The rules and phrases are generated and added to the data's own, so a smaller data set is still measured
// at the stated size.
const (
	speedTextBytes = 20 * 1024
	speedRules     = 200
	speedPhrases   = 200
	speedLimitMS   = 10
)

const sentence = "We build tools that help people find work. You will join a small team of engineers, " +
	"talk with customers, and live with the code you ship. Pay is fair; the work is in the open. "

// Speed is the average time to read one job (parse plus Decide with the current evaluator).
type Speed struct {
	Jobs         int     `json:"jobs"`
	TextBytes    int     `json:"text_bytes"`
	ExtraRules   int     `json:"extra_rules"`
	ExtraPhrases int     `json:"extra_red_flag_phrases"`
	AvgMS        float64 `json:"avg_ms_per_job"`
	LimitMS      int     `json:"limit_ms"`
}

// measureSpeed reads the same invented 20 KB job `jobs` times and returns the average. It builds a data directory
// of its own in a temporary folder: the data's geo files, and its rules and red flags plus the generated ones.
func measureSpeed(dataDir string, jobs int) (Speed, error) {
	dir, err := os.MkdirTemp("", "eval-speed-")
	if err != nil {
		return Speed{}, fmt.Errorf("speed: temporary folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if werr := writeSpeedData(dataDir, dir); werr != nil {
		return Speed{}, werr
	}
	p, err := parse.Load(dir)
	if err != nil {
		return Speed{}, fmt.Errorf("speed: %w", err)
	}
	g, err := geo.Load(dir)
	if err != nil {
		return Speed{}, fmt.Errorf("speed: %w", err)
	}
	j := job{Title: "Senior Engineer", Text: speedText(), Locations: []string{"Remote - LATAM"}}
	ev := geo.Current()
	start := time.Now()
	for range jobs {
		evaluateJob(p, g, ev, j)
	}
	return Speed{
		Jobs: jobs, TextBytes: len(j.Text), ExtraRules: speedRules, ExtraPhrases: speedPhrases,
		AvgMS: float64(time.Since(start)) / float64(time.Millisecond) / float64(jobs), LimitMS: speedLimitMS,
	}, nil
}

// writeSpeedData copies the geo files and writes the rules and red flags, each with the generated entries added.
func writeSpeedData(from, to string) error {
	files := []struct{ rel, extra string }{
		{"geo/aliases.yaml", ""}, {"geo/regions.yaml", ""},
		{"parsing/rules.yaml", extraRules()}, {"parsing/red_flags.yaml", extraPhrases()},
	}
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(from, filepath.FromSlash(f.rel))) //nolint:gosec // the -data folder
		if err != nil {
			return fmt.Errorf("speed: read %s: %w", f.rel, err)
		}
		body := string(raw)
		if !strings.HasSuffix(body, "\n") {
			body += "\n"
		}
		path := filepath.Join(to, filepath.FromSlash(f.rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fmt.Errorf("speed: %w", err)
		}
		//nolint:gosec // path is inside our own temporary folder
		if err := os.WriteFile(path, []byte(body+f.extra), 0o600); err != nil {
			return fmt.Errorf("speed: %w", err)
		}
	}
	return nil
}

func extraRules() string {
	var b strings.Builder
	for i := range speedRules / 2 {
		fmt.Fprintf(
			&b,
			"- {kind: work_mode, lang: en, pattern: \"(?i)\\\\bwork mode phrase %d\\\\b\", output: remote}\n",
			i,
		)
		fmt.Fprintf(&b, "- {kind: seniority, lang: en, pattern: \"(?i)\\\\blevel%d\\\\b\", output: l%d}\n", i, i)
	}
	return b.String()
}

// extraPhrases are shaped like real red flags: several words, a choice, an optional part, in three languages.
func extraPhrases() string {
	var b strings.Builder
	for i := range speedPhrases {
		var phrase, lang string
		switch i % 3 {
		case 0:
			phrase, lang = fmt.Sprintf("must (live|reside) in (the )?Zeta%dland", i), "en"
		case 1:
			phrase, lang = fmt.Sprintf("debes (vivir|residir) en (el )?Zeta%dlandia", i), "es"
		default:
			phrase, lang = fmt.Sprintf("deve (morar|residir) (no|na) Zeta%dlândia", i), "pt"
		}
		fmt.Fprintf(&b, "- {phrase: \"%s\", lang: %s, reason: r}\n", phrase, lang)
	}
	return b.String()
}

// speedText is 20 KB of plain prose with a few words that start the rules, so no pattern is skipped for free.
func speedText() string {
	text := strings.Repeat(sentence, speedTextBytes/len(sentence)+1)[:speedTextBytes-100]
	return text + " must live in the Zeta1 work mode phrase 1 level1 fully remote hybrid "
}
