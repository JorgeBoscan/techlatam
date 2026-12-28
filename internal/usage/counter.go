package usage

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// countTimeout bounds one counter write: counting must never hold a request back (NFR-002).
const countTimeout = time.Second

// FlushEvery is how often a buffered counter writes: the maintainer's decision (Q2 = B, 2026-12-26), a count that
// waits at most this long in memory.
const FlushEvery = 30 * time.Second

// maxBuffered bounds a buffered counter's memory: past this many (account, metric) pairs it writes at once.
const maxBuffered = 5000

// liveCounters are the buffered counters of this process, so Shutdown can write them all.
var liveCounters sync.Map // *Counter -> struct{}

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

// BatchStore is the one write a buffered counter makes. *store.Queries implements it.
type BatchStore interface {
	CounterStore
	IncrementCountersBatch(ctx context.Context, arg store.IncrementCountersBatchParams) error
}

// Counter adds to the daily counters, which carry no account. The acting account is passed only so the same SQL
// statement can skip an excluded one. A failure is logged and swallowed: counting never fails what it counts.
//
// A buffered counter (NewBufferedCounter, v1-76) keeps the counts of its process in memory and writes them in one
// statement about every `every`: by a ticker, and at the next request once the buffer is that old. The excluded list
// is read when the batch is written, and an excluded account is left out by that same statement; a list that cannot
// be read drops the batch (nothing is counted without it, as for an unbuffered write). The accounts stay in memory
// only until the write; the stored counts carry none. A process that is frozen or recycled before its write loses
// what it holds (an accepted undercount, docs/DECISIONS.md); Shutdown writes it on SIGTERM.
type Counter struct {
	store    CounterStore
	excluded func(ctx context.Context) ([]string, error)
	log      *slog.Logger

	every time.Duration // 0: every Add writes at once
	batch BatchStore
	now   func() time.Time
	mu    sync.Mutex
	buf   map[bufferedKey]int32
	since time.Time // when the oldest buffered count arrived
	stop  chan struct{}
	once  sync.Once // closes stop once, however many callers Close
}

// bufferedKey carries the UTC day of the request, so a count keeps its own day when the write comes after midnight.
type bufferedKey struct {
	user   uuid.UUID
	metric string
	day    time.Time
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

// NewBufferedCounter is a Counter that writes at most once per `every`, in one statement. It starts a ticker that
// writes the buffer; Close or Shutdown stops it after a last write.
func NewBufferedCounter(
	st BatchStore, excluded func(ctx context.Context) ([]string, error), log *slog.Logger, every time.Duration,
) *Counter {
	c := NewCounter(st, excluded, log)
	c.every, c.batch, c.now = every, st, time.Now
	c.buf = map[bufferedKey]int32{}
	c.stop = make(chan struct{})
	liveCounters.Store(c, struct{}{})

	go func() {
		t := time.NewTicker(every)
		defer t.Stop()

		for {
			select {
			case <-t.C:
				c.Flush(context.Background())
			case <-c.stop:
				return
			}
		}
	}()

	return c
}

// Shutdown writes every buffered counter of the process and stops their tickers: call it when the server is told to
// stop (SIGTERM), after the last request has been answered.
func Shutdown(ctx context.Context) {
	liveCounters.Range(func(k, _ any) bool {
		k.(*Counter).Close(ctx) //nolint:errcheck,forcetypeassert // only NewBufferedCounter stores here

		return true
	})
}

// Close stops the ticker and writes what is buffered. Safe to call twice, and from several goroutines at once.
func (c *Counter) Close(ctx context.Context) {
	if c.stop == nil {
		return
	}

	liveCounters.Delete(c)

	c.once.Do(func() { close(c.stop) })
	c.Flush(ctx)
}

// Flush writes the buffered counts now (a no-op on an unbuffered counter or an empty buffer).
func (c *Counter) Flush(ctx context.Context) {
	if c.batch == nil {
		return
	}

	c.mu.Lock()
	taken := c.buf
	c.buf = map[bufferedKey]int32{}
	c.mu.Unlock()

	if len(taken) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), countTimeout)
	defer cancel()

	excluded, err := c.excluded(ctx)
	if err != nil {
		c.log.WarnContext(ctx, "usage not counted: the excluded list is unavailable", "err", err)

		return
	}

	arg := store.IncrementCountersBatchParams{Excluded: excluded}
	if arg.Excluded == nil {
		arg.Excluded = []string{}
	}

	for k, n := range taken {
		arg.Users = append(arg.Users, pgtype.UUID{Bytes: k.user, Valid: k.user != uuid.Nil})
		arg.Metrics = append(arg.Metrics, k.metric)
		arg.Counts = append(arg.Counts, n)
		arg.Days = append(arg.Days, pgtype.Date{Time: k.day, Valid: true})
	}

	if err = c.batch.IncrementCountersBatch(ctx, arg); err != nil {
		c.log.WarnContext(ctx, "usage not counted", "metrics", strconv.Itoa(len(taken)), "err", err)
	}
}

// buffer adds one for each metric and reports whether the buffer is due for a write.
func (c *Counter) buffer(user uuid.UUID, metrics []string) (due bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()
	if len(c.buf) == 0 {
		c.since = now
	}

	day := now.UTC().Truncate(24 * time.Hour) //nolint:mnd // one day

	for _, m := range metrics {
		c.buf[bufferedKey{user: user, metric: m, day: day}]++
	}

	return now.Sub(c.since) >= c.every || len(c.buf) >= maxBuffered
}

// Add counts one for each metric today. user is the signed-in account, or uuid.Nil for none. It runs on a context
// that outlives the request (a client that hangs up still counts) with a one second limit.
func (c *Counter) Add(ctx context.Context, user uuid.UUID, metrics ...string) {
	if c.batch != nil {
		if c.buffer(user, metrics) {
			c.Flush(ctx)
		}

		return
	}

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
