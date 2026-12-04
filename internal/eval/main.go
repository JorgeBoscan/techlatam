// Command eval measures how well the fixed rules read a fixed set of invented jobs: per-field accuracy and unknown
// share, per-region precision and recall, country accuracy and the time to read one job. It writes JSON that holds
// no job text. The numbers show regressions between rule versions, not real-world accuracy (spec FR-018).
//
// Usage: go run ./internal/eval -data ./data-sample -out .eval/latest.json
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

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
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	fs.SetOutput(stderr)
	data := fs.String("data", "", "folder with the data files (required)")
	out := fs.String("out", "", "file for the JSON report (required)")
	if err := fs.Parse(args); err != nil {
		return exitBadStart
	}
	if *data == "" || *out == "" {
		_, _ = fmt.Fprintln(stderr, "eval: -data and -out are required")
		return exitBadStart
	}
	rep, err := measure(*data)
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
func measure(dataDir string) (Report, error) {
	p, err := parse.Load(dataDir)
	if err != nil {
		return Report{}, err
	}
	g, err := geo.Load(dataDir)
	if err != nil {
		return Report{}, err
	}
	jobs, err := loadJobs()
	if err != nil {
		return Report{}, err
	}
	rep := buildReport(jobs, p, g, geo.Current(), evaluatorName)
	speed, err := measureSpeed(dataDir, speedJobs)
	if err != nil {
		return Report{}, err
	}
	rep.Speed = &speed
	return rep, nil
}

func writeReport(path string, rep Report) error {
	body, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return fmt.Errorf("encode report: %w", err)
	}
	if err := os.WriteFile(path, append(body, '\n'), 0o600); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}
