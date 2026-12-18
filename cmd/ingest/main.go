// Command ingest runs one full collection pass over every enabled job
// source: company ATS adapters and the job boards this mission supports
// (docs/ARCHITECTURE.md §6). It is the one production caller of
// internal/ingest's RunIngestion and CloseMissed (T063): configure, open
// the store, load the curated data, run, close the miss ladder, report.
// No decision belongs here -- every rule this command exercises lives in
// internal/ingest, internal/source or the settings set.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/ingest/pass"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/lambdarun"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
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

// requiredSettings is everything ingest reads. The database address comes from DATABASE_URL or, on AWS, from the
// parameter store named by DATABASE_URL_PARAMETER (exactly one of the two).
var requiredSettings = []string{config.DatabaseSource, "LOG_LEVEL"}

// passRun is pass.Run; a test swaps it to see what run hands the pass.
var passRun = pass.Run

// parameterReader fetches a decrypted parameter store value; tests pass a fake.
type parameterReader func(ctx context.Context, name string) (string, error)

// openFunc has db.New's shape.
type openFunc func(context.Context, *config.Config) (*pgxpool.Pool, func(), error)

// loadConfig reads ingest's settings; tests call it to pin the list above.
func loadConfig() (*config.Config, error) { return config.Load(requiredSettings...) }

func main() {
	// On AWS one invocation is one ingest; its error ends the invocation as a function error, never the process.
	// The daily schedule sends the default scheduled event (no rerun_source: every enabled source); an admin re-run
	// sends {"rerun_source": "<key>"} (pass.Event).
	if lambdarun.Active() {
		lambdarun.StartWithEvent(func(ctx context.Context, ev pass.Event) error {
			return run(ctx, secrets.ReadParameter, ev.Options())
		})
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	opts, err := parseFlags(os.Args[1:], os.Stderr)
	if err != nil {
		os.Exit(exitStartupFailed)
	}
	err = run(ctx, secrets.ReadParameter, opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(exitCode(err))
}

// parseFlags reads the command line: `-source <key>` collects that one source only (an enabled configured one; the
// pass refuses anything else). Without it every enabled source runs.
func parseFlags(args []string, stderr io.Writer) (pass.Options, error) {
	flags := flag.NewFlagSet("ingest", flag.ContinueOnError)
	flags.SetOutput(stderr)
	only := flags.String("source", "", "collect only this source (an enabled configured source)")
	if err := flags.Parse(args); err != nil {
		return pass.Options{}, err
	}
	return pass.Options{Only: *only}, nil
}

// exitCode maps run's error to T063 step 2's three exit codes.
func exitCode(err error) int {
	if err == nil {
		return exitOK
	}
	var startErr *pass.StartupError
	if errors.As(err, &startErr) {
		return exitStartupFailed
	}
	return exitRunFailed
}

// run reads the configuration, opens the database and runs the whole sequence (pass.Run). Errors here come
// before any source is touched, so they are startup errors too.
func run(ctx context.Context, readParameter parameterReader, opts pass.Options) error {
	cfg, err := loadConfig()
	if err != nil {
		return &pass.StartupError{Err: fmt.Errorf("ingest: %w", err)}
	}
	slog.SetDefault(newLogger(cfg.LogLevel))
	if err = cfg.ResolveDatabaseURL(ctx, readParameter); err != nil {
		return &pass.StartupError{Err: fmt.Errorf("ingest: %w", err)}
	}

	// One tracer for the pool (a span per query) and the run (a span per run and per source task); Noop when off.
	tracer := tracing.FromConfig(cfg.TracingEnabled)
	pool, closePool, err := openPool(
		ctx,
		cfg,
		func(ctx context.Context, cfg *config.Config) (*pgxpool.Pool, func(), error) {
			return db.NewWithTracer(ctx, cfg, tracer)
		},
	)
	if err != nil {
		return err
	}
	defer closePool()

	opts.ReceiptRetentionDays, opts.Tracer = cfg.ConsentReceiptRetentionDays, tracer

	return passRun(ctx, pool, os.Stdout, opts)
}

// openPool opens the database. The error says only that the step failed and the error type (stepFailed): the text
// of a connection error can quote what the operator set.
func openPool(ctx context.Context, cfg *config.Config, open openFunc) (*pgxpool.Pool, func(), error) {
	pool, closePool, err := open(ctx, cfg)
	if err != nil {
		return nil, nil, &pass.StartupError{Err: pass.StepFailed("opening the database", err)}
	}
	return pool, closePool, nil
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
