// Command testdbtool creates (if missing) and resets the Postgres database
// named by its single command-line argument, a postgres:// connection URL.
// scripts/dev/testdb.sh calls this once its own "_test" name guard has
// passed; see docs/ARCHITECTURE.md §4 and AGENTS.md "Worktrees". It uses
// pgx (already pinned for the mission, research.md R4/R5) instead of
// requiring a psql client on the host.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// alreadyExistsCodes are the Postgres error codes CREATE DATABASE can
// return when the database already exists: 42P04 (duplicate_database) is
// the documented code, but under real concurrency two CREATE DATABASE
// statements can instead collide on the pg_database catalog's unique index
// and surface 23505 (unique_violation) before Postgres gets to the
// friendlier check. Two worktrees racing to create the same database both
// reach one of these; the loser must treat either as success, not a fatal
// error, so there is no check-then-create window.
var alreadyExistsCodes = map[string]bool{
	"42P04": true,
	"23505": true,
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: testdbtool <postgres-url>")
		os.Exit(1)
	}

	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "testdbtool:", err)
		os.Exit(1)
	}
}

func run(rawURL string) error {
	dbName, err := databaseName(rawURL)
	if err != nil {
		return err
	}
	if !strings.Contains(dbName, "_test") {
		return fmt.Errorf("refusing to touch %q: name has no \"_test\" marker", dbName)
	}

	ctx := context.Background()

	maintenanceURL, err := withDatabaseName(rawURL, "postgres")
	if err != nil {
		return err
	}
	if err := ensureDatabase(ctx, maintenanceURL, dbName); err != nil {
		return err
	}

	return resetSchema(ctx, rawURL)
}

func databaseName(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parsing the database URL: %w", err)
	}
	name := strings.TrimPrefix(parsed.Path, "/")
	if name == "" {
		return "", errors.New("the database URL has no database name")
	}
	return name, nil
}

func withDatabaseName(rawURL, name string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parsing the database URL: %w", err)
	}
	parsed.Path = "/" + name
	return parsed.String(), nil
}

// ensureDatabase creates dbName on the server maintenanceURL points at, if
// it does not already exist. It never touches any other database name.
func ensureDatabase(ctx context.Context, maintenanceURL, dbName string) error {
	conn, err := pgx.Connect(ctx, maintenanceURL)
	if err != nil {
		return fmt.Errorf("connecting to the maintenance database: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	createDatabase := "CREATE DATABASE " + pgx.Identifier{dbName}.Sanitize()
	if _, err := conn.Exec(ctx, createDatabase); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && alreadyExistsCodes[pgErr.Code] {
			return nil
		}
		return fmt.Errorf("creating database %q: %w", dbName, err)
	}
	return nil
}

// resetSchema drops and recreates the public schema of the database dsn
// points at, so a previous run cannot leak state into this one.
func resetSchema(ctx context.Context, dsn string) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connecting to the test database: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	const resetPublicSchema = "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"
	if _, err := conn.Exec(ctx, resetPublicSchema); err != nil {
		return fmt.Errorf("resetting schema public: %w", err)
	}
	return nil
}
