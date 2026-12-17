// Integration tests for the ban service (v0-25) against TEST_DATABASE_URL: what the database ends up holding after a
// ban, an unban, a refused ban and a failed sign-out.
package account

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

const adminEmail = "boss@example.test"

type banRig struct {
	*rig
	svc    *AdminUsers
	signer *fakeSigner
	admin  testUser
}

type auditRow struct {
	Admin, Action, TargetType, Target, Reason string
	Details                                   map[string]any
}

type fakeSigner struct {
	calls []string
	err   error
}

func (f *fakeSigner) SignOut(_ context.Context, username string) error {
	f.calls = append(f.calls, username)

	return f.err
}

func newBanRig(t *testing.T) *banRig {
	t.Helper()

	r := newRig(t)
	b := &banRig{rig: r, signer: &fakeSigner{}}
	b.svc = NewAdminUsers(AdminUsersConfig{
		Pool:          r.pool,
		Admins:        auth.NewEmailAdmins(adminEmail),
		Signer:        b.signer,
		SubjectSecret: func(context.Context) (string, error) { return receiptSecret, nil },
		Log:           slog.New(slog.NewJSONHandler(r.logs, nil)),
	})

	id := uuid.New()
	b.admin = testUser{id: id, sub: "sub-admin", name: "name-admin", email: adminEmail}
	r.exec(
		t,
		"INSERT INTO users (id, cognito_sub, email, status) VALUES ($1, $2, $3, 'active')",
		id,
		b.admin.sub,
		adminEmail,
	)

	return b
}

func (b *banRig) actor() auth.Identity {
	return auth.Identity{UserID: b.admin.id, Method: auth.MethodSession, Admin: true, Status: auth.StatusActive}
}

// target is an account with a recorded identity user name and the given number of live tokens.
func (b *banRig) target(t *testing.T, status string, tokens int) testUser {
	t.Helper()

	u := b.addUser(t, status, "en")
	b.exec(t, "UPDATE users SET cognito_username = $2 WHERE id = $1", u.id, "google_"+u.id.String())

	for range tokens {
		b.exec(
			t,
			`INSERT INTO api_tokens (id, user_id, name, hash)
			VALUES (gen_random_uuid(), $1, 'n', gen_random_uuid()::text)`,
			u.id,
		)
	}

	return u
}

func (b *banRig) status(t *testing.T, id uuid.UUID) (status, before string, banned bool) {
	t.Helper()

	var beforeP *string

	err := b.pool.QueryRow(context.Background(),
		"SELECT status, status_before_ban, banned_at IS NOT NULL FROM users WHERE id = $1", id).
		Scan(&status, &beforeP, &banned)
	if err != nil {
		t.Fatal(err)
	}

	if beforeP != nil {
		before = *beforeP
	}

	return status, before, banned
}

func (b *banRig) audit(t *testing.T, action string) []auditRow {
	t.Helper()

	rows, err := b.pool.Query(
		context.Background(),
		`SELECT admin_user_id::text, action, target_type, coalesce(target_id, ''),
		reason, coalesce(details_json::text, 'null') FROM admin_audit WHERE action = $1 ORDER BY created_at`,
		action,
	)
	if err != nil {
		t.Fatal(err)
	}

	defer rows.Close()

	var out []auditRow

	for rows.Next() {
		var a auditRow

		var details string
		if err = rows.Scan(&a.Admin, &a.Action, &a.TargetType, &a.Target, &a.Reason, &details); err != nil {
			t.Fatal(err)
		}

		_ = json.Unmarshal([]byte(details), &a.Details)
		out = append(out, a)
	}

	return out
}

func (b *banRig) liveTokens(t *testing.T, id uuid.UUID) int {
	t.Helper()

	var n int
	if err := b.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM api_tokens WHERE user_id = $1 AND revoked_at IS NULL", id).Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

// rowCounts is how many rows the user has in every table that references them.
func (b *banRig) rowCounts(t *testing.T, id uuid.UUID) map[string]int {
	t.Helper()

	out := map[string]int{}
	for _, fk := range catalogue(t, b.pool) {
		out[fk.Table+"."+fk.Column] = b.countWhere(t, fk, id)
	}

	return out
}

func TestBan_FlipsStatusRevokesTokensAuditsOnceAndKeepsEveryRow(t *testing.T) {
	b := newBanRig(t)
	u := b.target(t, "active", 2)
	b.exec(
		t,
		"UPDATE api_tokens SET revoked_at = now() WHERE id = (SELECT id FROM api_tokens WHERE user_id = $1 LIMIT 1)",
		u.id,
	)
	b.seedUser(t, u, b.addJob(t), false)
	before := b.rowCounts(t, u.id)

	res, err := b.svc.Ban(context.Background(), b.actor(), u.id, "  spamming the feed  ")
	if err != nil {
		t.Fatal(err)
	}

	if status, prev, banned := b.status(t, u.id); status != "banned" || prev != "active" || !banned {
		t.Fatalf("after ban: status %q before %q banned_at set %v", status, prev, banned)
	}

	// Two tokens were created, one revoked already, and seedUser added one more: two live ones were revoked.
	if res.TokensRevoked != 2 || b.liveTokens(t, u.id) != 0 {
		t.Fatalf("tokens revoked = %d, live now %d; want 2 and 0", res.TokensRevoked, b.liveTokens(t, u.id))
	}

	if !res.SignedOut || len(b.signer.calls) != 1 || b.signer.calls[0] != "google_"+u.id.String() {
		t.Fatalf("signed out %v calls %v; want one call with the recorded user name", res.SignedOut, b.signer.calls)
	}

	rows := b.audit(t, "user.ban")
	if len(rows) != 1 || rows[0].Admin != b.admin.id.String() || rows[0].TargetType != "user" ||
		rows[0].Target != u.id.String() || rows[0].Reason != "spamming the feed" ||
		rows[0].Details["previous_status"] != "active" || rows[0].Details["tokens_revoked"] != float64(2) {
		t.Fatalf("audit rows = %+v", rows)
	}

	if res.User.Status != "banned" || res.User.ID.Bytes != [16]byte(u.id) {
		t.Fatalf("result user = %+v", res.User)
	}

	if after := b.rowCounts(t, u.id); !equalCounts(before, after) {
		t.Fatalf("a ban changed the user's rows: before %v after %v", before, after)
	}
}

func equalCounts(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}

	for k, v := range a {
		if b[k] != v {
			return false
		}
	}

	return true
}

func TestBan_RefusesSelfAndAdminAuditsTheRefusalAndChangesNothing(t *testing.T) {
	b := newBanRig(t)

	// A second admin has its own address in the list.
	b.svc = NewAdminUsers(AdminUsersConfig{
		Pool: b.pool, Admins: auth.NewEmailAdmins(adminEmail, "second@example.test"), Signer: b.signer,
		Log: slog.New(slog.NewJSONHandler(b.logs, nil)),
	})
	second := uuid.New()
	b.exec(t, "INSERT INTO users (id, cognito_sub, email) VALUES ($1, 'sub-second', 'second@example.test')", second)

	// A slice, not a map: the audit rows are asserted in this order.
	for _, tc := range []struct {
		name   string
		target uuid.UUID
	}{{"self", b.admin.id}, {"another admin", second}} {
		_, err := b.svc.Ban(context.Background(), b.actor(), tc.target, "reason")
		if !errors.Is(err, ErrCannotBanAdmin) {
			t.Fatalf("%s: err = %v, want ErrCannotBanAdmin", tc.name, err)
		}

		if status, _, _ := b.status(t, tc.target); status != "active" {
			t.Fatalf("%s: status %q after a refused ban, want active", tc.name, status)
		}
	}

	rows := b.audit(t, "user.ban.refused")
	if len(rows) != 2 || rows[0].Details["why"] != "self" || rows[1].Details["why"] != "admin" ||
		rows[1].Target != second.String() {
		t.Fatalf("refusal audit = %+v", rows)
	}

	if len(b.audit(t, "user.ban")) != 0 || len(b.signer.calls) != 0 {
		t.Fatal("a refused ban wrote a ban row or signed someone out")
	}

	// Positive control, same fixture: an ordinary account with the same actor is banned.
	u := b.target(t, "active", 0)
	if _, err := b.svc.Ban(context.Background(), b.actor(), u.id, "reason"); err != nil {
		t.Fatalf("ordinary target: %v", err)
	}
}

func TestBan_RefusesAnInvalidReasonAnUnknownTargetAndABannedOne(t *testing.T) {
	b := newBanRig(t)
	u := b.target(t, "active", 1)
	ctx := context.Background()

	for _, reason := range []string{"", "   \n", strings.Repeat("x", 501)} {
		if _, err := b.svc.Ban(ctx, b.actor(), u.id, reason); !errors.Is(err, ErrInvalidReason) {
			t.Fatalf("reason of %d chars: err = %v, want ErrInvalidReason", len(reason), err)
		}
	}

	if _, err := b.svc.Ban(ctx, b.actor(), uuid.New(), "r"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("unknown user: err = %v, want ErrUserNotFound", err)
	}

	if status, _, _ := b.status(t, u.id); status != "active" || b.liveTokens(t, u.id) != 1 {
		t.Fatal("a refused ban changed the account")
	}

	if _, err := b.svc.Ban(ctx, b.actor(), u.id, strings.Repeat("é", 500)); err != nil {
		t.Fatalf("a reason of 500 characters: %v", err)
	}

	if _, err := b.svc.Ban(ctx, b.actor(), u.id, "again"); !errors.Is(err, ErrStateConflict) {
		t.Fatalf("second ban: err = %v, want ErrStateConflict", err)
	}

	if n := len(b.audit(t, "user.ban")); n != 1 {
		t.Fatalf("ban audit rows = %d, want 1 (a conflict writes none)", n)
	}
}

func TestBan_ASignOutFailureKeepsTheBanAndReportsIt(t *testing.T) {
	b := newBanRig(t)
	u := b.target(t, "active", 1)
	b.signer.err = errors.New("provider unreachable for google_secret")

	res, err := b.svc.Ban(context.Background(), b.actor(), u.id, "abuse")
	if err != nil || res.SignedOut {
		t.Fatalf("ban = %+v, %v; want success with SignedOut false", res, err)
	}

	if status, _, _ := b.status(t, u.id); status != "banned" || b.liveTokens(t, u.id) != 0 {
		t.Fatal("the sign-out failure rolled the ban back")
	}

	if strings.Contains(b.logs.String(), u.email) || strings.Contains(b.logs.String(), "google_secret") {
		t.Fatalf("the log holds an email or a user name: %s", b.logs.String())
	}

	// An account that never recorded a user name skips the call and is reported the same way.
	v := b.addUser(t, "active", "en")

	res, err = b.svc.Ban(context.Background(), b.actor(), v.id, "abuse")
	if err != nil || res.SignedOut || len(b.signer.calls) != 1 {
		t.Fatalf(
			"no username: %+v, %v, calls %v; want success, SignedOut false, no second call",
			res,
			err,
			b.signer.calls,
		)
	}
}

func TestUnban_RestoresThePreviousStatusAndEveryRowButTheRevokedTokens(t *testing.T) {
	for _, from := range []string{"active", "waitlist", "paused"} {
		t.Run(from, func(t *testing.T) {
			b := newBanRig(t)
			u := b.target(t, from, 1)
			b.seedUser(t, u, b.addJob(t), false)
			before := b.rowCounts(t, u.id)
			ctx := context.Background()

			if _, err := b.svc.Ban(ctx, b.actor(), u.id, "abuse"); err != nil {
				t.Fatal(err)
			}

			row, err := b.svc.Unban(ctx, b.actor(), u.id, " served ")
			if err != nil {
				t.Fatal(err)
			}

			if status, prev, banned := b.status(t, u.id); status != from || prev != "" || banned || row.Status != from {
				t.Fatalf(
					"after unban: status %q before %q banned_at set %v row %q; want %q",
					status,
					prev,
					banned,
					row.Status,
					from,
				)
			}

			if b.liveTokens(t, u.id) != 0 {
				t.Fatal("an unban brought a revoked token back")
			}

			if after := b.rowCounts(t, u.id); !equalCounts(before, after) {
				t.Fatalf("ban and unban changed the user's rows: before %v after %v", before, after)
			}

			rows := b.audit(t, "user.unban")
			if len(rows) != 1 || rows[0].Reason != "served" || rows[0].Details["restored_status"] != from {
				t.Fatalf("unban audit = %+v", rows)
			}
		})
	}
}

func TestUnban_RefusesAnAccountThatIsNotBannedOrDoesNotExist(t *testing.T) {
	b := newBanRig(t)
	u := b.target(t, "active", 0)
	ctx := context.Background()

	if _, err := b.svc.Unban(ctx, b.actor(), u.id, "r"); !errors.Is(err, ErrStateConflict) {
		t.Fatalf("unban of an active account: err = %v, want ErrStateConflict", err)
	}

	if _, err := b.svc.Unban(ctx, b.actor(), uuid.New(), "r"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("unban of an unknown account: err = %v, want ErrUserNotFound", err)
	}

	if _, err := b.svc.Unban(ctx, b.actor(), u.id, " "); !errors.Is(err, ErrInvalidReason) {
		t.Fatalf("empty reason: err = %v, want ErrInvalidReason", err)
	}

	if n := len(b.audit(t, "user.unban")); n != 0 {
		t.Fatalf("unban audit rows = %d, want none", n)
	}
}

func TestPrefixSuccessor_EdgePrefixes(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"ab", "ac", true},
		{"a%_", "a%`", true},
		{"é", "ê", true},
		{"a\U0010FFFF", "b", true}, // the last rune cannot grow: the one before it does
		{"\ud7ff", "\ue000", true}, // the surrogates are skipped
		{"\U0010FFFF", "", false},
		{"", "", false},
	} {
		got, ok := prefixSuccessor(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("prefixSuccessor(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}
