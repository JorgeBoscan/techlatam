package main

import (
	"bytes"
	"context"
	"go/ast"
	"log/slog"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// run is the entry point main calls: the database step must go through openPool, so that its failure is a startup
// error (exit code 2) with fixed words. A DSN with an invalid sslmode is accepted by config.Load and refused when
// the pool is opened, whatever database the developer has running.
func TestRun_DatabaseFailureIsAStartupError(t *testing.T) {
	const quoted = "QUOTED-DSN-MARKER"
	for key, value := range map[string]string{
		"DATABASE_URL": "postgres://127.0.0.1/" + quoted + "?sslmode=bogus", "SMTP_HOST": "localhost",
		"SMTP_PORT": "1025", "MAIL_FROM": "a@example.test", "SITE_URL": "http://localhost",
		"API_URL": "http://localhost", "MCP_URL": "http://localhost", "API_PORT": "8080", "MCP_PORT": "8081",
		"AUTH_MODE": config.AuthModeDev, "AI_MONTHLY_BUDGET_USD": "0",
		"BLOBSTORE_DIR": t.TempDir(), "LOG_LEVEL": "error",
	} {
		t.Setenv(key, value)
	}
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })

	err := run(context.Background(), noParameter)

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

// A job of a trusted target that its reply no longer lists is missed, and closing it fails here with the job's title
// in the database's own message. Through execute, the failure is a run failure (exit code 1), says which step failed
// and never carries the database's text.
func TestExecute_ClosingFailureNeverCarriesDatabaseText(t *testing.T) {
	const quoted = "QUOTED-JOB-TITLE-MARKER" // the title seedClosingJob gives its job
	ctx := context.Background()
	pool := freshPool(t)
	requests := countingSources(t)
	seedClosingJob(ctx, t, store.New(pool), ingest.TargetTrust{Source: "greenhouse", Target: "northwind-software"})
	// Activating a set re-checks the open jobs (an update), so it comes before the trigger that refuses updates.
	activate(t, pool, sampleFS(t))
	for _, sql := range []string{
		`CREATE FUNCTION refuse_update() RETURNS trigger LANGUAGE plpgsql AS
			$$ BEGIN RAISE EXCEPTION 'cannot update %', NEW.title; END $$`,
		`CREATE TRIGGER refuse_update BEFORE UPDATE ON jobs FOR EACH ROW EXECUTE FUNCTION refuse_update()`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}

	err := execute(ctx, pool, &bytes.Buffer{})

	if err == nil || exitCode(err) != exitRunFailed {
		t.Fatalf("exit code %d for %v, want %d", exitCode(err), err, exitRunFailed)
	}
	if strings.Contains(err.Error(), quoted) {
		t.Errorf("the database's text reached the error: %q", err)
	}
	if !strings.Contains(err.Error(), "close missed") || !strings.Contains(err.Error(), "error type") {
		t.Errorf("the step or the error type is missing: %q", err)
	}
	if requests.Load() == 0 {
		t.Error("control: the run made no request, so it did not get as far as closing")
	}
}

// ingest.BuildTasks can fail only on a duplicate entry, which the settings set refuses first, so no input reaches the
// error through execute. The source is checked instead: the one call is inside buildTasks, which words the error.
func TestBuildTasks_OnlyCalledThroughTheWrapper(t *testing.T) {
	var callers []string
	for _, f := range sources(t) {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok && isSelector(call.Fun, "ingest", "BuildTasks") {
					callers = append(callers, fn.Name.Name)
				}
				return true
			})
		}
	}
	if len(callers) != 1 || callers[0] != "buildTasks" {
		t.Errorf("ingest.BuildTasks is called from %v, want only buildTasks", callers)
	}
}
