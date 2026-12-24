// Command stats writes the public aggregates: `stats coverage -out <path>`
// writes coverage.json (schema coverage.v1) for the Coverage page, and
// `stats countries -out <path>` writes countries.json (schema countries.v1)
// for the country pages (docs/ARCHITECTURE.md §12.2). It never emits a job
// title, description or link: public pages show only aggregates (F19).
// Uploading the files is the deploy workflow's job, so this command uses no
// AWS SDK.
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
	"github.com/JorgeBoscan/techlatam/internal/countrystats"
	"github.com/JorgeBoscan/techlatam/internal/coverage"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

var commands = map[string]writer{
	"coverage": func(ctx context.Context, q *store.Queries, st *settings.Store, v *schema.Validator, out string) error {
		set, _, err := st.Active(ctx)
		if set, err = activeSet(set, err); err != nil {
			return err
		}
		f, err := coverage.Build(ctx, q, set, time.Now())
		if err != nil {
			return err
		}
		return coverage.Write(out, f, v)
	},
	"countries": func(
		ctx context.Context, q *store.Queries, st *settings.Store, v *schema.Validator, out string,
	) error {
		f, err := countrystats.Current(ctx, q, st, time.Now())
		if err != nil {
			return err
		}
		return countrystats.Write(out, f, v)
	},
}

// writer computes one aggregate against the database and the active settings set, and writes it to out.
type writer func(ctx context.Context, q *store.Queries, st *settings.Store, v *schema.Validator, out string) error

// say writes a line of output; a failed write to a terminal has nowhere to be reported.
func say(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format+"\n", a...) }

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stderr))
}

func run(ctx context.Context, args []string, stderr io.Writer) int {
	var write writer
	if len(args) > 0 {
		write = commands[args[0]]
	}
	if write == nil {
		say(stderr, "stats: usage: `stats coverage -out <path>` or `stats countries -out <path>`")
		return 1
	}
	flags := flag.NewFlagSet("stats "+args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	out := flags.String("out", "", "where to write the file")
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if *out == "" {
		say(stderr, "stats: %s needs -out <path>", args[0])
		return 2
	}
	if err := writeFile(ctx, write, *out); err != nil {
		say(stderr, "stats: %v", err)
		return 1
	}
	return 0
}

// writeFile runs write against the database in DATABASE_URL (or the parameter
// DATABASE_URL_PARAMETER names) and the active settings set.
func writeFile(ctx context.Context, write writer, out string) error {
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
	return write(ctx, store.New(pool), settings.NewStore(pool, v), v, out)
}

// activeSet treats "no settings set has been loaded yet" (a fresh environment) as a set with no enabled
// board and no country list, so the deploy writes an empty coverage file and the page's empty state ships.
// (countrystats.Current does the same for the countries file.) Any other error still stops the run.
func activeSet(set *settings.Set, err error) (*settings.Set, error) {
	if errors.Is(err, settings.ErrNoActiveSet) {
		return &settings.Set{}, nil
	}
	return set, err
}
