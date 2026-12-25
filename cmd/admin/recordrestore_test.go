package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

// FR-010: one admin_audit row, written by the command line, with the operator as actor and fixed action and reason.
func TestRecordRestore_WritesTheOneAuditRow(t *testing.T) {
	pool := freshDatabase(t)
	out, errOut := capture(t)

	code := run(context.Background(), []string{"record-restore", "--env", "dev", "--at", "2026-12-25T01:30:00Z"})
	if code != exitOK {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	if got := strings.TrimSpace(out.String()); got != "recorded" {
		t.Errorf("printed %q, want %q", got, "recorded")
	}

	var actor, action, targetType, targetID, reason string

	var details []byte

	err := pool.QueryRow(context.Background(),
		`SELECT actor, action, target_type, target_id, reason, details_json FROM admin_audit`).
		Scan(&actor, &action, &targetType, &targetID, &reason, &details)
	if err != nil {
		t.Fatalf("the audit row: %v", err)
	}

	const wantReason = "Maintainer restored the dev database to 2026-12-25T01:30:00Z from Neon's restore history."

	if !strings.HasPrefix(actor, "cli:") || len(actor) < 5 || action != "database.restore" || targetType != "dev" ||
		targetID != "dev" || reason != wantReason || details != nil {
		t.Errorf("audit = actor %q action %q target %q/%q reason %q details %q", actor, action, targetType, targetID,
			reason, details)
	}

	if n := count(t, pool, `SELECT count(*) FROM admin_audit`); n != 1 {
		t.Errorf("%d audit rows, want 1", n)
	}
}

func TestRecordRestore_ProdIsRecordedAsProd(t *testing.T) {
	pool := freshDatabase(t)
	capture(t)

	if code := run(
		context.Background(),
		[]string{"record-restore", "--env", "prod", "--at", "2026-12-25T01:30:00Z"},
	); code != 0 {
		t.Fatalf("exit %d", code)
	}

	if n := count(
		t,
		pool,
		`SELECT count(*) FROM admin_audit WHERE target_type = 'prod' AND target_id = 'prod'`,
	); n != 1 {
		t.Errorf("%d prod audit rows, want 1", n)
	}
}

// Anything but dev or prod, an unparseable or future time, a missing flag or an extra argument is a usage error and
// writes nothing.
func TestRecordRestore_UsageErrorsWriteNothing(t *testing.T) {
	pool := freshDatabase(t)
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)

	for name, args := range map[string][]string{
		"no flags":       {"record-restore"},
		"no env":         {"record-restore", "--at", "2026-12-25T01:30:00Z"},
		"no time":        {"record-restore", "--env", "dev"},
		"unknown env":    {"record-restore", "--env", "staging", "--at", "2026-12-25T01:30:00Z"},
		"bad time":       {"record-restore", "--env", "dev", "--at", "yesterday"},
		"future time":    {"record-restore", "--env", "dev", "--at", future},
		"extra argument": {"record-restore", "--env", "dev", "--at", "2026-12-25T01:30:00Z", "x"},
		"unknown flag":   {"record-restore", "--nope"},
	} {
		t.Run(name, func(t *testing.T) {
			_, errOut := capture(t)
			if code := run(
				context.Background(),
				args,
			); code != exitUsageError ||
				!strings.Contains(errOut.String(), "usage") {
				t.Errorf("exit %d, stderr %q; want 64 and a usage line", code, errOut)
			}
		})
	}

	if n := count(t, pool, `SELECT count(*) FROM admin_audit`); n != 0 {
		t.Errorf("%d audit rows after invalid calls, want 0", n)
	}
}
