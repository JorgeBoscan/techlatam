// Command ingest runs one full collection pass over every enabled job
// source: company ATS adapters and the job boards this mission supports
// (docs/ARCHITECTURE.md §6). It is the one production caller of
// internal/ingest's RunIngestion and CloseMissed (T063): configure, open
// the store, load the curated data, run, close the miss ladder, report.
// No decision belongs here -- every rule this command exercises lives in
// internal/ingest, internal/source or sources/limits.yaml.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Exit codes (T063 step 2). exitStartupFailed names a problem that
// stopped this process before any source was touched -- a bad config, an
// invalid curated data file, a database it could not reach -- distinct
// from exitRunFailed, which means every input was fine but at least one
// source came back failed or partial. An operator or scheduler can tell
// "we could not start" apart from "a source broke" from the exit code
// alone, without reading the run record.
const (
	exitOK            = 0
	exitRunFailed     = 1
	exitStartupFailed = 2
)

// requiredSettings is everything ingest reads. It takes the database address
// from DATABASE_URL only and does not use the parameter store, so a
// DATABASE_URL_PARAMETER alone does not start it.
var requiredSettings = []string{"DATABASE_URL", "DATA_DIR", "LOG_LEVEL"}

// startupError marks an error from before any source was touched, so
// exitCode can choose exitStartupFailed without re-parsing error text.
type startupError struct{ err error }

func (e *startupError) Error() string { return e.err.Error() }
func (e *startupError) Unwrap() error { return e.err }

// loadConfig reads ingest's settings; tests call it to pin the list above.
func loadConfig() (*config.Config, error) { return config.Load(requiredSettings...) }

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	err := run(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(exitCode(err))
}

// exitCode maps run's error to T063 step 2's three exit codes.
func exitCode(err error) int {
	if err == nil {
		return exitOK
	}
	var startErr *startupError
	if errors.As(err, &startErr) {
		return exitStartupFailed
	}
	return exitRunFailed
}

// run performs the whole sequence: configure, open the store, load the
// curated data, run, close the miss ladder, report. Every error before
// RunIngestion is wrapped as a *startupError (T063 step 3) -- each of
// config.Load, source.LoadLimits and ingest.Load already names every
// problem it finds at once, in internal/config's own style, so this
// function adds no further aggregation, only the wrapping.
func run(ctx context.Context) error {
	cfg, err := loadConfig()
	if err != nil {
		return &startupError{fmt.Errorf("ingest: %w", err)}
	}
	slog.SetDefault(newLogger(cfg.LogLevel))

	pool, closePool, err := db.New(ctx, cfg)
	if err != nil {
		return &startupError{fmt.Errorf("ingest: %w", err)}
	}
	defer closePool()

	deps, q, err := loadDeps(cfg, pool)
	if err != nil {
		return &startupError{err}
	}
	tasks, err := loadTasks(ctx, cfg, q, deps.Limits)
	if err != nil {
		return &startupError{err}
	}

	now := deps.Now()
	result, runErr := ingest.RunIngestion(ctx, tasks, deps)
	printSummary(os.Stdout, result)

	// CloseMissed is this command's to call (no other production caller
	// exists yet): it consumes this same run's trust verdicts and the
	// same injected `now`, so a posting's absence is judged against the
	// moment this run started, never a later clock reading.
	stats, closeErr := ingest.CloseMissed(ctx, q, result.Targets, now)
	if closeErr != nil {
		slog.Error("ingest: close missed failed", "error", closeErr)
	} else {
		_, _ = fmt.Fprintf(os.Stdout, "miss ladder: %d hidden, %d closed\n", stats.Hidden, stats.Closed)
	}

	return errors.Join(runErr, closeErr)
}

// loadDeps reads sources/limits.yaml and compiles the schema validator,
// returning RunIngestion's dependencies (wired to pool) and a
// *store.Queries sharing the same connection -- every later step needs
// both. now is read once here, not inline later, so the whole run shares
// one clock reading (Deps.Now's own contract).
func loadDeps(cfg *config.Config, pool *pgxpool.Pool) (ingest.Deps, *store.Queries, error) {
	lim, err := source.LoadLimits(cfg.DataDir)
	if err != nil {
		return ingest.Deps{}, nil, fmt.Errorf("ingest: %w", err)
	}
	validator, err := schema.New()
	if err != nil {
		return ingest.Deps{}, nil, fmt.Errorf("ingest: %w", err)
	}
	now := time.Now().UTC()
	deps := ingest.Deps{
		Client:    source.NewClient(lim),
		DB:        pool,
		Validator: validator,
		Limits:    lim,
		Now:       func() time.Time { return now },
	}
	return deps, store.New(pool), nil
}

// loadTasks reads companies/seed.yaml (WP07's Load, which also upserts
// each curated company) and turns it, together with lim, into today's
// full candidate task list (WP09's BuildTasks). Neither call makes a
// network request -- a configuration or curated-data mistake fails here,
// before any source is touched (T063 step 3).
func loadTasks(ctx context.Context, cfg *config.Config, q *store.Queries, lim source.Limits) ([]ingest.Task, error) {
	companies, err := ingest.Load(ctx, q, cfg.DataDir, lim)
	if err != nil {
		return nil, fmt.Errorf("ingest: %w", err)
	}
	tasks, err := ingest.BuildTasks(companies, lim)
	if err != nil {
		return nil, fmt.Errorf("ingest: %w", err)
	}
	return tasks, nil
}

// printSummary prints one line per source naming its outcome and the
// four counts (T063 step 4) -- a courtesy for an operator watching the
// terminal; source_runs, not this, is the authority on what happened.
func printSummary(w io.Writer, result ingest.RunResult) {
	for _, s := range result.Sources {
		_, _ = fmt.Fprintf(w, "%-10s %-8s returned=%d stored=%d updated=%d rejected=%d\n",
			s.Source, s.Outcome, s.Returned, s.Stored, s.Updated, s.Rejected)
	}
}

// newLogger builds the structured JSON logger this command uses
// (docs/ARCHITECTURE.md §17), mirroring cmd/api's own. It never receives
// a secret: cfg.LogLevel is the only value passed in, and every error
// logged elsewhere never contains the database address (internal/platform/db).
func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}
