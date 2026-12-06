// Command eval measures how well the fixed rules read a fixed set of invented jobs: per-field accuracy and unknown
// share, per-region precision and recall, country accuracy and the time to read one job. It writes JSON that holds
// no job text. The numbers show regressions between rule versions, not real-world accuracy (spec FR-018).
//
// Usage: go run ./internal/eval -data ./data-sample [-out .eval/latest.json] (-out defaults to that path;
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
	if err := flags.Parse(args); err != nil {
		return exitBadStart
	}
	if *data == "" {
		_, _ = fmt.Fprintln(stderr, "eval: -data is required")
		return exitBadStart
	}
	rep, err := measure(os.DirFS(*data))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "eval:", err)
		return exitBadStart
	}
	if err := writeReport(*out, rep); err != nil {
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
func measure(data fs.FS) (Report, error) {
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
	if rep.Ranking, err = measureRanking(data, p, g); err != nil {
		return Report{}, err
	}
	return rep, nil
}

func writeReport(path string, rep Report) error {
	body, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return fmt.Errorf("encode report: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	if err := os.WriteFile(path, append(body, '\n'), 0o600); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}
