// Package ingest: this file (run.go, WP09 T052-T055) is the run itself --
// RunIngestion, the package-level entry point docs/ARCHITECTURE.md §6.2
// describes, independent of any deployment (WP11's `main` is the one
// production caller; this package's own tests drive it directly).
//
// Three properties outrank everything else here (FR-014, FR-017, FR-018):
//
//   - One task's error never cancels the run. Every task runs through a
//     plain worker-bounded pool with per-task error collection, never an
//     error-cancelling errgroup -- the single most consequential line in
//     this file is the one that makes a task's own error return nil to
//     the pool.
//   - A reply that failed produces no misses. The per-target trust
//     verdict this file returns (RunResult.Targets) is computed per task,
//     never per source, so a company that answered establishes absence
//     for its own postings even when a sibling company at the same
//     source failed (WP10 consumes this, not the source-level outcome).
//   - Resume is keyed on outcome AND date, from the injected clock
//     (Deps.Now), never time.Now() read inline -- and a crashed run
//     (outcome 'ok' with a null finished_at) is never mistaken for a
//     finished one.
package ingest

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/sync/errgroup"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/ashby"
	"github.com/JorgeBoscan/techlatam/internal/source/gem"
	"github.com/JorgeBoscan/techlatam/internal/source/getonbrd"
	"github.com/JorgeBoscan/techlatam/internal/source/greenhouse"
	"github.com/JorgeBoscan/techlatam/internal/source/himalayas"
	"github.com/JorgeBoscan/techlatam/internal/source/jobicy"
	"github.com/JorgeBoscan/techlatam/internal/source/lever"
	"github.com/JorgeBoscan/techlatam/internal/source/remoteok"
	"github.com/JorgeBoscan/techlatam/internal/source/teamtailor"
	"github.com/JorgeBoscan/techlatam/internal/source/workday"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/taxonomy"
)

// maxBoardPages bounds how many pages run.go ever walks for one
// board-kind task, regardless of what a reply's meta.page and
// total_pages claim. WP05's reviewer found that ListPage trusts the
// reply's own page number: a board that always answers "page: 1" while
// claiming a further page would otherwise make this walk spin forever.
// The bound is generous for any board this mission's sources actually
// publish (at getonbrd.go's perPage of 50, 200 pages is 10,000 postings)
// and deliberately explicit rather than left to the per-task timeout,
// which would still eventually stop a runaway walk but only after
// burning the run's time budget on it.
//
// ponytail: a fixed ceiling, not a configured one -- the settings schema
// has no field for it (its global and site schemas close additionalProperties),
// and no board this mission collects from is anywhere near this size. Raise it, or make it configurable, only if a
// real board's page count ever approaches it.
const maxBoardPages = 200

// maxErrorChars bounds the error text FinishSourceRun writes.
// docs/source-adapter-contract.md and C-006 both treat a source's reply as
// untrusted; this is this file's own version of source.MaxTitleChars's
// "clip at the boundary, never store unbounded" rule, sized generously
// for a stack-less Go error chain while still refusing to carry a
// posting's description.
const maxErrorChars = 500

// recordMargin is the time kept, before the run's own deadline, for writing
// every source's outcome and closing what disappeared once the tasks stop:
// a few database round trips, well under a minute.
const recordMargin = 60 * time.Second

// outcomeFailed is a source or task that had a failure and no success; outcomePartial one that had both.
const (
	outcomeFailed  = "failed"
	outcomePartial = "partial"
)

// errUnsaved is the failure of a task with a job that could not be stored. The
// count is in the source's error text; nothing about the job is. Its type is
// what the safe error text names (see safeErrorText).
var errUnsaved error = unsavedError{}

// listAdapters builds each "ats" kind source's adapter, by source key.
var listAdapters = map[string]func(Deps) source.Source{
	"greenhouse": func(d Deps) source.Source { return greenhouse.New(d.Client) },
	"lever":      func(d Deps) source.Source { return lever.New(d.Client) },
	"ashby":      func(d Deps) source.Source { return ashby.New(d.Client) },
	"gem":        func(d Deps) source.Source { return gem.New(d.Client) },
	"teamtailor": func(d Deps) source.Source { return teamtailor.New(d.Client, countryFallback(d.Settings)) },
	"workday":    func(d Deps) source.Source { return workday.New(d.Client) },
}

// boardAdapters builds each board-kind source's adapter from the shared
// client and the site's credit wording. Wiring, like listAdapters.
var boardAdapters = map[string]func(c *source.Client, credit string) source.Board{
	"getonbrd":  func(c *source.Client, credit string) source.Board { return getonbrd.New(c, credit) },
	"himalayas": func(c *source.Client, credit string) source.Board { return himalayas.New(c, credit) },
	"remoteok":  func(c *source.Client, credit string) source.Board { return remoteok.New(c, credit) },
	"jobicy":    func(c *source.Client, credit string) source.Board { return jobicy.New(c, credit) },
}

// Deps carries everything RunIngestion needs, injected rather than read
// from a global or from time.Now() -- so a test can supply an httptest
// client, an in-memory clock, and its own database connection pool
// without any package-level state (T052 step 1).
type Deps struct {
	// Client is the one polite HTTP client every adapter shares (WP03);
	// RunIngestion builds no client of its own and adds no second
	// concurrency limiter -- the client's gates are the only ones.
	Client *source.Client

	// DB is the database every write in this run goes through: Upsert's
	// job/features pair, RecordBoardEmployer, Promote, and the run
	// record itself (StartSourceRun, FinishSourceRun, GetSourceRun).
	DB DB

	// Validator backs Upsert's attribution validation (C-007).
	Validator *schema.Validator

	// Limits is taken from the settings set (source.LimitsFrom): the run-wide bounds
	// and the authoritative list of configured sources, enabled or not.
	Limits source.Limits

	// Now returns the moment this run uses for "today" -- resume's date
	// comparison and every started_at/finished_at this run writes. Never
	// time.Now() read inline, so a test can hold a day fixed or advance
	// it (T055 step 3).
	Now func() time.Time

	// Parser, Gazetteer and Evaluator read each job (mission v0-03). With no
	// Parser the run behaves as in v0-02: no features are read, the
	// fingerprint has no facts, stored features stay as they are, regions are
	// not replaced and no Gazetteer is needed. A Parser without a Gazetteer
	// is an error before any request. The zero Evaluator means geo.Unknown.
	Parser    Parser
	Gazetteer *geo.Gazetteer
	Evaluator geo.Evaluator
	// Vocabulary is the skills vocabulary; with it, unknown skill terms of each posting are counted for review.
	Vocabulary *taxonomy.Vocabulary

	// Settings is the one settings set the whole run uses, read once at start, and SettingsSetID its id
	// (v0-09): a set activated while the run goes changes nothing in it. Upsert reads both.
	Settings      *settings.Set
	SettingsSetID pgtype.UUID

	// Only, when set, makes the run collect that one source and touch no other source's run record (the admin
	// re-run, v1-21). The source runs even if its record says it finished ok today. The caller has checked it is an
	// enabled configured source; empty is the daily run over every enabled source.
	Only string

	// Board, when set (it requires Only), narrows the run to that one company of Only (the admin Check, v1-41). Such a
	// run fetches that company and reports it to the miss ladder, and nothing else: it never opens, skips, finishes or
	// updates the source's run record, so it cannot make the day's pass skip the source or overwrite the last full
	// run's failures and counts. The caller has checked it is an enabled target of Only.
	Board string

	// Tracer makes the run's spans: the run is a root (StartRoot, within the monthly budget) with one child per source
	// task. Nil is no tracing.
	Tracer tracing.Tracer
}

// SourceOutcome is one enabled source's part of a run's RunResult: what
// FinishSourceRun wrote, kept alongside the trust verdicts so a caller
// never has to re-read source_runs to see what just happened (NFR-014).
type SourceOutcome struct {
	Source   string
	Outcome  string // "ok" | "failed" | "partial" | "not_reached"
	Error    string
	Returned int
	Stored   int
	Updated  int
	Rejected int
	// Crashed counts jobs stored with unknown features because their parse
	// crashed or gave a result that breaks its schema; Unsaved counts jobs
	// that could not be stored at all. Either makes the outcome partial or
	// failed, never ok.
	Crashed int
	Unsaved int
	// Skipped counts tasks the source's robots.txt refused: never sent,
	// never a failure, and never trusted for closure.
	Skipped int
}

// TargetTrust is one task's verdict: whether its reply succeeded, and
// the posting URLs it returned when it did. WP10's miss ladder consumes
// this, never SourceOutcome, because a `partial` source's record must
// not suppress closure for the targets that actually answered (T053
// step 6; finding A1).
type TargetTrust struct {
	Source  string
	Target  string // a curated company's board identifier, or "" for a board-kind task (the whole board is one target)
	Trusted bool
	URLs    []string
}

// RunResult is everything one call to RunIngestion produced.
type RunResult struct {
	Sources []SourceOutcome
	Targets []TargetTrust
}

// unsavedError is the type of errUnsaved.
type unsavedError struct{}

// storedJobs is what storeJobs did for one task. The counts of damaged jobs
// are in the accumulator the moment they happen, never only here, so no way
// out of a task can lose them.
type storedJobs struct {
	urls    []string // every posting that reached the database, crashed ones included
	saved   int      // jobs saved, crashed ones included; a refused posting is not a saved job
	crashed int
	unsaved int
	fresh   []freshJob // jobs newly inserted by this task, for storeQuestions
}

// adapterSet is every adapter RunIngestion built for this run, keyed by
// source key: list for an "ats" kind source (the plain source.Source
// interface is enough -- one request, no pagination), board for a
// "board" kind source (a source.Board, whose ListPage this file's walkBoard
// drives directly; see task.go's buildBoardTasks for why a board's pages are
// never separate, pool-scheduled tasks).
type adapterSet struct {
	list  map[string]source.Source
	board map[string]boardWalk
}

// boardWalk is one board's adapter and its window: maxPages > 0 walks only
// that many pages and treats them as the whole board (the site's max_pages).
type boardWalk struct {
	adapter  source.Board
	maxPages int
}

// sourceTally is one source's running counts, accumulated across every
// task that belongs to it -- possibly from many goroutines at once
// (accumulator guards every field below with its own mutex; sourceTally
// itself is never shared without it).
//
// anySuccess and anyFailure are tracked separately, rather than counting
// tasks succeeded vs. failed, because a single board-kind task can be
// BOTH: its earlier pages answering (anySuccess) and a later one failing
// (anyFailure), T053 step 3's own "partial" case. Counting whole tasks
// could never produce "partial" from one task alone -- classify needs
// to ask "did anything work" and "did anything fail", not "how many
// tasks of each".
type sourceTally struct {
	returned, stored, updated, rejected int
	crashed, unsaved, skipped           int
	anySuccess, anyFailure              bool
	failures                            []string
	// targetFailures: the failed targets kept for the admin (at most maxTargetFailures); failuresMore counts the rest.
	targetFailures []targetFailure
	failuresMore   int
	// dispatched and undispatched count this source's tasks that did and did not start; finishedAt is when the
	// last dispatched one finished (zero if none did).
	dispatched, undispatched int
	finishedAt               time.Time
}

// accumulator collects every task's outcome across the whole pool
// (runTasks launches one goroutine per task, bounded by the global
// concurrency gate), so every method here is safe for concurrent use.
// It never cancels or blocks a task -- see runTasks -- it only ever
// records what already happened.
type accumulator struct {
	now     func() time.Time // stamps each failed target
	mu      sync.Mutex
	sources map[string]*sourceTally
	targets []TargetTrust
}

func (unsavedError) Error() string { return "some jobs could not be stored" }

// failure is why a task did not fully work, or nil: the store's own error (a
// cancelled or timed-out context), else the fetch's, else jobs left unsaved.
func (s storedJobs) failure(storeErr, fetchErr error) error {
	switch {
	case storeErr != nil:
		return storeErr
	case fetchErr != nil:
		return fetchErr
	case s.unsaved > 0:
		return errUnsaved
	}
	return nil
}

// partial says whether a task that failed still worked in part. A task with a
// crashed or unsaved job worked when it saved a job; refused postings do not
// count. Otherwise only v0-02's own case is partial: a later page failed after
// pages that answered.
func (s storedJobs) partial(laterPageFailed bool) bool {
	damaged := s.crashed > 0 || s.unsaved > 0
	return damaged && s.saved > 0 || laterPageFailed && !damaged
}

// parsing is the part of Deps that reads a job.
func (d Deps) parsing() Parsing {
	return Parsing{Parser: d.Parser, Gazetteer: d.Gazetteer, Evaluator: d.Evaluator, Vocabulary: d.Vocabulary}
}

// tracer is Deps.Tracer, or the no-op one.
func (d Deps) tracer() tracing.Tracer {
	if d.Tracer == nil {
		return tracing.Noop{}
	}
	return d.Tracer
}

// buildAdapters wires deps.Client into one adapter per enabled source in
// deps.Limits. The source keys are fixed (C-001; also
// enforced by schemas/data/settings/site.json's key enum), so this
// mapping is wiring, not a business rule that belongs in configuration.
func buildAdapters(deps Deps) (adapterSet, error) {
	set := adapterSet{list: map[string]source.Source{}, board: map[string]boardWalk{}}
	for _, s := range deps.Limits.Sources() {
		newList, isList := listAdapters[s.Key]
		newBoard, isBoard := boardAdapters[s.Key]
		switch {
		case !s.Enabled:
		case isList:
			set.list[s.Key] = newList(deps)
		case isBoard:
			set.board[s.Key] = boardWalk{adapter: newBoard(deps.Client, s.Attribution), maxPages: s.MaxPages}
		default:
			return adapterSet{}, fmt.Errorf(
				"ingest: run: source %q has no adapter wired in this mission (C-001)",
				s.Key,
			)
		}
	}
	return set, nil
}

// RunIngestion runs every enabled source's part of today's collection:
// one row per enabled source is started (unless resume skips it),
// tasks.go's candidate tasks run under a worker-bounded pool, and each
// source's outcome, counts and failure text are written to the run
// record before this returns.
//
// tasks is the FULL day's candidate list (task.go's BuildTasks' output);
// RunIngestion itself decides, per source, which of them actually run
// (resumeSkip). It returns an error -- naming every failed or partial
// source -- when at least one source did not finish cleanly, so a
// caller's exit status reflects it without reading the record (FR-017).
func RunIngestion(ctx context.Context, tasks []Task, deps Deps) (RunResult, error) {
	start := time.Now()
	ctx, span := deps.tracer().StartRoot(ctx, "ingest run")
	result, err := runIngestion(ctx, tasks, deps)
	span.End(err)
	logRunFinished(start, result)
	return result, err
}

// logRunFinished writes the run's one summary line, the measurement of the on-time and failing-sources objectives:
// its duration in seconds, the sources it ran, how many failed (a failure and no success) and that share in percent.
func logRunFinished(start time.Time, result RunResult) {
	failed := 0
	for _, s := range result.Sources {
		if s.Outcome == outcomeFailed {
			failed++
		}
	}
	pct := 0.0
	if total := len(result.Sources); total > 0 {
		pct = float64(failed) * 100 / float64(total)
	}
	slog.Info("ingest run finished", "duration_s", time.Since(start).Seconds(),
		"sources_total", len(result.Sources), "sources_failed", failed, "sources_failed_pct", pct)
}

// runIngestion is RunIngestion without its span and summary line.
func runIngestion(ctx context.Context, tasks []Task, deps Deps) (RunResult, error) {
	if err := deps.parsing().check(); err != nil {
		return RunResult{}, err
	}
	adapters, err := buildAdapters(deps)
	if err != nil {
		return RunResult{}, err
	}
	if err = replaceRegions(ctx, deps); err != nil {
		return RunResult{}, err
	}

	q := store.New(deps.DB)
	now := deps.Now()
	bySource := indexTasksBySource(oneBoardOnly(tasks, deps))

	acc := newAccumulator(deps.Now)
	active, runnable, err := startSources(ctx, q, deps, bySource, acc, now)
	if err != nil {
		return RunResult{}, err
	}

	runTasks(ctx, orderTasks(runnable), deps, adapters, acc)

	// A run cut short by its context still records every source: the write is not cancelled with it.
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordMargin)
	defer cancel()
	result, failed := finishSources(recordCtx, q, active, acc, now, deps.Now())
	if undispatched := acc.undispatchedTotal(); undispatched > 0 {
		slog.Warn("ingest: run: tasks not dispatched", "undispatched", undispatched)
	}
	if len(failed) > 0 {
		return result, fmt.Errorf("ingest: run: source(s) failed or partial: %s", strings.Join(failed, ", "))
	}
	return result, nil
}

// startSources opens every enabled, non-skipped source's run record
// (T053 step 1) and returns, in the limits' own (key) order: the
// list of sources now active for this run, and every task belonging to
// one of them. A skipped source's tasks are dropped entirely -- no
// tasks, no requests (T055).
func startSources(
	ctx context.Context,
	q *store.Queries,
	deps Deps,
	bySource map[string][]Task,
	acc *accumulator,
	now time.Time,
) (active []string, runnable []Task, err error) {
	if deps.Board != "" { // a one-company run has no run record of its own: see Deps.Board
		return nil, bySource[deps.Only], nil
	}
	for _, s := range deps.Limits.Sources() {
		if !s.Enabled || (deps.Only != "" && s.Key != deps.Only) {
			continue
		}
		skip, skipErr := resumeSkipUnlessOnly(ctx, q, s.Key, deps, now)
		if skipErr != nil {
			return nil, nil, fmt.Errorf("ingest: run: resume check %q (%s)", s.Key, safeErrorText(skipErr))
		}
		if skip {
			if markErr := q.MarkSourceSkipped(ctx, store.MarkSourceSkippedParams{
				Source: s.Key, LastSkippedAt: pgtype.Timestamptz{Time: now, Valid: true},
			}); markErr != nil {
				return nil, nil, fmt.Errorf("ingest: run: mark skipped %q (%s)", s.Key, safeErrorText(markErr))
			}
			continue
		}
		if startErr := q.StartSourceRun(ctx, store.StartSourceRunParams{
			Source: s.Key, StartedAt: pgtype.Timestamptz{Time: now, Valid: true},
		}); startErr != nil {
			return nil, nil, fmt.Errorf("ingest: run: start %q (%s)", s.Key, safeErrorText(startErr))
		}
		active = append(active, s.Key)
		acc.ensure(s.Key) // guarantee a row even for a source with zero tasks today
		runnable = append(runnable, bySource[s.Key]...)
	}
	return active, runnable, nil
}

// oneBoardOnly keeps, for a one-company run (Deps.Board), only that company's task of Deps.Only; any other run keeps
// every task.
func oneBoardOnly(tasks []Task, deps Deps) []Task {
	if deps.Board == "" {
		return tasks
	}
	return slices.DeleteFunc(
		slices.Clone(tasks),
		func(t Task) bool { return t.Source != deps.Only || t.Target != deps.Board },
	)
}

// resumeSkipUnlessOnly is resumeSkip, except that a one-source re-run (Deps.Only) is never skipped: a source that
// finished ok today must still run when an admin asks for it.
func resumeSkipUnlessOnly(ctx context.Context, q *store.Queries, src string, deps Deps, now time.Time) (bool, error) {
	if deps.Only != "" {
		return false, nil
	}
	return resumeSkip(ctx, q, src, now, settingsLoadedAt(deps))
}

// resumeSkip reports whether src's latest run record means "already done
// today": outcome 'ok' AND a non-null finished_at AND that moment falls
// on now's date AND after setLoadedAt, the moment the active settings set
// became active (T055 step 1b). A new set makes the next run read every
// source again, even on the same day (v0-09 FR-022); a zero setLoadedAt
// (no set read from the store) keeps the date rule alone, and a run that
// finished at the very moment the set loaded is read again. A row absent
// entirely, a non-'ok' outcome, an in-flight row (finished_at null -- a
// crashed run, however its outcome reads), or an 'ok' row from an earlier
// date are all "do not skip" -- never the other way around, since skipping
// exactly the sources a restart exists to recover would defeat FR-018.
func resumeSkip(ctx context.Context, q *store.Queries, src string, now, setLoadedAt time.Time) (bool, error) {
	row, err := q.GetSourceRun(ctx, src)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if row.Outcome != "ok" || !row.FinishedAt.Valid {
		return false, nil
	}
	return sameUTCDate(row.FinishedAt.Time, now) && row.FinishedAt.Time.After(setLoadedAt), nil
}

// settingsLoadedAt is when the run's settings set became active; zero without one.
func settingsLoadedAt(deps Deps) time.Time {
	if deps.Settings == nil {
		return time.Time{}
	}
	return deps.Settings.LoadedAt
}

// sameUTCDate compares a and b's calendar date in UTC, since every
// moment this run reads or writes (started_at, finished_at, Deps.Now)
// is a timestamptz already normalised to UTC by the database and by this
// file's own callers.
func sameUTCDate(a, b time.Time) bool {
	ay, am, ad := a.UTC().Date()
	by, bm, bd := b.UTC().Date()
	return ay == by && am == bm && ad == bd
}

// indexTasksBySource groups tasks by their source key, preserving each
// group's original relative order.
func indexTasksBySource(tasks []Task) map[string][]Task {
	out := make(map[string][]Task)
	for _, t := range tasks {
		out[t.Source] = append(out[t.Source], t)
	}
	return out
}

// runTasks runs every task in tasks under a pool bounded at the run's
// global concurrency -- a worker bound, not a second rate or
// concurrency limiter; the client remains the sole authority on both
// (T052 step 2). A task's own error is collected (runOneTask, via acc)
// and never returned to the group, which is what stops one failure from
// cancelling every other task in flight (T052 step 3; this is the single
// most consequential line in this file). ctx cancellation stops new
// tasks from starting; an already-dispatched one finishes or fails on
// its own per-task deadline (T052 step 4).
func runTasks(ctx context.Context, tasks []Task, deps Deps, adapters adapterSet, acc *accumulator) {
	g := new(errgroup.Group)
	g.SetLimit(deps.Limits.Run.GlobalConcurrency)
	for _, task := range tasks {
		g.Go(func() error {
			// Checked when the task gets its worker, so a task that waited through the cancellation is counted
			// as not dispatched, never silently dropped.
			if cutShort(ctx) {
				acc.undispatch(task.Source)
				return nil
			}
			acc.dispatch(task.Source)
			runOneTask(ctx, task, deps, adapters, acc)
			acc.finish(task.Source, deps.Now())
			return nil // a task's own failure must never cancel the group (T052 step 3)
		})
	}
	_ = g.Wait()
}

// cutShort reports whether the run must stop starting tasks: ctx is done, or less than recordMargin is left of
// its deadline, which is kept for writing the sources' records.
func cutShort(ctx context.Context) bool {
	if ctx.Err() != nil {
		return true
	}
	deadline, ok := ctx.Deadline()
	return ok && time.Until(deadline) < recordMargin
}

// countryFallback reads location_country for a Teamtailor career site from the
// settings (company, else site, else global): true for fallback. With no
// settings, or a site the set can't resolve, it is the default (false).
func countryFallback(set *settings.Set) func(target string) bool {
	return func(target string) bool {
		if set == nil {
			return false
		}
		eff, err := set.Resolve("teamtailor", target)
		return err == nil && eff.LocationCountry.Value == "fallback"
	}
}

// orderTasks returns tasks with every company that has its own task_timeout
// first, longest first, and the rest in their order: a long task starts at
// the start of the run, so it fits inside the run's own time.
func orderTasks(tasks []Task) []Task {
	out := slices.Clone(tasks)
	slices.SortStableFunc(out, func(a, b Task) int {
		return cmp.Compare(b.Company.TaskTimeout, a.Company.TaskTimeout)
	})
	return out
}

// taskTimeout is task's bound: its company's task_timeout, else the run's,
// cut to the time ctx has left minus recordMargin, so no task outlives the
// invocation running it (the Lambda's context carries its deadline).
func taskTimeout(ctx context.Context, task Task, runDefault time.Duration) time.Duration {
	d := cmp.Or(task.Company.TaskTimeout, runDefault)
	if deadline, ok := ctx.Deadline(); ok {
		d = min(d, time.Until(deadline)-recordMargin)
	}
	return d
}

// runOneTask runs one task end to end -- adapter, excerpt and upsert, all
// through deps -- within a per-task deadline (T052 step 5, NFR-008), and
// records its outcome against acc: a trust verdict always, a promotion
// only on a curated company's full success (company.go's Promote).
//
// fetchTarget's error and its partial results are not mutually
// exclusive: walkBoard returns whatever pages it collected before a
// later one failed, alongside that failure (T053 step 3's board-page
// case). Nothing collected (fetchErr != nil and nothing came back) is a
// full failure; something collected despite an error is stored, same as
// any success, but the task is still recorded as a partial failure --
// untrusted for closure (acc.partialFail), since an incomplete walk must
// never be mistaken for "that board published only this much today".
func runOneTask(ctx context.Context, task Task, deps Deps, adapters adapterSet, acc *accumulator) {
	taskCtx, cancel := context.WithTimeout(ctx, taskTimeout(ctx, task, deps.Limits.Run.TaskTimeout))
	defer cancel()

	// One span per task, ended with the outcome the accumulator records (never the error's text).
	taskCtx, span := deps.tracer().
		Start(taskCtx, "ingest task", tracing.Attr{Key: tracing.KeySource, Value: task.Source})
	outcome, err := collectTask(taskCtx, task, deps, adapters, acc)
	span.SetAttr(tracing.Attr{Key: tracing.KeyOutcome, Value: outcome})
	span.End(err)
}

// collectTask is the body of runOneTask. It returns the task's outcome for its span: ok, partial, failed, or skipped
// (a request robots.txt refused, which is no failure), and the error behind a failed or partial one.
func collectTask(
	taskCtx context.Context, task Task, deps Deps, adapters adapterSet, acc *accumulator,
) (outcome string, err error) {
	jobs, rejections, fetchErr := fetchTarget(taskCtx, task, adapters)
	if fetchErr != nil && len(jobs) == 0 && len(rejections) == 0 {
		acc.fail(task, fetchErr)
		outcome = failedOutcome(fetchErr)
		noteCompanyFailure(taskCtx, deps, task, outcome)
		return outcome, fetchErr
	}

	q := store.New(deps.DB)
	stored, storeErr := storeJobs(taskCtx, deps, q, task, jobs, rejections, acc)
	err = stored.failure(storeErr, fetchErr)
	if err == nil {
		err = promoteCurated(taskCtx, q, task, deps.Now())
	}
	switch {
	case err == nil:
		acc.succeed(task, stored.urls)
		outcome = "ok"
	case stored.partial(storeErr == nil && fetchErr != nil):
		// Whatever was saved stays saved, but the task says nothing about what
		// the target no longer publishes: untrusted, so nothing closes.
		acc.partialFail(task, err)
		outcome = outcomePartial
	default:
		acc.fail(task, err)
		outcome = failedOutcome(err)
	}
	noteCompanyFailure(taskCtx, deps, task, outcome)
	// Last, and only on the time left: the jobs and the task's outcome are already recorded.
	qf, _ := adapters.list[task.Source].(source.QuestionFetcher)
	storeQuestions(taskCtx, q, qf, task, stored.fresh, deps.Limits.Run.RequestTimeout)
	return outcome, err
}

// noteCompanyFailure adds one to a curated company's run-in-a-row failure count when its fetch failed or only partly
// worked (what goes into target_failures); a success resets the count in Promote, and a request robots.txt refused
// ("skipped") is neither. It writes on a context of its own so a task that timed out is still counted. A failed write
// is only logged: it must not turn a task's outcome into another failure.
func noteCompanyFailure(ctx context.Context, deps Deps, task Task, outcome string) {
	if !task.isCuratedCompany() || (outcome != outcomeFailed && outcome != outcomePartial) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordMargin)
	defer cancel()
	err := store.New(deps.DB).MarkCompanyFailed(ctx, store.MarkCompanyFailedParams{
		Source: task.Company.Source, Board: task.Company.Board,
		FailedAt: pgtype.Timestamptz{Time: deps.Now(), Valid: true},
	})
	if err != nil {
		slog.Warn("ingest: run: company failure not recorded", "source", task.Source, "error_type", errType(err))
	}
}

// failedOutcome is "skipped" for an error robots.txt caused (recordFailure counts it as a skip, never a failure),
// else "failed".
func failedOutcome(err error) string {
	var refused *source.DisallowedError
	if errors.As(err, &refused) {
		return "skipped"
	}
	return outcomeFailed
}

// promoteCurated marks a curated company as having answered; any other target
// has nothing to promote.
func promoteCurated(ctx context.Context, q *store.Queries, task Task, now time.Time) error {
	if !task.isCuratedCompany() {
		return nil
	}
	if err := Promote(ctx, q, task.Company, now); err != nil {
		return fmt.Errorf("promote: %w", err)
	}
	return nil
}

// fetchTarget dispatches task to its adapter: a board-kind task walks
// every page via walkBoard; an "ats" kind task makes the one request its
// curated company needs.
func fetchTarget(ctx context.Context, task Task, adapters adapterSet) ([]source.RawJob, []source.Rejection, error) {
	if board, ok := adapters.board[task.Source]; ok {
		return walkBoard(ctx, board, task.Target)
	}
	ad, ok := adapters.list[task.Source]
	if !ok {
		return nil, nil, fmt.Errorf("ingest: run: %s: no adapter configured for this source", task)
	}
	return ad.List(ctx, task.Target)
}

// walkBoard drives a board's ListPage across its pages, strictly in order,
// until a page states no further one exists, the board's window
// (maxPages, when set) is full -- a clean end: the window is the whole board
// for closure --, a page fails, or the walk has not finished within
// maxBoardPages (T052,
// FR-014's bounded-walk finding). It always returns whatever jobs and
// rejections it collected before stopping, alongside the error when
// there is one: a later page's failure, or hitting the bound, must not
// discard an earlier page's results (T053 step 3) -- runOneTask is what
// decides those results are stored but the whole board stays untrusted
// for closure, never this function.
func walkBoard(
	ctx context.Context,
	board boardWalk,
	start string,
) ([]source.RawJob, []source.Rejection, error) {
	var jobs []source.RawJob
	var rejections []source.Rejection
	target := start
	for i := 0; i < maxBoardPages; i++ {
		if board.maxPages > 0 && i == board.maxPages {
			return jobs, rejections, nil
		}
		page, err := board.adapter.ListPage(ctx, target)
		if err != nil {
			return jobs, rejections, fmt.Errorf("board walk page %q: %w", target, err)
		}
		jobs = append(jobs, page.Jobs...)
		rejections = append(rejections, page.Rejections...)
		if !page.HasNext {
			return jobs, rejections, nil
		}
		target = page.NextTarget
	}
	return jobs, rejections, fmt.Errorf(
		"board walk: did not finish within %d pages (stuck requesting %q) -- refusing to walk further",
		maxBoardPages,
		target,
	)
}

// storeJobs upserts every job this task's reply translated and converts
// every rejection the adapter itself reported (RejectAdapter), tallying
// both against acc as it goes. A job that cannot be stored is counted and
// logged by link and error type, and the rest of the task goes on: one bad
// job must not hide the others. A job that fails because the context ended
// is not one of those: as in v0-02 the task stops there with that error,
// and nothing after it is counted, with what was done so far.
func storeJobs(
	ctx context.Context, deps Deps, q *store.Queries, task Task, jobs []source.RawJob, rejections []source.Rejection,
	acc *accumulator,
) (storedJobs, error) {
	out := storedJobs{urls: make([]string, 0, len(jobs))}
	for _, raw := range jobs {
		res, err := storeOne(ctx, deps, q, task, raw)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil && errors.Is(err, ctxErr) {
				return out, err
			}
			out.unsaved++
			acc.addDamage(task.Source, 0, 1)
			slog.Warn(
				"ingest: job not stored",
				"source",
				task.Source,
				"url",
				logLink(raw.URL),
				"error_type",
				errType(err),
			)
			continue
		}
		out.record(acc, task.Source, res)
		out.noteFresh(raw, res)
	}
	for _, rej := range rejections {
		RejectAdapter(task.Source, rej)
		acc.addOutcome(task.Source, OutcomeRejected)
	}
	acc.addReturned(task.Source, len(jobs)+len(rejections))
	return out, nil
}

// record tallies one job that reached Upsert: a refused one only counts as
// refused; any other is saved, and a crashed one is also counted as damaged.
func (s *storedJobs) record(acc *accumulator, src string, res Result) {
	if res.Crashed {
		s.crashed++
		acc.addDamage(src, 1, 0)
		slog.Warn("ingest: job stored with unknown features", "source", src, "url", logLink(res.URL))
	}
	acc.addOutcome(src, res.Outcome)
	if res.Outcome != OutcomeRejected {
		s.saved++
		s.urls = append(s.urls, res.URL)
	}
}

// storeOne resolves one job's company and upserts it.
func storeOne(ctx context.Context, deps Deps, q *store.Queries, task Task, raw source.RawJob) (Result, error) {
	raw = sanitizeRaw(raw)
	companyID, err := companyIDFor(ctx, q, task, raw)
	if err != nil {
		return Result{}, err
	}
	company := cmp.Or(raw.EmployerName, task.Company.Name)
	opts := []UpsertOption{WithSettings(deps.Settings, deps.SettingsSetID, deps.Now()), WithCompanyName(company)}
	return Upsert(ctx, deps.DB, deps.Validator, companyID, raw, deps.Limits, deps.parsing(), opts...)
}

// companyIDFor resolves the company id Upsert needs: a curated company's
// id, already known from task.Company, or -- for a board-kind task -- the
// discovered employer's id, from raw.EmployerName via RecordBoardEmployer
// (company.go), computed once per job since a board reply names its
// employer per posting, never once for the whole board.
func companyIDFor(ctx context.Context, q *store.Queries, task Task, raw source.RawJob) (pgtype.UUID, error) {
	if task.Company.ID.Valid {
		return task.Company.ID, nil
	}
	c, err := RecordBoardEmployer(ctx, q, task.Source, raw.EmployerName)
	if err != nil {
		return pgtype.UUID{}, err
	}
	return c.ID, nil
}

// finishSources writes FinishSourceRun for every source in active (in
// its given order) from acc's final tally, and returns the assembled
// Result together with the subset of active that did not finish 'ok' --
// the names RunIngestion's own returned error reports (T054).
func finishSources(
	ctx context.Context, q *store.Queries, active []string, acc *accumulator, startedAt, doneAt time.Time,
) (RunResult, []string) {
	var result RunResult
	var failed []string
	for _, src := range active {
		t := acc.snapshot(src)
		outcome, errText := classify(t)
		arg := store.FinishSourceRunParams{
			Source:     src,
			StartedAt:  pgtype.Timestamptz{Time: startedAt, Valid: true},
			Outcome:    outcome,
			Returned:   int32(t.returned), //nolint:gosec // bounded by one run's postings, never near int32's range
			Stored:     int32(t.stored),   //nolint:gosec // bounded by one run's postings, never near int32's range
			Updated:    int32(t.updated),  //nolint:gosec // bounded by one run's postings, never near int32's range
			Rejected:   int32(t.rejected), //nolint:gosec // bounded by one run's postings, never near int32's range
			FinishedAt: pgtype.Timestamptz{Time: cmp.Or(t.finishedAt, doneAt), Valid: true},
			Error:      optionalText(errText),
		}
		t.storeFailuresIn(&arg)
		if finishErr := q.FinishSourceRun(ctx, arg); finishErr != nil {
			slog.Error("ingest: run: finish source run failed", "source", src, "error_type", errType(finishErr))
		}

		result.Sources = append(result.Sources, SourceOutcome{
			Source: src, Outcome: outcome, Error: errText,
			Returned: t.returned, Stored: t.stored, Updated: t.updated, Rejected: t.rejected,
			Crashed: t.crashed, Unsaved: t.unsaved, Skipped: t.skipped,
		})
		if t.skipped > 0 {
			slog.Info("ingest: run: tasks skipped by robots.txt", "source", src, "skipped", t.skipped)
		}
		if t.crashed > 0 || t.unsaved > 0 {
			slog.Warn("ingest: run: damaged jobs", "source", src, "crashed", t.crashed, "unsaved", t.unsaved)
		}
		if outcome != "ok" {
			failed = append(failed, src)
		}
	}
	result.Targets = acc.targetsSnapshot()
	return result, failed
}

// classify decides one source's outcome from its tally (T053 step 3): no
// failure and no damaged job is 'ok' with no error; a failure with nothing
// ever succeeding is 'failed'; a failure alongside at least one success --
// whether that is a second company answering while a first one did not,
// or the same board-kind task's earlier pages answering before a later
// one failed -- is 'partial'. A crashed or unsaved job is a failure too: a
// source that lost any job is never 'ok'. A non-'ok' outcome always carries
// a non-empty, length-bounded error text (source_runs' own check
// constraint; T053 steps 4-5), and when jobs were damaged the two counts
// come first, so the cut keeps them. A source with tasks of which none were
// dispatched (the run was cut short) is 'not_reached'; with some dispatched it
// is 'partial', and either way the error says "not reached: N tasks".
func classify(t sourceTally) (outcome, errText string) {
	if t.undispatched > 0 && t.dispatched == 0 {
		return "not_reached", notReachedText(t)
	}
	damaged := t.crashed > 0 || t.unsaved > 0
	if !t.anyFailure && !damaged && t.undispatched == 0 {
		return "ok", ""
	}
	text := truncateError(failureText(t, damaged))
	if !t.anySuccess && t.undispatched == 0 {
		return outcomeFailed, text
	}
	return outcomePartial, text
}

// failureText is the error text of a source that is not ok: the tasks not reached first, then the damaged-job counts,
// then each failure, so truncation keeps the first two.
func failureText(t sourceTally, damaged bool) string {
	failures := t.failures
	if t.undispatched > 0 {
		failures = append([]string{notReachedText(t)}, failures...)
	}
	text := strings.Join(failures, "; ")
	if damaged {
		text = strings.TrimSuffix(
			fmt.Sprintf("crashed jobs: %d; unsaved jobs: %d; %s", t.crashed, t.unsaved, text),
			"; ",
		)
	}
	return text
}

// notReachedText is the error text of tasks the run never dispatched.
func notReachedText(t sourceTally) string {
	return fmt.Sprintf("not reached: %d tasks", t.undispatched)
}

// truncateError clips s to maxErrorChars on a rune boundary. The failure
// text is already the safe form (safeErrorText: task, error type and the
// context's own error, never an error's message), but it grows with the
// number of failed targets and must never reach the database unbounded.
func truncateError(s string) string {
	r := []rune(s)
	if len(r) <= maxErrorChars {
		return s
	}
	return string(r[:maxErrorChars])
}

// newAccumulator returns an empty accumulator; now stamps each failed target.
func newAccumulator(now func() time.Time) *accumulator {
	return &accumulator{now: now, sources: make(map[string]*sourceTally)}
}

// ensure returns src's tally, creating an empty one on first use -- so a
// source with zero tasks today still gets a tally (and so a row) rather
// than being absent from the accumulator entirely.
func (a *accumulator) ensure(src string) *sourceTally {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ensureLocked(src)
}

func (a *accumulator) ensureLocked(src string) *sourceTally {
	t, ok := a.sources[src]
	if !ok {
		t = &sourceTally{}
		a.sources[src] = t
	}
	return t
}

// dispatch, undispatch and finish count a source's tasks that started, never started, and finished (at).
func (a *accumulator) dispatch(src string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ensureLocked(src).dispatched++
}

func (a *accumulator) undispatch(src string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ensureLocked(src).undispatched++
}

func (a *accumulator) finish(src string, at time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if t := a.ensureLocked(src); at.After(t.finishedAt) {
		t.finishedAt = at
	}
}

// undispatchedTotal is the number of tasks, over every source, the run never started.
func (a *accumulator) undispatchedTotal() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, t := range a.sources {
		n += t.undispatched
	}
	return n
}

// addOutcome tallies one posting's Upsert outcome against src: a new
// posting counts as stored, a changed or reopened one as updated (both
// mean "the source's record of this posting changed"; data-model.md's
// own "updated" column has no separate bucket for a reopen), a rejected
// one as rejected, and an unchanged posting advances no counter here --
// source_runs has no column for it (its content is implied by
// returned - stored - updated - rejected).
func (a *accumulator) addOutcome(src string, outcome Outcome) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t := a.ensureLocked(src)
	switch outcome {
	case OutcomeStored:
		t.stored++
	case OutcomeUpdated, OutcomeReopened:
		t.updated++
	case OutcomeRejected:
		t.rejected++
	case OutcomeUnchanged:
		// no column tracks this bucket; see the comment above.
	}
}

// addDamage adds one task's crashed and unsaved jobs to src's tally.
func (a *accumulator) addDamage(src string, crashed, unsaved int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t := a.ensureLocked(src)
	t.crashed += crashed
	t.unsaved += unsaved
}

// addReturned adds n to src's "postings the source returned" count: the
// jobs an adapter translated plus the rejections it reported, since both
// were present in the reply (data-model.md's own description of
// "returned").
func (a *accumulator) addReturned(src string, n int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ensureLocked(src).returned += n
}

// succeed records task as having completed fully and successfully: a
// success for its source, and a trusted verdict naming the URLs it
// returned.
func (a *accumulator) succeed(task Task, urls []string) {
	a.mu.Lock()
	a.ensureLocked(task.Source).anySuccess = true
	a.mu.Unlock()
	a.addTrust(task, true, urls)
}

// fail records task as a total failure -- nothing of it succeeded: a
// failure for its source and no success, the failure logged once, and an
// untrusted verdict with no URLs. err's message is never used, because
// it can quote a reply or a database value: only the safe form of it is
// logged and recorded (safeErrorText).
func (a *accumulator) fail(task Task, err error) {
	a.recordFailure(task, err)
	a.addTrust(task, false, nil)
}

// partialFail records task as having collected something before
// failing -- a board's earlier pages, say -- so it counts as BOTH a
// success and a failure for its source (T053 step 3's own "partial"
// case; see sourceTally's comment). What it did collect was already
// stored by the caller before this is called; the trust verdict is
// still untrusted with no URLs, since an incomplete walk must never
// read as "that's everything this target published" (finding A1).
func (a *accumulator) partialFail(task Task, err error) {
	a.mu.Lock()
	a.ensureLocked(task.Source).anySuccess = true
	a.mu.Unlock()
	a.recordFailure(task, err)
	a.addTrust(task, false, nil)
}

// recordFailure marks src's tally as having seen at least one failure
// and appends the failure text, shared by fail and partialFail. A request
// robots.txt refused is a skip instead: counted and logged at INFO, never a
// failure, so it cannot make the source fail or trip the ingest alarm.
func (a *accumulator) recordFailure(task Task, err error) {
	a.mu.Lock()
	t := a.ensureLocked(task.Source)
	var refused *source.DisallowedError
	if errors.As(err, &refused) {
		t.skipped++
		a.mu.Unlock()
		slog.Info("ingest: run: task skipped by robots.txt", "source", task.Source, "target", task.Target,
			"path", logPath(refused.Path))
		return
	}
	t.anyFailure = true
	safe := safeErrorText(err)
	t.failures = append(t.failures, fmt.Sprintf("%s: %s", task, safe))
	t.addTargetFailure(task, err, a.now())
	a.mu.Unlock()
	slog.Warn("ingest: run: task failed", "source", task.Source, "target", task.Target, "error", safe)
}

// safeErrorText is the only form in which a task's error is logged, returned or
// stored. An error's own text can carry what a source's reply or a database
// quoted (an employer name, a posting's title), and no list of known errors can
// promise otherwise, so the text is never used: only the type of the innermost
// error and the context's own error (deadline exceeded or canceled), which are
// fixed words. The task, which names curated data only, is added by the caller.
func safeErrorText(err error) string {
	text := "error type " + errType(err) + "; kind " + errKind(err)
	for _, ctxErr := range []error{context.DeadlineExceeded, context.Canceled} {
		if errors.Is(err, ctxErr) {
			text += "; " + ctxErr.Error()
		}
	}
	return text
}

// addTrust appends task's per-target trust verdict.
func (a *accumulator) addTrust(task Task, trusted bool, urls []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.targets = append(a.targets, TargetTrust{
		Source: task.Source, Target: task.trustTarget(), Trusted: trusted, URLs: urls,
	})
}

// snapshot returns a copy of src's tally (ensure never mutates the
// original's slice header concurrently with a reader) once the pool has
// finished and no further writer can race it.
func (a *accumulator) snapshot(src string) sourceTally {
	a.mu.Lock()
	defer a.mu.Unlock()
	return *a.ensureLocked(src)
}

// targetsSnapshot returns a copy of every trust verdict recorded so far.
func (a *accumulator) targetsSnapshot() []TargetTrust {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]TargetTrust(nil), a.targets...)
}
