package store

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// TraceGrants grants trace roots against the month's cap (tracing.Budget; ARCHITECTURE §17). Every instance of an
// environment shares the one counter, so the cap holds across Lambdas.
type TraceGrants struct {
	q       *Queries
	cap     int32
	now     func() time.Time
	refused atomic.Int64 // unix time of the first day of the month the cap was found reached, or 0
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

	_, err := b.q.GrantTraceRoot(ctx, GrantTraceRootParams{Month: pgtype.Date{Time: month, Valid: true}, Cap: b.cap})
	if errors.Is(err, pgx.ErrNoRows) {
		b.refused.Store(month.Unix())
	}

	return err == nil
}
