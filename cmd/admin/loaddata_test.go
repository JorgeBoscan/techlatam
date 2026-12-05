package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleDir = "../../data-sample"

func TestLoadData_SampleActivatesThenIsUnchanged(t *testing.T) {
	pool := freshDatabase(t)
	out, errOut := capture(t)
	ctx := context.Background()

	if code := run(ctx, []string{"load-data", sampleDir}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out.String(), "activated") {
		t.Errorf("stdout must say activated, got %q", out)
	}
	out.Reset()
	if code := run(ctx, []string{"load-data", sampleDir}); code != 0 {
		t.Fatalf("second load: exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out.String(), "unchanged") {
		t.Errorf("stdout must say unchanged, got %q", out)
	}

	var actor, action string
	err := pool.QueryRow(ctx, `SELECT actor, action FROM admin_audit ORDER BY created_at LIMIT 1`).Scan(&actor, &action)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(actor, "cli:") || len(actor) <= len("cli:") || action != "settings.load" {
		t.Errorf("audit actor %q action %q", actor, action)
	}
	var origin string
	if err := pool.QueryRow(ctx, `SELECT origin FROM settings_sets WHERE active`).Scan(&origin); err != nil {
		t.Fatal(err)
	}
	if origin != "local:data-sample" {
		t.Errorf("origin %q, want local:data-sample", origin)
	}
}

func TestLoadData_InvalidExits2WithOneLinePerProblem(t *testing.T) {
	pool := freshDatabase(t)
	_, errOut := capture(t)
	ctx := context.Background()

	dir := filepath.Join(t.TempDir(), "broken")
	if err := os.CopyFS(dir, os.DirFS(sampleDir)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "settings", "global.yaml")); err != nil {
		t.Fatal(err)
	}
	if code := run(ctx, []string{"load-data", dir}); code != 2 {
		t.Fatalf("exit %d, want 2; stderr %q", code, errOut)
	}
	if !strings.Contains(errOut.String(), "settings/global.yaml") {
		t.Errorf("stderr must name the file, got %q", errOut)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM settings_sets`).Scan(&n); err != nil || n != 0 {
		t.Errorf("nothing may be stored: %d %v", n, err)
	}
}

func TestLoadData_OtherFailuresExit1And64(t *testing.T) {
	freshDatabase(t)
	_, _ = capture(t)
	ctx := context.Background()

	if code := run(ctx, []string{"load-data"}); code != 64 {
		t.Errorf("no directory: exit %d, want 64", code)
	}
	if code := run(ctx, []string{"load-data", filepath.Join(t.TempDir(), "missing")}); code != 1 {
		t.Errorf("missing directory: exit %d, want 1", code)
	}
	t.Setenv("DATABASE_URL", "")
	if code := run(ctx, []string{"load-data", sampleDir}); code != 1 {
		t.Errorf("no database address: exit %d, want 1", code)
	}
}

func TestLoadData_AuditWriteFailureExits1NotInvalid(t *testing.T) {
	pool := freshDatabase(t)
	_, errOut := capture(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DROP TABLE admin_audit`); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "broken")
	if err := os.CopyFS(dir, os.DirFS(sampleDir)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "settings", "global.yaml")); err != nil {
		t.Fatal(err)
	}
	if code := run(ctx, []string{"load-data", dir}); code != 1 {
		t.Fatalf("exit %d, want 1 (the audit could not be written); stderr %q", code, errOut)
	}
}
