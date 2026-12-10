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

	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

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
	if err := testdb.EnsureDatabase(ctx, maintenanceURL, dbName); err != nil {
		return err
	}

	return testdb.ResetSchema(ctx, rawURL)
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
