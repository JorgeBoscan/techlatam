package settings_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

// The settings-backed admin and user-cap sources (FR-023, FR-024). They check
// which set is active at most once per settings.ActiveSetCheckInterval (a
// provisional default, DECISIONS) and fail closed. The tests step a fake clock
// over that interval instead of waiting.

// clock is the fake time the auth source reads.
type clock struct{ t time.Time }

func (c *clock) now() time.Time       { return c.t }
func (c *clock) pass(d time.Duration) { c.t = c.t.Add(d) }
func (c *clock) overTheInterval()     { c.pass(settings.ActiveSetCheckInterval) }

// sourceOn is an auth source on s with a clock the test controls.
func sourceOn(s *settings.Store) (*settings.AuthSource, *clock) {
	src, clk := settings.NewAuthSource(s), &clock{t: time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)}
	src.SetClock(clk.now)
	return src, clk
}

// globalWith is the sample with its admin_emails and max_active_users lines
// replaced by admin and cap (a whole YAML line each, or "" to leave it out).
func globalWith(t *testing.T, admin, userCap string) fstest.MapFS {
	t.Helper()
	m := sampleFS(t)
	g := string(m["settings/global.yaml"].Data)
	g = strings.ReplaceAll(g, "admin_emails: [dev-admin@example.test]\n", admin)
	g = strings.ReplaceAll(g, "max_active_users: 500\n", userCap)
	if strings.Contains(g, "dev-admin@example.test") && !strings.Contains(admin, "dev-admin@example.test") {
		t.Fatal("the sample's admin line was not replaced")
	}
	m["settings/global.yaml"] = &fstest.MapFile{Data: []byte(g)}
	return m
}

func activate(t *testing.T, s *settings.Store, files fstest.MapFS) {
	t.Helper()
	if _, err := s.Activate(context.Background(), files, "local:auth-test", "cli:test", "settings.load"); err != nil {
		t.Fatalf("activate: %v", err)
	}
}

func claim(email string, verified bool) auth.Claims {
	return auth.Claims{Subject: "sub", Email: email, EmailVerified: verified}
}

func TestAuthSource_Admins(t *testing.T) {
	s, _ := storeFor(t)
	src, _ := sourceOn(s)
	ctx := context.Background()
	activate(t, s, globalWith(t, "admin_emails: [boss@example.test, other@example.test]\n", ""))

	for _, tc := range []struct {
		name  string
		claim auth.Claims
		want  bool
	}{
		{"in the list", claim("boss@example.test", true), true},
		{"the second one in the list", claim("other@example.test", true), true},
		{"not in the list", claim("someone@example.test", true), false},
		{"a case difference", claim("  BOSS@Example.Test ", true), true},
		{"an unverified email", claim("boss@example.test", false), false},
		{"no email", claim("", true), false},
	} {
		got, err := src.IsAdmin(ctx, tc.claim)
		if err != nil || got != tc.want {
			t.Errorf("%s: IsAdmin = %v, %v; want %v, nil", tc.name, got, err, tc.want)
		}
	}
}

func TestAuthSource_AnEmptyOrAbsentListMeansNoAdmins(t *testing.T) {
	s, _ := storeFor(t)
	src, clk := sourceOn(s)
	for _, line := range []string{"admin_emails: []\n", ""} {
		clk.overTheInterval()
		activate(t, s, globalWith(t, line, ""))
		if got, err := src.IsAdmin(context.Background(), claim("dev-admin@example.test", true)); err != nil || got {
			t.Errorf("admin line %q: IsAdmin = %v, %v; want false, nil", line, got, err)
		}
	}
}

// Within the interval no query is made at all: the database can be gone and the
// last answer still comes back (NFR-004).
func TestAuthSource_WithinTheIntervalNothingIsQueried(t *testing.T) {
	s, pool := storeFor(t)
	src, clk := sourceOn(s)
	ctx := context.Background()
	activate(t, s, globalWith(t, "admin_emails: [boss@example.test]\n", "max_active_users: 3\n"))
	if got, _ := src.IsAdmin(ctx, claim("boss@example.test", true)); !got {
		t.Fatal("the first read: boss is not an admin")
	}
	pool.Close()

	clk.pass(settings.ActiveSetCheckInterval - time.Second)
	if got, err := src.IsAdmin(ctx, claim("boss@example.test", true)); err != nil || !got {
		t.Errorf("IsAdmin inside the interval = %v, %v; want true, nil (no query)", got, err)
	}
	if n, capped, err := src.MaxActiveUsers(ctx); err != nil || n != 3 || !capped {
		t.Errorf("MaxActiveUsers inside the interval = %d, %v, %v; want 3, true, nil (no query)", n, capped, err)
	}
}

// After the interval the active id is checked, and a new activation switches
// the admin list and the cap.
func TestAuthSource_ANewActivationTakesEffectAfterTheInterval(t *testing.T) {
	s, _ := storeFor(t)
	src, clk := sourceOn(s)
	ctx := context.Background()
	activate(t, s, globalWith(t, "admin_emails: [boss@example.test]\n", "max_active_users: 3\n"))
	if got, _ := src.IsAdmin(ctx, claim("boss@example.test", true)); !got {
		t.Fatal("the first set: boss is not an admin")
	}
	activate(t, s, globalWith(t, "admin_emails: [new@example.test]\n", "max_active_users: 7\n"))
	clk.pass(settings.ActiveSetCheckInterval - time.Second)
	if got, _ := src.IsAdmin(ctx, claim("boss@example.test", true)); !got {
		t.Error("inside the interval the old list should still answer")
	}

	clk.pass(time.Second)
	if got, _ := src.IsAdmin(ctx, claim("boss@example.test", true)); got {
		t.Error("the second set: boss is still an admin")
	}
	if got, _ := src.IsAdmin(ctx, claim("new@example.test", true)); !got {
		t.Error("the second set: new is not an admin")
	}
	if n, capped, _ := src.MaxActiveUsers(ctx); n != 7 || !capped {
		t.Errorf("the second set: cap = %d, %v; want 7, true", n, capped)
	}
}

// With no active set nothing is cached, so the first activation shows at once.
func TestAuthSource_NoActiveSetIsNotCached(t *testing.T) {
	s, _ := storeFor(t)
	src, _ := sourceOn(s)
	ctx := context.Background()
	if got, _ := src.IsAdmin(ctx, claim("boss@example.test", true)); got {
		t.Fatal("no set: boss is an admin")
	}
	activate(t, s, globalWith(t, "admin_emails: [boss@example.test]\n", ""))
	if got, _ := src.IsAdmin(ctx, claim("boss@example.test", true)); !got {
		t.Error("the first activation is not seen on the next call")
	}
}

func TestAuthSource_NoActiveSetIsNoAdminAndNoCap(t *testing.T) {
	s, _ := storeFor(t)
	src, _ := sourceOn(s)
	ctx := context.Background()
	if got, err := src.IsAdmin(ctx, claim("dev-admin@example.test", true)); err != nil || got {
		t.Errorf("IsAdmin = %v, %v; want false, nil", got, err)
	}
	// ErrNoActiveSet means uncapped (DECISIONS, v0-10): a new install can sign people up.
	if n, capped, err := src.MaxActiveUsers(ctx); err != nil || capped || n != 0 {
		t.Errorf("MaxActiveUsers = %d, %v, %v; want 0, false, nil", n, capped, err)
	}
}

func TestAuthSource_TheCap(t *testing.T) {
	s, _ := storeFor(t)
	src, clk := sourceOn(s)
	ctx := context.Background()
	for _, tc := range []struct {
		line   string
		n      int
		capped bool
	}{{"", 0, false}, {"max_active_users: 25\n", 25, true}, {"max_active_users: 0\n", 0, true}} {
		clk.overTheInterval()
		activate(t, s, globalWith(t, "", tc.line))
		n, capped, err := src.MaxActiveUsers(ctx)
		if err != nil || n != tc.n || capped != tc.capped {
			t.Errorf("cap line %q: %d, %v, %v; want %d, %v, nil", tc.line, n, capped, err, tc.n, tc.capped)
		}
	}
}

// A failed check fails closed: no admin and an error that never names the
// email, and the answer cached before it is never served again (not even
// before the next interval ends).
func TestAuthSource_AFailedCheckFailsClosedAndNeverServesAStaleList(t *testing.T) {
	s, pool := storeFor(t)
	src, clk := sourceOn(s)
	ctx := context.Background()
	activate(t, s, globalWith(t, "admin_emails: [boss@example.test]\n", "max_active_users: 3\n"))
	if got, _ := src.IsAdmin(ctx, claim("boss@example.test", true)); !got {
		t.Fatal("the first read: boss is not an admin")
	}
	pool.Close()
	clk.overTheInterval()

	for range 2 { // the second call is inside a fresh interval and must still fail
		got, err := src.IsAdmin(ctx, claim("boss@example.test", true))
		if err == nil || got {
			t.Fatalf("IsAdmin on a dead database = %v, %v; want false and an error", got, err)
		}
		if strings.Contains(err.Error(), "boss@example.test") {
			t.Errorf("the error names the email: %v", err)
		}
		clk.pass(time.Second)
	}
}

// A cap read error refuses NEW sign-ups and leaves existing users alone: the
// source answers "capped at zero", which auth's account creation turns into the
// waitlist, while a user who already has an account never reaches the cap.
func TestAuthSource_ACapReadErrorRefusesNewSignUpsOnly(t *testing.T) {
	s, pool := storeFor(t)
	dsn := testdb.DSN(t)
	sp, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sp.Close)
	src, clk := sourceOn(settings.NewStore(sp, validator(t)))
	activate(t, s, globalWith(t, "", "max_active_users: 500\n"))
	accounts := auth.NewAccounts(pool, src, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	old, err := accounts.Resolve(ctx, auth.Claims{Subject: "sub-old", Email: "old@example.test"})
	if err != nil || old.Status != string(auth.StatusActive) {
		t.Fatalf("an account made while the cap reads fine = %q, %v; want active", old.Status, err)
	}
	sp.Close() // the settings read now fails; the accounts pool is separate and fine
	clk.overTheInterval()

	if n, capped, capErr := src.MaxActiveUsers(ctx); capErr != nil || !capped || n != 0 {
		t.Errorf("MaxActiveUsers on a dead database = %d, %v, %v; want 0, true, nil", n, capped, capErr)
	}
	fresh, err := accounts.Resolve(ctx, auth.Claims{Subject: "sub-new", Email: "new@example.test"})
	if err != nil || fresh.Status != string(auth.StatusWaitlist) {
		t.Errorf("a new sign-up during a cap read error = %q, %v; want waitlist", fresh.Status, err)
	}
	again, err := accounts.Resolve(ctx, auth.Claims{Subject: "sub-old", Email: "old@example.test"})
	if err != nil || again.Status != string(auth.StatusActive) {
		t.Errorf("an existing user during a cap read error = %q, %v; want active", again.Status, err)
	}
}

// Paused follows the active set's flag; no set or a failed read is not paused (a settings failure must not take
// the service down; the provider-side caps remain the hard stop).
func TestAuthSource_Paused(t *testing.T) {
	s, pool := storeFor(t)
	src, clk := sourceOn(s)
	ctx := context.Background()
	if src.Paused(ctx) {
		t.Error("no active set must not be paused")
	}
	for _, tc := range []struct {
		line string
		want bool
	}{{"paused: true\n", true}, {"paused: false\n", false}, {"paused: true\n", true}} {
		clk.overTheInterval()
		files := globalWith(t, "", "max_active_users: 500\n")
		files["settings/global.yaml"].Data = []byte(
			strings.Replace(string(files["settings/global.yaml"].Data), "paused: false\n", tc.line, 1),
		)
		activate(t, s, files)
		if got := src.Paused(ctx); got != tc.want {
			t.Errorf("flag %q: Paused = %v, want %v", tc.line, got, tc.want)
		}
	}
	clk.overTheInterval()
	pool.Close()
	if src.Paused(ctx) {
		t.Error("a failed read must not pause the service")
	}
}
