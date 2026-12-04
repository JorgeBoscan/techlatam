package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// closingTargets are three trusted targets whose replies listed no job, so every open job of theirs is missed. The
// second one is the one the failure is aimed at.
var closingTargets = []ingest.TargetTrust{
	{Source: "greenhouse", Target: "first", Trusted: true, URLs: []string{}},
	{Source: "lever", Target: "second", Trusted: true, URLs: []string{}},
	{Source: "ashby", Target: "third", Trusted: true, URLs: []string{}},
}

// closingResult is what a closing left behind: what it printed, its error, and each job's status and missed runs
// by source.
type closingResult struct {
	out   string
	err   error
	state map[string]string
}

// closingScenario seeds one open job for each target, optionally makes every update of a lever job fail with the
// job's title in the database's message, and runs closing.
func closingScenario(
	t *testing.T, failing bool,
	closing func(ctx context.Context, q *store.Queries, w *bytes.Buffer, now time.Time) error,
) closingResult {
	t.Helper()
	ctx := context.Background()
	pool := freshPool(t)
	q := store.New(pool)
	for _, target := range closingTargets {
		seedClosingJob(ctx, t, q, target)
	}
	if failing {
		for _, sql := range []string{
			`CREATE FUNCTION refuse_lever() RETURNS trigger LANGUAGE plpgsql AS
				$$ BEGIN IF NEW.source = 'lever' THEN RAISE EXCEPTION 'cannot update %', NEW.title; END IF;
				RETURN NEW; END $$`,
			`CREATE TRIGGER refuse_lever BEFORE UPDATE ON jobs FOR EACH ROW EXECUTE FUNCTION refuse_lever()`,
		} {
			if _, err := pool.Exec(ctx, sql); err != nil {
				t.Fatal(err)
			}
		}
	}
	var out bytes.Buffer
	err := closing(ctx, q, &out, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	return closingResult{out: out.String(), err: err, state: closingState(ctx, t, pool)}
}

func seedClosingJob(ctx context.Context, t *testing.T, q *store.Queries, target ingest.TargetTrust) {
	t.Helper()
	company := ingest.CompanyID(target.Source, target.Target)
	err := q.UpsertCompany(ctx, store.UpsertCompanyParams{
		ID: company, Name: "Seeded " + target.Target, Source: target.Source, Board: target.Target,
		Status: "discovered", DiscoveredVia: pgtype.Text{String: "manual", Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	var id [16]byte
	if _, readErr := rand.Read(id[:]); readErr != nil {
		t.Fatal(readErr)
	}
	url := "https://boards.example.test/" + target.Target + "/jobs/1"
	_, err = q.UpsertJobByURL(ctx, store.UpsertJobByURLParams{
		ID: pgtype.UUID{Bytes: id, Valid: true}, CompanyID: company, Source: target.Source,
		ExternalID: pgtype.Text{String: "ext-1", Valid: true}, Url: url,
		Title:       pgtype.Text{String: "QUOTED-JOB-TITLE-MARKER", Valid: true},
		Summary:     pgtype.Text{String: "A short excerpt.", Valid: true},
		ContentHash: pgtype.Text{String: "hash-" + url, Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func closingState(ctx context.Context, t *testing.T, pool *pgxpool.Pool) map[string]string {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT source, status, missed_runs FROM jobs ORDER BY source`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	state := map[string]string{}
	for rows.Next() {
		var source, status string
		var missed int32
		if err := rows.Scan(&source, &status, &missed); err != nil {
			t.Fatal(err)
		}
		state[source] = fmt.Sprintf("%s/%d", status, missed)
	}
	return state
}

// allAtOnce is how the command closed jobs at b883cb8: one call for every target, the summary printed only when it
// succeeded, and the error handed on.
func allAtOnce(ctx context.Context, q *store.Queries, w *bytes.Buffer, now time.Time) error {
	stats, err := ingest.CloseMissed(ctx, q, closingTargets, now)
	if err == nil {
		_, _ = fmt.Fprintf(w, "miss ladder: %d hidden, %d closed\n", stats.Hidden, stats.Closed)
	}
	return errors.Join(nil, err)
}

// oneByOne is the command's way now: closeAndReport, with the closing the command passes to it.
func oneByOne(ctx context.Context, q *store.Queries, w *bytes.Buffer, now time.Time) error {
	closeErr := closeAndReport(ctx, w, closingTargets, func(
		ctx context.Context, targets []ingest.TargetTrust,
	) (ingest.ClosureStats, error) {
		return ingest.CloseMissed(ctx, q, targets, now)
	})
	return errors.Join(nil, closeErr)
}

// Closing one target at a time must leave the jobs, the summary and the exit code as closing all of them in one
// call did. With the second target failing: the first target's job is hidden, the second's stays open, and the third
// is not touched because the failure stops the rest, as it did.
func TestCloseAndReport_OneFailingTargetLeavesTheRestAsBefore(t *testing.T) {
	for name, failing := range map[string]bool{"all succeed": false, "the second fails": true} {
		t.Run(name, func(t *testing.T) {
			before := closingScenario(t, failing, allAtOnce)
			now := closingScenario(t, failing, oneByOne)

			if fmt.Sprint(now.state) != fmt.Sprint(before.state) {
				t.Errorf("jobs are %v, were %v", now.state, before.state)
			}
			if now.out != before.out {
				t.Errorf("summary is %q, was %q", now.out, before.out)
			}
			if exitCode(now.err) != exitCode(before.err) || (now.err == nil) != (before.err == nil) {
				t.Errorf(
					"exit code %d for %v, was %d for %v",
					exitCode(now.err),
					now.err,
					exitCode(before.err),
					before.err,
				)
			}
			if failing {
				want := "map[ashby:open/0 greenhouse:open/1 lever:open/0]"
				if got := fmt.Sprint(now.state); got != want {
					t.Errorf("jobs are %s, want %s", got, want)
				}
				if exitCode(now.err) != exitRunFailed || now.out != "" || strings.Contains(now.err.Error(), marker) {
					t.Errorf("exit code %d, summary %q, error %q", exitCode(now.err), now.out, now.err)
				}
				return
			}
			if want := "map[ashby:open/1 greenhouse:open/1 lever:open/1]"; fmt.Sprint(now.state) != want {
				t.Errorf("control: jobs are %v, want %s", now.state, want)
			}
			if now.err != nil || now.out != "miss ladder: 3 hidden, 0 closed\n" {
				t.Errorf("control: error %v, summary %q", now.err, now.out)
			}
		})
	}
}
