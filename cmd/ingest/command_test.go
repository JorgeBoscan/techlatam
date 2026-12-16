package main

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/ingest/pass"
)

// run is the entry point main calls: the database step must go through openPool, so that its failure is a startup
// error (exit code 2) with fixed words. A DSN with an invalid sslmode is accepted by config.Load and refused when
// the pool is opened, whatever database the developer has running.
func TestRun_DatabaseFailureIsAStartupError(t *testing.T) {
	const quoted = "QUOTED-DSN-MARKER"
	for key, value := range map[string]string{
		"DATABASE_URL": "postgres://127.0.0.1/" + quoted + "?sslmode=bogus",
		"SITE_URL":     "http://localhost",
		"API_URL":      "http://localhost", "MCP_URL": "http://localhost", "API_PORT": "8080", "MCP_PORT": "8081",
		"AUTH_MODE": config.AuthModeDev, "AI_MONTHLY_BUDGET_USD": "0",
		"BLOBSTORE_DIR": t.TempDir(), "LOG_LEVEL": "error",
	} {
		t.Setenv(key, value)
	}
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })

	err := run(context.Background(), noParameter, pass.Options{})

	if err == nil || exitCode(err) != exitStartupFailed {
		t.Fatalf("exit code %d for %v, want %d", exitCode(err), err, exitStartupFailed)
	}
	if strings.Contains(err.Error(), quoted) {
		t.Error("the connection string reached the error")
	}
	if !strings.Contains(err.Error(), "opening the database") {
		t.Errorf("the step is missing: %q", err)
	}
}
