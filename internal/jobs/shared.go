package jobs

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/fx"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// markTTL is how long a process trusts its shared set without asking the database whether it changed: the change
	// mark is one aggregate over every open job, so checking it on every call costs the database compute. A change of
	// a shared job (ingest, settings recheck, admin action) shows at most this much later; nothing of a user's own is
	// delayed, it is read on every call.
	markTTL = 30 * time.Second

	// dataTTL is how long a process keeps data that changes once a day or once per ingest run (exchange rates, the
	// moment of the last refresh).
	dataTTL = 60 * time.Second
)

// ttlCache keeps one value for a while. A failed load is not kept.
type ttlCache[T any] struct {
	mu  sync.Mutex
	at  time.Time
	set bool
	val T
}

// mark says whether the shared set changed: how many rows it has and the sum of a hash of what each says
// (SharedRankableJobsMark). A hash-sum collision with an equal count would hide a change; at 64 bits that needs two
// independent edits to cancel out, and the next change of any job reloads the set anyway.
type mark struct {
	count int64
	sum   string
}

// sharedSet is the user-independent part of the ranking input (every open, parsed job), kept per process: a warm
// Lambda serves many requests for many users. It is read in full again only when its change mark differs from the
// stored one; the per-user state (statuses, reports, added jobs) is never kept here. See docs/DECISIONS.md (v1-76).
//
// The rows are read-only once stored: a request builds its own values from them and never writes into the slice or
// the byte slices in it (Item.Source aliases SourcesJson; every consumer only reads it).
type sharedSet struct {
	mu      sync.Mutex
	loaded  bool
	mark    mark
	checked time.Time // when the mark was last compared with the database
	rows    []store.ListSharedRankableJobsRow
	loads   atomic.Int64 // full reads so far; a test reads it
	marks   atomic.Int64 // mark queries so far; a test reads it
}

// rateSet is what fx.LoadRates answered.
type rateSet struct {
	rates fx.Rates
	ok    bool
}

func (c *ttlCache[T]) get(now time.Time, ttl time.Duration, load func() (T, error)) (T, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if age := now.Sub(c.at); c.set && age >= 0 && age < ttl {
		return c.val, nil
	}

	v, err := load()
	if err != nil {
		var zero T

		return zero, err
	}

	c.val, c.at, c.set = v, now, true

	return v, nil
}

// get returns the shared set: the stored rows within markTTL of the last check, then the stored rows when the mark read
// now is unchanged, else a fresh read. The stored mark always comes from the statement that read the rows, never from
// the separate mark query, so a change that commits between the two cannot leave rows stored under a newer mark than
// they have. The lock is held throughout so concurrent cold requests load once. On an error nothing changes.
func (c *sharedSet) get(
	ctx context.Context,
	q *store.Queries,
	now time.Time,
) ([]store.ListSharedRankableJobsRow, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if age := now.Sub(c.checked); c.loaded && age >= 0 && age < markTTL {
		return c.rows, nil
	}

	c.marks.Add(1)

	m, err := q.SharedRankableJobsMark(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // List wraps it
	}

	if c.loaded && c.mark == (mark{m.MarkCount, m.MarkSum}) {
		c.checked = now

		return c.rows, nil
	}

	rows, err := q.ListSharedRankableJobs(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // List wraps it
	}

	c.loads.Add(1)
	slog.InfoContext(ctx, "jobs: shared job set read", "rows", len(rows)) // how often a process pays for it

	c.mark = mark{count: 0, sum: "0"} // an empty set is the mark the mark query gives for it
	if len(rows) > 0 {
		c.mark = mark{rows[0].MarkCount, rows[0].MarkSum}
	}

	c.rows, c.loaded, c.checked = rows, true, now

	return rows, nil
}

// fillDetails completes the page's shared jobs with what the cached set does not hold: the place text, the company,
// the sources document and the full features (with their origins), read in one query for the page's jobs only.
// Everything the ranking, the filters and the paging used came from the cached rows, so the page is the one the full
// rows give. A job the database no longer finds (skipped, unparsed or deleted since the set was read, within the mark's
// window) leaves the page, as the next list will without it; it still counts in this call's totals, like any change in
// that window.
func (s *Service) fillDetails(ctx context.Context, page *Page) error {
	var ids []pgtype.UUID

	for _, it := range page.Items {
		if it.slim {
			ids = append(ids, pgtype.UUID{Bytes: it.ID, Valid: true})
		}
	}

	if len(ids) == 0 {
		return nil
	}

	rows, err := s.q.ListSharedJobDetails(ctx, ids)
	if err != nil {
		return err //nolint:wrapcheck // List wraps it
	}

	byID := make(map[pgtype.UUID]store.ListSharedJobDetailsRow, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}

	items := page.Items[:0]

	for _, it := range page.Items {
		if it.slim {
			d, ok := byID[pgtype.UUID{Bytes: it.ID, Valid: true}]
			if !ok || !decode(d.FeaturesJson, &it.Features) {
				continue
			}

			it.Location, it.Company, it.Source, it.slim = d.Location, d.CompanyName, d.SourcesJson, false
		}

		items = append(items, it)
	}

	page.Items = items

	return nil
}
