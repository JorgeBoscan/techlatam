package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
)

// On AWS the database address comes from DATABASE_URL_PARAMETER, read from the
// parameter store, exactly as cmd/api does; DATABASE_URL may be unset.
func TestCommands_ReadTheDatabaseAddressFromTheParameterStore(t *testing.T) {
	freshDatabase(t)
	dsn := os.Getenv("DATABASE_URL")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DATABASE_URL_PARAMETER", "/techlatam/test/database_url")
	var asked []string
	readParameter = func(_ context.Context, name string) (string, error) {
		asked = append(asked, name)
		return dsn, nil
	}
	t.Cleanup(func() { readParameter = secrets.ReadParameter })
	_, errOut := capture(t)

	for _, args := range [][]string{{"load-data", sampleDir}, {"skipped"}} {
		if code := run(context.Background(), args); code != 0 {
			t.Fatalf("%s: exit %d, stderr %q", args[0], code, errOut)
		}
	}
	if len(asked) != 2 || asked[0] != "/techlatam/test/database_url" {
		t.Errorf("parameter reads = %q, want the configured name once per command", asked)
	}
}

// A failed parameter read exits 1 and never prints the parameter's value.
func TestCommands_AParameterReadFailureExits1(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DATABASE_URL_PARAMETER", "/techlatam/test/database_url")
	readParameter = func(context.Context, string) (string, error) { return "", errors.New("access denied") }
	t.Cleanup(func() { readParameter = secrets.ReadParameter })
	_, errOut := capture(t)

	if code := run(context.Background(), []string{"skipped"}); code != 1 {
		t.Fatalf("exit %d, want 1; stderr %q", code, errOut)
	}
	if !strings.Contains(errOut.String(), "database address") {
		t.Errorf("stderr %q should say the database address could not be read", errOut)
	}
}
