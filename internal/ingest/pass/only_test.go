package pass

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
)

// scheduledEvent is the default event EventBridge sends the ingest function: the daily rule has no `input`, so Lambda
// receives this, with a top-level "source". It is why the re-run field is `rerun_source`, not `source`.
const scheduledEvent = `{"version":"0","id":"53dc4d37-cffa-4f76-80c9-8b7d4a4d2eaa","detail-type":"Scheduled Event",` +
	`"source":"aws.events","account":"123456789012","time":"2026-12-16T06:00:00Z","region":"us-east-1",` +
	`"resources":["arn:aws:events:us-east-1:123456789012:rule/x"],"detail":{}}`

func runRows(ctx context.Context, t *testing.T, pool *pgxpool.Pool) map[string]string {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT source, row_to_json(r)::text FROM source_runs r`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var source, row string
		if err = rows.Scan(&source, &row); err != nil {
			t.Fatal(err)
		}
		out[source] = row
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// seedRun writes a finished, ok source_runs row, with the last-skipped time that makes it recognisable.
func seedRun(ctx context.Context, t *testing.T, pool *pgxpool.Pool, source string, finished time.Time) {
	t.Helper()
	_, err := pool.Exec(ctx, `INSERT INTO source_runs (source, started_at, finished_at, outcome, last_skipped_at)
		VALUES ($1, $2, $2, 'ok', $2)`, source, finished)
	if err != nil {
		t.Fatal(err)
	}
}

func enabledSources(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	set, id, err := activeSet(context.Background(), pool)
	if err != nil {
		t.Fatal(err)
	}
	deps, _, err := loadDeps(set, id, pool)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, s := range deps.Limits.Sources() {
		if s.Enabled {
			keys = append(keys, s.Key)
		}
	}
	if len(keys) < 2 {
		t.Fatalf("the sample has %d enabled sources; these tests need at least two", len(keys))
	}
	return keys
}

// The daily run: the scheduled event decodes to no re-run source, and every enabled source gets a run row. This is
// the workspace's required test (research R2): a field named `source` would turn this into a run of "aws.events".
func TestRun_ScheduledEventRunsEveryEnabledSource(t *testing.T) {
	var ev Event
	if err := json.Unmarshal([]byte(scheduledEvent), &ev); err != nil {
		t.Fatal(err)
	}
	if ev.RerunSource != "" || ev.Options().Only != "" {
		t.Fatalf("the scheduled event decoded to a re-run of %q", ev.RerunSource)
	}
	pool := freshPool(t)
	requests := countingSources(t)
	activate(t, pool, sampleFS(t))
	ctx := context.Background()

	if err := Run(ctx, pool, &bytes.Buffer{}, ev.Options()); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	rows := runRows(ctx, t, pool)
	for _, key := range enabledSources(t, pool) {
		if rows[key] == "" {
			t.Errorf("enabled source %q has no run row after the daily run", key)
		}
	}
	if requests.Load() == 0 {
		t.Error("control: the run made no request")
	}
}

// A re-run event decodes to its source and runs that source only, even one that finished ok earlier today. Every
// other source's row is byte-equal afterwards: not started, not marked skipped.
func TestRun_OnlyRunsThatSourceAndLeavesTheOthersUntouched(t *testing.T) {
	var ev Event
	if err := json.Unmarshal([]byte(`{"rerun_source":"lever"}`), &ev); err != nil {
		t.Fatal(err)
	}
	pool := freshPool(t)
	requests := countingSources(t)
	activate(t, pool, sampleFS(t))
	ctx := context.Background()
	keys := enabledSources(t, pool)
	// Every enabled source "finished ok" just now (after the set was activated): the daily run would skip them all.
	finished := time.Now().UTC()
	for _, key := range keys {
		seedRun(ctx, t, pool, key, finished)
	}
	before := runRows(ctx, t, pool)

	if err := Run(ctx, pool, &bytes.Buffer{}, ev.Options()); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}

	after := runRows(ctx, t, pool)
	if after["lever"] == before["lever"] {
		t.Error("the re-run did not touch lever's row: the done-today skip was not bypassed")
	}
	for _, key := range keys {
		if key != "lever" && after[key] != before[key] {
			t.Errorf("source %q row changed:\nbefore %s\nafter  %s", key, before[key], after[key])
		}
	}
	if requests.Load() == 0 {
		t.Error("control: the re-run made no request")
	}
}

// A key that is not an enabled configured source (unknown, a URL, a path, empty-looking junk, or one the settings
// disabled) is a startup error naming no value, and nothing is started or requested.
func TestRun_OnlyRefusesAnythingButAnEnabledSource(t *testing.T) {
	disabled := sampleFS(t)
	disabled["settings/sites/lever.yaml"] = &fstest.MapFile{
		Data: append(disabled["settings/sites/lever.yaml"].Data, []byte("enabled: false\n")...),
	}
	for name, c := range map[string]struct {
		files fstest.MapFS
		only  string
	}{
		"unknown":  {sampleFS(t), "nonesuch"},
		"url":      {sampleFS(t), "https://evil.example/x"},
		"path":     {sampleFS(t), "../x"},
		"disabled": {disabled, "lever"},
	} {
		t.Run(name, func(t *testing.T) {
			pool := freshPool(t)
			requests := countingSources(t)
			activate(t, pool, c.files)
			ctx := context.Background()
			seedRun(ctx, t, pool, "greenhouse", time.Now().UTC())
			before := runRows(ctx, t, pool)

			err := Run(ctx, pool, &bytes.Buffer{}, Options{Only: c.only})

			if err == nil || exitCode(err) != exitStartupFailed {
				t.Fatalf("exit code %d for %v, want %d", exitCode(err), err, exitStartupFailed)
			}
			if err.Error() != "ingest: rerun_source is not an enabled source" {
				t.Errorf("error %q, want the fixed words naming no value", err)
			}
			if strings.Contains(err.Error(), c.only) {
				t.Errorf("the value reached the error: %q", err)
			}
			if requests.Load() != 0 {
				t.Error("requests were made for a refused source")
			}
			after := runRows(ctx, t, pool)
			if len(after) != len(before) || after["greenhouse"] != before["greenhouse"] {
				t.Errorf("source_runs changed: before %v after %v", before, after)
			}
		})
	}
}

// RunIngestion with Only reports, and so trusts for closing, that source's targets and no others: CloseMissed
// never judges another source's postings against a run that did not look at them.
func TestRunIngestion_OnlyReportsThatSourcesTargetsOnly(t *testing.T) {
	pool := freshPool(t)
	countingSources(t)
	activate(t, pool, sampleFS(t))
	ctx := context.Background()
	set, id, err := activeSet(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	deps, q, err := loadDeps(set, id, pool)
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := loadTasks(ctx, q, set, deps.Limits)
	if err != nil {
		t.Fatal(err)
	}
	deps.Only = "greenhouse"

	result, runErr := ingest.RunIngestion(ctx, tasks, deps)

	if runErr != nil {
		t.Fatalf("RunIngestion = %v", runErr)
	}
	if len(result.Sources) != 1 || result.Sources[0].Source != "greenhouse" {
		t.Errorf("sources reported: %+v, want greenhouse only", result.Sources)
	}
	if len(result.Targets) == 0 {
		t.Fatal("control: no target was reported, so the check below proves nothing")
	}
	for _, target := range result.Targets {
		if target.Source != "greenhouse" {
			t.Errorf("target of %q reported for a greenhouse re-run", target.Source)
		}
	}
}
