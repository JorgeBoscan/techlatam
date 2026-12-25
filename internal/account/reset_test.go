// Integration tests for the admin reset (v0-30) against TEST_DATABASE_URL: what the database holds after a reset.
package account

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// resetTables and keptTables are the two lists a table with a foreign key to users must be in (research R3). A new
// user-keyed table in neither fails TestReset_EveryTableKeyedToUsersIsDecided.
var (
	resetTables = []string{
		"profiles", "profile_history", "user_prefs", "consents", "user_jobs", "added_jobs", "job_reports",
		"ai_rankings", "cv_contents", "tailorings", "service_reviews", "review_prompts", "oauth_requests", "api_tokens",
	}
	// consent_receipts is kept by design and is in neither list: it has no foreign key to users (a receipt must outlive
	// the account and lead back to nobody), so the scan below cannot see it. A reset writes its receipts before it
	// clears consents (receipts_test.go), and the deletion and the export, which walk the foreign keys, never touch it.
	//
	// rate_counters is kept: it is limit state, not data about the person's use (ids, a window and a count, no
	// content), expires on its own (the daily purge deletes windows older than 48 hours) and is deleted with the
	// account by its cascade. Clearing it would let a reset hand a limited token's owner a fresh window.
	//
	// cost_ceiling_trips is kept: it is the service's own state (a month's trip and who resumed it), not data about a
	// person's use, and it keeps the trip when the admin who resumed it is deleted (resumed_by is ON DELETE SET NULL).
	//
	// admin_second_factors is kept: it is the admin's security setting, not data about their use, and its only reset
	// is the maintainer's command line (admin-totp D1), never an admin action on the web.
	keptTables = []string{"admin_audit", "ai_usage", "user_active_days", "user_channel_days", "ai_grants",
		"admin_second_factors", "rate_counters", "cost_ceiling_trips"}
)

// userRow is the whole users row of one account as JSON, without the two columns a reset rewrites.
func (b *banRig) userRow(t *testing.T, id uuid.UUID) string {
	t.Helper()

	var s string
	if err := b.pool.QueryRow(context.Background(),
		"SELECT (to_jsonb(u) - 'locale' - 'theme')::text FROM users u WHERE u.id = $1", id).Scan(&s); err != nil {
		t.Fatal(err)
	}

	return s
}

func (b *banRig) settings(t *testing.T, id uuid.UUID) (locale, theme string) {
	t.Helper()

	if err := b.pool.QueryRow(context.Background(), "SELECT locale, theme FROM users WHERE id = $1", id).
		Scan(&locale, &theme); err != nil {
		t.Fatal(err)
	}

	return locale, theme
}

// seeded is an account in the given status with a row in every table, es and dark settings, and an audit row about it.
func (b *banRig) seeded(t *testing.T, status string) testUser {
	t.Helper()

	u := b.addUser(t, status, "es")
	b.exec(t, "UPDATE users SET theme = 'dark' WHERE id = $1", u.id)

	if status == "banned" {
		b.exec(t, "UPDATE users SET status_before_ban = 'active', banned_at = now() WHERE id = $1", u.id)
	}

	b.seedUser(t, u, b.addJob(t), false)
	b.exec(t, `INSERT INTO admin_audit (id, admin_user_id, action, target_type, target_id, reason)
		VALUES (gen_random_uuid(), $1, 'user.ban', 'user', $2, 'r')`, b.admin.id, u.id.String())

	return u
}

func (b *banRig) auditAbout(t *testing.T, id uuid.UUID) int {
	t.Helper()

	var n int
	if err := b.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM admin_audit WHERE target_id = $1", id.String()).Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func TestReset_DeletesOnlyTheTargetsDataAndKeepsTheLedgers(t *testing.T) {
	b := newBanRig(t)
	a, other := b.seeded(t, "active"), b.seeded(t, "active")
	beforeA, beforeB := b.rowCounts(t, a.id), b.rowCounts(t, other.id)
	auditBefore := b.auditAbout(t, a.id)

	if _, err := b.svc.Reset(context.Background(), b.actor(), a.id); err != nil {
		t.Fatal(err)
	}

	afterA, afterB := b.rowCounts(t, a.id), b.rowCounts(t, other.id)

	for _, table := range resetTables {
		key := table + ".user_id"
		if beforeA[key] == 0 {
			t.Errorf("%s: the seed put no row there, so the test proves nothing for it", key)
		}

		if afterA[key] != 0 {
			t.Errorf("%s: %d rows left for the reset account, want 0", key, afterA[key])
		}
	}

	if afterA["ai_usage.user_id"] == 0 || afterA["ai_usage.user_id"] != beforeA["ai_usage.user_id"] {
		t.Errorf("ai_usage rows = %d, was %d; the spend ledger must stay", afterA["ai_usage.user_id"],
			beforeA["ai_usage.user_id"])
	}

	if !equalCounts(beforeB, afterB) {
		t.Fatalf("the other account's rows changed: before %v after %v", beforeB, afterB)
	}

	if got := b.auditAbout(t, a.id); got != auditBefore+1 {
		t.Fatalf("audit rows about the account = %d, want %d (kept, plus the reset)", got, auditBefore+1)
	}
}

func TestReset_KeepsTheAccountAndOnlyRewritesLanguageAndTheme(t *testing.T) {
	b := newBanRig(t)
	u := b.seeded(t, "active")
	row := b.userRow(t, u.id)

	res, err := b.svc.Reset(context.Background(), b.actor(), u.id)
	if err != nil {
		t.Fatal(err)
	}

	if got := b.userRow(t, u.id); got != row {
		t.Fatalf("the users row changed:\nbefore %s\nafter  %s", row, got)
	}

	if locale, theme := b.settings(t, u.id); locale != "en" || theme != "system" {
		t.Fatalf("settings = %s/%s, want en/system", locale, theme)
	}

	if res.User.ID.Bytes != [16]byte(u.id) || res.User.Email != u.email {
		t.Fatalf("result user = %+v", res.User)
	}
}

func TestReset_KeepsTheStatus(t *testing.T) {
	for _, status := range []string{"banned", "waitlist", "paused"} {
		b := newBanRig(t)
		u := b.seeded(t, status)
		row := b.userRow(t, u.id)

		if _, err := b.svc.Reset(context.Background(), b.actor(), u.id); err != nil {
			t.Fatalf("%s: %v", status, err)
		}

		if got := b.userRow(t, u.id); got != row {
			t.Fatalf("%s: the users row changed:\nbefore %s\nafter  %s", status, row, got)
		}
	}
}

func TestReset_AuditsOnceWithWhetherItWasTheAdminsOwnAccount(t *testing.T) {
	b := newBanRig(t)
	u := b.seeded(t, "active")

	if _, err := b.svc.Reset(context.Background(), b.actor(), u.id); err != nil {
		t.Fatal(err)
	}

	rows := b.audit(t, "user.reset")
	if len(rows) != 1 || rows[0].Admin != b.admin.id.String() || rows[0].TargetType != "user" ||
		rows[0].Target != u.id.String() || rows[0].Details["self"] != false {
		t.Fatalf("audit rows = %+v", rows)
	}

	if _, err := b.svc.Reset(context.Background(), b.actor(), b.admin.id); err != nil {
		t.Fatal(err)
	}

	rows = b.audit(t, "user.reset")
	if len(rows) != 2 || rows[1].Target != b.admin.id.String() || rows[1].Details["self"] != true {
		t.Fatalf("audit rows after a self reset = %+v", rows)
	}
}

func TestReset_AnotherAdminCanBeReset(t *testing.T) {
	b := newBanRig(t)
	b.seedUser(t, b.admin, b.addJob(t), false)

	second := auth.Identity{UserID: uuid.New(), Method: auth.MethodSession, Admin: true, Status: auth.StatusActive}
	b.exec(t, "INSERT INTO users (id, cognito_sub, email, status) VALUES ($1, 'sub-two', 'two@example.test', 'active')",
		second.UserID)

	if _, err := b.svc.Reset(context.Background(), second, b.admin.id); err != nil {
		t.Fatal(err)
	}

	if n := b.countWhere(t, userFK{Table: "profiles", Column: "user_id"}, b.admin.id); n != 0 {
		t.Fatalf("the admin still has %d profile rows", n)
	}
}

func TestReset_UnknownAccountIsNotFoundAndNotAudited(t *testing.T) {
	b := newBanRig(t)

	if _, err := b.svc.Reset(context.Background(), b.actor(), uuid.New()); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("err = %v, want ErrUserNotFound", err)
	}

	if rows := b.audit(t, "user.reset"); len(rows) != 0 {
		t.Fatalf("audit rows = %+v, want none", rows)
	}
}

func TestReset_IsAllOrNothing(t *testing.T) {
	b := newBanRig(t)
	u := b.seeded(t, "active")
	before := b.rowCounts(t, u.id)
	row := b.userRow(t, u.id)

	// An actor that is not an account: the audit insert breaks its foreign key after the delete has run.
	ghost := auth.Identity{UserID: uuid.New(), Method: auth.MethodSession, Admin: true, Status: auth.StatusActive}
	if _, err := b.svc.Reset(context.Background(), ghost, u.id); err == nil {
		t.Fatal("reset succeeded although its audit row could not be written")
	}

	if after := b.rowCounts(t, u.id); !equalCounts(before, after) {
		t.Fatalf("a failed reset changed the data: before %v after %v", before, after)
	}

	if locale, theme := b.settings(t, u.id); locale != "es" || theme != "dark" || b.userRow(t, u.id) != row {
		t.Fatalf("a failed reset changed the account: %s/%s", locale, theme)
	}
}

func TestReset_EveryTableKeyedToUsersIsDecided(t *testing.T) {
	b := newBanRig(t)
	seen := map[string]bool{}

	for _, fk := range catalogue(t, b.pool) {
		seen[fk.Table] = true

		if !slices.Contains(resetTables, fk.Table) && !slices.Contains(keptTables, fk.Table) {
			t.Errorf("table %s has a foreign key to users but is in neither the reset nor the kept list: "+
				"add it to ResetUserData and resetTables, or to keptTables with a reason", fk.Table)
		}
	}

	for _, table := range resetTables {
		if !seen[table] {
			t.Errorf("resetTables lists %s, which has no foreign key to users", table)
		}
	}
}

func TestReset_AnEmptyAccountResetsAndIsAudited(t *testing.T) {
	b := newBanRig(t)
	u := b.addUser(t, "active", "en")

	if _, err := b.svc.Reset(context.Background(), b.actor(), u.id); err != nil {
		t.Fatal(err)
	}

	if rows := b.audit(t, "user.reset"); len(rows) != 1 {
		t.Fatalf("audit rows = %+v, want one", rows)
	}
}

func TestReset_IsPromptWithAThousandTrackedJobs(t *testing.T) {
	b := newBanRig(t)
	u := b.seeded(t, "active")
	company := uuid.New()

	b.exec(t, "INSERT INTO companies (id, name, source, board) VALUES ($1, 'Big', 'greenhouse', $2)",
		company, company.String())
	b.exec(t, `INSERT INTO jobs (id, company_id, source, external_id, url, title, status)
		SELECT gen_random_uuid(), $1, 'greenhouse', g::text, 'https://example.test/big/' || g, 't', 'open'
		FROM generate_series(1, 1000) g`, company)
	b.exec(t, "INSERT INTO user_jobs (user_id, job_id) SELECT $1, id FROM jobs WHERE company_id = $2", u.id, company)

	start := time.Now()

	if _, err := b.svc.Reset(context.Background(), b.actor(), u.id); err != nil {
		t.Fatal(err)
	}

	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("reset took %s, want under 2s (NFR-004)", took)
	}

	if n := b.countWhere(t, userFK{Table: "user_jobs", Column: "user_id"}, u.id); n != 0 {
		t.Fatalf("%d tracked jobs left", n)
	}
}

// ResetData is the reset's two statements on their own (the restore replay redoes a reset with it): the account's data
// goes, the account and the audit trail stay, and nothing is written (no receipt, no audit row).
func TestResetData_DeletesTheDataAndKeepsTheAccount(t *testing.T) {
	b := newBanRig(t)
	u := b.seeded(t, "active")
	row, auditBefore, before := b.userRow(t, u.id), b.auditAbout(t, u.id), b.rowCounts(t, u.id)

	if err := ResetData(context.Background(), store.New(b.pool), toPG(u.id)); err != nil {
		t.Fatal(err)
	}

	after := b.rowCounts(t, u.id)

	for _, table := range resetTables {
		if key := table + ".user_id"; before[key] == 0 || after[key] != 0 {
			t.Errorf("%s: %d rows before, %d after; want some, then none", key, before[key], after[key])
		}
	}

	if b.userRow(t, u.id) != row || b.auditAbout(t, u.id) != auditBefore {
		t.Errorf("ResetData changed the account row or wrote an audit row")
	}
}
