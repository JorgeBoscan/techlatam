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
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/lambdarun"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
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

// noActiveSet is what the command says when the database holds no settings set (US4): what to run, not a stack.
const noActiveSet = `ingest: no active settings set: run "admin load-data <dir>" or "admin refresh-config"`

// requiredSettings is everything ingest reads. The database address comes from DATABASE_URL or, on AWS, from the
// parameter store named by DATABASE_URL_PARAMETER (exactly one of the two).
var requiredSettings = []string{config.DatabaseSource, "LOG_LEVEL"}

// parameterReader fetches a decrypted parameter store value; tests pass a fake.
type parameterReader func(ctx context.Context, name string) (string, error)

// openFunc has db.New's shape.
type openFunc func(context.Context, *config.Config) (*pgxpool.Pool, func(), error)

// startupError marks an error from before any source was touched, so
// exitCode can choose exitStartupFailed without re-parsing error text.
type startupError struct{ err error }

func (e *startupError) Error() string { return e.err.Error() }
func (e *startupError) Unwrap() error { return e.err }

// loadConfig reads ingest's settings; tests call it to pin the list above.
func loadConfig() (*config.Config, error) { return config.Load(requiredSettings...) }

func main() {
	// On AWS one invocation is one ingest; its error ends the invocation as a function error, never the process.
	if lambdarun.Active() {
		lambdarun.Start(func(ctx context.Context) error { return run(ctx, secrets.ReadParameter) })
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	err := run(ctx, secrets.ReadParameter)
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

// run reads the configuration, opens the database and runs the whole sequence (execute). Errors here come
// before any source is touched, so they are startup errors too.
func run(ctx context.Context, readParameter parameterReader) error {
	cfg, err := loadConfig()
	if err != nil {
		return &startupError{fmt.Errorf("ingest: %w", err)}
	}
	slog.SetDefault(newLogger(cfg.LogLevel))
	if err = resolveDatabaseURL(ctx, cfg, readParameter); err != nil {
		return &startupError{fmt.Errorf("ingest: %w", err)}
	}

	pool, closePool, err := openPool(ctx, cfg, db.New)
	if err != nil {
		return err
	}
	defer closePool()

	return execute(ctx, pool, os.Stdout)
}

// resolveDatabaseURL fetches the database address from the parameter store when DATABASE_URL_PARAMETER names one.
// Errors name the parameter, never the address, and the address is never logged.
// Same shape as cmd/api and cmd/mcp; one shared helper is a tracked follow-up.
func resolveDatabaseURL(ctx context.Context, cfg *config.Config, readParameter parameterReader) error {
	if cfg.DatabaseURLParameter == "" {
		return nil
	}
	value, err := readParameter(ctx, cfg.DatabaseURLParameter)
	if err != nil {
		return fmt.Errorf("database address: parameter %s: %w", cfg.DatabaseURLParameter, err)
	}
	if err = cfg.SetDatabaseURL(value); err != nil {
		return fmt.Errorf("database address: parameter %s: %w", cfg.DatabaseURLParameter, err)
	}
	slog.Info("ingest: database address read", "parameter", cfg.DatabaseURLParameter)
	return nil
}

// openPool opens the database. The error says only that the step failed and the error type (stepFailed): the text
// of a connection error can quote what the operator set.
func openPool(ctx context.Context, cfg *config.Config, open openFunc) (*pgxpool.Pool, func(), error) {
	pool, closePool, err := open(ctx, cfg)
	if err != nil {
		return nil, nil, &startupError{stepFailed("opening the database", err)}
	}
	return pool, closePool, nil
}

// execute performs the sequence: read the active settings set once, load the limits, the rules and places and the
// companies from it, run, close the miss ladder, report. Every error before RunIngestion is a *startupError (T063
// step 3). It names the step that failed and the error type, never the error's own text, which can quote a file or a
// database value (stepFailed).
func execute(ctx context.Context, pool *pgxpool.Pool, stdout io.Writer) error {
	set, setID, err := activeSet(ctx, pool)
	if err != nil {
		return &startupError{err}
	}
	deps, q, err := loadDeps(set, setID, pool)
	if err != nil {
		return &startupError{err}
	}
	tasks, err := loadTasks(ctx, q, set, deps.Limits)
	if err != nil {
		return &startupError{err}
	}

	now := deps.Now()
	result, runErr := ingest.RunIngestion(ctx, tasks, deps)
	printSummary(stdout, result)

	// CloseMissed is this command's to call (no other production caller
	// exists yet): it consumes this same run's trust verdicts and the
	// same injected `now`, so a posting's absence is judged against the
	// moment this run started, never a later clock reading.
	closeErr := closeAndReport(ctx, stdout, result.Targets, func(
		ctx context.Context, targets []ingest.TargetTrust,
	) (ingest.ClosureStats, error) {
		return ingest.CloseMissed(ctx, q, targets, now)
	})

	return errors.Join(runErr, closeErr)
}

// activeSet reads the active settings set and its id, once: the whole run uses this one value (US4). With none, it
// stops with the words that say what to run -- before the HTTP client exists, so no request is possible.
func activeSet(ctx context.Context, pool *pgxpool.Pool) (*settings.Set, pgtype.UUID, error) {
	validator, err := schema.New()
	if err != nil {
		return nil, pgtype.UUID{}, fmt.Errorf("ingest: %w", err)
	}
	set, id, err := settings.NewStore(pool, validator).Active(ctx)
	if errors.Is(err, settings.ErrNoActiveSet) {
		return nil, pgtype.UUID{}, errors.New(noActiveSet)
	}
	if err != nil {
		return nil, pgtype.UUID{}, stepFailed("reading the active settings set", err)
	}
	return set, id, nil
}

// loadDeps builds the limits and the rules from set and compiles the schema validator, returning RunIngestion's
// dependencies (wired to pool and carrying the set and its id) and a *store.Queries sharing the same connection --
// every later step needs both. now is read once here, not inline later, so the whole run shares one clock reading
// (Deps.Now's own contract).
func loadDeps(set *settings.Set, setID pgtype.UUID, pool *pgxpool.Pool) (ingest.Deps, *store.Queries, error) {
	lim, err := source.LimitsFrom(set)
	if err != nil {
		return ingest.Deps{}, nil, stepFailed("loading the source limits", err)
	}
	validator, err := schema.New()
	if err != nil {
		return ingest.Deps{}, nil, fmt.Errorf("ingest: %w", err)
	}
	// The rules and places are read before the client exists, so bad data
	// stops the run with no request made.
	parser, gazetteer, err := loadParsing(set.FS())
	if err != nil {
		return ingest.Deps{}, nil, err
	}
	now := time.Now().UTC()
	deps := ingest.Deps{
		Client:        source.NewClient(lim),
		DB:            pool,
		Validator:     validator,
		Limits:        lim,
		Now:           func() time.Time { return now },
		Parser:        parser,
		Gazetteer:     gazetteer,
		Evaluator:     geo.Current(),
		Settings:      set,
		SettingsSetID: setID,
	}
	return deps, store.New(pool), nil
}

// loadTasks turns the set's company entries (CompaniesFrom, which also upserts each curated company) and lim into
// today's full candidate task list (BuildTasks). Neither call makes a network request -- a settings mistake fails
// here, before any source is touched (T063 step 3). A set with nothing to collect at all (no enabled job site and no
// company to fetch) is a startup error, never a run that quietly does nothing.
func loadTasks(ctx context.Context, q *store.Queries, set *settings.Set, lim source.Limits) ([]ingest.Task, error) {
	companies, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		return nil, stepFailed("loading the companies", err)
	}
	tasks, err := buildTasks(companies, lim)
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, errors.New("ingest: nothing to collect: the active settings set has no enabled job site or company")
	}
	return tasks, nil
}

// buildTasks turns the curated companies and the limits into tasks. The error says only that the step failed and
// the error type: a duplicate entry's own message quotes the company's board.
func buildTasks(companies []ingest.Company, lim source.Limits) ([]ingest.Task, error) {
	tasks, err := ingest.BuildTasks(companies, lim)
	if err != nil {
		return nil, stepFailed("building the tasks", err)
	}
	return tasks, nil
}

// printSummary prints one line per source naming its outcome and the
// six counts (T063 step 4) -- a courtesy for an operator watching the
// terminal; source_runs, not this, is the authority on what happened.
func printSummary(w io.Writer, result ingest.RunResult) {
	for _, s := range result.Sources {
		_, _ = fmt.Fprintf(w, "%-10s %-8s returned=%d stored=%d updated=%d rejected=%d crashed=%d unsaved=%d\n",
			s.Source, s.Outcome, s.Returned, s.Stored, s.Updated, s.Rejected, s.Crashed, s.Unsaved)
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
