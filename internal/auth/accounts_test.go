// Integration tests for accounts.go against TEST_DATABASE_URL: the properties
// here (exactly one row under concurrency, an exact cap, a conflict that
// touches nothing) are about what the database ends up holding.
package auth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

var migrateOnce sync.Once

type capFunc func(context.Context) (int, bool, error)

// accountsPool resets TEST_DATABASE_URL to the migrated schema once per test
// binary, then empties users for each test. Skips when the variable is unset.
// ponytail: no shared helper exists (each package keeps its own); extract a testdb package when a third copy appears.
func accountsPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	migrateOnce.Do(func() {
		for _, q := range []string{"DROP SCHEMA public CASCADE", "CREATE SCHEMA public"} {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}

		// #nosec G204 G702 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
		cmd := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "../store/migrations", "postgres", dsn, "up")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("apply migrations: %v\n%s", err, out)
		}
	})

	if _, err := pool.Exec(ctx, "TRUNCATE users, deleted_subjects CASCADE"); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	return pool
}

func (f capFunc) MaxActiveUsers(ctx context.Context) (int, bool, error) { return f(ctx) }

func capOf(n int) UserCap {
	return capFunc(func(context.Context) (int, bool, error) { return n, true, nil })
}

func newAccounts(pool *pgxpool.Pool, c UserCap) (*Accounts, *bytes.Buffer) {
	logs := &bytes.Buffer{}

	return NewAccounts(pool, c, slog.New(slog.NewJSONHandler(logs, nil))), logs
}

func claimsFor(n int) Claims {
	return Claims{Subject: fmt.Sprintf("sub-%d", n), Email: fmt.Sprintf("user%d@example.test", n), EmailVerified: true}
}

func countUsers(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()

	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM users").Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func TestUUIDConversion(t *testing.T) {
	id := uuid.New()
	if got := toUUID(toPG(id)); got != id {
		t.Fatalf("round trip = %v, want %v", got, id)
	}

	if p := toPG(id); !p.Valid || p.Bytes != [16]byte(id) {
		t.Fatalf("toPG = %+v", p)
	}
}

func TestResolveCreatesOnceThenFinds(t *testing.T) {
	pool := accountsPool(t)
	a, _ := newAccounts(pool, Uncapped{})
	ctx := context.Background()

	// Unverified email still creates the account.
	c := claimsFor(1)
	c.EmailVerified = false

	first, err := a.Resolve(ctx, c)
	if err != nil {
		t.Fatal(err)
	}

	if first.Status != "active" || first.Email != c.Email || first.CognitoSub.String != c.Subject || !first.ID.Valid {
		t.Fatalf("created = %+v", first)
	}

	again, err := a.Resolve(ctx, c)
	if err != nil || again.ID != first.ID || countUsers(t, pool) != 1 {
		t.Fatalf("second resolve: %v id %v, rows %d", err, again.ID, countUsers(t, pool))
	}
}

func TestResolveConcurrentFirstRequestsCreateOneRow(t *testing.T) {
	pool := accountsPool(t)
	a, _ := newAccounts(pool, Uncapped{})

	const (
		n      = 20
		rounds = 10 // each round is a new sub; one lucky round must not hide a race
	)

	for round := range rounds {
		ids := make([]pgtype.UUID, n)
		errs := make([]error, n)
		start := make(chan struct{})

		var wg sync.WaitGroup
		for i := range n {
			wg.Add(1)

			go func() {
				defer wg.Done()

				<-start

				var u store.User

				u, errs[i] = a.Resolve(context.Background(), claimsFor(round))
				ids[i] = u.ID
			}()
		}

		close(start)
		wg.Wait()

		for i := range n {
			if errs[i] != nil || ids[i] != ids[0] {
				t.Fatalf("round %d request %d: err %v id %v, first id %v", round, i, errs[i], ids[i], ids[0])
			}
		}
	}

	if got := countUsers(t, pool); got != rounds {
		t.Fatalf("rows = %d, want %d (one per sub)", got, rounds)
	}
}

func TestResolveCapBoundary(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name   string
		active int
		other  string // one extra existing user in this status ("" for none)
		limit  int
		want   string
	}{
		{"below the cap", 1, "", 2, "active"},
		{"at the cap", 2, "", 2, "waitlist"},
		{"over the cap", 3, "", 2, "waitlist"},
		{"waitlisted users do not count", 1, "waitlist", 2, "active"},
		{"paused users do not count", 1, "paused", 2, "active"},
		{"cap zero", 0, "", 0, "waitlist"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pool := accountsPool(t)
			a, _ := newAccounts(pool, capOf(tc.limit))
			seed, _ := newAccounts(pool, Uncapped{})

			for i := range tc.active {
				if _, err := seed.Resolve(ctx, claimsFor(i)); err != nil {
					t.Fatal(err)
				}
			}

			if tc.other != "" {
				if _, err := pool.Exec(
					ctx,
					"INSERT INTO users (id, cognito_sub, email, status) VALUES ($1, 'sub-x', 'x@example.test', $2)",
					uuid.New(),
					tc.other,
				); err != nil {
					t.Fatal(err)
				}
			}

			u, err := a.Resolve(ctx, claimsFor(100))
			if err != nil || u.Status != tc.want {
				t.Fatalf("status %q err %v, want %q", u.Status, err, tc.want)
			}
		})
	}
}

func TestResolveCapHoldsUnderConcurrency(t *testing.T) {
	pool := accountsPool(t)
	a, _ := newAccounts(pool, capOf(3))

	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if _, err := a.Resolve(context.Background(), claimsFor(i)); err != nil {
				t.Errorf("user %d: %v", i, err)
			}
		}()
	}

	wg.Wait()

	var active, waitlist int
	if err := pool.QueryRow(context.Background(),
		"SELECT count(*) FILTER (WHERE status='active'), count(*) FILTER (WHERE status='waitlist') FROM users").
		Scan(&active, &waitlist); err != nil {
		t.Fatal(err)
	}

	if active != 3 || waitlist != 9 {
		t.Fatalf("active %d waitlist %d, want 3 and 9", active, waitlist)
	}
}

func TestResolveCapSeamErrorMeansUncapped(t *testing.T) {
	pool := accountsPool(t)
	failing := capFunc(func(context.Context) (int, bool, error) {
		return 0, true, errors.New("no set marker-7f3a@example.test")
	})
	a, logs := newAccounts(pool, failing)

	c := claimsFor(1)
	c.Email = markerEmail

	u, err := a.Resolve(context.Background(), c)
	if err != nil || u.Status != "active" {
		t.Fatalf("status %q err %v", u.Status, err)
	}

	if !strings.Contains(logs.String(), "uncapped") {
		t.Fatalf("no warning logged: %q", logs.String())
	}

	if strings.Contains(logs.String(), "marker-7f3a") || strings.Contains(logs.String(), "sub-1") {
		t.Fatalf("warning carries values: %s", logs.String())
	}
}

func TestResolveConflictTouchesNothing(t *testing.T) {
	pool := accountsPool(t)
	a, _ := newAccounts(pool, Uncapped{})
	ctx := context.Background()

	orig, err := a.Resolve(ctx, Claims{Subject: "sub-A", Email: "Shared@Example.test", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}

	// Different sub, same email apart from case: refused.
	_, err = a.Resolve(ctx, Claims{Subject: "sub-B", Email: "shared@example.TEST", EmailVerified: true})
	if !errors.Is(err, ErrAccountConflict) {
		t.Fatalf("err = %v, want ErrAccountConflict", err)
	}

	after, err := store.New(pool).GetUserByCognitoSub(ctx, pgtype.Text{String: "sub-A", Valid: true})
	if err != nil || after != orig {
		t.Fatalf("existing row changed: %+v -> %+v (%v)", orig, after, err)
	}

	if _, err := store.New(pool).GetUserByCognitoSub(ctx, pgtype.Text{String: "sub-B", Valid: true}); err == nil {
		t.Fatal("the conflicting sub got a row")
	}

	if got := countUsers(t, pool); got != 1 {
		t.Fatalf("rows = %d, want 1", got)
	}

	// Positive control: a new sub with a new email is created.
	if _, err := a.Resolve(ctx, claimsFor(2)); err != nil {
		t.Fatalf("control: %v", err)
	}
}

// End to end through the exported Middleware: the marker email must not reach
// the logs or any body on the conflict and capped-error paths (NFR-002).
func TestMiddlewareWithRealAccountsKeepsEmailOut(t *testing.T) {
	pool := accountsPool(t)
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	failing := capFunc(func(context.Context) (int, bool, error) { return 0, true, errors.New("down") })
	v := verifierFunc(func(_ context.Context, b string) (Claims, error) {
		return Claims{Subject: "sub-" + b, Email: markerEmail, EmailVerified: true}, nil
	})

	mw, err := Middleware(Config{
		Verifier: v, Admins: DenyAll{}, Accounts: NewAccounts(pool, failing, log), Log: log,
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /v1/me", mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })))

	call := func(tok string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), "GET", "/v1/me", nil)
		req.Header.Set("Authorization", "Bearer "+tok)

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		return rec
	}

	if rec := call("one"); rec.Code != 204 {
		t.Fatalf("first sign-in: %d %s", rec.Code, rec.Body)
	}

	rec := call("two") // same email, other sub
	if rec.Code != 409 || errCode(t, rec) != "account_conflict" {
		t.Fatalf("conflict: %d %s", rec.Code, rec.Body)
	}

	if strings.Contains(rec.Body.String(), "marker") || strings.Contains(logs.String(), "marker-7f3a") {
		t.Fatalf("email leaked: body %s logs %s", rec.Body, logs)
	}
}

func TestResolveWithoutEmailCreatesNothing(t *testing.T) {
	pool := accountsPool(t)
	a, _ := newAccounts(pool, Uncapped{})
	ctx := context.Background()

	for _, email := range []string{"", "   ", "\t\n"} {
		_, err := a.Resolve(ctx, Claims{Subject: "sub-noemail", Email: email, EmailVerified: true})
		if !errors.Is(err, ErrNoEmail) {
			t.Fatalf("email %q: err = %v, want ErrNoEmail", email, err)
		}
	}

	if got := countUsers(t, pool); got != 0 {
		t.Fatalf("rows = %d, want 0", got)
	}

	// A returning user is found by sub even when this token has no email.
	existing, err := a.Resolve(ctx, claimsFor(1))
	if err != nil {
		t.Fatal(err)
	}

	got, err := a.Resolve(ctx, Claims{Subject: claimsFor(1).Subject})
	if err != nil || got.ID != existing.ID {
		t.Fatalf("returning user without email: %v id %v, want %v", err, got.ID, existing.ID)
	}
}

func tombstone(t *testing.T, pool *pgxpool.Pool, sub string, age string) {
	t.Helper()

	_, err := pool.Exec(context.Background(),
		"INSERT INTO deleted_subjects (cognito_sub, deleted_at) VALUES ($1, now() - $2::interval)", sub, age)
	if err != nil {
		t.Fatal(err)
	}
}

// A token issued before the account was deleted re-creates no account while the tombstone is fresh.
func TestResolveRefusesAFreshTombstone(t *testing.T) {
	pool := accountsPool(t)
	a, _ := newAccounts(pool, Uncapped{})
	c := claimsFor(7)
	tombstone(t, pool, c.Subject, "1 minute")

	if _, err := a.Resolve(context.Background(), c); !errors.Is(err, ErrAccountDeleted) {
		t.Fatalf("Resolve = %v, want ErrAccountDeleted", err)
	}

	if n := countUsers(t, pool); n != 0 {
		t.Fatalf("%d users exist, want none", n)
	}
}

// An expired tombstone no longer blocks sign-up, and creating an account purges expired rows (and only those).
func TestResolveIgnoresAndPurgesExpiredTombstones(t *testing.T) {
	pool := accountsPool(t)
	a, _ := newAccounts(pool, Uncapped{})
	c := claimsFor(8)
	tombstone(t, pool, c.Subject, "2 hours")
	tombstone(t, pool, "old-other", "3 hours")
	tombstone(t, pool, "fresh-other", "1 minute")

	if _, err := a.Resolve(context.Background(), c); err != nil {
		t.Fatalf("Resolve = %v, want the account created", err)
	}

	var subs []string
	rows, err := pool.Query(context.Background(), "SELECT cognito_sub FROM deleted_subjects")
	if err != nil {
		t.Fatal(err)
	}

	subs, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(subs) != 1 || subs[0] != "fresh-other" {
		t.Fatalf("tombstones left = %v (%v), want only fresh-other", subs, err)
	}
}

// The tombstone window is the configured token lifetime.
func TestResolveHonoursTheConfiguredTombstoneTTL(t *testing.T) {
	pool := accountsPool(t)
	a := NewAccounts(pool, Uncapped{}, slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)), WithTombstoneTTL(5))
	c := claimsFor(9)
	tombstone(t, pool, c.Subject, "10 minutes")

	if _, err := a.Resolve(context.Background(), c); err != nil {
		t.Fatalf("Resolve = %v, want the account created after a 5-minute window", err)
	}
}

// A banned account keeps its row and its email, so a new sign-in identity with that email (any case) is refused as
// suspended and creates nothing. A fresh email from the same fixture still signs up; another account's email is
// still a plain conflict (FR-008).
func TestResolveRefusesABannedEmail(t *testing.T) {
	pool := accountsPool(t)
	a, _ := newAccounts(pool, Uncapped{})
	ctx := context.Background()

	banned, other := claimsFor(1), claimsFor(2)

	for _, c := range []Claims{banned, other} {
		if _, err := a.Resolve(ctx, c); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := pool.Exec(ctx, `UPDATE users SET status = 'banned', status_before_ban = 'active', banned_at = now()
		WHERE email = $1`, banned.Email); err != nil {
		t.Fatal(err)
	}

	again := Claims{Subject: "sub-new", Email: strings.ToUpper(banned.Email), EmailVerified: true}
	if _, err := a.Resolve(ctx, again); !errors.Is(err, ErrAccountSuspended) {
		t.Fatalf("banned email, new subject: err = %v, want ErrAccountSuspended", err)
	}

	if _, err := a.Resolve(ctx, Claims{Subject: "sub-new", Email: other.Email}); !errors.Is(err, ErrAccountConflict) {
		t.Fatalf("another account's email: err = %v, want ErrAccountConflict", err)
	}

	if _, err := a.Resolve(ctx, Claims{Subject: "sub-new", Email: "fresh@example.test"}); err != nil {
		t.Fatalf("fresh email, same fixture: %v", err)
	}

	if n := countUsers(t, pool); n != 3 {
		t.Fatalf("users = %d, want 3 (the refused sign-up created no row)", n)
	}
}

// Resolve records the identity provider user name from the verified claims, and writes again only when it changes.
func TestResolveStampsTheUsernameOnce(t *testing.T) {
	pool := accountsPool(t)
	a, _ := newAccounts(pool, Uncapped{})
	ctx := context.Background()

	read := func() (name, version string) {
		t.Helper()

		var n *string
		if err := pool.QueryRow(ctx, "SELECT cognito_username, xmin::text FROM users").Scan(&n, &version); err != nil {
			t.Fatal(err)
		}

		if n != nil {
			name = *n
		}

		return name, version
	}

	c := claimsFor(1)
	if _, err := a.Resolve(ctx, c); err != nil {
		t.Fatal(err)
	}

	if name, _ := read(); name != "" {
		t.Fatalf("no username in the claims: stored %q, want none", name)
	}

	c.Username = "google_123"
	if _, err := a.Resolve(ctx, c); err != nil {
		t.Fatal(err)
	}

	name, v1 := read()
	if name != "google_123" {
		t.Fatalf("stored username = %q, want google_123", name)
	}

	if _, err := a.Resolve(ctx, c); err != nil {
		t.Fatal(err)
	}

	if _, v2 := read(); v2 != v1 {
		t.Fatal("a second sign-in with the same username wrote the row again")
	}

	c.Username = "google_456"
	if _, err := a.Resolve(ctx, c); err != nil {
		t.Fatal(err)
	}

	if name, _ := read(); name != "google_456" {
		t.Fatalf("changed username: stored %q, want google_456", name)
	}

	// A first sign-in carries the name too.
	if _, err := pool.Exec(ctx, "TRUNCATE users CASCADE"); err != nil {
		t.Fatal(err)
	}

	fresh := claimsFor(9)
	fresh.Username = "google_9"

	if _, err := a.Resolve(ctx, fresh); err != nil {
		t.Fatal(err)
	}

	if name, _ := read(); name != "google_9" {
		t.Fatalf("first sign-in: stored %q, want google_9", name)
	}
}
