// Command stats writes the public aggregates: `stats coverage -out <path>`
// writes coverage.json (schema coverage.v1) for the Coverage page. It never
// emits a job title, description or link: public pages show only aggregates
// (F19). The per-country aggregate is not implemented yet (see
// docs/ARCHITECTURE.md §12.2). Uploading the file is the deploy workflow's
// job, so this command uses no AWS SDK.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/coverage"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// say writes a line of output; a failed write to a terminal has nowhere to be reported.
func say(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format+"\n", a...) }

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stderr))
}

func run(ctx context.Context, args []string, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "coverage" {
		say(stderr, "stats: only `stats coverage -out <path>` is implemented (see docs/ARCHITECTURE.md §12.2)")
		return 1
	}
	flags := flag.NewFlagSet("stats coverage", flag.ContinueOnError)
	flags.SetOutput(stderr)
	out := flags.String("out", "", "where to write coverage.json")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if *out == "" {
		say(stderr, "stats: coverage needs -out <path>")
		return 2
	}
	if err := writeCoverage(ctx, *out); err != nil {
		say(stderr, "stats: %v", err)
		return 1
	}
	return 0
}

// writeCoverage counts against the database in DATABASE_URL (or the parameter
// DATABASE_URL_PARAMETER names) and the active settings set.
func writeCoverage(ctx context.Context, out string) error {
	cfg, err := config.Load(config.DatabaseSource)
	if err != nil {
		return err
	}
	if err = cfg.ResolveDatabaseURL(ctx, secrets.ReadParameter); err != nil {
		return err
	}
	pool, closePool, err := db.New(ctx, cfg)
	if err != nil {
		return err
	}
	defer closePool()
	v, err := schema.New()
	if err != nil {
		return err
	}
	set, _, err := settings.NewStore(pool, v).Active(ctx)
	if set, err = activeSet(set, err); err != nil {
		return err
	}
	f, err := coverage.Build(ctx, store.New(pool), set, time.Now())
	if err != nil {
		return err
	}
	return coverage.Write(out, f, v)
}

// activeSet treats "no settings set has been loaded yet" (a fresh environment) as a set with no enabled
// board, so the deploy writes an empty coverage file and the page's empty state ships. Any other error
// still stops the run.
func activeSet(set *settings.Set, err error) (*settings.Set, error) {
	if errors.Is(err, settings.ErrNoActiveSet) {
		return &settings.Set{}, nil
	}
	return set, err
}
