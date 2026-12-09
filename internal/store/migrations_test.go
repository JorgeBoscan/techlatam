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
	"os"
	"os/exec"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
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
	"service_reviews", "review_prompts", "admin_audit",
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
}

// columnInfo is one (table, column) pair from information_schema.
type columnInfo struct {
	table  string
	column string
}

// testDSN returns the test database URL, or skips the test with a clear
// reason when it is unset.
func testDSN(t testing.TB) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}
	return dsn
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
	pool, poolErr := newPool(ctx, dsn)
	if poolErr != nil {
		return poolErr
	}
	defer pool.Close()

	if _, execErr := pool.Exec(ctx, "DROP SCHEMA public CASCADE"); execErr != nil {
		return execErr
	}
	_, execErr := pool.Exec(ctx, "CREATE SCHEMA public")
	return execErr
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
