// Tests for the per-source run record that the admin overview reads (v0-40 WP01, FR-007, FR-008, FR-012, FR-013):
// a source's time is its own finish, a run that was overtaken cannot overwrite a newer run's row, and the tasks a cut
// short run never dispatched are recorded as not reached, then retried the same day.
package ingest_test

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// runOneAtATimeLimitsYAML enables greenhouse and lever with one worker, so the second source's task waits for a slot
// and a cancellation lands before it is dispatched.
const runOneAtATimeLimitsYAML = `
run:
  global_concurrency: 1
  per_host_concurrency: 1
  request_timeout: 5s
  task_timeout: 5s
  max_attempts: 1
  excerpt_max_chars: 1200
  user_agent_contact: hola@techlatam.dev
sources:
  - key: greenhouse
    kind: ats
    host: boards-api.greenhouse.io
    rate: { requests: 1000, per: 1s }
    enabled: true
  - key: lever
    kind: ats
    host: api.lever.co
    rate: { requests: 1000, per: 1s }
    enabled: true
  - key: ashby
    kind: ats
    host: api.ashbyhq.com
    rate: { requests: 1000, per: 1s }
    enabled: false
  - key: getonbrd
    kind: board
    host: www.getonbrd.com
    rate: { requests: 1000, per: 1s }
    attribution: Get on Board
    enabled: false
`

const runTwoCompaniesYAML = `
- name: Acme GH
  source: greenhouse
  board: acme-gh
- name: Acme LV
  source: lever
  board: acme-lv
`

// waitFor polls cond for up to five seconds.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatal("condition not reached within 5s")
}

// runStatusTasks builds the tasks for runTwoCompaniesYAML under limitsYAML.
func runStatusTasks(
	ctx context.Context, t *testing.T, q *store.Queries, limitsYAML, companies string,
) ([]ingest.Task, source.Limits) {
	t.Helper()
	set, lim := runFixtureSet(t, companies, limitsYAML)
	curated, err := ingest.CompaniesFrom(ctx, q, set, lim)
	if err != nil {
		t.Fatalf("CompaniesFrom() = %v, want nil", err)
	}
	tasks, err := ingest.BuildTasks(curated, lim)
	if err != nil {
		t.Fatalf("BuildTasks() = %v, want nil", err)
	}
	return tasks, lim
}

// FR-012: bug 4's cause. Run A starts at 15:20 and is still fetching when run B starts at 15:31 (the 15-minute
// Lambda leaves room for it), B fetches and finishes, then A finishes. A's finish used to overwrite B's row with
// A's own start time, so the overview kept reading 15:20 after a 15:31 run that did fetch.
func TestRunIngestion_AnOverlappedRunCannotOverwriteANewerRunsRow(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)
	q := store.New(pool)

	release := make(chan struct{})
	var calls atomic.Int32
	inner := runGreenhouseHandler(0, nil, nil)
	ghSrv := runServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("questions") != "true" && calls.Add(1) == 1 {
			<-release // run A's request is held until run B is done
		}
		inner(w, r)
	})
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})

	tasks, lim := runStatusTasks(
		ctx,
		t,
		q,
		runGreenhouseOnlyLimitsYAML,
		"- name: Acme GH\n  source: greenhouse\n  board: acme-gh\n",
	)

	runA := time.Date(2026, 12, 10, 15, 20, 0, 0, time.UTC)
	runB := runA.Add(11 * time.Minute)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = ingest.RunIngestion(ctx, tasks, runDeps(t, lim, pool, newRunClock(runA).Now))
	}()

	// Wait until A has opened its row and is blocked in its request.
	waitFor(t, func() bool { return calls.Load() == 1 })

	if _, err := ingest.RunIngestion(ctx, tasks, runDeps(t, lim, pool, newRunClock(runB).Now)); err != nil {
		t.Fatalf("run B = %v, want nil", err)
	}
	close(release)
	<-done

	row, err := q.GetSourceRun(ctx, "greenhouse")
	if err != nil {
		t.Fatalf("GetSourceRun() = %v", err)
	}
	if !row.FinishedAt.Valid || row.FinishedAt.Time.Before(runB) {
		t.Errorf(
			"finished_at = %v, want run B's (>= %v): the older run overwrote the newer run's row",
			row.FinishedAt,
			runB,
		)
	}
	if !row.StartedAt.Time.Equal(runB) {
		t.Errorf("started_at = %v, want run B's %v", row.StartedAt.Time, runB)
	}
}

// FR-013: a source's finished_at is when its own part finished, not the run's start.
func TestRunIngestion_FinishedAtIsTheSourcesOwnFinish(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)
	q := store.New(pool)

	start := time.Date(2026, 12, 10, 15, 20, 0, 0, time.UTC)
	clock := newRunClock(start)
	inner := runGreenhouseHandler(0, nil, nil)
	ghSrv := runServer(t, func(w http.ResponseWriter, r *http.Request) {
		clock.Advance(3 * time.Minute) // the source takes three minutes
		inner(w, r)
	})
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})
	tasks, lim := runStatusTasks(
		ctx,
		t,
		q,
		runGreenhouseOnlyLimitsYAML,
		"- name: Acme GH\n  source: greenhouse\n  board: acme-gh\n",
	)

	if _, err := ingest.RunIngestion(ctx, tasks, runDeps(t, lim, pool, clock.Now)); err != nil {
		t.Fatalf("RunIngestion() = %v, want nil", err)
	}
	row, err := q.GetSourceRun(ctx, "greenhouse")
	if err != nil {
		t.Fatalf("GetSourceRun() = %v", err)
	}
	if want := start.Add(3 * time.Minute); row.FinishedAt.Time.Before(want) {
		t.Errorf(
			"finished_at = %v, want its own finish (>= %v), not the run's start %v",
			row.FinishedAt.Time,
			want,
			start,
		)
	}
}

// FR-007, FR-009, SC-002: a run cut short leaves source X not_reached; a same-day rerun dispatches X.
func TestRunIngestion_ACutShortRunLeavesNotReachedThenASameDayRerunDispatchesIt(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)
	q := store.New(pool)

	ghCounter, lvCounter := &runCounter{}, &runCounter{}
	ghSrv := runServer(t, runGreenhouseHandler(400*time.Millisecond, ghCounter, nil))
	lvSrv := runServer(t, runLeverHandler(0, lvCounter, nil))
	runDialRoutes(t, map[string]string{
		"boards-api.greenhouse.io": ghSrv.Listener.Addr().String(),
		"api.lever.co":             lvSrv.Listener.Addr().String(),
	})
	tasks, lim := runStatusTasks(ctx, t, q, runOneAtATimeLimitsYAML, runTwoCompaniesYAML)

	clock := newRunClock(time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC))
	deps := runDeps(t, lim, pool, clock.Now)

	cutCtx, cancel := context.WithCancel(ctx)
	time.AfterFunc(100*time.Millisecond, cancel) // greenhouse is in flight; lever still waits for the one worker
	result, err := ingest.RunIngestion(cutCtx, tasks, deps)
	if err == nil {
		t.Error("RunIngestion() = nil, want an error naming the sources that did not finish")
	}

	lv := runSourceOutcome(t, result, "lever")
	if lv.Outcome != "not_reached" || lv.Error != "not reached: 1 tasks" {
		t.Fatalf("lever = %q %q, want not_reached with %q", lv.Outcome, lv.Error, "not reached: 1 tasks")
	}
	if got := lvCounter.total.Load(); got != 0 {
		t.Fatalf("lever requests = %d, want 0 in the cut-short run", got)
	}
	row, err := q.GetSourceRun(ctx, "lever")
	if err != nil || row.Outcome != "not_reached" || !strings.HasPrefix(row.Error.String, "not reached: ") {
		t.Fatalf(
			"lever row = %q %q err=%v, want not_reached: the cancelled run must still write it",
			row.Outcome,
			row.Error.String,
			err,
		)
	}

	clock.Advance(20 * time.Minute) // the same UTC day
	rerun, err := ingest.RunIngestion(ctx, tasks, deps)
	if err != nil {
		t.Fatalf("same-day rerun = %v, want nil", err)
	}
	if got := lvCounter.total.Load(); got != 1 {
		t.Errorf("lever requests after the rerun = %d, want 1: a not_reached source is retried the same day", got)
	}
	if lv := runSourceOutcome(t, rerun, "lever"); lv.Outcome != "ok" {
		t.Errorf("lever after the rerun = %q, want ok", lv.Outcome)
	}
	row, _ = q.GetSourceRun(ctx, "lever")
	if row.Outcome != "ok" || row.FinishedAt.Time.Before(clock.Now()) {
		t.Errorf(
			"lever row = %q finished %v, want ok at the rerun's time %v",
			row.Outcome,
			row.FinishedAt.Time,
			clock.Now(),
		)
	}
}

// FR-007: some tasks of a source dispatched and some not is partial, with the count.
func TestRunIngestion_ACutShortRunLeavesPartialWhenSomeTasksRan(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)
	q := store.New(pool)

	ghSrv := runServer(t, runGreenhouseHandler(400*time.Millisecond, nil, nil))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})
	tasks, lim := runStatusTasks(
		ctx,
		t,
		q,
		runOneAtATimeLimitsYAML,
		"- name: A\n  source: greenhouse\n  board: a\n"+
			"- name: B\n  source: greenhouse\n  board: b\n"+
			"- name: C\n  source: greenhouse\n  board: c\n",
	)

	cutCtx, cancel := context.WithCancel(ctx)
	time.AfterFunc(100*time.Millisecond, cancel)
	result, _ := ingest.RunIngestion(
		cutCtx,
		tasks,
		runDeps(t, lim, pool, newRunClock(time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC)).Now),
	)

	gh := runSourceOutcome(t, result, "greenhouse")
	if gh.Outcome != "partial" || !strings.Contains(gh.Error, "not reached: 2 tasks") {
		t.Errorf("greenhouse = %q %q, want partial containing %q", gh.Outcome, gh.Error, "not reached: 2 tasks")
	}
}

// A source with no tasks stays ok: there was nothing to reach.
func TestRunIngestion_ASourceWithNoTasksStaysOk(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)
	q := store.New(pool)
	tasks, lim := runStatusTasks(ctx, t, q, runOneAtATimeLimitsYAML, "- name: A\n  source: greenhouse\n  board: a\n")

	ghSrv := runServer(t, runGreenhouseHandler(400*time.Millisecond, nil, nil))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})
	cutCtx, cancel := context.WithCancel(ctx)
	time.AfterFunc(100*time.Millisecond, cancel)
	result, _ := ingest.RunIngestion(
		cutCtx,
		tasks,
		runDeps(t, lim, pool, newRunClock(time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC)).Now),
	)
	if lv := runSourceOutcome(t, result, "lever"); lv.Outcome != "ok" {
		t.Errorf("lever (no tasks) = %q, want ok", lv.Outcome)
	}
}

// FR-008: a same-day resume skip is recorded in last_skipped_at and changes nothing else in the row.
func TestRunIngestion_ASkipIsRecordedInLastSkippedAt(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)
	q := store.New(pool)
	ghSrv := runServer(t, runGreenhouseHandler(0, nil, nil))
	runDialRoutes(t, map[string]string{"boards-api.greenhouse.io": ghSrv.Listener.Addr().String()})
	tasks, lim := runStatusTasks(
		ctx,
		t,
		q,
		runGreenhouseOnlyLimitsYAML,
		"- name: A\n  source: greenhouse\n  board: a\n",
	)

	clock := newRunClock(time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC))
	deps := runDeps(t, lim, pool, clock.Now)
	if _, err := ingest.RunIngestion(ctx, tasks, deps); err != nil {
		t.Fatalf("first run = %v", err)
	}
	first, _ := q.GetSourceRun(ctx, "greenhouse")
	if first.LastSkippedAt.Valid {
		t.Fatalf("last_skipped_at = %v after a run that fetched, want NULL", first.LastSkippedAt)
	}
	clock.Advance(11 * time.Minute)
	if _, err := ingest.RunIngestion(ctx, tasks, deps); err != nil {
		t.Fatalf("second run = %v", err)
	}
	got, _ := q.GetSourceRun(ctx, "greenhouse")
	if !got.LastSkippedAt.Valid || !got.LastSkippedAt.Time.Equal(clock.Now()) {
		t.Errorf("last_skipped_at = %v, want the skipping run's time %v", got.LastSkippedAt, clock.Now())
	}
	if !got.FinishedAt.Time.Equal(first.FinishedAt.Time) || got.Outcome != first.Outcome {
		t.Errorf(
			"a skip changed the finish record: %v %q, was %v %q",
			got.FinishedAt,
			got.Outcome,
			first.FinishedAt,
			first.Outcome,
		)
	}
}
