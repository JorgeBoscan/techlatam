package store_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// sharedJobs matches the shared jobs table, but not added_jobs or user_jobs.
var sharedJobs = regexp.MustCompile(`(?i)(^|[^_\w])jobs\b`)

// Migration 00017 (F18, mission v0-24): expand only, a nullable discard_reason and the owner/date index; it goes
// down and up again cleanly.
func TestMigrations_00017AddsDiscardReasonAndTheOwnerDateIndexAndRollsBack(t *testing.T) {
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

	state := func() (column string, index bool) {
		_ = pool.QueryRow(ctx, `SELECT is_nullable FROM information_schema.columns
			WHERE table_name = 'added_jobs' AND column_name = 'discard_reason'`).Scan(&column)
		_ = pool.QueryRow(ctx, `SELECT count(*) = 1 FROM pg_indexes
			WHERE tablename = 'added_jobs' AND indexname = 'added_jobs_user_created_idx'
			AND indexdef LIKE '%(user_id, created_at)%'`).Scan(&index)

		return column, index
	}

	if col, idx := state(); col != "YES" || !idx {
		t.Fatalf("after up: discard_reason nullable %q, index %v; want a nullable column and the index", col, idx)
	}

	// #nosec G204 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
	down := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "migrations", "postgres", dsn, "down-to", "16")
	if out, err := down.CombinedOutput(); err != nil {
		t.Fatalf("goose down-to 16: %v\n%s", err, out)
	}

	if col, idx := state(); col != "" || idx {
		t.Fatalf("after down: column %q, index %v; want both gone", col, idx)
	}

	if out, _, err := applyMigrations(ctx, dsn); err != nil {
		t.Fatalf("apply again: %v\n%s", err, out)
	}

	if col, idx := state(); col != "YES" || !idx {
		t.Fatalf("after up again: column %q, index %v; want both back", col, idx)
	}
}

// Every statement on added_jobs is owner-scoped and none touches the shared jobs table (migration 00005's rule),
// and no other query file reads added_jobs. A static proof next to the behavioural ones in internal/jobs.
func TestAddedJobsQueries_AreOwnerScopedAndNeverTouchSharedJobs(t *testing.T) {
	files, err := filepath.Glob("queries/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("queries: %v", err)
	}

	for _, f := range files {
		raw, err := os.ReadFile(f) //nolint:gosec // a fixed path under queries/
		if err != nil {
			t.Fatal(err)
		}

		code := stripComments(string(raw))
		if !strings.Contains(code, "added_jobs") {
			continue
		}

		if filepath.Base(f) != "21_added_jobs.sql" {
			t.Errorf("%s reads added_jobs; only 21_added_jobs.sql may (F18 privacy)", f)

			continue
		}

		for _, stmt := range strings.Split(code, ";") {
			stmt = strings.TrimSpace(stmt)
			if stmt == "" || !strings.Contains(stmt, "added_jobs") { // LockUserForAddedJob reads users only
				continue
			}

			if !strings.Contains(stmt, "user_id") {
				t.Errorf("statement is not scoped to the owner:\n%s", stmt)
			}

			if strings.HasPrefix(stmt, "SELECT") && strings.Contains(stmt, "added_jobs") &&
				!regexp.MustCompile(`WHERE user_id = (\$1|sqlc\.arg\(user_id\))`).MatchString(stmt) {
				t.Errorf("a read of added_jobs has no WHERE user_id = ...:\n%s", stmt)
			}

			if sharedJobs.MatchString(stmt) {
				t.Errorf("statement touches the shared jobs table:\n%s", stmt)
			}
		}
	}
}

// stripComments drops SQL line comments, keeping the sqlc annotations out too (they are comments).
func stripComments(sql string) string {
	var b strings.Builder

	for _, line := range strings.Split(sql, "\n") {
		if i := strings.Index(line, "--"); i >= 0 {
			line = line[:i]
		}

		b.WriteString(line + "\n")
	}

	return b.String()
}
