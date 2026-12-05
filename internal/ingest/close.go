// Package ingest: this file (close.go, WP10 T058-T062) is the miss
// ladder -- the only place a stored posting ever loses visibility or
// closes (ARCHITECTURE §6.2, data-model.md "jobs").
//
// The one rule everything else here protects (FR-014): absence is
// computed ONLY from a reply that succeeded, and only for the postings
// that reply would have listed. A reply that failed produces zero
// misses -- never read as "an empty list", because a timeout and an
// empty board look identical from the caller's side, and treating them
// the same would close a source's entire output on one outage. WP09's
// run.go already separates this: its RunResult.Targets ([]TargetTrust)
// carries a trust verdict PER TARGET, never per source, so a `partial`
// ATS source (one company answered, one failed) still lets the
// answering company's postings close while the failing company's stay
// untouched (finding A1). CloseMissed below consumes that slice
// directly and never re-derives Trusted from "URLs is empty" or
// anything else observable about the reply itself.
//
// The second rule is the reader-visible one (D-4): one miss HIDES a
// posting (status stays 'open', missed_runs becomes 1 -- PRD §8.2's
// 24-hour removal promise), a second consecutive miss CLOSES it
// (status becomes 'closed', closed_at set -- ARCHITECTURE §6.2's two-run
// tolerance). The threshold is deliberately not configurable (T059 step
// 5): closing at one miss breaks §6.2, deferring the hide to the second
// breaks §8.2.
//
// Three queries do every write here, all from WP01 and all scoped by
// source AND (optionally) by company -- this file adds none:
// ListOpenJobURLsBySource, BumpMissedRuns, CloseMissedJobs. Reappearance
// is WP08's UpsertJobByURL job (it resets missed_runs and, for a
// previously closed posting, reopens it and clears closed_at) -- this
// file never undoes a miss or reopens anything itself.
package ingest

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// ClosureStats totals one call to CloseMissed: Hidden counts postings
// that reached their FIRST consecutive miss this run (still open,
// invisible from now on); Closed counts postings that reached their
// SECOND consecutive miss this run (closed, with closed_at set). A
// posting counted in Closed was never counted in Hidden for the same
// run -- it skipped straight from visible-or-hidden to closed (T059
// step 6).
type ClosureStats struct {
	Hidden int
	Closed int
}

// Visible is FR-012's rule for "offered to a reader": status = 'open'
// AND missed_runs = 0 AND not skipped, never status alone. A posting hidden by its
// first miss still has status = 'open' -- a query that checks status
// without missed_runs would show it anyway, breaking the 24-hour
// removal promise silently. Every reader of jobs must use this
// predicate (T062); there is deliberately only one place it is spelled
// out.
func Visible(status string, missedRuns int32, skipped bool) bool {
	return status == "open" && missedRuns == 0 && !skipped
}

// add folds src into the receiver, used to accumulate CloseMissed's
// per-target totals.
func (s *ClosureStats) add(src ClosureStats) {
	s.Hidden += src.Hidden
	s.Closed += src.Closed
}

// CloseMissed runs the miss ladder once, for every target in targets
// (WP09's RunResult.Targets, in whatever order the run produced them --
// order has no bearing here, since every target is scoped to its own
// source and company). now is the injected clock's reading for this
// run (never time.Now() read inline), stamped onto closed_at for every
// posting this call closes.
//
// An untrusted target (t.Trusted == false) is skipped entirely: no read
// and no write for any of its postings, not a no-op that still touches
// something (T058 step 2). That is the guard this whole file exists
// for -- a failed reply must look exactly like it was never attempted.
func CloseMissed(ctx context.Context, q *store.Queries, targets []TargetTrust, now time.Time) (ClosureStats, error) {
	var total ClosureStats
	for _, t := range targets {
		if !t.Trusted {
			continue
		}
		stats, err := closeOneTarget(ctx, q, t, now)
		if err != nil {
			return total, fmt.Errorf("ingest: close missed: source %q target %q: %w", t.Source, t.Target, err)
		}
		total.add(stats)
	}
	return total, nil
}

// targetCompanyID resolves t's scope into the nullable company_id
// ListOpenJobURLsBySource, BumpMissedRuns and CloseMissedJobs all
// expect (a NULL means "the whole source"). The empty case is written
// out explicitly rather than left to pgtype.UUID's own zero value,
// because t.Target == "" has exactly one meaning here -- a board-kind
// task, where the whole board is the one target (task.go's
// trustTarget) -- never an ATS company whose identifier happened to
// come back empty. If a company target's board identifier is ever
// empty that is a curated-data bug for WP07's loader to reject, not
// something this file may paper over by treating it as "every company
// at this source" (T058 step 5; finding A1's mirror image).
func targetCompanyID(t TargetTrust) pgtype.UUID {
	if t.Target == "" {
		return pgtype.UUID{}
	}
	return CompanyID(t.Source, t.Target)
}

// closeOneTarget runs the ladder for one trusted target: bump every one
// of its open postings that the reply did not return, then close
// whichever of those has now missed twice in a row (bump-then-close, so
// a posting reaching its second miss closes in the SAME run rather than
// waiting for a third -- T059 step 3). The before/after read of
// ListOpenJobURLsBySource (already required to compute absence) is also
// how this reports counts without a fourth query: any URL open before
// this call and no longer open after it was closed just now; every
// other absent URL was merely hidden.
func closeOneTarget(ctx context.Context, q *store.Queries, t TargetTrust, now time.Time) (ClosureStats, error) {
	companyID := targetCompanyID(t)

	before, err := q.ListOpenJobURLsBySource(ctx, store.ListOpenJobURLsBySourceParams{
		Source: t.Source, CompanyID: companyID,
	})
	if err != nil {
		return ClosureStats{}, fmt.Errorf("list open before: %w", err)
	}

	absent := len(subtractURLs(before, t.URLs))
	if absent == 0 {
		return ClosureStats{}, nil
	}

	// SeenUrls must never be a nil slice: pgx encodes a nil []string as SQL
	// NULL, and `url = ANY(NULL)` is NULL rather than false, which would
	// make BumpMissedRuns' `NOT (url = ANY($3))` filter out every row
	// instead of matching all of them -- silently bumping nothing for a
	// target whose successful reply legitimately listed zero postings
	// (T058 step 3's own case). A non-nil empty slice encodes as '{}' and
	// behaves correctly.
	seenURLs := t.URLs
	if seenURLs == nil {
		seenURLs = []string{}
	}
	if err = q.BumpMissedRuns(ctx, store.BumpMissedRunsParams{
		Source: t.Source, CompanyID: companyID, SeenUrls: seenURLs,
	}); err != nil {
		return ClosureStats{}, fmt.Errorf("bump missed runs: %w", err)
	}

	if err = q.CloseMissedJobs(ctx, store.CloseMissedJobsParams{
		Source: t.Source, ClosedAt: pgtype.Timestamptz{Time: now, Valid: true}, CompanyID: companyID,
	}); err != nil {
		return ClosureStats{}, fmt.Errorf("close missed jobs: %w", err)
	}

	after, err := q.ListOpenJobURLsBySource(ctx, store.ListOpenJobURLsBySourceParams{
		Source: t.Source, CompanyID: companyID,
	})
	if err != nil {
		return ClosureStats{}, fmt.Errorf("list open after: %w", err)
	}

	closed := len(before) - len(after)
	return ClosureStats{Hidden: absent - closed, Closed: closed}, nil
}

// subtractURLs returns every entry of before that is not in returned,
// preserving before's order. before comes from ListOpenJobURLsBySource
// (already deduplicated and sorted by url, since url is UNIQUE); the
// absent set is used only for its size, so order is incidental.
func subtractURLs(before, returned []string) []string {
	seen := make(map[string]struct{}, len(returned))
	for _, u := range returned {
		seen[u] = struct{}{}
	}
	absent := make([]string, 0, len(before))
	for _, u := range before {
		if _, ok := seen[u]; !ok {
			absent = append(absent, u)
		}
	}
	return absent
}
