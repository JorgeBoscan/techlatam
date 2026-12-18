// Package ratelimit takes units from fixed-window counters kept in Postgres (v1-38). The counters are shared by every
// server instance and the take is one atomic statement, so parallel requests cannot pass a limit together. It holds
// no request content: only the kind, the token or user id, the window start and a count.
package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The counter kinds; they are the values the table's check allows.
const (
	MCPCalls Kind = "mcp_calls"
	MCPJobs  Kind = "mcp_jobs"
	APICalls Kind = "api_calls"
	// MCPUserCalls and MCPUserJobs count what MCPCalls and MCPJobs count, for the token's whole user.
	MCPUserCalls Kind = "mcp_user_calls"
	MCPUserJobs  Kind = "mcp_user_jobs"
)

// The budget that ran out first in a take (see Taken).
const (
	ScopeToken Scope = "token"
	ScopeUser  Scope = "user"
)

// userKind is the user's counter kind for each token counter kind of TakeMCP.
var userKind = map[Kind]Kind{MCPCalls: MCPUserCalls, MCPJobs: MCPUserJobs}

// Scope says which budget a take ran into: the token's own or the user's, summed over all the user's tokens.
type Scope string

// Kind is what a counter counts.
type Kind string

// Querier is the two queries the limiter needs. *store.Queries implements them.
type Querier interface {
	TakeRate(ctx context.Context, arg store.TakeRateParams) (int32, error)
	TakeRatePair(ctx context.Context, arg store.TakeRatePairParams) (store.TakeRatePairRow, error)
}

// Taken is the answer of TakeMCP: how many units were granted, and when fewer than asked, how long until the window
// resets and which budget ran out first (the smaller remainder governs).
type Taken struct {
	Granted    int
	RetryAfter time.Duration
	Scope      Scope
}

// Limiter takes units from the counters. Build it with New.
type Limiter struct {
	q   Querier
	now func() time.Time
}

// New returns a Limiter over q that reads the current time from now (time.Now in production).
func New(q Querier, now func() time.Time) *Limiter { return &Limiter{q: q, now: now} }

// Take takes up to n units from subject's current window of the given length and returns how many it got and, when it
// got fewer than n, how long until the window resets (whole seconds rounded up, at least one). The window is the
// clock minute, hour or UTC day the length names. limit 0 means no limit: it returns n with no database call. n < 1
// takes nothing. A refused take adds nothing; a take that crosses the limit is cut to what was left. A store error is
// returned and the caller must refuse the request (fail closed).
func (l *Limiter) Take(
	ctx context.Context, kind Kind, subject, user uuid.UUID, window time.Duration, n, limit int,
) (granted int, retryAfter time.Duration, err error) {
	if n < 1 {
		return 0, 0, nil
	}

	if limit == 0 {
		return n, 0, nil
	}

	now := l.now().UTC()
	start := now.Truncate(window)

	count, err := l.q.TakeRate(ctx, store.TakeRateParams{
		Kind:    string(kind),
		Subject: pgUUID(subject),
		UserID:  pgUUID(user),
		WindowStart: pgtype.Timestamptz{
			Time:  start,
			Valid: true,
		},
		N:   int32(n),     //nolint:gosec // an answer's job count: far below 2^31
		Cap: int32(limit), //nolint:gosec // configuration, at most 1e6
	})
	if errors.Is(err, pgx.ErrNoRows) { // the window was already full: nothing was added
		return 0, retryIn(start.Add(window).Sub(now)), nil
	}

	if err != nil {
		return 0, 0, fmt.Errorf("ratelimit: take failed (%s)", safeText(err))
	}

	// The stored value grew by exactly n, so the old count is count - n and the room that was left is limit - old.
	granted = min(n, limit-(int(count)-n))
	if granted >= n {
		return n, 0, nil
	}

	return granted, retryIn(start.Add(window).Sub(now)), nil
}

// safeText is the only form in which a store failure leaves this package: the type of the innermost error. A Postgres
// error text can quote a value, such as the user id of a foreign key. (internal/ingest/pass has the same rule, but does
// not export it, and this package cannot import a command's package.)
func safeText(err error) string {
	inner := err
	for next := errors.Unwrap(inner); next != nil; next = errors.Unwrap(inner) {
		inner = next
	}

	return fmt.Sprintf("error type %T", inner)
}

// TakeMCP takes up to n units from a token's window and from its user's window at once, in one database round trip: a
// call must pass both budgets, so the grant is the smaller of what each has left, added to both (a refused or cut take
// never burns the other budget). kind is MCPCalls or MCPJobs; the user's counter is the matching MCPUser kind. A limit
// of 0 is no limit for that budget, and with both 0 it makes no database call (an admin). Windows and the store error
// work as in Take: a store error is returned and the caller must refuse (fail closed).
func (l *Limiter) TakeMCP(
	ctx context.Context, kind Kind, token, user uuid.UUID, window time.Duration, n, tokenLimit, userLimit int,
) (Taken, error) {
	if n < 1 {
		return Taken{}, nil
	}

	if tokenLimit == 0 && userLimit == 0 {
		return Taken{Granted: n}, nil
	}

	now := l.now().UTC()
	start := now.Truncate(window)

	row, err := l.q.TakeRatePair(ctx, store.TakeRatePairParams{
		TokenKind:   string(kind),
		TokenID:     pgUUID(token),
		UserKind:    string(userKind[kind]),
		UserID:      pgUUID(user),
		WindowStart: pgtype.Timestamptz{Time: start, Valid: true},
		N:           int32(n), //nolint:gosec // an answer's job count: far below 2^31
		TokenCap:    capOrOpen(tokenLimit),
		UserCap:     capOrOpen(userLimit),
	})
	if err != nil {
		return Taken{}, fmt.Errorf("ratelimit: take failed (%s)", safeText(err))
	}

	if int(row.Granted) >= n {
		return Taken{Granted: n}, nil
	}

	return Taken{
		Granted: int(row.Granted), RetryAfter: retryIn(start.Add(window).Sub(now)), Scope: Scope(row.Binding),
	}, nil
}

// capOrOpen is the cap a limit stands for: 0 is no limit, which no count can reach.
func capOrOpen(limit int) int32 {
	if limit == 0 {
		return math.MaxInt32
	}

	return int32(limit) //nolint:gosec // configuration, at most 1e6
}

// retryIn rounds d up to whole seconds, at least one.
func retryIn(d time.Duration) time.Duration {
	return max(time.Second, (d+time.Second-1)/time.Second*time.Second)
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }
