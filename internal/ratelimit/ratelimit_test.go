package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

var t0 = time.Date(2026, time.June, 15, 10, 20, 30, 0, time.UTC)

type failing struct{ calls int }

// leaky is a store whose error is the one it is given.
type leaky struct{ err error }

type rig struct {
	pool    *pgxpool.Pool
	l       *Limiter
	user    uuid.UUID
	subject uuid.UUID
	now     time.Time
}

// newRig gives a migrated database with one user, and a Limiter whose clock the test moves through r.now.
func newRig(t *testing.T) *rig {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), testdb.Fresh(t))
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	r := &rig{pool: pool, user: uuid.New(), subject: uuid.New(), now: t0}
	if _, err = pool.Exec(context.Background(),
		`INSERT INTO users (id, email) VALUES ($1, 'who@example.test')`, r.user); err != nil {
		t.Fatal(err)
	}

	r.l = New(store.New(pool), func() time.Time { return r.now })

	return r
}

func (r *rig) take(t *testing.T, k Kind, window time.Duration, n, limit int) (int, time.Duration) {
	t.Helper()

	granted, retry, err := r.l.Take(context.Background(), k, r.subject, r.user, window, n, limit)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}

	return granted, retry
}

func (r *rig) stored(t *testing.T) (total int) {
	t.Helper()

	if err := r.pool.QueryRow(context.Background(),
		`SELECT COALESCE(SUM(count), 0) FROM rate_counters WHERE subject = $1`, r.subject).Scan(&total); err != nil {
		t.Fatal(err)
	}

	return total
}

// Limit hit, then refused, then allowed again once the window has reset.
func TestTake_RefusesPastTheLimitAndResetsWithTheWindow(t *testing.T) {
	r := newRig(t)

	for i := 1; i <= 3; i++ {
		if g, _ := r.take(t, MCPCalls, time.Hour, 1, 3); g != 1 {
			t.Fatalf("call %d: granted %d, want 1", i, g)
		}
	}

	g, retry := r.take(t, MCPCalls, time.Hour, 1, 3)
	if g != 0 {
		t.Fatalf("call 4: granted %d, want 0 (the limit is 3)", g)
	}

	if want := 39*time.Minute + 30*time.Second; retry != want {
		t.Errorf("retryAfter = %v, want %v (to the end of the clock hour)", retry, want)
	}

	r.now = time.Date(2026, time.June, 15, 11, 0, 0, 0, time.UTC) // the next hour

	if g, _ := r.take(t, MCPCalls, time.Hour, 1, 3); g != 1 {
		t.Errorf("first call of the next window: granted %d, want 1", g)
	}
}

// A refused take adds nothing: the stored count stays where the limit stopped it, however many calls are refused.
func TestTake_ARefusedTakeAddsNothing(t *testing.T) {
	r := newRig(t)

	for range 3 {
		r.take(t, MCPCalls, time.Hour, 1, 3)
	}

	for range 5 {
		r.take(t, MCPCalls, time.Hour, 1, 3)
	}

	if got := r.stored(t); got != 3 {
		t.Errorf("stored count = %d, want 3", got)
	}
}

// 480 used and a 50-job answer: 20 granted in this take, then nothing (US2).
func TestTake_CutsTheCrossingTakeToTheRemainderThenRefuses(t *testing.T) {
	r := newRig(t)

	if g, _ := r.take(t, MCPJobs, 24*time.Hour, 480, 500); g != 480 {
		t.Fatalf("first take granted %d, want 480", g)
	}

	if g, _ := r.take(t, MCPJobs, 24*time.Hour, 50, 500); g != 20 {
		t.Fatalf("crossing take granted %d, want 20", g)
	}

	if g, retry := r.take(t, MCPJobs, 24*time.Hour, 1, 500); g != 0 || retry < time.Second {
		t.Fatalf("take at the cap = %d, retry %v; want 0 and a retry of at least a second", g, retry)
	}

	r.now = time.Date(2026, time.June, 16, 0, 0, 0, 0, time.UTC) // the next UTC day

	if g, _ := r.take(t, MCPJobs, 24*time.Hour, 50, 500); g != 50 {
		t.Errorf("next day granted %d, want 50", g)
	}
}

// A first take bigger than the limit is cut to the limit, not refused.
func TestTake_AFirstTakeBiggerThanTheLimitIsCut(t *testing.T) {
	r := newRig(t)

	if g, _ := r.take(t, MCPJobs, 24*time.Hour, 600, 500); g != 500 {
		t.Fatalf("granted %d, want 500", g)
	}

	if g, _ := r.take(t, MCPJobs, 24*time.Hour, 1, 500); g != 0 {
		t.Errorf("the next take granted %d, want 0", g)
	}
}

// NFR-002: 20 parallel takes at limit-1 let exactly one through. Real Postgres, real goroutines.
func TestTake_TwentyParallelTakesAtLimitMinusOneGrantExactlyOne(t *testing.T) {
	r := newRig(t)
	r.take(t, MCPCalls, time.Hour, 59, 60) // 59 used: one left

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		granted int
		start   = make(chan struct{})
	)

	for range 20 {
		wg.Add(1)

		go func() {
			defer wg.Done()
			<-start

			g, _, err := r.l.Take(context.Background(), MCPCalls, r.subject, r.user, time.Hour, 1, 60)
			if err != nil {
				t.Errorf("Take: %v", err)
			}

			mu.Lock()
			granted += g
			mu.Unlock()
		}()
	}

	close(start)
	wg.Wait()

	if granted != 1 {
		t.Errorf("granted %d of 20 parallel takes at limit-1, want exactly 1", granted)
	}

	if got := r.stored(t); got != 60 {
		t.Errorf("stored count = %d, want 60", got)
	}
}

// Kinds and subjects are separate counters.
func TestTake_KindsAndSubjectsAreSeparate(t *testing.T) {
	r := newRig(t)
	r.take(t, MCPCalls, time.Hour, 1, 1)

	if g, _ := r.take(t, APICalls, time.Hour, 1, 1); g != 1 {
		t.Errorf("another kind granted %d, want 1", g)
	}

	other := uuid.New()

	g, _, err := r.l.Take(context.Background(), MCPCalls, other, r.user, time.Hour, 1, 1)
	if err != nil || g != 1 {
		t.Errorf("another subject: granted %d, err %v; want 1", g, err)
	}
}

func (f *failing) TakeRate(context.Context, store.TakeRateParams) (int32, error) {
	f.calls++

	return 0, errors.New("the store is down")
}

func (f *failing) TakeRatePair(context.Context, store.TakeRatePairParams) (store.TakeRatePairRow, error) {
	f.calls++

	return store.TakeRatePairRow{}, errors.New("the store is down")
}

// Limit 0 (an admin) makes no database call; n < 1 takes nothing and makes none.
func TestTake_NoLimitAndNothingToTakeMakeNoDatabaseCall(t *testing.T) {
	q := &failing{}
	l := New(q, func() time.Time { return t0 })

	g, _, err := l.Take(context.Background(), MCPCalls, uuid.New(), uuid.New(), time.Hour, 7, 0)
	if err != nil || g != 7 {
		t.Errorf("limit 0: granted %d, err %v; want 7 and no error", g, err)
	}

	g, _, err = l.Take(context.Background(), MCPJobs, uuid.New(), uuid.New(), time.Hour, 0, 500)
	if err != nil || g != 0 {
		t.Errorf("n = 0: granted %d, err %v; want 0 and no error", g, err)
	}

	if q.calls != 0 {
		t.Errorf("%d database calls, want none", q.calls)
	}
}

// NFR-003: a store error comes back as an error and grants nothing, so the caller can refuse the request.
func TestTake_AStoreErrorIsReturnedAndGrantsNothing(t *testing.T) {
	l := New(&failing{}, func() time.Time { return t0 })

	g, _, err := l.Take(context.Background(), MCPCalls, uuid.New(), uuid.New(), time.Hour, 1, 60)
	if err == nil || g != 0 {
		t.Errorf("granted %d, err %v; want 0 and an error", g, err)
	}
}

// A store error is returned as its type only: a Postgres error text can quote an id, and callers log what Take returns.
func TestTake_AStoreErrorCarriesItsTypeNotItsText(t *testing.T) {
	const quoted = "6f1c2f0e-0b0e-4c53-9d5e-3c6f0d1d9a11"

	q := &leaky{err: fmt.Errorf("wrapped: %w", errors.New("Key (user_id)=("+quoted+") is not present"))}
	l := New(q, func() time.Time { return t0 })

	_, _, err := l.Take(context.Background(), MCPCalls, uuid.New(), uuid.New(), time.Hour, 1, 60)
	if err == nil || strings.Contains(err.Error(), quoted) || !strings.Contains(err.Error(), "*errors.errorString") {
		t.Errorf("err = %v, want the error type and no quoted id", err)
	}
}

func (l *leaky) TakeRate(context.Context, store.TakeRateParams) (int32, error) { return 0, l.err }

func (l *leaky) TakeRatePair(context.Context, store.TakeRatePairParams) (store.TakeRatePairRow, error) {
	return store.TakeRatePairRow{}, l.err
}

// FR-008: deleting the user deletes the counters.
func TestTake_TheCountersGoWithTheAccount(t *testing.T) {
	r := newRig(t)
	r.take(t, MCPCalls, time.Hour, 1, 60)

	if _, err := r.pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, r.user); err != nil {
		t.Fatal(err)
	}

	if got := r.stored(t); got != 0 {
		t.Errorf("%d counted units left after the account was deleted", got)
	}
}

func TestRetryIn_RoundsUpToWholeSecondsAtLeastOne(t *testing.T) {
	for in, want := range map[time.Duration]time.Duration{
		0: time.Second, time.Millisecond: time.Second, time.Second: time.Second,
		1001 * time.Millisecond: 2 * time.Second, 39*time.Minute + 30*time.Second: 39*time.Minute + 30*time.Second,
	} {
		if got := retryIn(in); got != want {
			t.Errorf("retryIn(%v) = %v, want %v", in, got, want)
		}
	}
}

// takeMCP takes from one token of the rig's user (the token is the given subject) and fails the test on a store error.
func (r *rig) takeMCP(t *testing.T, k Kind, token uuid.UUID, n, tokenLimit, userLimit int) Taken {
	t.Helper()

	window := time.Hour
	if k == MCPJobs {
		window = 24 * time.Hour
	}

	got, err := r.l.TakeMCP(context.Background(), k, token, r.user, window, n, tokenLimit, userLimit)
	if err != nil {
		t.Fatalf("TakeMCP: %v", err)
	}

	return got
}

func (r *rig) userStored(t *testing.T, k Kind) (total int) {
	t.Helper()

	if err := r.pool.QueryRow(context.Background(),
		`SELECT COALESCE(SUM(count), 0) FROM rate_counters WHERE kind = $1 AND subject = $2`, string(k), r.user,
	).Scan(&total); err != nil {
		t.Fatal(err)
	}

	return total
}

// Two tokens of one user draw on the user's budget; the smaller remainder governs and names its scope; each counter is
// charged only what was granted.
func TestTakeMCP_TheSmallerRemainderGovernsAndEachCounterIsChargedWhatWasGranted(t *testing.T) {
	r := newRig(t)
	a, b := uuid.New(), uuid.New()

	if got := r.takeMCP(t, MCPJobs, a, 300, 400, 500); got.Granted != 300 || got.Scope != "" {
		t.Fatalf("token A: %+v, want 300 granted", got)
	}

	got := r.takeMCP(t, MCPJobs, b, 300, 400, 500) // the user has 200 left, the token 400
	if got.Granted != 200 || got.Scope != ScopeUser || got.RetryAfter < time.Second {
		t.Fatalf("token B: %+v, want 200 granted, the user scope and a wait", got)
	}

	got = r.takeMCP(t, MCPJobs, b, 10, 400, 500)
	if got.Granted != 0 || got.Scope != ScopeUser {
		t.Fatalf("token B again: %+v, want nothing and the user scope", got)
	}

	if user := r.userStored(t, MCPUserJobs); user != 500 {
		t.Errorf("the user's counter holds %d, want 500", user)
	}

	// The next day, with the token's own cap the smaller one: it governs.
	r.now = r.now.Add(24 * time.Hour)

	got = r.takeMCP(t, MCPJobs, a, 50, 20, 500)
	if got.Granted != 20 || got.Scope != ScopeToken {
		t.Errorf("token A, next day: %+v, want 20 granted and the token scope", got)
	}

	if user := r.userStored(t, MCPUserJobs); user != 520 {
		t.Errorf("the user's counters hold %d, want 500 + 20: the user is charged only the grant", user)
	}
}

// The user's counter is keyed by the user, never by the token.
func TestTakeMCP_TheUserCounterIsOneRowForAllTheUsersTokens(t *testing.T) {
	r := newRig(t)

	for range 3 {
		r.takeMCP(t, MCPCalls, uuid.New(), 1, 60, 60)
	}

	var rows int
	if err := r.pool.QueryRow(
		context.Background(),
		`SELECT count(*) FROM rate_counters WHERE kind = 'mcp_user_calls' AND subject = $1`,
		r.user,
	).Scan(&rows); err != nil {
		t.Fatal(err)
	}

	if got := r.userStored(t, MCPUserCalls); got != 3 || rows != 1 {
		t.Errorf("user counter = %d in %d rows, want 3 in 1", got, rows)
	}
}

// Parallel takes on two tokens of one user never pass the user's cap.
func TestTakeMCP_ParallelTakesOnTwoTokensNeverPassTheUsersCap(t *testing.T) {
	r := newRig(t)
	tokens := [2]uuid.UUID{uuid.New(), uuid.New()}

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		granted int
		start   = make(chan struct{})
	)

	for i := range 40 {
		wg.Add(1)

		go func() {
			defer wg.Done()
			<-start

			got, err := r.l.TakeMCP(context.Background(), MCPCalls, tokens[i%2], r.user, time.Hour, 1, 30, 30)
			if err != nil {
				t.Errorf("TakeMCP: %v", err)
			}

			mu.Lock()
			granted += got.Granted
			mu.Unlock()
		}()
	}

	close(start)
	wg.Wait()

	if granted != 30 || r.userStored(t, MCPUserCalls) != 30 {
		t.Errorf("granted %d, user counter %d, want exactly 30", granted, r.userStored(t, MCPUserCalls))
	}
}

// Both limits 0 (an admin) makes no database call; one 0 leaves only the other.
func TestTakeMCP_NoLimitMakesNoDatabaseCallAndOneZeroLimitIsOpen(t *testing.T) {
	q := &failing{}

	got, err := New(q, func() time.Time { return t0 }).TakeMCP(
		context.Background(), MCPCalls, uuid.New(), uuid.New(), time.Hour, 5, 0, 0)
	if err != nil || got.Granted != 5 || q.calls != 0 {
		t.Errorf("both 0: %+v, %v, %d database calls; want 5 granted and none", got, err, q.calls)
	}

	r := newRig(t)
	if got := r.takeMCP(t, MCPCalls, uuid.New(), 5, 0, 3); got.Granted != 3 || got.Scope != ScopeUser {
		t.Errorf("token limit 0, user limit 3: %+v, want 3 granted by the user scope", got)
	}
}

// The user's rows go with the account and with the purge, like the token's.
func TestTakeMCP_TheUsersRowsAreDeletedWithTheAccountAndThePurge(t *testing.T) {
	r := newRig(t)
	r.takeMCP(t, MCPCalls, uuid.New(), 1, 60, 60)

	n, err := store.New(r.pool).PurgeRateCounters(context.Background(),
		pgtype.Timestamptz{Time: r.now.Add(72 * time.Hour), Valid: true})
	if err != nil || n != 2 {
		t.Fatalf("purge removed %d rows (%v), want the token's and the user's", n, err)
	}
}
