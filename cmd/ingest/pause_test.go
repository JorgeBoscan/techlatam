package main

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/ingest/pass"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const skipLine = "ingest: the service is paused; skipping this run"

// pauseRun is one real run() over a migrated database with the pass swapped for a counter and the log captured.
type pauseRun struct {
	dsn    string
	pool   *pgxpool.Pool
	passes int
	logs   *bytes.Buffer
}

func TestPausedCause(t *testing.T) {
	yes := func(context.Context) bool { return true }
	no := func(context.Context) bool { return false }

	for _, tc := range []struct {
		name         string
		manual, trip func(context.Context) bool
		want         string
	}{
		{"neither", no, no, ""},
		{"manual", yes, no, "manual"},
		{"cost ceiling", no, yes, "cost_ceiling"},
		{"both", yes, yes, "both"},
	} {
		if got := pausedCause(context.Background(), tc.manual, tc.trip); got != tc.want {
			t.Errorf("%s: cause %q, want %q", tc.name, got, tc.want)
		}
	}
}

func newPauseRun(t *testing.T) *pauseRun {
	t.Helper()

	dsn := testdb.Fresh(t)

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	p := &pauseRun{dsn: dsn, pool: pool, logs: &bytes.Buffer{}}

	env := ingestEnv()
	env["DATABASE_URL"] = dsn
	setEnv(t, env)

	previousPass, previousOut := passRun, logWriter
	passRun = func(context.Context, *pgxpool.Pool, io.Writer, pass.Options) error { p.passes++; return nil }
	logWriter = p.logs

	t.Cleanup(func() { passRun, logWriter = previousPass, previousOut })

	return p
}

func (p *pauseRun) run(t *testing.T) {
	t.Helper()

	if err := run(context.Background(), noParameter, pass.Options{}); err != nil {
		t.Fatalf("run = %v, want nil (a skipped run is not a failure)", err)
	}
}

func (p *pauseRun) openTrip(t *testing.T) {
	t.Helper()

	if _, err := p.pool.Exec(context.Background(), `INSERT INTO cost_ceiling_trips (month, spend_usd, ceiling_usd)
		VALUES (date_trunc('month', now()), 11, 10)`); err != nil {
		t.Fatal(err)
	}
}

// activateManualPause makes the active settings say `paused: true`.
func (p *pauseRun) activateManualPause(t *testing.T) {
	t.Helper()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	m := fstest.MapFS{}
	sample := os.DirFS("../../data-sample")

	err = fs.WalkDir(sample, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		raw, readErr := fs.ReadFile(sample, path)
		if path == "settings/global.yaml" {
			raw = []byte(strings.Replace(string(raw), "paused: false", "paused: true", 1))
		}

		m[path] = &fstest.MapFile{Data: raw}

		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err = settings.NewStore(p.pool, v).Activate(
		context.Background(), m, "local:test", "cli:test", "settings.load"); err != nil {
		t.Fatalf("activate: %v", err)
	}
}

// FR-015 (FULL, cost): with the manual flag on, a run collects nothing, exits 0 and says why.
func TestRun_SkipsUnderTheManualPause(t *testing.T) {
	p := newPauseRun(t)
	p.activateManualPause(t)
	p.run(t)

	if p.passes != 0 {
		t.Errorf("the pass ran %d times under the manual pause", p.passes)
	}

	if !strings.Contains(p.logs.String(), skipLine) || !strings.Contains(p.logs.String(), `"cause":"manual"`) ||
		!strings.Contains(p.logs.String(), `"level":"INFO"`) {
		t.Errorf("want one INFO line naming the cause manual: %s", p.logs)
	}
}

// FR-015 (FULL, cost): with an open cost-ceiling trip, a run collects nothing, exits 0 and says why.
func TestRun_SkipsUnderTheCostCeilingTrip(t *testing.T) {
	p := newPauseRun(t)
	p.openTrip(t)
	p.run(t)

	if p.passes != 0 {
		t.Errorf("the pass ran %d times under an open trip", p.passes)
	}

	if !strings.Contains(p.logs.String(), skipLine) || !strings.Contains(p.logs.String(), `"cause":"cost_ceiling"`) {
		t.Errorf("want the skip line naming the cause cost_ceiling: %s", p.logs)
	}
}

func TestRun_SkipsUnderBothPausesAndNamesBoth(t *testing.T) {
	p := newPauseRun(t)
	p.activateManualPause(t)
	p.openTrip(t)
	p.run(t)

	if p.passes != 0 || !strings.Contains(p.logs.String(), `"cause":"both"`) {
		t.Errorf("passes %d, logs %s", p.passes, p.logs)
	}
}

// Neither pause: the run goes ahead, once, with no skip line.
func TestRun_RunsWhenNeitherPauseIsOn(t *testing.T) {
	p := newPauseRun(t)
	p.run(t)

	if p.passes != 1 || strings.Contains(p.logs.String(), skipLine) {
		t.Errorf("passes %d, logs %s; want one pass and no skip line", p.passes, p.logs)
	}
}

// A resumed trip does not skip: only an unresolved one does.
func TestRun_ARunAfterTheResumeGoesAhead(t *testing.T) {
	p := newPauseRun(t)
	p.openTrip(t)

	if _, err := p.pool.Exec(context.Background(), "UPDATE cost_ceiling_trips SET resumed_at = now()"); err != nil {
		t.Fatal(err)
	}

	p.run(t)

	if p.passes != 1 {
		t.Errorf("passes %d after a resume, want 1", p.passes)
	}
}

// A pause state that cannot be read counts as not paused (the API's fail safe): collection must not stop silently
// because a table is unreadable. The warning carries no database text.
func TestRun_AStateReadErrorLetsTheRunGoAhead(t *testing.T) {
	p := newPauseRun(t)

	if _, err := p.pool.Exec(context.Background(), "DROP TABLE cost_ceiling_trips"); err != nil {
		t.Fatal(err)
	}

	p.run(t)

	if p.passes != 1 {
		t.Errorf("passes %d with an unreadable trip state, want 1", p.passes)
	}

	if !strings.Contains(p.logs.String(), `"level":"WARN"`) || strings.Contains(p.logs.String(), "cost_ceiling_trips") {
		t.Errorf("want a warning with no database text: %s", p.logs)
	}
}
