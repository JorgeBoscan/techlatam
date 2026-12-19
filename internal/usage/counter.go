package usage

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// countTimeout bounds one counter write: counting must never hold a request back (NFR-002).
const countTimeout = time.Second

// Screens are the signed-in screens the beacon counts. A test in internal/httpapi keeps this list equal to the
// contract's UsageScreen enum; anything else is refused and never counted.
var Screens = []string{
	"today", "jobs", "job", "applications", "add_job", "ai_run", "connect", "profile", "settings", "onboarding",
	"oauth_consent", "privacy",
}

// CounterStore is the one write a counter makes. *store.Queries implements it.
type CounterStore interface {
	IncrementCounters(ctx context.Context, arg store.IncrementCountersParams) error
}

// Counter adds to the daily counters, which carry no account. The acting account is passed only so the same SQL
// statement can skip an excluded one. A failure is logged and swallowed: counting never fails what it counts.
type Counter struct {
	store    CounterStore
	excluded func(ctx context.Context) ([]string, error)
	log      *slog.Logger
}

// ValidScreen reports whether s is one of Screens.
func ValidScreen(s string) bool { return slices.Contains(Screens, s) }

// ScreenKey is the metrics_daily key of a screen's views.
func ScreenKey(screen string) string { return screenPrefix + screen }

// ToolKey is the metrics_daily key of an MCP tool's calls.
func ToolKey(tool string) string { return toolPrefix + tool }

// RequestKeys are the keys a response of status on channel ("api" or "mcp") counts under: the channel total, and its
// 4xx or 5xx error key.
func RequestKeys(channel string, status int) []string {
	total, e4xx, e5xx := requestKeys(channel)

	switch {
	case status >= 500: //nolint:mnd // the HTTP status classes
		return []string{total, e5xx}
	case status >= 400: //nolint:mnd // the HTTP status classes
		return []string{total, e4xx}
	default:
		return []string{total}
	}
}

// NewCounter builds a Counter. excluded is the same list the tabs use.
func NewCounter(
	st CounterStore, excluded func(ctx context.Context) ([]string, error), log *slog.Logger,
) *Counter {
	return &Counter{store: st, excluded: excluded, log: log}
}

// Add counts one for each metric today. user is the signed-in account, or uuid.Nil for none. It runs on a context
// that outlives the request (a client that hangs up still counts) with a one second limit.
func (c *Counter) Add(ctx context.Context, user uuid.UUID, metrics ...string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), countTimeout)
	defer cancel()

	excluded, err := c.excluded(ctx)
	if err != nil {
		// Without the list nothing is counted: an excluded account must never slip in.
		c.log.WarnContext(ctx, "usage not counted: the excluded list is unavailable", "err", err)

		return
	}

	if excluded == nil {
		excluded = []string{}
	}

	arg := store.IncrementCountersParams{Metrics: metrics, Excluded: excluded}
	if user != uuid.Nil {
		arg.UserID = pgtype.UUID{Bytes: user, Valid: true}
	}

	if err = c.store.IncrementCounters(ctx, arg); err != nil {
		c.log.WarnContext(ctx, "usage not counted", "metrics", strconv.Itoa(len(metrics)), "err", err)
	}
}
