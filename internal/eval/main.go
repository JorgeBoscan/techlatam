// Command eval measures how well the fixed rules read a fixed set of invented jobs: per-field accuracy and unknown
// share, per-region precision and recall, country accuracy and the time to read one job. It writes JSON that holds
// no job text. The numbers show regressions between rule versions, not real-world accuracy (spec FR-018).
//
// Usage: go run ./internal/eval -data ./data-sample [-out .eval/latest.json] [-release evals/<version>.json]
// [-readme README.md -evals evals] [-ai-recordings dir [-ai-cost-recordings dir]] (-out defaults to that path;
// the data folder is read as an fs.FS; the same code reads a settings set's files in memory)
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/JorgeBoscan/techlatam/internal/eval/quality"
	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// Exit codes: 2 means the command could not start (a flag, the data or the test set), 1 means it ran and found a
// restricted job that lists a country (SC-002).
const (
	exitOK       = 0
	exitFailed   = 1
	exitBadStart = 2

	evaluatorName = "geo.Current()"
	speedJobs     = 100
	defaultOut    = ".eval/latest.json"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("eval", flag.ContinueOnError)
	flags.SetOutput(stderr)
	data := flags.String("data", "", "folder with the data files (required)")
	out := flags.String("out", defaultOut, "file for the JSON report")
	release := flags.String("release", "", "also write the release file here (no speed; empty means off)")
	readme := flags.String("readme", "", "README to regenerate the quality section in, from the files in -evals")
	evals := flags.String("evals", "evals", "folder with the release files, for -readme")
	var dirs aiDirs
	flags.StringVar(
		&dirs.frozen,
		"ai-recordings",
		"",
		"folder with the recorded AI re-ranking of the frozen set (empty: none)",
	)
	flags.StringVar(
		&dirs.realsize,
		"ai-cost-recordings",
		"",
		"folder with the real-size recording the cost is read from",
	)
	if err := flags.Parse(args); err != nil {
		return exitBadStart
	}
	if *data == "" {
		_, _ = fmt.Fprintln(stderr, "eval: -data is required")
		return exitBadStart
	}
	rep, err := measure(os.DirFS(*data), dirs)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "eval:", err)
		return exitBadStart
	}
	if err := writeOutputs(rep, *out, *release, *readme, *evals); err != nil {
		_, _ = fmt.Fprintln(stderr, "eval:", err)
		return exitBadStart
	}
	_, _ = fmt.Fprintf(stdout, "eval: %d invented jobs, report written to %s\n", rep.Jobs, *out)
	if rep.Restricted.WithCountries > 0 {
		_, _ = fmt.Fprintln(stderr, "eval: a restricted job lists a country (SC-002)")
		return exitFailed
	}
	return exitOK
}

// measure loads the data and the test set and builds the whole report, speed included. Errors come from the
// loaders, which name a file and an entry number and never its contents.
func measure(data fs.FS, dirs aiDirs) (Report, error) {
	p, err := parse.Load(data)
	if err != nil {
		return Report{}, err
	}
	g, err := geo.Load(data)
	if err != nil {
		return Report{}, err
	}
	jobs, err := loadJobs()
	if err != nil {
		return Report{}, err
	}
	rep := buildReport(jobs, p, g, geo.Current(), evaluatorName)
	speed, err := measureSpeed(data, speedJobs)
	if err != nil {
		return Report{}, err
	}
	rep.Speed = &speed
	rs, err := loadRankingSet(data, p, g)
	if err != nil {
		return Report{}, err
	}
	if rep.Ranking, err = rs.measureRanking(); err != nil {
		return Report{}, err
	}
	rep.AIRanking, rep.AIRankingAbsent, err = rs.measureAI(data, dirs)
	return rep, err
}

// writeOutputs writes the full report, then the release file and the README section when they were asked for. The
// README is built from the release files, so the new one is written first.
func writeOutputs(rep Report, out, release, readme, evals string) error {
	if err := writeReport(out, rep); err != nil {
		return err
	}
	if release != "" {
		if err := writeRelease(release, rep); err != nil {
			return err
		}
	}
	if readme != "" {
		return quality.Write(readme, evals)
	}
	return nil
}

func writeReport(path string, rep Report) error {
	body, err := encodeReport(rep)
	if err != nil {
		return err
	}
	return writeFile(path, body)
}

// encodeReport is the one encoding of a report, for the full report and the release file alike: two-space indent,
// a trailing newline, map keys sorted by encoding/json.
func encodeReport(rep Report) ([]byte, error) {
	body, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode report: %w", err)
	}
	return append(body, '\n'), nil
}

// writeRelease writes the committed evals/<version>.json: the same report without the speed, which is wall-clock
// time and would change on every run.
func writeRelease(path string, rep Report) error {
	rep.Speed = nil
	body, err := encodeReport(rep)
	if err != nil {
		return err
	}
	return writeFile(path, body)
}

func writeFile(path string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}
