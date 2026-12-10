package testdb_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

func TestName(t *testing.T) {
	t.Parallel()
	cases := []struct{ base, pkg, want string }{
		{"techlatam_test", "internal/ingest", "techlatam_test_internal_ingest"},
		{"techlatam_test", "cmd/ingest", "techlatam_test_cmd_ingest"},
		{"techlatam_test", "internal/platform/db", "techlatam_test_internal_platform_db"},
		{"techlatam_test", ".", "techlatam_test__"},
	}
	for _, c := range cases {
		if got := testdb.Name(c.base, c.pkg); got != c.want {
			t.Errorf("Name(%q, %q) = %q, want %q", c.base, c.pkg, got, c.want)
		}
	}
}

func TestNameStaysWithinPostgresLimitAndDistinct(t *testing.T) {
	t.Parallel()
	base := "techlatam_test_v0_99_a_very_long_mission_slug_lane_a"
	a := testdb.Name(base, "internal/countrystats")
	b := testdb.Name(base, "internal/coverage_stats")
	if len(a) > 63 || len(b) > 63 {
		t.Fatalf("names over 63 bytes: %q (%d), %q (%d)", a, len(a), b, len(b))
	}
	if a == b {
		t.Fatalf("two packages share a database: %q", a)
	}
	if !strings.HasPrefix(a, base) {
		t.Fatalf("%q lost its base name %q", a, base)
	}
}

func TestFreshGivesAMigratedDatabaseOfItsOwn(t *testing.T) {
	dsn := testdb.Fresh(t)
	if !strings.Contains(dsn, "_internal_testdb") {
		t.Fatalf("Fresh returned %q, not this package's own database", dsn)
	}
	if again := testdb.Migrated(t); again != dsn {
		t.Fatalf("Migrated returned %q, want %q", again, dsn)
	}
}

// A reset leaves the migrated schema with no data and no table the previous test made.
func TestFreshResetsToTheMigratedSchema(t *testing.T) {
	ctx := context.Background()
	dsn := testdb.Fresh(t)
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(ctx, "CREATE TABLE left_by_a_test (id int)"); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close(ctx)

	conn, err = pgx.Connect(ctx, testdb.Fresh(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	var leftover, migrated bool
	var versions int
	if err := conn.QueryRow(ctx, `SELECT to_regclass('left_by_a_test') IS NOT NULL, to_regclass('jobs') IS NOT NULL,
		(SELECT count(*) FROM goose_db_version)`).Scan(&leftover, &migrated, &versions); err != nil {
		t.Fatal(err)
	}
	if leftover || !migrated || versions == 0 {
		t.Fatalf("after Fresh: previous table present %v, jobs table present %v, migrations recorded %d",
			leftover, migrated, versions)
	}
}
