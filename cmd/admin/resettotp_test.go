package main

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// admin with an enrolled factor, a pending-free confirmed row and one verified session.
func seedFactor(t *testing.T, pool *pgxpool.Pool, email string) uuid.UUID {
	t.Helper()

	id := uuid.New()
	ctx := context.Background()

	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO users (id, email, status) VALUES ($1, $2, 'active')`, []any{id, email}},
		{`INSERT INTO admin_second_factors (user_id, secret_sealed, confirmed_at)
		  VALUES ($1, 'sealed', now())`, []any{id}},
		{`INSERT INTO admin_verified_sessions (user_id, session_hash, expires_at)
		  VALUES ($1, 'hash', now() + interval '12 hours')`, []any{id}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	return id
}

func count(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()

	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

// Admin tier (FULL): FR-010. The reset deletes the factor and the admin's verified sessions and writes the audit row
// with the operator as actor; another admin's factor is untouched.
func TestResetTOTP_DeletesTheFactorAndItsSessionsAndAudits(t *testing.T) {
	pool := freshDatabase(t)
	target := seedFactor(t, pool, "Lost.Phone@Example.test")
	other := seedFactor(t, pool, "keeps@example.test")
	out, errOut := capture(t)

	if code := run(context.Background(), []string{"reset-totp", "lost.phone@example.test"}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	if got := strings.TrimSpace(out.String()); got != "reset" {
		t.Errorf("printed %q, want %q", got, "reset")
	}

	if n := count(t, pool, `SELECT count(*) FROM admin_second_factors WHERE user_id = $1`, target); n != 0 {
		t.Errorf("the factor survives the reset")
	}

	if n := count(t, pool, `SELECT count(*) FROM admin_verified_sessions WHERE user_id = $1`, target); n != 0 {
		t.Errorf("%d verified sessions survive the reset", n)
	}

	if n := count(t, pool, `SELECT count(*) FROM admin_second_factors WHERE user_id = $1`, other); n != 1 {
		t.Errorf("another admin's factor was touched")
	}

	if n := count(t, pool, `SELECT count(*) FROM admin_verified_sessions WHERE user_id = $1`, other); n != 1 {
		t.Errorf("another admin's session was touched")
	}

	var actor, action, targetType, targetID, reason string

	var adminUserID *uuid.UUID

	if err := pool.QueryRow(context.Background(),
		`SELECT actor, action, target_type, target_id, reason, admin_user_id FROM admin_audit`).
		Scan(&actor, &action, &targetType, &targetID, &reason, &adminUserID); err != nil {
		t.Fatalf("the audit row: %v", err)
	}

	if !strings.HasPrefix(actor, "cli:") || len(actor) < 5 || action != "second_factor.reset" ||
		targetType != "admin_second_factor" || targetID != target.String() || reason == "" || adminUserID != nil {
		t.Errorf("audit = actor %q action %q target %q/%q reason %q admin %v", actor, action, targetType, targetID,
			reason, adminUserID)
	}

	if n := count(t, pool, `SELECT count(*) FROM admin_audit`); n != 1 {
		t.Errorf("%d audit rows, want 1 (nothing for the untouched admin)", n)
	}
}

func TestResetTOTP_NoFactorChangesNothingAndSaysSo(t *testing.T) {
	pool := freshDatabase(t)
	seedFactor(t, pool, "keeps@example.test")

	if _, err := pool.Exec(
		context.Background(),
		`INSERT INTO users (id, email, status) VALUES (gen_random_uuid(), 'nofactor@example.test', 'active')`,
	); err != nil {
		t.Fatal(err)
	}

	for _, email := range []string{"nofactor@example.test", "nobody@example.test"} {
		out, errOut := capture(t)

		if code := run(context.Background(), []string{"reset-totp", email}); code != 0 {
			t.Fatalf("%s: exit %d, stderr %q", email, code, errOut)
		}

		if got := strings.TrimSpace(out.String()); got != "no factor for that email" {
			t.Errorf("%s: printed %q", email, got)
		}
	}

	if n := count(t, pool, `SELECT count(*) FROM admin_second_factors`); n != 1 {
		t.Errorf("%d factors left, want the untouched 1", n)
	}

	if n := count(t, pool, `SELECT count(*) FROM admin_audit`); n != 0 {
		t.Errorf("%d audit rows for a reset that changed nothing, want 0", n)
	}
}

func TestResetTOTP_UsageErrors(t *testing.T) {
	freshDatabase(t)

	for name, args := range map[string][]string{
		"no email": {"reset-totp"}, "two emails": {"reset-totp", "a@example.test", "b@example.test"},
		"not an email": {"reset-totp", "nonsense"}, "empty": {"reset-totp", " "},
	} {
		t.Run(name, func(t *testing.T) {
			_, errOut := capture(t)
			if code := run(context.Background(), args); code != 64 || !strings.Contains(errOut.String(), "usage") {
				t.Errorf("exit %d, stderr %q; want 64 and a usage line", code, errOut)
			}
		})
	}
}
