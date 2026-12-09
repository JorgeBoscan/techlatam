package store_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

const (
	cliAuditSQL = `INSERT INTO admin_audit (id, admin_user_id, actor, action, target_type, reason)
		VALUES (gen_random_uuid(), $1, $2, 'settings.load', 'settings_set', 'x')`
	cognitoCommentStart = "One row per account. No role/is_admin column: the Cognito"
)

// freshMigrated resets the test database and applies every migration.
func freshMigrated(ctx context.Context, t testing.TB) (dsn string) {
	t.Helper()
	dsn = testDSN(t)
	if err := resetToEmpty(ctx, dsn); err != nil {
		t.Fatalf("resetToEmpty: %v", err)
	}
	if out, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply migrations: %v\n%s", err, out)
	}
	return dsn
}

// expectFail runs stmt in a savepoint and reports whether it failed.
func expectFail(ctx context.Context, t *testing.T, tx pgx.Tx, stmt string, args ...any) bool {
	t.Helper()
	if _, err := tx.Exec(ctx, "SAVEPOINT s"); err != nil {
		t.Fatal(err)
	}
	_, err := tx.Exec(ctx, stmt, args...)
	if _, rbErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT s"); rbErr != nil {
		t.Fatal(rbErr)
	}
	return err != nil
}

func TestSettingsMigration_Constraints(t *testing.T) {
	ctx := context.Background()
	dsn := freshMigrated(ctx, t)
	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const user = "11111111-1111-1111-1111-111111111111"
	if _, err := tx.Exec(ctx, `INSERT INTO users (id, email) VALUES ($1, 'a@example.test')`, user); err != nil {
		t.Fatal(err)
	}
	// An audit row needs a user or an actor (decided 2026-12-04).
	if !expectFail(ctx, t, tx, cliAuditSQL, nil, "") {
		t.Error("an audit row with neither user nor actor must be refused")
	}
	if expectFail(ctx, t, tx, cliAuditSQL, nil, "cli:maintainer") {
		t.Error("an audit row with an actor and no user must be accepted")
	}
	if expectFail(ctx, t, tx, cliAuditSQL, user, "") {
		t.Error("an audit row with a user and no actor must be accepted")
	}

	// Exactly one active set.
	const ins = `INSERT INTO settings_sets (id, origin, files, loaded_by, active, content_hash)
		VALUES (gen_random_uuid(), 'local:x', '{}', 'cli:m', $1, $2)`
	if _, err := tx.Exec(ctx, ins, true, "h1"); err != nil {
		t.Fatalf("first active set must be accepted: %v", err)
	}
	if !expectFail(ctx, t, tx, ins, true, "h2") {
		t.Error("a second active set must be refused by the partial unique index")
	}
	if expectFail(ctx, t, tx, ins, false, "h3") {
		t.Error("any number of inactive sets must be accepted")
	}
}

func TestSettingsMigration_JobColumns(t *testing.T) {
	ctx := context.Background()
	dsn := freshMigrated(ctx, t)
	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const ins = `INSERT INTO jobs (id, source, url, department, language)
		VALUES (gen_random_uuid(), 'x', 'https://example.test/' || $1::text, $2, $3)`
	if expectFail(ctx, t, tx, ins, "ok", strings.Repeat("d", 200), "es") {
		t.Error("department of 200 characters and a short language must be accepted")
	}
	if !expectFail(ctx, t, tx, ins, "long-dept", strings.Repeat("d", 201), "es") {
		t.Error("department of 201 characters must be refused")
	}
	if !expectFail(ctx, t, tx, ins, "long-lang", "eng", strings.Repeat("l", 9)) {
		t.Error("language of 9 characters must be refused")
	}
	var skip, setID int
	err = tx.QueryRow(ctx, `SELECT count(skip_reason), count(settings_set_id) FROM jobs`).Scan(&skip, &setID)
	if err != nil {
		t.Fatalf("skip_reason and settings_set_id must exist: %v", err)
	}
}

func TestSettingsMigration_AppRoleMayOnlyActivate(t *testing.T) {
	ctx := context.Background()
	dsn := freshMigrated(ctx, t)
	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const id = "22222222-2222-2222-2222-222222222222"
	_, err = tx.Exec(ctx, `INSERT INTO settings_sets (id, origin, files, loaded_by, content_hash)
		VALUES ($1, 'local:x', '{}', 'cli:m', 'h')`, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SET ROLE techlatam_app"); err != nil {
		t.Fatal(err)
	}
	if expectFail(ctx, t, tx, `UPDATE settings_sets SET active = true WHERE id = $1`, id) {
		t.Error("techlatam_app must be able to update active")
	}
	if !expectFail(ctx, t, tx, `UPDATE settings_sets SET origin = 'local:y' WHERE id = $1`, id) {
		t.Error("techlatam_app must not update any other column")
	}
	if !expectFail(ctx, t, tx, `DELETE FROM settings_sets WHERE id = $1`, id) {
		t.Error("techlatam_app must not delete a set")
	}
	if expectFail(ctx, t, tx, `SELECT count(*) FROM settings_sets`) {
		t.Error("techlatam_app must be able to read sets")
	}
}

func usersComment(ctx context.Context, t *testing.T, dsn string) string {
	t.Helper()
	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var c string
	if err := pool.QueryRow(ctx, `SELECT obj_description('users'::regclass)`).Scan(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSettingsMigration_UsersCommentAndDown(t *testing.T) {
	ctx := context.Background()
	dsn := freshMigrated(ctx, t)

	up := usersComment(ctx, t, dsn)
	if !strings.Contains(up, "admin_emails") || !strings.Contains(up, "—") || strings.Contains(up, "Cognito") {
		t.Errorf("users comment after up must name admin_emails, keep the em dash and drop Cognito: %q", up)
	}

	// #nosec G204 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
	down := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "migrations", "postgres", dsn, "down-to", "9")
	if out, err := down.CombinedOutput(); err != nil {
		t.Fatalf("down: %v\n%s", err, out)
	}
	if c := usersComment(ctx, t, dsn); !strings.HasPrefix(c, cognitoCommentStart) {
		t.Errorf("users comment after down must be 00001's text, got %q", c)
	}
	if out, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("up again: %v\n%s", err, out)
	}
}

func TestSettingsMigration_DownRefusesWhileCLIAuditRowsExist(t *testing.T) {
	ctx := context.Background()
	dsn := freshMigrated(ctx, t)
	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err = pool.Exec(ctx, cliAuditSQL, nil, "cli:maintainer"); err != nil {
		t.Fatal(err)
	}

	// #nosec G204 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
	down := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "migrations", "postgres", dsn, "down-to", "9")
	out, err := down.CombinedOutput()
	if err == nil {
		t.Fatalf("down-to 9 must fail while a CLI audit row exists\n%s", out)
	}
	if !strings.Contains(string(out), "admin_audit rows have no user id (CLI actors); down to 9 refused") {
		t.Errorf("the output must carry the refusal message:\n%s", out)
	}
	var version int
	err = pool.QueryRow(
		ctx,
		`SELECT version_id FROM goose_db_version WHERE is_applied ORDER BY id DESC LIMIT 1`,
	).Scan(&version)
	if err != nil {
		t.Fatal(err)
	}
	if version != 10 {
		t.Errorf("the database must stay at version 10, got %d", version)
	}
	var actor string
	err = pool.QueryRow(ctx, `SELECT actor FROM admin_audit WHERE admin_user_id IS NULL`).Scan(&actor)
	if err != nil || actor != "cli:maintainer" {
		t.Errorf("the CLI audit row must survive with its actor: %q %v", actor, err)
	}
	if c := usersComment(
		ctx,
		t,
		dsn,
	); !strings.Contains(c, "admin_emails") ||
		strings.HasPrefix(c, cognitoCommentStart) {
		t.Errorf("the refused down must roll the users comment back to the new one: %q", c)
	}
}
