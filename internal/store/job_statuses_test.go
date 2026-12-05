package store_test

import (
	"context"
	"os/exec"
	"testing"
)

// 00012: a closed job becomes rejected; a job with a discard reason becomes discarded (reason kept); the
// rest is untouched.
func TestJobStatusesMigration_ConvertsOldRows(t *testing.T) {
	ctx := context.Background()
	dsn := freshMigrated(ctx, t)

	// #nosec G204 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
	down := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "migrations", "postgres", dsn, "down-to", "11")
	if out, err := down.CombinedOutput(); err != nil {
		t.Fatalf("down: %v\n%s", err, out)
	}

	pool, err := newPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	for _, q := range []string{
		`INSERT INTO users (id, email) VALUES ('00000000-0000-0000-0000-000000000001', 'a@example.test')`,
		`INSERT INTO jobs (id, source, url) VALUES
			('00000000-0000-0000-0000-0000000000a1', 'x', 'https://example.test/1'),
			('00000000-0000-0000-0000-0000000000a2', 'x', 'https://example.test/2'),
			('00000000-0000-0000-0000-0000000000a3', 'x', 'https://example.test/3'),
			('00000000-0000-0000-0000-0000000000a4', 'x', 'https://example.test/4')`,
		`INSERT INTO user_jobs (user_id, job_id, status, discard_reason) VALUES
			('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-0000000000a1', 'closed', NULL),
			('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-0000000000a2', 'saved', 'nope'),
			('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-0000000000a3', 'applied', NULL),
			('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-0000000000a4', 'closed', 'meh')`,
	} {
		if _, execErr := pool.Exec(ctx, q); execErr != nil {
			t.Fatalf("%s: %v", q, execErr)
		}
	}

	if out, _, upErr := applyMigrations(ctx, dsn); upErr != nil {
		t.Fatalf("up: %v\n%s", upErr, out)
	}

	want := map[string]string{"a1": "rejected", "a2": "discarded", "a3": "applied", "a4": "discarded"}

	rows, err := pool.Query(ctx, `SELECT right(job_id::text, 2), status FROM user_jobs`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	for rows.Next() {
		var id, status string
		if scanErr := rows.Scan(&id, &status); scanErr != nil {
			t.Fatal(scanErr)
		}

		if want[id] != status {
			t.Errorf("job %s status = %q, want %q", id, status, want[id])
		}
	}
}
