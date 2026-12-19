package pass

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

func TestEvent_RerunBoardBecomesTheBoardOption(t *testing.T) {
	var ev Event
	if err := json.Unmarshal([]byte(`{"rerun_source":"greenhouse","rerun_board":"cedro-data"}`), &ev); err != nil {
		t.Fatal(err)
	}
	if got := ev.Options(); got.Only != "greenhouse" || got.Board != "cedro-data" {
		t.Errorf("Options = %+v", got)
	}
}

// A board that is not an enabled target of the (overlaid) set for that source is a startup error naming no value,
// before any company is stored, any run record is opened or any request is made. This is the second check of a
// check: the first is the API's, so a forged event cannot fetch a value the set does not name.
func TestRun_BoardRefusesAnythingButAnEnabledTargetOfThatSource(t *testing.T) {
	for name, c := range map[string]Options{
		"url":                {Only: "greenhouse", Board: "https://evil.example/x"},
		"path":               {Only: "greenhouse", Board: "../x"},
		"host":               {Only: "greenhouse", Board: "evil.example"},
		"unknown id":         {Only: "greenhouse", Board: "nonesuch"},
		"other source":       {Only: "greenhouse", Board: "quetzal-labs"},
		"disabled by data":   {Only: "ashby", Board: "paused-co"},
		"disabled by admin":  {Only: "greenhouse", Board: "northwind-software"},
		"a board source":     {Only: "getonbrd", Board: "1234"},
		"a case difference":  {Only: "greenhouse", Board: "Cedro-Data"},
		"board with no only": {Board: "cedro-data"},
	} {
		t.Run(name, func(t *testing.T) {
			pool := freshPool(t)
			log := recordingSources(t)
			activate(t, pool, sampleFS(t))
			companyOverride(t, pool, "greenhouse", "northwind-software", "", false)
			ctx := context.Background()
			seedRun(ctx, t, pool, "greenhouse", time.Now().UTC())
			before := runRows(ctx, t, pool)

			err := Run(ctx, pool, &bytes.Buffer{}, c)

			if err == nil || exitCode(err) != exitStartupFailed {
				t.Errorf("exit code %d for %v, want %d", exitCode(err), err, exitStartupFailed)
			}
			if err != nil && c.Board != "" && strings.Contains(err.Error(), c.Board) {
				t.Errorf("the board reached the error: %q", err)
			}
			if n := log.count(); n != 0 {
				t.Errorf("%d requests were made for a refused board", n)
			}
			if after := runRows(
				ctx,
				t,
				pool,
			); len(after) != len(before) ||
				after["greenhouse"] != before["greenhouse"] {
				t.Errorf("source_runs changed: before %v after %v", before, after)
			}
			var companies int
			if err = pool.QueryRow(ctx, `SELECT count(*) FROM companies`).
				Scan(&companies); err != nil ||
				companies != 0 {
				t.Errorf("%d companies stored before the refusal (%v)", companies, err)
			}
		})
	}
}

func seedOpenJob(ctx context.Context, t *testing.T, pool *pgxpool.Pool, board string) {
	t.Helper()
	seedClosingJob(ctx, t, store.New(pool), ingest.TargetTrust{Source: "greenhouse", Target: board})
}

func missedRuns(ctx context.Context, t *testing.T, pool *pgxpool.Pool) map[string]int {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT c.board, j.missed_runs FROM jobs j JOIN companies c ON c.id = j.company_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var board string
		var missed int
		if err = rows.Scan(&board, &missed); err != nil {
			t.Fatal(err)
		}
		out[board] = missed
	}
	return out
}

// A one-company check fetches that company only, opens no run row (see check_test.go), and reports only that target
// to the miss ladder: the source's other companies get no miss.
func TestRun_BoardChecksOneCompanyAndLeavesTheOthersMissCountersAlone(t *testing.T) {
	pool := freshPool(t)
	log := recordingSources(t)
	activate(t, pool, sampleFS(t))
	ctx := context.Background()
	seedOpenJob(ctx, t, pool, "cedro-data")
	seedOpenJob(ctx, t, pool, "northwind-software")
	seedRun(ctx, t, pool, "lever", time.Now().UTC())
	leverBefore := runRows(ctx, t, pool)["lever"]

	if err := Run(ctx, pool, &bytes.Buffer{}, Options{Only: "greenhouse", Board: "cedro-data"}); err != nil {
		t.Fatalf("Run = %v", err)
	}

	if !log.has(greenhouseHost + "/v1/boards/cedro-data/jobs") {
		t.Error("control: the checked company was not fetched")
	}
	if log.has(northwindPath) {
		t.Error("another greenhouse company was fetched by a one-company check")
	}
	rows := runRows(ctx, t, pool)
	if rows["greenhouse"] != "" || rows["lever"] != leverBefore {
		t.Errorf(
			"run rows: greenhouse %q, lever changed %v; a check opens none",
			rows["greenhouse"],
			rows["lever"] != leverBefore,
		)
	}
	got := missedRuns(ctx, t, pool)
	if got["cedro-data"] != 1 || got["northwind-software"] != 0 {
		t.Errorf("missed runs = %v, want cedro-data 1 (it answered with no job) and northwind-software 0", got)
	}
}

// Control for the test above: the whole-source run misses both, so the zero above is the check's doing.
func TestRun_WholeSourceMissesEveryCompanyOfIt(t *testing.T) {
	pool := freshPool(t)
	recordingSources(t)
	activate(t, pool, sampleFS(t))
	ctx := context.Background()
	seedOpenJob(ctx, t, pool, "cedro-data")
	seedOpenJob(ctx, t, pool, "northwind-software")

	if err := Run(ctx, pool, &bytes.Buffer{}, Options{Only: "greenhouse"}); err != nil {
		t.Fatalf("Run = %v", err)
	}

	if got := missedRuns(ctx, t, pool); got["cedro-data"] != 1 || got["northwind-software"] != 1 {
		t.Errorf("missed runs = %v, want both 1", got)
	}
}
