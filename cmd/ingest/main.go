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
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/ceiling"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/fx"
	"github.com/JorgeBoscan/techlatam/internal/ingest/pass"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/lambdarun"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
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

// skipMessage is the one INFO line of a run skipped for a pause; the log is its only record.
const skipMessage = "ingest: the service is paused; skipping this run"

// requiredSettings is everything ingest reads. The database address comes from DATABASE_URL or, on AWS, from the
// parameter store named by DATABASE_URL_PARAMETER (exactly one of the two).
var requiredSettings = []string{config.DatabaseSource, "LOG_LEVEL"}

// passRun is pass.Run; a test swaps it to see what run hands the pass.
var passRun = pass.Run

// fxRefresh is fx.Refresh; a test swaps it to read the context the step runs under.
var fxRefresh = fx.Refresh

// loadConfig reads ingest's settings; tests call it to pin the list above and swap it to point the rate step at
// an httptest server (config refuses http).
var loadConfig = func() (*config.Config, error) { return config.Load(requiredSettings...) }

// logWriter is where the structured log goes; a test swaps it to read the lines.
var logWriter io.Writer = os.Stdout

// parameterReader fetches a decrypted parameter store value; tests pass a fake.
type parameterReader func(ctx context.Context, name string) (string, error)

// openFunc has db.New's shape.
type openFunc func(context.Context, *config.Config) (*pgxpool.Pool, func(), error)

func main() {
	// On AWS one invocation is one ingest; its error ends the invocation as a function error, never the process.
	// The daily schedule sends the default scheduled event (no rerun_source: every enabled source); an admin re-run
	// sends {"rerun_source": "<key>"}, and an admin Check adds "rerun_board": "<id>" (pass.Event, validated again by
	// the pass before any request).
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
	// Each run asks the monthly trace budget first (cfg.TraceMonthlyCap), admin re-runs included.
	grants := &tracing.LateBudget{}
	tracer := tracing.FromConfig(cfg.TracingEnabled, grants)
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
	grants.Set(store.NewTraceGrants(pool, cfg.TraceMonthlyCap, time.Now))

	skip, err := skipForPause(ctx, pool)
	if err != nil {
		return err
	}
	if skip {
		return nil
	}

	refreshRates(ctx, pool, opts, cfg.FXSourceURL)

	opts.ReceiptRetentionDays, opts.Tracer = cfg.ConsentReceiptRetentionDays, tracer

	return passRun(ctx, pool, os.Stdout, opts)
}

// refreshRates is the first step of the scheduled run, after the pause check: it reads the ECB daily file and stores
// its rates (internal/fx). An admin re-run (opts.Only or opts.Board set) makes no request. A failure is one WARN line
// with no user data and never changes the run's outcome, its source runs or its exit code; the last stored rates stay
// in use. An empty address (FX_SOURCE_URL, validated by internal/config) skips the step.
func refreshRates(ctx context.Context, pool *pgxpool.Pool, opts pass.Options, url string) {
	if opts.Only != "" || opts.Board != "" {
		return
	}

	if url == "" {
		slog.InfoContext(ctx, "ingest: FX_SOURCE_URL is not set; exchange rates are not refreshed")

		return
	}

	ctx, cancel := context.WithTimeout(ctx, fx.Timeout)
	defer cancel()

	if err := fxRefresh(ctx, url, pool, time.Now()); err != nil {
		slog.WarnContext(ctx, "ingest: exchange rates not refreshed", "error", err.Error())
	}
}

// skipForPause says whether this run must collect nothing because the service is paused (PRD §11, ARCHITECTURE §16):
// the manual settings flag, or an open cost-ceiling trip, whichever is on. The skip is one INFO line and no run row
// (source_runs.outcome has no skipped value, and adding one would change the admin views), and the run ends with exit
// 0, so the schedule does not count a failure. The trip is read from its stored state only: ingestion has no spend
// source and makes no Budgets call.
func skipForPause(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	v, err := schema.New()
	if err != nil {
		return false, &pass.StartupError{Err: errors.New("ingest: the settings schemas cannot be loaded")}
	}

	// A state that cannot be read counts as not paused, with a warning (both reads log it): the API's own fail safe, so
	// an outage of one table cannot stop collection silently.
	trip, err := ceiling.New(ceiling.Config{Pool: pool, Log: slog.Default()})
	if err != nil {
		return false, &pass.StartupError{Err: err}
	}

	manual := settings.NewAuthSource(settings.NewStore(pool, v)).Paused

	cause := pausedCause(ctx, manual, trip.Paused)
	if cause == "" {
		return false, nil
	}

	slog.InfoContext(ctx, skipMessage, "cause", cause)

	return true, nil
}

// pausedCause names why ingestion must not run: "manual" (the settings flag), "cost_ceiling" (an open trip), "both",
// or "" when neither is on.
func pausedCause(ctx context.Context, manual, trip func(context.Context) bool) string {
	m, c := manual(ctx), trip(ctx)

	switch {
	case m && c:
		return "both"
	case m:
		return "manual"
	case c:
		return "cost_ceiling"
	default:
		return ""
	}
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
	return slog.New(slog.NewJSONHandler(logWriter, &slog.HandlerOptions{Level: lvl}))
}
