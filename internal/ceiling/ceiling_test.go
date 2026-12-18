package ceiling

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const (
	ceilingUSD  = 10.0
	providerMsg = "arn:aws:budgets::123456789012:budget/secret-name AccessDenied"
)

var errProvider = errors.New(providerMsg)

// cancellingSpend cancels the request while the spend is being read, as a client that hangs up does, and then answers
// like a real source: with the context's error when it was cancelled, else with the spend.
type cancellingSpend struct {
	cancel context.CancelFunc
	usd    float64
}

// fakeSpend is a spend source whose answer and call count a test controls.
type fakeSpend struct {
	mu    sync.Mutex
	usd   float64
	err   error
	calls int
}

// logBuf is a goroutine-safe log sink.
type logBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

// clock is a movable time.Now.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

// rig is one Service over the test database with fake spend sources.
type rig struct {
	pool *pgxpool.Pool
	aws  *fakeSpend
	ai   *fakeSpend
	clk  *clock
	logs *logBuf
	svc  *Service
}

// countingStore counts reads and can fail them.
type countingStore struct {
	trips
	reads atomic.Int32
	fail  atomic.Bool
}

func (f *fakeSpend) MonthSpendUSD(context.Context) (float64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++

	return f.usd, f.err
}

func (f *fakeSpend) set(usd float64, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.usd, f.err = usd, err
}

func (f *fakeSpend) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls
}

func (l *logBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.b.Write(p)
}

func (l *logBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.b.String()
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), testdb.Migrated(t))
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	if _, err = pool.Exec(context.Background(), "TRUNCATE cost_ceiling_trips; TRUNCATE users CASCADE"); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	return pool
}

func newRig(t *testing.T) *rig {
	t.Helper()

	r := &rig{
		pool: testPool(t), aws: &fakeSpend{}, ai: &fakeSpend{}, logs: &logBuf{},
		clk: &clock{t: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)},
	}
	r.svc = r.service(r.aws, true)

	return r
}

// service builds another Service over the same database, as another Lambda instance would be. withSpend false is the
// MCP server's: it reads the trip state and never the spend.
func (r *rig) service(aws SpendSource, withSpend bool) *Service {
	cfg := Config{
		Pool: r.pool, CeilingUSD: ceilingUSD, StateTTL: time.Minute, CheckEvery: time.Hour, Now: r.clk.now,
		Log: slog.New(slog.NewJSONHandler(r.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
	if withSpend {
		cfg.AWS, cfg.AISpend = aws, r.ai.MonthSpendUSD
	}

	s, err := New(cfg)
	if err != nil {
		panic(err)
	}

	return s
}

func (r *rig) rows(t *testing.T) int {
	t.Helper()

	var n int
	if err := r.pool.QueryRow(context.Background(), "SELECT count(*) FROM cost_ceiling_trips").Scan(&n); err != nil {
		t.Fatalf("count trips: %v", err)
	}

	return n
}

func (r *rig) admin(t *testing.T) uuid.UUID {
	t.Helper()

	id := uuid.New()
	if _, err := r.pool.Exec(context.Background(),
		`INSERT INTO users (id, email) VALUES ($1, $2)`, id, id.String()+"@example.test"); err != nil {
		t.Fatalf("insert admin: %v", err)
	}

	return id
}

// pastTheCache moves the clock beyond both the state cache and the spend check interval.
func (r *rig) pastTheCache() { r.clk.advance(2 * time.Hour) }

// Trip tier (FULL, cost path): the comparison is "reaches": 9.99 does not trip, 10.00 and 10.01 do.
func TestPaused_TripsWhenTheSpendReachesTheCeiling(t *testing.T) {
	for _, tc := range []struct {
		name   string
		aws    float64
		ai     float64
		paused bool
	}{
		{"just under", 7.00, 2.99, false},
		{"exactly the ceiling", 7.00, 3.00, true},
		{"just over", 7.00, 3.01, true},
		{"aws alone", 10.00, 0, true},
		{"ai alone cannot be the whole month", 0, 9.99, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			r.aws.set(tc.aws, nil)
			r.ai.set(tc.ai, nil)

			if got := r.svc.Paused(context.Background()); got != tc.paused {
				t.Fatalf("Paused = %v, want %v", got, tc.paused)
			}

			want := 0
			if tc.paused {
				want = 1
			}

			if n := r.rows(t); n != want {
				t.Errorf("%d trip rows, want %d", n, want)
			}
		})
	}
}

// A trip records the month, the spend and the ceiling it saw.
func TestPaused_TheTripRecordsSpendAndCeiling(t *testing.T) {
	r := newRig(t)
	r.aws.set(7.5, nil)
	r.ai.set(3.25, nil)

	if !r.svc.Paused(context.Background()) {
		t.Fatal("not paused at 10.75")
	}

	tr, err := r.svc.Trip(context.Background())
	if err != nil || tr == nil {
		t.Fatalf("Trip = %v, %v", tr, err)
	}

	if tr.SpendUSD != 10.75 || tr.CeilingUSD != ceilingUSD ||
		!tr.Month.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("trip = %+v", tr)
	}
}

// Fail safe (FULL): a spend read that fails never pauses; the error line has no provider text.
func TestPaused_ASpendReadFailureNeverPauses(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(r *rig)
	}{
		{"aws fails", func(r *rig) { r.aws.set(0, errProvider); r.ai.set(50, nil) }},
		{"ai ledger fails", func(r *rig) { r.aws.set(50, nil); r.ai.set(0, errProvider) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			tc.set(r)

			if r.svc.Paused(context.Background()) {
				t.Fatal("paused although the spend could not be read")
			}

			if n := r.rows(t); n != 0 {
				t.Errorf("%d trip rows, want 0", n)
			}

			logs := r.logs.String()
			if !strings.Contains(logs, `"level":"ERROR"`) ||
				!strings.Contains(logs, "cost ceiling: this month's spend could not be read; not pausing") {
				t.Errorf("no error line about the spend read: %s", logs)
			}

			for _, leak := range []string{"arn:", "secret-name", "AccessDenied", "123456789012"} {
				if strings.Contains(logs, leak) {
					t.Errorf("the log carries provider text %q: %s", leak, logs)
				}
			}
		})
	}
}

// A trip never ends by itself: a later read failure, spend falling to 0, or the month changing leave it open.
func TestPaused_AnOpenTripHolds(t *testing.T) {
	for _, tc := range []struct {
		name  string
		after func(r *rig)
	}{
		{"spend read fails", func(r *rig) { r.aws.set(0, errProvider) }},
		{"spend falls to zero", func(r *rig) { r.aws.set(0, nil); r.ai.set(0, nil) }},
		{"month changes", func(r *rig) { r.aws.set(0, nil); r.ai.set(0, nil); r.clk.advance(40 * 24 * time.Hour) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			r.aws.set(10, nil)

			if !r.svc.Paused(context.Background()) {
				t.Fatal("did not trip")
			}

			tc.after(r)
			r.pastTheCache()

			if !r.svc.Paused(context.Background()) {
				t.Fatal("the trip ended by itself")
			}

			if n := r.rows(t); n != 1 {
				t.Errorf("%d trip rows, want 1", n)
			}
		})
	}
}

// One trip per month under concurrency, across instances: 20 services check at once, one row, every one paused.
func TestPaused_ConcurrentChecksRecordOneTrip(t *testing.T) {
	r := newRig(t)
	r.aws.set(12, nil)

	const n = 20

	var (
		wg      sync.WaitGroup
		paused  atomic.Int32
		start   = make(chan struct{})
		sources = make([]*Service, n)
	)

	for i := range sources {
		sources[i] = r.service(r.aws, true)
	}

	for _, s := range sources {
		wg.Add(1)

		go func() {
			defer wg.Done()
			<-start

			if s.Paused(context.Background()) {
				paused.Add(1)
			}
		}()
	}

	close(start)
	wg.Wait()

	if rows := r.rows(t); rows != 1 {
		t.Errorf("%d trip rows, want exactly 1", rows)
	}

	if paused.Load() != n {
		t.Errorf("%d of %d instances paused, want all", paused.Load(), n)
	}
}

// Resume ends the trip and records who and when; the month then never trips again, the next month can.
func TestResume_EndsTheTripAndTheMonthNeverTripsAgain(t *testing.T) {
	r := newRig(t)
	r.aws.set(11, nil)
	ctx := context.Background()

	if !r.svc.Paused(ctx) {
		t.Fatal("did not trip")
	}

	admin := r.admin(t)
	audits := 0

	resumed, err := r.svc.Resume(ctx, admin, func(_ context.Context, _ *store.Queries, tr Trip) error {
		audits++

		if tr.SpendUSD != 11 || tr.CeilingUSD != ceilingUSD {
			t.Errorf("audit saw %+v", tr)
		}

		return nil
	})
	if err != nil || !resumed || audits != 1 {
		t.Fatalf("Resume = %v, %v, audits %d", resumed, err, audits)
	}

	if r.svc.Paused(ctx) {
		t.Fatal("still paused on the instance that resumed")
	}

	var by pgtype.UUID

	var at pgtype.Timestamptz
	if err = r.pool.QueryRow(ctx, "SELECT resumed_by, resumed_at FROM cost_ceiling_trips").Scan(&by, &at); err != nil ||
		by.Bytes != admin || !at.Valid {
		t.Fatalf("resumed_by %v resumed_at %v: %v", by, at, err)
	}

	// Later the same month, still over the ceiling: no second trip, and the spend is not even read (FR-005).
	before := r.aws.count()

	r.pastTheCache() // two hours on, still December

	if r.svc.Paused(ctx) || r.rows(t) != 1 {
		t.Fatalf("tripped again in the resumed month (rows %d)", r.rows(t))
	}

	if got := r.aws.count(); got != before {
		t.Errorf("spend read %d more times in a resumed month", got-before)
	}

	// Next month over the ceiling: the check starts fresh.
	r.clk.advance(30 * 24 * time.Hour)

	if !r.svc.Paused(ctx) || r.rows(t) != 2 {
		t.Fatalf("no new trip next month (rows %d)", r.rows(t))
	}
}

// With no open trip Resume changes nothing, writes no audit row and says false.
func TestResume_WithNoOpenTripDoesNothing(t *testing.T) {
	r := newRig(t)
	calls := 0

	resumed, err := r.svc.Resume(context.Background(), r.admin(t),
		func(context.Context, *store.Queries, Trip) error { calls++; return nil })
	if err != nil || resumed || calls != 0 {
		t.Fatalf("Resume = %v, %v, audit calls %d", resumed, err, calls)
	}
}

// A failed audit write rolls the resume back: the trip stays open (an unaudited resume is not allowed).
func TestResume_ARefusedAuditKeepsTheTripOpen(t *testing.T) {
	r := newRig(t)
	r.aws.set(10, nil)

	if !r.svc.Paused(context.Background()) {
		t.Fatal("did not trip")
	}

	_, err := r.svc.Resume(context.Background(), r.admin(t),
		func(context.Context, *store.Queries, Trip) error { return errors.New("audit down") })
	if err == nil {
		t.Fatal("Resume succeeded although the audit failed")
	}

	var open int
	if err = r.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM cost_ceiling_trips WHERE resumed_at IS NULL").Scan(&open); err != nil || open != 1 {
		t.Fatalf("open trips %d: %v", open, err)
	}
}

// FR-007: no ceiling, no check, no spend read.
func TestPaused_NoCeilingNeverReadsTheSpend(t *testing.T) {
	r := newRig(t)
	r.aws.set(1000, nil)

	s, err := New(Config{
		Pool: r.pool, AWS: r.aws, AISpend: r.ai.MonthSpendUSD, CeilingUSD: 0, StateTTL: time.Minute,
		CheckEvery: time.Hour, Now: r.clk.now, Log: slog.Default(),
	})
	if err != nil {
		t.Fatal(err)
	}

	if s.Paused(context.Background()) || r.aws.count() != 0 || r.ai.count() != 0 {
		t.Errorf("a service with no ceiling paused or read the spend (aws %d, ai %d)", r.aws.count(), r.ai.count())
	}
}

// The MCP server's service has no spend source: it never reads one, and still sees a trip another instance wrote.
func TestPaused_WithoutASpendSourceItOnlyReadsTheTripState(t *testing.T) {
	r := newRig(t)
	r.aws.set(50, nil)
	mcp := r.service(r.aws, false)

	if mcp.Paused(context.Background()) || r.aws.count() != 0 || r.rows(t) != 0 {
		t.Fatalf("the read-only service checked the spend (aws calls %d, rows %d)", r.aws.count(), r.rows(t))
	}

	if !r.svc.Paused(context.Background()) {
		t.Fatal("the API instance did not trip")
	}

	r.pastTheCache()

	if !mcp.Paused(context.Background()) {
		t.Fatal("the read-only service did not see the trip")
	}
}

func (c *countingStore) GetOpenCeilingTrip(ctx context.Context) (store.GetOpenCeilingTripRow, error) {
	c.reads.Add(1)

	if c.fail.Load() {
		return store.GetOpenCeilingTripRow{}, errors.New("postgres: password authentication failed for user secretuser")
	}

	return c.trips.GetOpenCeilingTrip(ctx)
}

// NFR-001: the trip state is read at most once per StateTTL.
func TestPaused_TheStateIsCachedForTheTTL(t *testing.T) {
	r := newRig(t)
	cs := &countingStore{trips: r.svc.q}
	r.svc.q = cs

	for range 5 {
		r.svc.Paused(context.Background())
	}

	if got := cs.reads.Load(); got != 1 {
		t.Fatalf("%d state reads inside the TTL, want 1", got)
	}

	r.clk.advance(61 * time.Second)
	r.svc.Paused(context.Background())

	if got := cs.reads.Load(); got != 2 {
		t.Fatalf("%d state reads after the TTL, want 2", got)
	}
}

// A state read that fails never resumes (a cached "paused" stays) and, with nothing cached, answers not paused with a
// warning that holds no database text.
func TestPaused_AStateReadFailureNeverResumes(t *testing.T) {
	r := newRig(t)
	r.aws.set(10, nil)
	ctx := context.Background()

	cs := &countingStore{trips: r.svc.q}
	r.svc.q = cs

	if !r.svc.Paused(ctx) {
		t.Fatal("did not trip")
	}

	cs.fail.Store(true)
	r.clk.advance(2 * time.Minute)

	if !r.svc.Paused(ctx) {
		t.Fatal("a failed state read resumed the service")
	}

	fresh := r.service(r.aws, false)
	fresh.q = cs

	if fresh.Paused(ctx) {
		t.Fatal("a failed state read with nothing cached paused the service")
	}

	logs := r.logs.String()
	if !strings.Contains(logs, `"level":"WARN"`) || strings.Contains(logs, "secretuser") {
		t.Errorf("want a warning with no database text: %s", logs)
	}
}

// Q2: "an admin resume holds for the rest of the UTC month in which the admin resumed". A trip from December that an
// admin resumes on 3 January holds January (no row of January's own is needed), and February can trip again.
func TestResume_HoldsTheMonthInWhichTheAdminResumed(t *testing.T) {
	r := newRig(t)
	r.aws.set(11, nil)
	ctx := context.Background()

	if !r.svc.Paused(ctx) {
		t.Fatal("did not trip in December")
	}

	r.clk.advance(24 * 24 * time.Hour) // 3 January 2027: the trip holds across the month change

	if !r.svc.Paused(ctx) {
		t.Fatal("the December trip ended with the month")
	}

	if resumed, err := r.svc.Resume(
		ctx,
		r.admin(t),
		func(context.Context, *store.Queries, Trip) error { return nil },
	); err != nil ||
		!resumed {
		t.Fatalf("Resume = %v, %v", resumed, err)
	}

	r.clk.advance(2 * time.Hour) // a later check, still 3 January, still over the ceiling

	if r.svc.Paused(ctx) || r.rows(t) != 1 {
		t.Fatalf("tripped again in the month of the resume (rows %d)", r.rows(t))
	}

	r.clk.advance(30 * 24 * time.Hour) // February

	if !r.svc.Paused(ctx) || r.rows(t) != 2 {
		t.Fatalf("no new trip the month after (rows %d)", r.rows(t))
	}
}

func (c cancellingSpend) MonthSpendUSD(ctx context.Context) (float64, error) {
	c.cancel()

	if err := ctx.Err(); err != nil {
		return 0, err
	}

	return c.usd, nil
}

// A client that disconnects during the spend read must not cancel the check: no false error line, the trip is recorded
// and this instance answers paused on the next call at once.
func TestPaused_AClientHangingUpDoesNotCancelTheCheck(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(context.Background())
	r.svc = r.service(cancellingSpend{cancel: cancel, usd: 12}, true)

	r.svc.Paused(ctx)

	if r.rows(t) != 1 {
		t.Fatalf("%d trip rows after a cancelled request, want 1", r.rows(t))
	}

	if strings.Contains(r.logs.String(), `"level":"ERROR"`) {
		t.Errorf("a client hang-up logged an error: %s", r.logs.String())
	}

	if !r.svc.Paused(context.Background()) {
		t.Error("the instance that recorded the trip is not paused on the next call")
	}
}
