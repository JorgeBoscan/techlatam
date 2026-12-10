package testdb

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func writeMigration(t *testing.T, dir, name, table string) {
	t.Helper()
	body := "-- +goose Up\nCREATE TABLE " + table + " (id int);\n-- +goose Down\nDROP TABLE " + table + ";\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// templateState reads the template's database id and whether the tables exist in it.
func templateState(ctx context.Context, t *testing.T, target string, tables ...string) (oid uint32, has []bool) {
	t.Helper()
	u, _ := url.Parse(target)
	maint, err := pgx.Connect(ctx, maintenanceURL(target))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = maint.Close(ctx) }()
	if err = maint.QueryRow(ctx, "SELECT oid FROM pg_database WHERE datname = $1", templateName(target)).
		Scan(&oid); err != nil {
		t.Fatalf("template %q is missing: %v", templateName(target), err)
	}
	conn, err := pgx.Connect(ctx, withDatabase(*u, templateName(target)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	for _, table := range tables {
		var exists bool
		if err := conn.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", table).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		has = append(has, exists)
	}
	return oid, has
}

// A template built from older migration files must not be reused: a new or changed migration rebuilds it, an
// unchanged set keeps it.
func TestEnsureTemplateRebuildsWhenTheMigrationsChange(t *testing.T) {
	ctx := context.Background()
	u, _ := url.Parse(DSN(t))
	// A name of its own, so this test never touches the real template of the package.
	target := withDatabase(*u, strings.TrimPrefix(u.Path, "/")+"_stale")
	t.Cleanup(func() {
		if conn, err := pgx.Connect(ctx, maintenanceURL(target)); err == nil {
			_, _ = conn.Exec(
				ctx,
				"DROP DATABASE IF EXISTS "+pgx.Identifier{templateName(target)}.Sanitize()+" WITH (FORCE)",
			)
			_ = conn.Close(ctx)
		}
	})
	dir := t.TempDir()
	writeMigration(t, dir, "00001_a.sql", "tpl_a")

	if err := ensureTemplate(ctx, target, dir); err != nil {
		t.Fatal(err)
	}
	first, has := templateState(ctx, t, target, "tpl_a", "tpl_b")
	if !has[0] || has[1] {
		t.Fatalf("first build: tpl_a, tpl_b exist = %v, want [true false]", has)
	}

	if err := ensureTemplate(ctx, target, dir); err != nil {
		t.Fatal(err)
	}
	if same, _ := templateState(ctx, t, target); same != first {
		t.Fatalf("an unchanged migration set rebuilt the template (database id %d, then %d)", first, same)
	}

	writeMigration(t, dir, "00002_b.sql", "tpl_b")
	if err := ensureTemplate(ctx, target, dir); err != nil {
		t.Fatal(err)
	}
	rebuilt, has := templateState(ctx, t, target, "tpl_a", "tpl_b")
	if rebuilt == first || !has[0] || !has[1] {
		t.Fatalf(
			"after a new migration: database id %d -> %d, tpl_a, tpl_b exist = %v; want a rebuilt template with both",
			first,
			rebuilt,
			has,
		)
	}
}
