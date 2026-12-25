// Package pass is one ingest pass: read the active settings set, load the rules, the places and the companies from it,
// run the sources, close the miss ladder and report. cmd/ingest runs it as a command; the API's local starter runs it
// in-process (internal/platform/ingestrun). No decision belongs here -- every rule lives in internal/ingest,
// internal/source or the settings set.
package pass

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/taxonomy"
)

// noActiveSet is what the pass says when the database holds no settings set (US4): what to run, not a stack.
const noActiveSet = `ingest: no active settings set: run "admin load-data <dir>" or "admin refresh-config"`

// errNotEnabled is all a refused re-run says: a free value named in an error could be logged or echoed.
var errNotEnabled = errors.New("ingest: rerun_source is not an enabled source")

// errBoardNotEnabled is the same for rerun_board: a board that is not an enabled target of the source, however the
// event came to carry it.
var errBoardNotEnabled = errors.New("ingest: rerun_board is not an enabled target of rerun_source")

// Options narrows a pass.
type Options struct {
	// Only, when set, is the one source to collect: it must be an enabled configured source, and no other source's
	// run record is touched. Empty is the daily pass over every enabled source.
	Only string
	// Board, when set (it requires Only), narrows the one source to that one company: it must be an enabled target of
	// Only in the set with the admin's pending changes (the admin "Check", v1-41). The source's run row is opened as
	// for a one-source run, and only that company is fetched and reported to the miss ladder.
	Board string
	// ReceiptRetentionDays is how long a consent receipt is kept (CONSENT_RECEIPT_RETENTION_DAYS); the pass purges the
	// older ones at its end. Zero purges nothing: a caller that did not read the configuration must not purge all.
	ReceiptRetentionDays int
	// Now is the pass's clock, read once and frozen (nil is time.Now at load). It replaces deps.Now for the whole run:
	// RunIngestion's run, source, failure, curated-promotion and settings stamps, CloseMissed's absence judgement, the
	// receipt purge and purgeRateCounters; only RunIngestion's elapsed-time measure reads the wall clock. Only a test
	// sets it.
	Now func() time.Time
	// Tracer makes the run's spans (cmd/ingest sets it from TRACING_ENABLED); nil is no tracing.
	Tracer tracing.Tracer
}

// Event is what the ingest Lambda is invoked with. The daily EventBridge rule has no `input`, so it sends the default
// scheduled event, whose top-level "source" is "aws.events": the re-run field is therefore not called `source`, and a
// scheduled event decodes to an empty Event (the daily pass).
type Event struct {
	RerunSource string `json:"rerun_source"`
	RerunBoard  string `json:"rerun_board"`
}

// StartupError marks an error from before any source was touched, so a caller can tell "could not start" apart from
// "a source broke" (cmd/ingest's exit codes) without re-parsing error text.
type StartupError struct{ Err error }

func (e *StartupError) Error() string { return e.Err.Error() }
func (e *StartupError) Unwrap() error { return e.Err }

// Options is the pass the event asks for.
func (e Event) Options() Options { return Options{Only: e.RerunSource, Board: e.RerunBoard} }

// Run performs the sequence: read the active settings set once, load the limits, the rules and places and the
// companies from it, run, close the miss ladder, report. Every error before RunIngestion is a *startupError (T063
// step 3). It names the step that failed and the error type, never the error's own text, which can quote a file or a
// database value (stepFailed).
//
// A one-source pass (opts.Only) still runs replaceRegions and CompaniesFrom, which upserts every curated company, for
// all sources. Both are idempotent and make no network calls.
func Run(ctx context.Context, pool *pgxpool.Pool, stdout io.Writer, opts Options) error {
	set, setID, err := activeSet(ctx, pool)
	if err != nil {
		return &StartupError{err}
	}
	deps, q, err := loadDeps(set, setID, pool)
	if err != nil {
		return &StartupError{err}
	}
	if opts.Now != nil {
		now := opts.Now().UTC()
		deps.Now = func() time.Time { return now }
	}
	if err = checkOnly(opts, deps.Limits, set); err != nil {
		return &StartupError{err}
	}
	deps.Only, deps.Board, deps.Tracer = opts.Only, opts.Board, opts.Tracer
	tasks, err := loadTasks(ctx, q, set, deps.Limits)
	if err != nil {
		return &StartupError{err}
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

	purgeReceipts(ctx, q, stdout, now, opts.ReceiptRetentionDays)
	purgeRateCounters(ctx, q, stdout, now)

	return errors.Join(runErr, closeErr)
}

// checkOnly refuses a one-source pass for anything but an enabled configured source, and a one-company pass for
// anything but an enabled target of that source in set, before any company is stored or any run record is touched.
// Empty is the daily pass; a board without a source is refused.
func checkOnly(opts Options, lim source.Limits, set *settings.Set) error {
	if opts.Only == "" {
		if opts.Board != "" {
			return errBoardNotEnabled
		}
		return nil
	}
	if !slices.ContainsFunc(lim.Sources(), func(s source.SourceLimit) bool { return s.Enabled && s.Key == opts.Only }) {
		return errNotEnabled
	}
	if opts.Board != "" && !slices.ContainsFunc(set.Targets(opts.Only), func(t settings.Target) bool {
		return t.ID == opts.Board
	}) {
		return errBoardNotEnabled
	}
	return nil
}

// activeSet reads the active settings set and its id, once: the whole run uses this one value (US4), with the admin's
// pending changes applied (v1-41; they can switch things off or add a fixed-host ATS company, never add a host). With
// none, it stops with the words that say what to run -- before the HTTP client exists, so no request is possible.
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
		return nil, pgtype.UUID{}, StepFailed("reading the active settings set", err)
	}
	overlay, err := settings.LoadOverlay(ctx, store.New(pool))
	if err != nil {
		return nil, pgtype.UUID{}, StepFailed("reading the pending changes", err)
	}
	return set.WithOverlay(overlay, source.AddRule(set)), id, nil
}

// loadDeps builds the limits and the rules from set and compiles the schema validator, returning RunIngestion's
// dependencies (wired to pool and carrying the set and its id) and a *store.Queries sharing the same connection --
// every later step needs both. now is read once here, not inline later, so the whole run shares one clock reading
// (Deps.Now's own contract).
func loadDeps(set *settings.Set, setID pgtype.UUID, pool *pgxpool.Pool) (ingest.Deps, *store.Queries, error) {
	lim, err := source.LimitsFrom(set)
	if err != nil {
		return ingest.Deps{}, nil, StepFailed("loading the source limits", err)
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
	vocabulary, err := taxonomy.Load(set.FS(), validator)
	if err != nil {
		return ingest.Deps{}, nil, fmt.Errorf("ingest: %w", err)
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
		Vocabulary:    vocabulary,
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
		return nil, StepFailed("loading the companies", err)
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
		return nil, StepFailed("building the tasks", err)
	}
	return tasks, nil
}

// printSummary prints one line per source naming its outcome and the
// seven counts (T063 step 4; skipped: refused by robots.txt) -- a courtesy for an operator watching the
// terminal; source_runs, not this, is the authority on what happened.
func printSummary(w io.Writer, result ingest.RunResult) {
	for _, s := range result.Sources {
		_, _ = fmt.Fprintf(w,
			"%-10s %-8s returned=%d stored=%d updated=%d rejected=%d crashed=%d unsaved=%d skipped=%d\n",
			s.Source, s.Outcome, s.Returned, s.Stored, s.Updated, s.Rejected, s.Crashed, s.Unsaved, s.Skipped)
	}
}
