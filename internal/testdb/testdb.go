// Package testdb gives each Go test binary (one package under test) a Postgres database of its own, derived from
// TEST_DATABASE_URL and the package's path, so `go test` can run packages in parallel without one package's schema
// reset wiping another's tables mid-run. Only tests import it.
package testdb

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver goose runs on
	"github.com/pressly/goose/v3"
)

// maxIdentifier is Postgres's limit on a database name, in bytes.
const maxIdentifier = 63

// migrationLockKey serializes the first migration of each test binary across the server: migration 00008 creates
// the cluster-wide techlatam_app role behind an IF NOT EXISTS check, which two databases migrating at the same moment
// on a fresh server would both pass.
const migrationLockKey = 7_302_031

// alreadyExistsCodes are what CREATE DATABASE returns when the database exists: 42P04 (duplicate_database), or 23505
// (unique_violation) when two creators collide on pg_database's index first.
var alreadyExistsCodes = map[string]bool{"42P04": true, "23505": true}

var (
	dsnOnce, migrateOnce, firstFresh sync.Once
	dsn                              string
	dsnErr                           error
	migrated                         string
)

// DSN returns this test binary's own database URL (created if missing; its contents are left as they are). It
// skips the test when TEST_DATABASE_URL is unset.
func DSN(t testing.TB) string {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}
	dsnOnce.Do(func() { dsn, dsnErr = packageDatabase(context.Background(), base) })
	if dsnErr != nil {
		t.Fatalf("testdb: %v", dsnErr)
	}
	return dsn
}

// Fresh replaces this binary's database with a copy of its migrated template (empty tables, every migration
// applied) and returns its URL. The template is built on the first call of the binary, and rebuilt when the
// migration files changed since it was built; every later call is one DROP/CREATE DATABASE, not a re-migration.
// Connections open on the database from an earlier call are closed by the reset.
func Fresh(t testing.TB) string {
	t.Helper()
	target := DSN(t)
	var err error
	run := func() { err = restoreTemplate(context.Background(), target) }
	ran := false
	firstFresh.Do(func() {
		ran = true
		err = withMigrationLock(context.Background(), target, func() {
			if err = buildTemplate(context.Background(), target); err == nil {
				run()
			}
		})
	})
	if !ran {
		run()
	}
	if err != nil {
		t.Fatalf("testdb: %v", err)
	}
	return target
}

// Migrated is Fresh once per test binary: later calls return the same URL without resetting.
func Migrated(t testing.TB) string {
	t.Helper()
	migrateOnce.Do(func() { migrated = Fresh(t) })
	if migrated == "" {
		t.Fatal("testdb: an earlier test failed to migrate this binary's database")
	}
	return migrated
}

// packageDatabase derives this binary's database from base and creates it if missing.
func packageDatabase(ctx context.Context, base string) (string, error) {
	_, pkg, err := packagePath()
	if err != nil {
		return "", err
	}
	parsed, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("parsing TEST_DATABASE_URL: %w", err)
	}
	name := Name(strings.TrimPrefix(parsed.Path, "/"), pkg)
	if !strings.Contains(name, "_test") {
		return "", fmt.Errorf(
			"refusing to touch %q: TEST_DATABASE_URL must name a database with a \"_test\" marker",
			name,
		)
	}
	if err := EnsureDatabase(ctx, withDatabase(*parsed, "postgres"), name); err != nil {
		return "", err
	}
	return withDatabase(*parsed, name), nil
}

// Name is the database for package pkg (a slash path such as "internal/ingest") under the base database name: base,
// "_", then pkg with every character outside [a-z0-9] as "_"; past Postgres's 63 bytes it is cut and ends in a hash.
func Name(base, pkg string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(pkg) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	name := base + "_" + b.String()
	if len(name) <= maxIdentifier {
		return name
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	suffix := fmt.Sprintf("_%08x", h.Sum32())
	return name[:maxIdentifier-len(suffix)] + suffix
}

// EnsureDatabase creates name on the server maintenanceURL points at, if it does not exist. It never touches any
// other database.
func EnsureDatabase(ctx context.Context, maintenanceURL, name string) error {
	conn, err := pgx.Connect(ctx, maintenanceURL)
	if err != nil {
		return fmt.Errorf("connecting to the maintenance database: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && alreadyExistsCodes[pgErr.Code] {
			return nil
		}
		return fmt.Errorf("creating database %q: %w", name, err)
	}
	return nil
}

// ResetSchema drops and recreates the public schema of the database target points at.
func ResetSchema(ctx context.Context, target string) error {
	conn, err := pgx.Connect(ctx, target)
	if err != nil {
		return fmt.Errorf("connecting to the test database: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		return fmt.Errorf("resetting schema public: %w", err)
	}
	return nil
}

// buildTemplate makes sure this binary's template database holds every migration of the repository as it is now.
func buildTemplate(ctx context.Context, target string) error {
	root, _, err := packagePath()
	if err != nil {
		return err
	}
	return ensureTemplate(ctx, target, filepath.Join(root, "internal", "store", "migrations"))
}

// ensureTemplate builds the template of the database target points at from the migrations in dir, unless it already
// exists for exactly these files. The template carries the hash of the files (migrationHash) as its database comment,
// set last, so a build that died half-way is rebuilt, and so is a template older than a changed or new migration.
func ensureTemplate(ctx context.Context, target, dir string) error {
	hash, err := migrationHash(dir)
	if err != nil {
		return err
	}
	tpl := templateName(target)
	conn, err := pgx.Connect(ctx, maintenanceURL(target))
	if err != nil {
		return fmt.Errorf("connecting to the maintenance database: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	current, err := templateIsCurrent(ctx, conn, tpl, hash)
	if err != nil || current {
		return err
	}
	quoted := pgx.Identifier{tpl}.Sanitize()
	for _, stmt := range []string{"DROP DATABASE IF EXISTS " + quoted + " WITH (FORCE)", "CREATE DATABASE " + quoted} {
		if _, err = conn.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("creating template %q: %w", tpl, err)
		}
	}
	if err = migrate(ctx, maintenanceURLFor(target, tpl), dir); err != nil {
		return err
	}
	// hash is hex, so it is safe inside a literal.
	if _, err = conn.Exec(ctx, "COMMENT ON DATABASE "+quoted+" IS '"+hash+"'"); err != nil {
		return fmt.Errorf("marking template %q: %w", tpl, err)
	}
	return nil
}

// templateIsCurrent says whether template tpl exists and was built from the migration set with this hash.
func templateIsCurrent(ctx context.Context, conn *pgx.Conn, tpl, hash string) (bool, error) {
	var built *string // the comment: nil when the template does not exist or was never finished
	err := conn.QueryRow(ctx, "SELECT shobj_description(oid, 'pg_database') FROM pg_database WHERE datname = $1",
		tpl).Scan(&built)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("reading template %q: %w", tpl, err)
	}
	return built != nil && *built == hash, nil
}

// restoreTemplate replaces the database target points at with a copy of its template. The template has no open
// connection (migrate closes its own), which CREATE DATABASE ... TEMPLATE needs.
func restoreTemplate(ctx context.Context, target string) error {
	u, err := url.Parse(target)
	if err != nil {
		return fmt.Errorf("parsing the test database URL: %w", err)
	}
	conn, err := pgx.Connect(ctx, maintenanceURL(target))
	if err != nil {
		return fmt.Errorf("connecting to the maintenance database: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	name := pgx.Identifier{strings.TrimPrefix(u.Path, "/")}.Sanitize()
	for _, stmt := range []string{
		"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)",
		"CREATE DATABASE " + name + " TEMPLATE " + pgx.Identifier{templateName(target)}.Sanitize(),
	} {
		if _, err = conn.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("restoring the test database from its template: %w", err)
		}
	}
	return nil
}

// templateName is the template database of the one target points at: the same name plus "_tpl", so the worktree's
// "<name>_%" cleanup drops it with the rest.
func templateName(target string) string {
	u, _ := url.Parse(target) // target came from packageDatabase, which parsed it
	return Name(strings.TrimPrefix(u.Path, "/"), "tpl")
}

func maintenanceURL(target string) string { return maintenanceURLFor(target, "postgres") }

// maintenanceURLFor is target's URL pointed at database name.
func maintenanceURLFor(target, name string) string {
	u, _ := url.Parse(target) // as in templateName
	return withDatabase(*u, name)
}

// migrationHash identifies the migration set in dir: every file's name and content, in name order.
func migrationHash(dir string) (string, error) {
	fsys := os.DirFS(dir)
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return "", fmt.Errorf("reading migrations: %w", err)
	}
	h := sha256.New()
	for _, e := range entries { // ReadDir sorts by name
		body, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return "", fmt.Errorf("reading migration %s: %w", e.Name(), err)
		}
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00", e.Name(), len(body))
		_, _ = h.Write(body)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// migrate applies every migration in dir to the database at target and closes its connections.
func migrate(ctx context.Context, target, dir string) error {
	db, err := sql.Open("pgx", target)
	if err != nil {
		return fmt.Errorf("opening the test database: %w", err)
	}
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS(dir))
	if err != nil {
		return fmt.Errorf("loading migrations: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("applying migrations: %w", err)
	}
	return nil
}

// withMigrationLock runs fn holding a server-wide advisory lock (taken in the maintenance database, so every test
// database on the server shares it).
func withMigrationLock(ctx context.Context, target string, fn func()) error {
	parsed, err := url.Parse(target)
	if err != nil {
		return fmt.Errorf("parsing the test database URL: %w", err)
	}
	conn, err := pgx.Connect(ctx, withDatabase(*parsed, "postgres"))
	if err != nil {
		return fmt.Errorf("connecting to the maintenance database: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationLockKey); err != nil {
		return fmt.Errorf("taking the migration lock: %w", err)
	}
	defer func() { _, _ = conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", migrationLockKey) }()
	fn()
	return nil
}

// packagePath returns the module root and the package under test's path in it. `go test` runs each test binary in
// its package's directory, so that is the working directory.
func packagePath() (root, pkg string, err error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", "", fmt.Errorf("working directory: %w", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			rel, relErr := filepath.Rel(dir, wd)
			return dir, filepath.ToSlash(rel), relErr
		}
		if filepath.Dir(dir) == dir {
			return "", "", fmt.Errorf("no go.mod above %s", wd)
		}
	}
}

func withDatabase(u url.URL, name string) string {
	u.Path = "/" + name
	return u.String()
}
