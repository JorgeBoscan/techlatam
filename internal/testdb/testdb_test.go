package testdb_test

import (
	"strings"
	"testing"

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
