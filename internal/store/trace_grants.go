package store

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// The blocks of roots a process takes from the month's counter at once (v1-76). The first is small, so a process that
// serves a few requests and is recycled leaves few roots unused (they stay counted against the cap, so a lost block
// only means fewer traces, never more than the cap); a busy process then takes full blocks.
const (
	firstTraceBlock = 10
	traceBlock      = 100
)

// TraceGrants grants trace roots against the month's cap (tracing.Budget; ARCHITECTURE §17). Every instance of an
// environment shares the one counter, so the cap holds across Lambdas. A process takes roots in blocks and hands them
// out from memory; only a block that fits under the cap is taken, and the last roots of the month are taken one at a
// time, so the counter never passes the cap.
type TraceGrants struct {
	q       *Queries
	cap     int32
	now     func() time.Time
	refused atomic.Int64 // unix time of the first day of the month the cap was found reached, or 0

	mu      sync.Mutex
	month   int64 // unix time of the month the fields below belong to
	left    int32 // roots taken for this month and not yet handed out
	blocks  int   // blocks taken this month
	singles bool  // less than a block was left: one root at a time
}

// NewTraceGrants is a budget of at most cap roots a UTC month; cap 0 grants nothing and never queries.
func NewTraceGrants(db DBTX, limit int, now func() time.Time) *TraceGrants {
	return &TraceGrants{q: New(db), cap: int32(min(max(limit, 0), 1<<30)), now: now}
}

// Grant counts one root and reports whether it may be traced. Any error is a refusal (fail closed, not remembered:
// the next call asks again). A refusal for a month is remembered, so a month at its cap costs no more queries.
func (b *TraceGrants) Grant(ctx context.Context) bool {
	if b.cap == 0 {
		return false
	}

	n := b.now().UTC()
	month := time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, time.UTC)

	if b.refused.Load() == month.Unix() {
		return false
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if b.month != month.Unix() {
		b.month, b.left, b.blocks, b.singles = month.Unix(), 0, 0, false
	}

	if b.left > 0 {
		b.left--

		return true
	}

	if !b.singles {
		size := int32(traceBlock)
		if b.blocks == 0 {
			size = firstTraceBlock
		}

		if size > b.cap {
			b.singles = true
		} else if b.takeBlock(ctx, month, size) {
			b.blocks++
			b.left = size - 1

			return true
		}
	}

	return b.takeOne(ctx, month)
}

// takeBlock asks for a whole block and says whether it got one. When it did not (the cap is too near, or an error)
// the caller goes on with one root.
func (b *TraceGrants) takeBlock(ctx context.Context, month time.Time, size int32) bool {
	_, err := b.q.GrantTraceRootBlock(ctx,
		GrantTraceRootBlockParams{Month: pgtype.Date{Time: month, Valid: true}, Cap: b.cap, Block: size})
	if err == nil {
		return true
	}

	if errors.Is(err, pgx.ErrNoRows) {
		b.singles = true // fewer than a block is left this month
	}

	return false
}

// takeOne is the grant of a single root.
func (b *TraceGrants) takeOne(ctx context.Context, month time.Time) bool {
	_, err := b.q.GrantTraceRoot(ctx, GrantTraceRootParams{Month: pgtype.Date{Time: month, Valid: true}, Cap: b.cap})
	if errors.Is(err, pgx.ErrNoRows) {
		b.refused.Store(month.Unix())
	}

	return err == nil
}
