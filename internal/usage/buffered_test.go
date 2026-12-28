package usage_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// bufferedSpy counts the batch statements that reach the database.
type bufferedSpy struct {
	usage.BatchStore
	batches int
}

func (b *bufferedSpy) IncrementCountersBatch(ctx context.Context, arg store.IncrementCountersBatchParams) error {
	b.batches++

	return b.BatchStore.IncrementCountersBatch(ctx, arg)
}

// v1-76 (Q2 = B): a buffered counter writes nothing until its interval has passed, then writes everything in one
// statement, and the day's totals equal what unbuffered counting gives for the same calls. An excluded account is never
// counted, the same as unbuffered, and an unreadable list counts nothing.
func TestBufferedCounter_TotalsEqualUnbufferedAndExclusionStaysExact(t *testing.T) {
	r := newRig(t, 1)
	normal := r.user(t, "n@example.test", "2026-12-01T00:00:00Z")
	admin := r.user(t, adminEmail, "2026-12-01T00:00:00Z")
	tester := r.user(t, strings.ToUpper(testerEmail), "2026-12-01T00:00:00Z")
	spy := &bufferedSpy{BatchStore: r.q}
	logs := &bytes.Buffer{}
	c := usage.NewBufferedCounter(spy, fixedList, slog.New(slog.NewTextHandler(logs, nil)), time.Hour)
	t.Cleanup(func() { c.Close(context.Background()) })
	ctx := context.Background()

	// The same calls as TestCounter_SkipsExcludedAccounts, with repeats.
	for range 3 {
		c.Add(ctx, normal, "screen:jobs", "req:api")
		c.Add(ctx, uuid.Nil, "screen:jobs")
		c.Add(ctx, admin, "screen:jobs", "req:api")
		c.Add(ctx, tester, "screen:jobs")
	}

	if got := r.counterValue(t, "screen:jobs"); got != 0 || spy.batches != 0 {
		t.Fatalf("written before the interval: screen:jobs = %v after %d batches", got, spy.batches)
	}

	c.Flush(ctx)

	if spy.batches != 1 {
		t.Errorf("%d batch statements, want 1", spy.batches)
	}

	if got := r.counterValue(t, "screen:jobs"); got != 6 { // 3 x (the normal account and the request with no account)
		t.Errorf("screen:jobs = %v, want 6", got)
	}

	if got := r.counterValue(t, "req:api"); got != 3 {
		t.Errorf("req:api = %v, want 3 (the admin's requests are not counted)", got)
	}

	c.Flush(ctx) // an empty buffer writes nothing

	if spy.batches != 1 {
		t.Errorf("an empty flush made a statement: %d", spy.batches)
	}
}

// The next Add once the buffer is older than the interval writes it; Close writes the rest (the SIGTERM path); a list
// that cannot be read drops the batch rather than count it without the list.
func TestBufferedCounter_FlushesWhenOldAndOnCloseAndFailsClosed(t *testing.T) {
	r := newRig(t, 1)
	normal := r.user(t, "n@example.test", "2026-12-01T00:00:00Z")
	ctx := context.Background()

	c := usage.NewBufferedCounter(
		r.q,
		fixedList,
		slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)),
		50*time.Millisecond,
	)
	c.Add(ctx, normal, "screen:jobs")
	time.Sleep(120 * time.Millisecond) // older than the interval: the ticker or the next Add writes it
	c.Add(ctx, normal, "screen:jobs")
	c.Close(ctx)

	if got := r.counterValue(t, "screen:jobs"); got != 2 {
		t.Errorf("screen:jobs = %v, want 2 (one written when old, one on close)", got)
	}

	logs := &bytes.Buffer{}
	broken := usage.NewBufferedCounter(r.q,
		func(context.Context) ([]string, error) { return nil, errors.New("list down") },
		slog.New(slog.NewTextHandler(logs, nil)), time.Hour)
	broken.Add(ctx, normal, "screen:privacy")
	broken.Close(ctx)

	if got := r.counterValue(t, "screen:privacy"); got != 0 {
		t.Errorf("counted without the excluded list: %v", got)
	}

	if !strings.Contains(logs.String(), "excluded list is unavailable") {
		t.Errorf("no warning for the unreadable list: %s", logs.String())
	}
}

// A count keeps the UTC day of its request when the write comes after midnight (the buffer is held for up to 30 s).
func TestBufferedCounter_CountsKeepTheirOwnDayAcrossMidnight(t *testing.T) {
	r := newRig(t, 1)
	normal := r.user(t, "n@example.test", "2026-12-01T00:00:00Z")
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 23, 59, 58, 0, time.UTC)
	c := usage.NewBufferedCounter(r.q, fixedList, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), time.Hour)
	c.SetClock(func() time.Time { return now })
	t.Cleanup(func() { c.Close(ctx) })

	c.Add(ctx, normal, "screen:jobs")
	c.Add(ctx, uuid.Nil, "screen:jobs")

	now = now.Add(4 * time.Second) // 00:00:02 the next day

	c.Add(ctx, normal, "screen:jobs")
	c.Flush(ctx)

	rows, err := r.pool.Query(ctx,
		"SELECT to_char(date, 'YYYY-MM-DD'), value::int FROM metrics_daily WHERE metric = 'screen:jobs' ORDER BY date")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	got := map[string]int{}

	for rows.Next() {
		var day string
		var n int

		if err = rows.Scan(&day, &n); err != nil {
			t.Fatal(err)
		}

		got[day] = n
	}

	if len(got) != 2 || got["2026-12-26"] != 2 || got["2026-12-27"] != 1 {
		t.Errorf("counts by day = %v, want 2026-12-26: 2 and 2026-12-27: 1", got)
	}
}

// Close from several goroutines at once (a SIGTERM handler and a test cleanup, say) neither panics on a double close
// nor loses the buffered count.
func TestBufferedCounter_ConcurrentCloseIsSafe(t *testing.T) {
	r := newRig(t, 1)
	normal := r.user(t, "n@example.test", "2026-12-01T00:00:00Z")
	ctx := context.Background()
	c := usage.NewBufferedCounter(r.q, fixedList, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), time.Hour)
	c.Add(ctx, normal, "screen:jobs")

	var wg sync.WaitGroup

	for range 16 {
		wg.Go(func() { c.Close(ctx) })
	}

	wg.Wait()
	usage.Shutdown(ctx) // and again through the process-wide path

	if got := r.counterValue(t, "screen:jobs"); got != 1 {
		t.Errorf("screen:jobs = %v, want 1", got)
	}
}
