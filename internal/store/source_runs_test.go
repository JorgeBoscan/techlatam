// Integration tests for the per-source ingestion run record (WP01 T006).
//
// These assert DATABASE behaviour: the check constraints are what make "a
// failure with no reason" unstorable, which is the state that would make a
// decaying source invisible (FR-016, NFR-014). A Go-side validation would
// prove nothing about them.
//
// Every absence assertion below is paired with a positive control on the
// same row shape, so an implementation that rejected everything could not
// pass (tactic: acceptance-criteria-non-vacuity).
//
// None of these call t.Parallel(): they share one database with the
// migration tests in this package.
package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// freshSchema applies every migration to an empty database and returns a
// querier over it.
func freshSchema(ctx context.Context, t *testing.T) *store.Queries {
	t.Helper()
	dsn := testDSN(t)
	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("reset database: %v", err)
	}
	if out, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply migrations: %v\n%s", err, out)
	}
	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return store.New(pool)
}

// TestSourceRuns_FailureMustCarryAReason is the invariant that keeps a
// decaying source visible: outcome <> 'ok' requires an error string, and
// outcome = 'ok' forbids one. Both directions, each with its control.
func TestSourceRuns_FailureMustCarryAReason(t *testing.T) {
	ctx := context.Background()
	q := freshSchema(ctx, t)
	started := time.Now().UTC()

	if err := q.StartSourceRun(ctx, store.StartSourceRunParams{
		Source: "greenhouse", StartedAt: ts(started),
	}); err != nil {
		t.Fatalf("start run: %v", err)
	}

	// A failure with no reason must be refused by the database.
	err := q.FinishSourceRun(ctx, store.FinishSourceRunParams{
		Source: "greenhouse", StartedAt: ts(started), FinishedAt: ts(started), Outcome: "failed",
		Error: pgtype.Text{}, Returned: 0, Stored: 0, Updated: 0, Rejected: 0,
	})
	if err == nil {
		t.Error("a 'failed' outcome with no error was stored; the check constraint is missing or wrong")
	}

	// Positive control: the same row, with a reason, stores.
	reason := "boards-api.greenhouse.io: 503"
	if err := q.FinishSourceRun(ctx, store.FinishSourceRunParams{
		Source: "greenhouse", StartedAt: ts(started), FinishedAt: ts(started), Outcome: "failed",
		Error: txt(reason), Returned: 0, Stored: 0, Updated: 0, Rejected: 0,
	}); err != nil {
		t.Fatalf("control: a 'failed' outcome with a reason must store: %v", err)
	}

	// The mirror direction: 'ok' must not carry an error...
	if err := q.FinishSourceRun(ctx, store.FinishSourceRunParams{
		Source: "greenhouse", StartedAt: ts(started), FinishedAt: ts(started), Outcome: "ok",
		Error: txt(reason), Returned: 1, Stored: 1, Updated: 0, Rejected: 0,
	}); err == nil {
		t.Error("an 'ok' outcome carrying an error was stored; the check constraint is missing or wrong")
	}

	// ...and its control.
	if err := q.FinishSourceRun(ctx, store.FinishSourceRunParams{
		Source: "greenhouse", StartedAt: ts(started), FinishedAt: ts(started), Outcome: "ok",
		Error: pgtype.Text{}, Returned: 1, Stored: 1, Updated: 0, Rejected: 0,
	}); err != nil {
		t.Fatalf("control: an 'ok' outcome with no error must store: %v", err)
	}
}

// TestSourceRuns_CountsRoundTripAndStartResets covers the tally: the four
// counts survive a write-and-read, and starting a new run clears the
// previous one's numbers rather than inheriting them.
func TestSourceRuns_CountsRoundTripAndStartResets(t *testing.T) {
	ctx := context.Background()
	q := freshSchema(ctx, t)
	started := time.Now().UTC()

	if err := q.StartSourceRun(ctx, store.StartSourceRunParams{Source: "lever", StartedAt: ts(started)}); err != nil {
		t.Fatalf("start run: %v", err)
	}
	if err := q.FinishSourceRun(ctx, store.FinishSourceRunParams{
		Source: "lever", StartedAt: ts(started), FinishedAt: ts(started.Add(time.Second)), Outcome: "ok",
		Error: pgtype.Text{}, Returned: 42, Stored: 7, Updated: 3, Rejected: 1,
		TasksNotStarted: 3, JobsUnsaved: 4, JobsCrashed: 2,
	}); err != nil {
		t.Fatalf("finish run: %v", err)
	}

	got, err := q.GetSourceRun(ctx, "lever")
	if err != nil {
		t.Fatalf("read run: %v", err)
	}
	if got.Returned != 42 || got.Stored != 7 || got.Updated != 3 || got.Rejected != 1 {
		t.Errorf("counts did not round-trip: got returned=%d stored=%d updated=%d rejected=%d, want 42/7/3/1",
			got.Returned, got.Stored, got.Updated, got.Rejected)
	}
	if got.TasksNotStarted != 3 || got.JobsUnsaved != 4 || got.JobsCrashed != 2 {
		t.Errorf("explaining counts did not round-trip: %d/%d/%d, want 3/4/2",
			got.TasksNotStarted, got.JobsUnsaved, got.JobsCrashed)
	}
	if got.Outcome != "ok" || got.Error.Valid {
		t.Errorf("outcome round-trip: got %q error=%v, want \"ok\" with no error", got.Outcome, got.Error)
	}

	// A second day's run must reuse the row and reset the tally, so
	// yesterday's numbers are never read as today's.
	if restartErr := q.StartSourceRun(ctx, store.StartSourceRunParams{
		Source: "lever", StartedAt: ts(started.Add(24 * time.Hour)),
	}); restartErr != nil {
		t.Fatalf("restart run: %v", restartErr)
	}
	after, err := q.GetSourceRun(ctx, "lever")
	if err != nil {
		t.Fatalf("read restarted run: %v", err)
	}
	if after.Returned != 0 || after.Stored != 0 || after.Updated != 0 || after.Rejected != 0 {
		t.Errorf("StartSourceRun did not reset the counts: %+v", after)
	}
	if after.TasksNotStarted != 0 || after.JobsUnsaved != 0 || after.JobsCrashed != 0 {
		t.Errorf("StartSourceRun did not reset the explaining counts: %+v", after)
	}
	if after.FinishedAt.Valid {
		t.Error("StartSourceRun left the previous finished_at in place; a crashed run would look finished")
	}

	// One row per source, four in steady state: the source is the key.
	all, err := q.ListSourceRuns(ctx)
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(all) != 1 {
		t.Errorf("got %d rows for one source, want 1 (source is the primary key)", len(all))
	}
}

// ts and txt build the pgtype values the generated querier takes.
func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func txt(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }
