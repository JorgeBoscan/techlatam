// Package store_test exercises the goose migration baseline (WP05 T030)
// against a real Postgres database. These are integration tests: they
// skip with a clear reason when TEST_DATABASE_URL is unset, rather than
// failing, so a contributor running unit tests without Docker sees no red
// (AGENTS.md "Worktrees"; WP05 test strategy).
//
// None of the tests in this file call t.Parallel(): they reset and apply
// migrations against the same database, so running them concurrently
// would race (WP05 test strategy, "Parallel-safety").
package store_test

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

// expectedTables is ARCHITECTURE §15's table list, held here independently
// of the migrations, so the conformance test below can catch drift in
// either direction (WP05 T030, "the important one").
var expectedTables = []string{
	"users", "profiles", "profile_history", "user_prefs", "api_tokens",
	"companies", "jobs", "job_features", "user_jobs", "parse_rules",
	"gazetteer_countries", "gazetteer_cities", "regions",
	"taxonomy_occupations", "taxonomy_skills", "taxonomy_aliases",
	"skill_relations", "unknown_terms", "fx_rates", "job_reports",
	"added_jobs", "metrics_daily", "country_stats", "ai_rankings",
	"ai_usage", "consents", "cv_contents", "tailorings",
	"service_reviews", "review_prompts", "admin_audit", "admin_second_factors", "admin_verified_sessions",
	// M9 — the per-source ingestion run record (ARCHITECTURE §6.2).
	// §15's list predates it; it is listed here because this test is the
	// drift guard in both directions and the table is part of the
	// first-release schema from mission v0-02 onward.
	"source_runs",
	// M10 -- stored settings sets (mission v0-09).
	"settings_sets",
	// M14 -- remembered sign-in subjects of deleted accounts (mission v0-19).
	"deleted_subjects",
	// M16 -- OAuth sign-in for MCP clients: registered clients and authorization requests (mission v0-23).
	"oauth_clients", "oauth_requests",
	// M26 -- AI run abuse controls: the days a user was active and the admin grants (mission v1-01).
	"user_active_days", "ai_grants",
	// M29 -- usage metrics: the channel of each active day (mission v1-24).
	"user_channel_days",
	// M31 -- pseudonymous consent receipts kept after account deletion or reset (mission v1-26).
	"consent_receipts",
	// M33 -- the fixed-window counters of the rate limits (mission v1-38).
	"rate_counters",
	// M35 -- the automatic cost pause: one trip per UTC month (mission v1-39).
	"cost_ceiling_trips", "trace_budget",
	// M36 -- the admin pending-changes overlay (mission v1-41).
	"company_overrides", "source_overrides",
}

// columnInfo is one (table, column) pair from information_schema.
type columnInfo struct {
	table  string
	column string
}

// testDSN returns this package's own test database (internal/testdb), or
// skips the test with a clear reason when TEST_DATABASE_URL is unset.
func testDSN(t testing.TB) string {
	t.Helper()
	return testdb.DSN(t)
}

// newPool is the one place in this package's tests that opens a
// connection pool, shared by migrations_test.go and privacy_test.go.
func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	return pgxpool.New(ctx, dsn)
}

// resetToEmpty drops and recreates the public schema, so the next
// migration run starts from a genuinely empty database. Postgres roles
// (e.g. the techlatam_app role migration 00008 creates) are cluster-level,
// not schema-level, and are deliberately left in place: migration
// 00008's idempotent CREATE ROLE guard depends on that (data-model.md M8).
func resetToEmpty(ctx context.Context, dsn string) error {
	return testdb.ResetSchema(ctx, dsn)
}

// applyMigrations runs `go tool goose ... up` against dsn from the
// package directory (internal/store/migrations, relative to this test's
// working directory) and returns combined output and how long it took.
func applyMigrations(ctx context.Context, dsn string) (output string, duration time.Duration, err error) {
	start := time.Now()
	// #nosec G204 -- dsn comes from TEST_DATABASE_URL, a developer-controlled
	// local setting, never external input.
	cmd := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "migrations", "postgres", dsn, "up")
	out, runErr := cmd.CombinedOutput()
	return string(out), time.Since(start), runErr
}

// fetchColumns returns every (table, column) pair for base tables in the
// public schema, ordered so two snapshots can be compared for equality
// (used by the determinism and idempotency tests).
func fetchColumns(ctx context.Context, dsn string) ([]columnInfo, error) {
	pool, err := newPool(ctx, dsn)
	if err != nil {
		return nil, err
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, `
		SELECT c.table_name, c.column_name
		FROM information_schema.columns c
		JOIN information_schema.tables t
			ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		WHERE c.table_schema = 'public' AND t.table_type = 'BASE TABLE'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cols []columnInfo
	for rows.Next() {
		var c columnInfo
		if err := rows.Scan(&c.table, &c.column); err != nil {
			return nil, err
		}
		cols = append(cols, c)
	}
	sort.Slice(cols, func(i, j int) bool {
		if cols[i].table != cols[j].table {
			return cols[i].table < cols[j].table
		}
		return cols[i].column < cols[j].column
	})
	return cols, rows.Err()
}

func columnSnapshotKey(cols []columnInfo) string {
	parts := make([]string, 0, len(cols))
	for _, c := range cols {
		parts = append(parts, c.table+"."+c.column)
	}
	return strings.Join(parts, "\n")
}

func tableSet(cols []columnInfo) map[string]bool {
	set := make(map[string]bool)
	for _, c := range cols {
		set[c.table] = true
	}
	return set
}

// TestMigrations_ApplyFromZero proves FR-010: every §15 table exists after
// applying the eight migrations from an empty database, and NFR-005's
// 60-second budget is met.
func TestMigrations_ApplyFromZero(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("resetToEmpty: %v", err)
	}

	out, duration, err := applyMigrations(ctx, dsn)
	if err != nil {
		t.Fatalf("apply migrations from zero failed: %v\noutput:\n%s", err, out)
	}
	if duration > 60*time.Second {
		t.Fatalf("apply-from-zero took %s, want under 60s (NFR-005)", duration)
	}
}

// TestMigrations_ConformsToArchitectureSection15 asserts the applied
// schema's table list matches ARCHITECTURE §15 in BOTH directions: no §15
// table is missing, and no unexpected table is present. A one-directional
// check would pass a schema that quietly gained ten extra tables (WP05
// T030).
func TestMigrations_ConformsToArchitectureSection15(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("resetToEmpty: %v", err)
	}
	if _, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	cols, err := fetchColumns(ctx, dsn)
	if err != nil {
		t.Fatalf("fetchColumns: %v", err)
	}
	actual := tableSet(cols)
	// goose's own bookkeeping table, not a product table ARCHITECTURE §15
	// could ever list.
	delete(actual, "goose_db_version")

	expected := make(map[string]bool, len(expectedTables))
	for _, name := range expectedTables {
		expected[name] = true
	}

	var missing, unexpected []string
	for name := range expected {
		if !actual[name] {
			missing = append(missing, name)
		}
	}
	for name := range actual {
		if !expected[name] {
			unexpected = append(unexpected, name)
		}
	}
	sort.Strings(missing)
	sort.Strings(unexpected)

	if len(missing) > 0 {
		t.Errorf("tables in ARCHITECTURE §15 missing from the schema: %v", missing)
	}
	if len(unexpected) > 0 {
		t.Errorf("tables in the schema not listed in ARCHITECTURE §15: %v", unexpected)
	}
}

// TestMigrations_IdempotentReapply asserts that applying the already-
// applied migrations again changes nothing and still succeeds (FR-010).
func TestMigrations_IdempotentReapply(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("resetToEmpty: %v", err)
	}
	if _, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("first apply: %v", err)
	}

	before, err := fetchColumns(ctx, dsn)
	if err != nil {
		t.Fatalf("fetchColumns before: %v", err)
	}

	if _, _, secondErr := applyMigrations(ctx, dsn); secondErr != nil {
		t.Fatalf("second apply (expected no-op): %v", secondErr)
	}

	after, err := fetchColumns(ctx, dsn)
	if err != nil {
		t.Fatalf("fetchColumns after: %v", err)
	}

	if columnSnapshotKey(before) != columnSnapshotKey(after) {
		t.Fatal("re-applying migrations changed the table/column list; migrations must be idempotent")
	}
}

// TestMigrations_DeterministicAcrossThreeRuns applies the baseline from
// zero three times in a row and asserts the table-and-column list is
// identical every time (NFR-005's "three identical runs").
func TestMigrations_DeterministicAcrossThreeRuns(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	var snapshots []string
	const runs = 3
	for i := 0; i < runs; i++ {
		if err := resetToEmpty(ctx, dsn); err != nil {
			t.Fatalf("run %d: resetToEmpty: %v", i+1, err)
		}
		out, duration, err := applyMigrations(ctx, dsn)
		if err != nil {
			t.Fatalf("run %d: apply migrations: %v\noutput:\n%s", i+1, err, out)
		}
		if duration > 60*time.Second {
			t.Fatalf("run %d: apply took %s, want under 60s (NFR-005)", i+1, duration)
		}

		cols, err := fetchColumns(ctx, dsn)
		if err != nil {
			t.Fatalf("run %d: fetchColumns: %v", i+1, err)
		}
		snapshots = append(snapshots, columnSnapshotKey(cols))
	}

	for i := 1; i < len(snapshots); i++ {
		if snapshots[i] != snapshots[0] {
			t.Fatalf("run %d produced a different table/column list than run 1; migrations are not deterministic", i+1)
		}
	}
}

// TestMigrations_AdminAuditInsertOnlyForApplicationRole proves migration
// 00008's grant actually makes admin_audit insert-only for the
// techlatam_app role (WP05 T028), in both directions on the same
// connection: UPDATE and DELETE must be rejected (the property the table
// exists for), and INSERT and SELECT must succeed (the positive control —
// a test that only proved writes were rejected would also pass against a
// role that can do nothing at all, which would prove nothing).
func TestMigrations_AdminAuditInsertOnlyForApplicationRole(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("resetToEmpty: %v", err)
	}
	if _, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatalf("newPool: %v", err)
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // discard every change this test makes, every path.

	// A row in users to satisfy admin_audit's FK, inserted as the owning
	// (migration-applying) role before switching roles below.
	adminID := "11111111-1111-1111-1111-111111111111"
	if _, insertErr := tx.Exec(ctx,
		`INSERT INTO users (id, email) VALUES ($1, 'admin-audit-test@example.com')`, adminID,
	); insertErr != nil {
		t.Fatalf("seed admin user: %v", insertErr)
	}

	if _, setRoleErr := tx.Exec(ctx, "SET ROLE techlatam_app"); setRoleErr != nil {
		t.Fatalf("SET ROLE techlatam_app: %v", setRoleErr)
	}

	auditID := "22222222-2222-2222-2222-222222222222"

	// Positive control: INSERT and SELECT must succeed. Without this half,
	// a grant query that matched the wrong role or the wrong table would
	// also make the negative assertions below pass trivially.
	insertAuditSQL := `INSERT INTO admin_audit (id, admin_user_id, action, target_type, reason) ` +
		`VALUES ($1, $2, 'test_action', 'test_target', 'test reason')`
	if _, insertErr := tx.Exec(ctx, insertAuditSQL, auditID, adminID); insertErr != nil {
		t.Fatalf("techlatam_app INSERT on admin_audit should succeed, got: %v", insertErr)
	}
	var count int
	selectErr := tx.QueryRow(ctx, "SELECT count(*) FROM admin_audit WHERE id = $1", auditID).Scan(&count)
	if selectErr != nil {
		t.Fatalf("techlatam_app SELECT on admin_audit should succeed, got: %v", selectErr)
	}
	if count != 1 {
		t.Fatalf("expected the inserted row to be visible, got count=%d", count)
	}

	// Negative half, each in its own savepoint so one rejected statement
	// doesn't abort the whole transaction before the next check runs.
	if _, spErr := tx.Exec(ctx, "SAVEPOINT before_update"); spErr != nil {
		t.Fatalf("SAVEPOINT: %v", spErr)
	}
	_, updateErr := tx.Exec(ctx, "UPDATE admin_audit SET reason = 'changed' WHERE id = $1", auditID)
	if updateErr == nil {
		t.Error("techlatam_app UPDATE on admin_audit should be rejected, got no error")
	}
	if _, rbErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT before_update"); rbErr != nil {
		t.Fatalf("ROLLBACK TO SAVEPOINT: %v", rbErr)
	}

	if _, spErr := tx.Exec(ctx, "SAVEPOINT before_delete"); spErr != nil {
		t.Fatalf("SAVEPOINT: %v", spErr)
	}
	_, deleteErr := tx.Exec(ctx, "DELETE FROM admin_audit WHERE id = $1", auditID)
	if deleteErr == nil {
		t.Error("techlatam_app DELETE on admin_audit should be rejected, got no error")
	}
	if _, rbErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT before_delete"); rbErr != nil {
		t.Fatalf("ROLLBACK TO SAVEPOINT: %v", rbErr)
	}
}

// TestMigrations_00015AddsANullableWebActivityColumnAndRollsBack: expand only (a nullable column, nothing
// removed), and it goes down and up again cleanly.
func TestMigrations_00015AddsANullableWebActivityColumnAndRollsBack(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("resetToEmpty: %v", err)
	}
	if out, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply migrations: %v\n%s", err, out)
	}

	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	nullable := func() (string, bool) {
		var v string
		err := pool.QueryRow(ctx, `SELECT is_nullable FROM information_schema.columns
			WHERE table_name = 'users' AND column_name = 'last_web_active_at'`).Scan(&v)
		return v, err == nil
	}

	if v, ok := nullable(); !ok || v != "YES" {
		t.Fatalf("users.last_web_active_at: present %v, nullable %q; want a nullable column", ok, v)
	}

	// #nosec G204 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
	down := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "migrations", "postgres", dsn, "down-to", "14")
	if out, err := down.CombinedOutput(); err != nil {
		t.Fatalf("goose down-to 14: %v\n%s", err, out)
	}

	if _, ok := nullable(); ok {
		t.Fatal("users.last_web_active_at is still there after down")
	}

	if out, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply again: %v\n%s", err, out)
	}

	if _, ok := nullable(); !ok {
		t.Fatal("users.last_web_active_at is missing after up again")
	}
}

// TestMigrations_00019OAuthExpandsAPITokensAndRollsBack: expand only (two new tables, nullable columns on
// api_tokens, so every existing personal token row stays valid), and it goes down and up again cleanly.
func TestMigrations_00019OAuthExpandsAPITokensAndRollsBack(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("resetToEmpty: %v", err)
	}

	if out, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply migrations: %v\n%s", err, out)
	}

	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	columns := []string{
		"client_id",
		"scope",
		"expires_at",
		"refresh_hash",
		"previous_refresh_hash",
		"refresh_expires_at",
	}

	// present counts the new api_tokens columns that exist and are nullable, and the new tables.
	present := func() (nullableCols, tables int) {
		for _, c := range columns {
			var v string
			if pool.QueryRow(ctx, `SELECT is_nullable FROM information_schema.columns
				WHERE table_name = 'api_tokens' AND column_name = $1`, c).Scan(&v) == nil && v == "YES" {
				nullableCols++
			}
		}

		_ = pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
			WHERE table_name IN ('oauth_clients', 'oauth_requests')`).Scan(&tables)

		return nullableCols, tables
	}

	if cols, tables := present(); cols != len(columns) || tables != 2 {
		t.Fatalf("after up: %d nullable columns, %d tables; want %d and 2", cols, tables, len(columns))
	}

	// #nosec G204 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
	down := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "migrations", "postgres", dsn, "down-to", "18")
	if out, err := down.CombinedOutput(); err != nil {
		t.Fatalf("goose down-to 18: %v\n%s", err, out)
	}

	if cols, tables := present(); cols != 0 || tables != 0 {
		t.Fatalf("after down: %d columns, %d tables; want none", cols, tables)
	}

	if out, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply again: %v\n%s", err, out)
	}

	if cols, tables := present(); cols != len(columns) || tables != 2 {
		t.Fatalf("after up again: %d columns, %d tables", cols, tables)
	}
}

// TestMigrations_00020WidensStatusAddsBanColumnsAndRollsBack: expand only (a wider CHECK, three nullable columns and an
// index), 'banned' is accepted and nothing else is, and the down migration refuses to run over a banned account.
func TestMigrations_00020WidensStatusAddsBanColumnsAndRollsBack(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("resetToEmpty: %v", err)
	}
	if out, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply migrations: %v\n%s", err, out)
	}

	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	for _, col := range []string{"status_before_ban", "banned_at", "cognito_username"} {
		var nullable string
		if err = pool.QueryRow(ctx, `SELECT is_nullable FROM information_schema.columns
			WHERE table_name = 'users' AND column_name = $1`, col).Scan(&nullable); err != nil || nullable != "YES" {
			t.Fatalf("users.%s: nullable %q, %v; want a nullable column", col, nullable, err)
		}
	}

	insert := func(status, before string) error {
		_, insertErr := pool.Exec(ctx, `INSERT INTO users (id, email, status, status_before_ban)
			VALUES (gen_random_uuid(), gen_random_uuid()::text || '@example.test', $1, NULLIF($2, ''))`, status, before)
		return insertErr
	}

	if err = insert("banned", "waitlist"); err != nil {
		t.Fatalf("a banned account was refused: %v", err)
	}
	for name, args := range map[string][2]string{
		"unknown status":        {"suspended", ""},
		"before-ban of deleted": {"banned", "deleted"},
		"before-ban of banned":  {"banned", "banned"},
	} {
		if err = insert(args[0], args[1]); err == nil {
			t.Errorf("%s was accepted, want a CHECK violation", name)
		}
	}

	// #nosec G204 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
	down := func() ([]byte, error) {
		return exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "migrations", "postgres", dsn, "down-to", "19").
			CombinedOutput()
	}

	if _, err = down(); err == nil {
		t.Fatal("down-to 19 over a banned account succeeded, want it refused")
	}

	if _, err = pool.Exec(ctx, "DELETE FROM users"); err != nil {
		t.Fatal(err)
	}
	if out, err := down(); err != nil {
		t.Fatalf("goose down-to 19: %v\n%s", err, out)
	}
	if out, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply again: %v\n%s", err, out)
	}
}

// gooseTo runs one goose command ("up-to 25", "down-to 25", "up") against dsn.
func gooseTo(ctx context.Context, t *testing.T, dsn string, args ...string) {
	t.Helper()

	full := append([]string{"tool", "goose", "-dir", "migrations", "postgres", dsn}, args...)
	// #nosec G204 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
	if out, err := exec.CommandContext(ctx, "go", full...).CombinedOutput(); err != nil {
		t.Fatalf("goose %v: %v\n%s", args, err, out)
	}
}

// newUser inserts an account and returns its id; created is when it signed up.
func newUser(ctx context.Context, t *testing.T, pool *pgxpool.Pool, created time.Time, extra string) pgtype.UUID {
	t.Helper()

	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, email, created_at) VALUES ($1, $2, $3)`,
		id, id.String()+"@example.test", created); err != nil {
		t.Fatal(err)
	}

	if extra != "" {
		if _, err := pool.Exec(ctx, "UPDATE users SET "+extra+" WHERE id = $1", id); err != nil {
			t.Fatal(err)
		}
	}

	return pgtype.UUID{Bytes: id, Valid: true}
}

func activeDays(ctx context.Context, t *testing.T, pool *pgxpool.Pool, id pgtype.UUID) []string {
	t.Helper()

	rows, err := pool.Query(ctx, `SELECT day::text FROM user_active_days WHERE user_id = $1 ORDER BY day`, id)
	if err != nil {
		t.Fatal(err)
	}

	days, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}

	return days
}

func todayUTC() string { return time.Now().UTC().Format("2006-01-02") }

// 00026 gives exactly one active day (today, UTC) to an account with any recorded activity, so the gate does not lock
// out the people who were already using the service, and none to an account with no activity. It rolls back and
// forward cleanly, and ai_grants has no column beyond the key and the time (the account export dumps every column
// with a foreign key to users; who granted it and the note belong in admin_audit).
func TestMigrations_00026BackfillsActiveDaysAndRollsBack(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("resetToEmpty: %v", err)
	}

	gooseTo(ctx, t, dsn, "up-to", "25")

	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	now := time.Now()
	web := newUser(ctx, t, pool, now, "last_web_active_at = now()")
	token := newUser(ctx, t, pool, now, "")
	unusedToken := newUser(ctx, t, pool, now, "")
	idle := newUser(ctx, t, pool, now, "")

	for u, used := range map[pgtype.UUID]string{token: "now()", unusedToken: "NULL"} {
		if _, err = pool.Exec(ctx, `INSERT INTO api_tokens (id, user_id, name, hash, last_used_at)
			VALUES (gen_random_uuid(), $1, 't', gen_random_uuid()::text, `+used+`)`, u); err != nil {
			t.Fatal(err)
		}
	}

	gooseTo(ctx, t, dsn, "up")

	want := map[string]struct {
		id   pgtype.UUID
		days []string
	}{
		"web activity":       {web, []string{todayUTC()}},
		"a used token":       {token, []string{todayUTC()}},
		"a token never used": {unusedToken, nil},
		"no activity":        {idle, nil},
	}
	for name, w := range want {
		if got := activeDays(ctx, t, pool, w.id); len(got) != len(w.days) || (len(got) == 1 && got[0] != w.days[0]) {
			t.Errorf("%s: active days = %v, want %v", name, got, w.days)
		}
	}

	var cols []string
	rows, err := pool.Query(ctx, `SELECT column_name FROM information_schema.columns
		WHERE table_name = 'ai_grants' ORDER BY ordinal_position`)
	if err != nil {
		t.Fatal(err)
	}

	if cols, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil || len(cols) != 2 ||
		cols[0] != "user_id" || cols[1] != "granted_at" {
		t.Fatalf("ai_grants columns = %v, %v; want user_id and granted_at only", cols, err)
	}

	gooseTo(ctx, t, dsn, "down-to", "25")
	gooseTo(ctx, t, dsn, "up")
}

// The activity touches write one user_active_days row per user per UTC day however often they run (NFR-001), keep
// their own rate limit, and write nothing when they touch no row.
func TestTouch_WritesOneActiveDayRowPerUserPerDay(t *testing.T) {
	ctx := context.Background()

	pool, err := newPool(ctx, freshMigrated(ctx, t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	q := store.New(pool)
	web := newUser(ctx, t, pool, time.Now(), "")
	owner := newUser(ctx, t, pool, time.Now(), "")

	var tokenID pgtype.UUID
	if err = pool.QueryRow(ctx, `INSERT INTO api_tokens (id, user_id, name, hash)
		VALUES (gen_random_uuid(), $1, 't', gen_random_uuid()::text) RETURNING id`, owner).Scan(&tokenID); err != nil {
		t.Fatal(err)
	}

	touches := map[string]struct {
		user   pgtype.UUID
		touch  func() error
		rewind string // makes the next touch pass its own rate limit
	}{
		"web": {web, func() error { return q.TouchWebActivity(ctx, web) },
			"UPDATE users SET last_web_active_at = now() - interval '2 hours' WHERE id = $1"},
		"token": {owner, func() error { return q.TouchToken(ctx, tokenID) },
			"UPDATE api_tokens SET last_used_at = now() - interval '2 minutes' WHERE user_id = $1"},
	}

	for name, tc := range touches {
		for i := range 3 {
			if err = tc.touch(); err != nil {
				t.Fatalf("%s touch %d: %v", name, i, err)
			}
			// Past its rate limit the touch updates the user's row again, and the day row must not be written twice.
			if _, err = pool.Exec(ctx, tc.rewind, tc.user); err != nil {
				t.Fatal(err)
			}
		}

		if got := activeDays(ctx, t, pool, tc.user); len(got) != 1 || got[0] != todayUTC() {
			t.Errorf("%s: active days after three touches = %v, want one row for %s", name, got, todayUTC())
		}
	}

	// A touch inside its rate limit changes nothing, and a token that does not exist writes no day.
	if err = q.TouchToken(ctx, pgtype.UUID{Bytes: uuid.New(), Valid: true}); err != nil {
		t.Fatal(err)
	}

	if n, countErr := q.CountActiveDays(ctx, owner); countErr != nil || n != 1 {
		t.Errorf("CountActiveDays = %d, %v; want 1", n, countErr)
	}

	// Another day is another row: the earlier day is kept and today's is added.
	if _, err = pool.Exec(ctx, `UPDATE user_active_days SET day = day - 1 WHERE user_id = $1`, web); err != nil {
		t.Fatal(err)
	}

	if _, err = pool.Exec(
		ctx,
		`UPDATE users SET last_web_active_at = now() - interval '2 hours' WHERE id = $1`,
		web,
	); err != nil {
		t.Fatal(err)
	}

	if err = q.TouchWebActivity(ctx, web); err != nil {
		t.Fatal(err)
	}

	if n, countErr := q.CountActiveDays(ctx, web); countErr != nil || n != 2 {
		t.Errorf("CountActiveDays after a touch on a new day = %d, %v; want 2", n, countErr)
	}
}

// The new-account cap counts rankings started today by accounts younger than the age, and not the failed ones.
func TestCountNewAccountRunsToday_SkipsFailedRunsOldAccountsAndEarlierDays(t *testing.T) {
	ctx := context.Background()

	pool, err := newPool(ctx, freshMigrated(ctx, t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	young := newUser(ctx, t, pool, time.Now().AddDate(0, 0, -3), "")
	old := newUser(ctx, t, pool, time.Now().AddDate(0, 0, -60), "")

	rank := func(user pgtype.UUID, status string, ago time.Duration) {
		t.Helper()

		if _, err = pool.Exec(
			ctx,
			`INSERT INTO ai_rankings (id, user_id, month, input_job_ids, output_json, model, status,
			created_at) VALUES (gen_random_uuid(), $1, date_trunc('month', now())::date, '{}', '{}', 'm', $2,
			date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' + $3::interval)`,
			user,
			status,
			ago.String(),
		); err != nil {
			t.Fatal(err)
		}
	}

	// Offsets from today's UTC midnight: +1s is today, -1s is yesterday.
	rank(young, "done", time.Second)
	rank(young, "running", time.Second)
	rank(young, "failed", time.Second) // not counted
	rank(young, "done", -time.Second)  // yesterday
	rank(old, "done", time.Second)     // an old account

	q := store.New(pool)
	if n, err := q.CountNewAccountRunsToday(ctx, 30); err != nil || n != 2 {
		t.Fatalf("CountNewAccountRunsToday(30) = %d, %v; want 2 (done and running, young account, today)", n, err)
	}

	if n, err := q.CountNewAccountRunsToday(ctx, 90); err != nil || n != 3 {
		t.Fatalf(
			"CountNewAccountRunsToday(90) = %d, %v; want 3 (the 60-day-old account is young under 90 days)",
			n,
			err,
		)
	}
}

func TestAIGrantQueries_InsertIsIdempotentAndDeleteSaysWhetherItRemovedOne(t *testing.T) {
	ctx := context.Background()

	pool, err := newPool(ctx, freshMigrated(ctx, t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	q := store.New(pool)
	u := newUser(ctx, t, pool, time.Now(), "")

	for i, want := range []int64{1, 0} {
		if n, insertErr := q.InsertAIGrant(ctx, u); insertErr != nil || n != want {
			t.Fatalf("InsertAIGrant #%d = %d, %v; want %d", i+1, n, insertErr, want)
		}
	}

	if g, getErr := q.GetAIGrant(ctx, u); getErr != nil || g.UserID != u || !g.GrantedAt.Valid {
		t.Fatalf("GetAIGrant = %+v, %v", g, getErr)
	}

	for i, want := range []int64{1, 0} {
		if n, delErr := q.DeleteAIGrant(ctx, u); delErr != nil || n != want {
			t.Fatalf("DeleteAIGrant #%d = %d, %v; want %d", i+1, n, delErr, want)
		}
	}

	if _, getErr := q.GetAIGrant(ctx, u); !errors.Is(getErr, pgx.ErrNoRows) {
		t.Fatalf("GetAIGrant after revoke = %v, want no rows", getErr)
	}

	// The cap lock is a transaction lock: taking it inside a transaction works and needs no unlock.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if err = q.WithTx(tx).LockNewAccountCap(ctx); err != nil {
		t.Fatal(err)
	}

	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

// The sign-up count is today's accounts (UTC), not deleted ones; the Users list can be cut to them and marks the
// granted accounts.
func TestSignupsTodayAndTheUsersListFilter(t *testing.T) {
	ctx := context.Background()

	pool, err := newPool(ctx, freshMigrated(ctx, t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	q := store.New(pool)
	midnight := time.Now().UTC().Truncate(24 * time.Hour)
	fresh := newUser(ctx, t, pool, midnight.Add(time.Second), "")
	granted := newUser(ctx, t, pool, midnight.Add(2*time.Second), "")
	newUser(ctx, t, pool, midnight.Add(3*time.Second), "status = 'deleted'")
	yesterday := newUser(ctx, t, pool, midnight.Add(-time.Second), "")

	if _, err = q.InsertAIGrant(ctx, granted); err != nil {
		t.Fatal(err)
	}

	if n, countErr := q.CountSignupsToday(ctx); countErr != nil || n != 2 {
		t.Fatalf("CountSignupsToday = %d, %v; want 2 (not the deleted one, not yesterday's)", n, countErr)
	}

	list := func(today bool) map[pgtype.UUID]bool {
		rows, listErr := q.AdminListUsers(
			ctx,
			store.AdminListUsersParams{CreatedToday: today, Status: "all", RowLimit: 50},
		)
		if listErr != nil {
			t.Fatal(listErr)
		}

		out := map[pgtype.UUID]bool{}
		for _, r := range rows {
			out[r.ID] = r.AiGrant
		}

		return out
	}

	if got := list(true); len(got) != 2 || got[fresh] || !got[granted] {
		t.Errorf("created today list = %v, want the two fresh accounts with only the granted one marked", got)
	}

	if got := list(false); len(got) != 3 || got[yesterday] {
		t.Errorf("full list = %v, want the three live accounts", got)
	}
}

// The review queries: one review per ranking that a second PUT edits, the dismissal, and the admin aggregates, which
// read no account.
func TestReviewQueries(t *testing.T) {
	ctx := context.Background()

	pool, err := newPool(ctx, freshMigrated(ctx, t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	q := store.New(pool)
	alice := newUser(ctx, t, pool, time.Now(), "")
	bob := newUser(ctx, t, pool, time.Now(), "")

	ranking := func(user pgtype.UUID) pgtype.UUID {
		id := pgtype.UUID{Bytes: uuid.New(), Valid: true}
		if _, execErr := pool.Exec(
			ctx,
			`INSERT INTO ai_rankings (id, user_id, month, input_job_ids, output_json, model, status)
			VALUES ($1, $2, date_trunc('month', now())::date, '{}', '{}', 'm', 'done')`,
			id,
			user,
		); execErr != nil {
			t.Fatal(execErr)
		}

		return id
	}
	review := func(user, rank pgtype.UUID, stars int32, comment string) {
		_, upErr := q.UpsertServiceReview(ctx, store.UpsertServiceReviewParams{
			ID: pgtype.UUID{Bytes: uuid.New(), Valid: true}, UserID: user, AiRankingID: rank, Stars: stars,
			Comment: pgtype.Text{String: comment, Valid: comment != ""},
		})
		if upErr != nil {
			t.Fatal(upErr)
		}
	}

	ra, rb := ranking(alice), ranking(bob)

	if _, getErr := q.GetServiceReviewForRanking(ctx,
		store.GetServiceReviewForRankingParams{RankingID: ra, UserID: bob}); !errors.Is(getErr, pgx.ErrNoRows) {
		t.Fatalf("another user's ranking = %v, want no rows", getErr)
	}

	review(alice, ra, 2, "first")
	review(alice, ra, 5, "edited") // the same ranking: an edit, not a second review
	review(bob, rb, 1, "")

	got, err := q.GetServiceReviewForRanking(ctx, store.GetServiceReviewForRankingParams{RankingID: ra, UserID: alice})
	if err != nil || got.Stars.Int32 != 5 || got.Comment.String != "edited" || !got.UpdatedAt.Valid {
		t.Fatalf("review of alice's ranking = %+v, %v; want the edit", got, err)
	}

	if err = q.DismissReviewPrompt(ctx, store.DismissReviewPromptParams{UserID: bob, AiRankingID: rb}); err != nil {
		t.Fatal(err)
	}

	dismissed := func(u, r pgtype.UUID) bool {
		d, dErr := q.GetReviewPromptDismissal(ctx, store.GetReviewPromptDismissalParams{UserID: u, AiRankingID: r})
		if dErr != nil {
			t.Fatal(dErr)
		}

		return d
	}
	if !dismissed(bob, rb) || dismissed(alice, ra) {
		t.Error("dismissal: want bob's prompt dismissed and alice's not")
	}

	agg, err := q.AdminReviewAggregates(ctx)
	if err != nil || agg.AllCount != 2 || agg.AllAverage != 3 || agg.MonthCount != 2 || agg.WithCommentPct != 50 ||
		agg.Stars1 != 1 || agg.Stars5 != 1 || agg.Stars2 != 0 {
		t.Fatalf("aggregates = %+v, %v", agg, err)
	}

	latest, err := q.AdminLatestReviewComments(ctx, 20)
	if err != nil || len(latest) != 1 || latest[0].Comment.String != "edited" || latest[0].Stars != 5 {
		t.Fatalf("latest comments = %+v, %v; want only the commented review", latest, err)
	}
}

// 00027 deletes the junk the review queue held (markup, the ignore words, example customers, work-mode-only places) and
// nothing real: "temporal", "at&t" and "Santiago" stay, and a word is deleted only under the kind it is junk for.
func TestMigrations_00027CleansTheReviewQueueAndKeepsRealTerms(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("resetToEmpty: %v", err)
	}

	gooseTo(ctx, t, dsn, "up-to", "26")

	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	junk := map[string][]string{
		"skill": {
			"li", "nbsp", "p> <p>&nbsp", "li&amp", "temporal&amp", "&#160;", "<li>", "color", "national origin",
			"orientación sexual", "bayer", "sans-serif", "lt",
		},
		"location": {"Hybrid", "Híbrido", "REMOTE", "presencial", "On-site"},
	}
	real := map[string][]string{
		"skill":    {"temporal", "at&t", "r&d", "c++", "agent", "manage", "hybrid"},
		"location": {"Santiago", "Hybrid Santiago", "li"},
	}

	for _, terms := range []map[string][]string{junk, real} {
		for kind, list := range terms {
			for _, term := range list {
				if _, err = pool.Exec(
					ctx,
					`INSERT INTO unknown_terms (term, kind, count, last_seen_at) VALUES ($1, $2, 3, now())`,
					term,
					kind,
				); err != nil {
					t.Fatal(err)
				}
			}
		}
	}

	gooseTo(ctx, t, dsn, "up")

	rows, err := pool.Query(ctx, `SELECT kind, term FROM unknown_terms`)
	if err != nil {
		t.Fatal(err)
	}

	left := map[string][]string{}

	for rows.Next() {
		var kind, term string
		if err = rows.Scan(&kind, &term); err != nil {
			t.Fatal(err)
		}

		left[kind] = append(left[kind], term)
	}

	rows.Close()

	for kind, want := range real {
		got := left[kind]
		slices.Sort(got)
		slices.Sort(want)

		if !slices.Equal(got, want) {
			t.Errorf("%s terms left = %q, want only the real ones %q", kind, got, want)
		}
	}

	// the down step is a no-op that goose can still run, and up runs again
	gooseTo(ctx, t, dsn, "down-to", "26")
	gooseTo(ctx, t, dsn, "up")
}
