package ingest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/platform/db"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing/tracingtest"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

// runFinishedLines is the "ingest run finished" lines (the contract the SLO metric filters read).
func runFinishedLines(t *testing.T, raw []byte) []map[string]any {
	t.Helper()

	var out []map[string]any

	for _, line := range bytes.Split(raw, []byte("\n")) {
		var m map[string]any
		if json.Unmarshal(line, &m) == nil && m["msg"] == "ingest run finished" {
			out = append(out, m)
		}
	}

	return out
}

// SC-002: one run is one trace, a run span with one child per source task carrying its source and outcome and the
// task's own database queries below it; and the run writes its summary line with the failed share.
func TestTracing_RunIsOneTraceWithOneSpanPerSourceTask(t *testing.T) {
	ctx := context.Background()
	_ = runFreshSchema(ctx, t) // resets the test database; the traced pool below reads the same one

	rec := &tracingtest.Recorder{}

	pool, closePool, err := db.NewWithTracer(ctx, &config.Config{DatabaseURL: testdb.DSN(t)}, rec)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(closePool)

	var logs bytes.Buffer

	old := slog.Default()

	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	ghSrv := runServer(t, runGreenhouseHandler(0, nil, nil))
	lvSrv := runServer(
		t,
		func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
	)
	runDialRoutes(t, map[string]string{
		"boards-api.greenhouse.io": ghSrv.Listener.Addr().String(),
		"api.lever.co":             lvSrv.Listener.Addr().String(),
	})

	tasks, lim := runStatusTasks(ctx, t, store.New(pool), runOneAtATimeLimitsYAML, runTwoCompaniesYAML)
	deps := runDeps(t, lim, pool, newRunClock(time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC)).Now)
	deps.Tracer = rec

	if _, err = ingest.RunIngestion(ctx, tasks, deps); err == nil {
		t.Fatal("RunIngestion() = nil, want the failing source reported")
	}

	runs := rec.Named("ingest run")
	if len(runs) != 1 || !runs[0].Ended || runs[0].Parent != nil {
		t.Fatalf("run spans = %+v, want one ended root span", runs)
	}

	outcomes := map[string]string{}

	for _, task := range rec.Named("ingest task") {
		if task.Parent != runs[0] || !task.Ended {
			t.Errorf("task span %v is not an ended child of the run span", task.Attrs)
		}

		outcomes[task.Attrs[tracing.KeySource]] = task.Attrs[tracing.KeyOutcome]

		if len(task.Attrs) != 2 {
			t.Errorf("task span attrs = %v, want only source and outcome", task.Attrs)
		}
	}

	if len(outcomes) != 2 || outcomes["greenhouse"] != "ok" || outcomes["lever"] != "failed" {
		t.Errorf("task outcomes = %v, want greenhouse ok and lever failed", outcomes)
	}

	underATask := 0

	for _, sp := range rec.Named("db") {
		if sp.Parent != nil && sp.Parent.Name == "ingest task" {
			underATask++
		}
	}

	if underATask == 0 {
		t.Error("no database span is below a task span")
	}

	lines := runFinishedLines(t, logs.Bytes())
	if len(lines) != 1 {
		t.Fatalf(`"ingest run finished" lines = %d, want 1`, len(lines))
	}

	got := lines[0]
	if got["sources_total"] != float64(2) || got["sources_failed"] != float64(1) ||
		got["sources_failed_pct"] != float64(50) {
		t.Errorf("summary line = %v, want 2 sources, 1 failed, 50 percent", got)
	}

	if secs, isNumber := got["duration_s"].(float64); !isNumber || secs < 0 {
		t.Errorf("duration_s = %v, want a number", got["duration_s"])
	}
}

// With nothing to run the share is 0, never a division by zero.
func TestTracing_RunWithNoSourcesLogsZeroPercent(t *testing.T) {
	ctx := context.Background()
	pool := runFreshSchema(ctx, t)

	var logs bytes.Buffer

	old := slog.Default()

	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	tasks, lim := runStatusTasks(ctx, t, store.New(pool), runOneAtATimeLimitsYAML, runTwoCompaniesYAML)
	deps := runDeps(t, lim, pool, newRunClock(time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC)).Now)
	deps.Only = "ashby" // not enabled: no source runs

	_, _ = ingest.RunIngestion(ctx, tasks, deps)

	lines := runFinishedLines(t, logs.Bytes())
	if len(lines) != 1 || lines[0]["sources_total"] != float64(0) || lines[0]["sources_failed_pct"] != float64(0) {
		t.Errorf("lines = %v, want one line with 0 sources and 0 percent", lines)
	}
}
