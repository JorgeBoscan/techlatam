// Integration tests for the waitlist place (WP16, FR-016). They run on a
// fresh Postgres: the place is a database computation, so only the database
// can prove it. None call t.Parallel(): they share one database.
package store_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Users 3, 4, 1 and 8 are waitlisted, in that order. 3 and 4 signed up at the
// same instant, so only the id tells them apart; 1 has the lowest id but
// signed up later than both, so ordering by id alone gets it wrong. Active, paused and deleted accounts sit
// between and before them and must not count.
var wlFixture = []wlUser{
	{n: 1, status: "waitlist", minutes: 5},
	{n: 2, status: "active", minutes: 1},
	{n: 3, status: "waitlist", minutes: 2},
	{n: 4, status: "waitlist", minutes: 2},
	{n: 5, status: "active", minutes: 3},
	{n: 6, status: "paused", minutes: -5},
	{n: 7, status: "deleted", minutes: -4},
	{n: 8, status: "waitlist", minutes: 9},
}

var wlBase = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

type wlUser struct {
	n       int // 1..9, becomes the id's last digit so id order is known
	status  string
	minutes int // sign-up time, minutes after a fixed base
}

func wlID(n int) pgtype.UUID {
	var id pgtype.UUID
	if err := id.Scan(fmt.Sprintf("00000000-0000-0000-0000-00000000000%d", n)); err != nil {
		panic(err)
	}

	return id
}

func seedWaitlist(ctx context.Context, t *testing.T, users []wlUser) (*store.Queries, *pgxpool.Pool) {
	t.Helper()

	dsn := testDSN(t)
	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("reset database: %v", err)
	}

	if out, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply migrations: %v\n%s", err, out)
	}

	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	for _, u := range users {
		_, err := pool.Exec(ctx,
			`INSERT INTO users (id, email, status, created_at) VALUES ($1, $2, $3, $4)`,
			wlID(u.n), fmt.Sprintf("u%d@example.test", u.n), u.status, wlBase.Add(time.Duration(u.minutes)*time.Minute))
		if err != nil {
			t.Fatalf("seed user %d: %v", u.n, err)
		}
	}

	return store.New(pool), pool
}

// position asks the way the handler does: from the user's own row.
func position(ctx context.Context, t *testing.T, q *store.Queries, n int) int32 {
	t.Helper()

	u, err := q.GetUserByID(ctx, wlID(n))
	if err != nil {
		t.Fatalf("load user %d: %v", n, err)
	}

	got, err := q.WaitlistPosition(ctx, store.WaitlistPositionParams{CreatedAt: u.CreatedAt, ID: u.ID})
	if err != nil {
		t.Fatalf("position of user %d: %v", n, err)
	}

	return got
}

func wantPositions(ctx context.Context, t *testing.T, q *store.Queries, want map[int]int32) {
	t.Helper()

	for n, w := range want {
		if got := position(ctx, t, q, n); got != w {
			t.Errorf("user %d: position %d, want %d", n, got, w)
		}
	}
}

func TestWaitlistPosition_OrdersBySignupThenIDAndSkipsEveryoneNotWaitlisted(t *testing.T) {
	ctx := context.Background()
	q, _ := seedWaitlist(ctx, t, wlFixture)

	wantPositions(ctx, t, q, map[int]int32{3: 1, 4: 2, 1: 3, 8: 4})
}

func TestWaitlistPosition_MovesUpWhenSomeoneAheadIsActivated(t *testing.T) {
	ctx := context.Background()
	q, pool := seedWaitlist(ctx, t, wlFixture)

	if _, err := pool.Exec(ctx, `UPDATE users SET status = 'active' WHERE id = $1`, wlID(3)); err != nil {
		t.Fatal(err)
	}

	wantPositions(ctx, t, q, map[int]int32{4: 1, 1: 2, 8: 3})
}

func TestWaitlistPosition_MovesUpWhenSomeoneAheadLeaves(t *testing.T) {
	ctx := context.Background()
	q, pool := seedWaitlist(ctx, t, wlFixture)

	// Leaving is a status change to deleted or the row going; both must count.
	if _, err := pool.Exec(ctx, `UPDATE users SET status = 'deleted' WHERE id = $1`, wlID(3)); err != nil {
		t.Fatal(err)
	}

	wantPositions(ctx, t, q, map[int]int32{4: 1, 1: 2, 8: 3})

	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, wlID(4)); err != nil {
		t.Fatal(err)
	}

	wantPositions(ctx, t, q, map[int]int32{1: 1, 8: 2})
}

// A later sign-up never changes an earlier user's place.
func TestWaitlistPosition_ALaterSignupDoesNotMoveAnEarlierOne(t *testing.T) {
	ctx := context.Background()
	q, pool := seedWaitlist(ctx, t, wlFixture)

	if _, err := pool.Exec(ctx,
		`INSERT INTO users (id, email, status, created_at) VALUES ($1, 'late@example.test', 'waitlist', $2)`,
		wlID(9), wlBase.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	wantPositions(ctx, t, q, map[int]int32{3: 1, 4: 2, 1: 3, 8: 4, 9: 5})
}
