package main

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

// replayKindKeys is the table of kinds the command prints, in order. It is pinned here on purpose: a renamed or new
// kind is a decision to make, not a side effect.
var replayKindKeys = []string{
	"deletions", "resets", "account_rows", "consents", "ai_usage", "admin_audit", "consent_receipts", "tombstones",
	"withdrawal_effects", "bans", "pauses", "token_revocations", "oauth_rotations", "overrides", "second_factors",
	"ai_grant_revocations",
}

var countLine = regexp.MustCompile(`(?m)^\s*([a-z_]+)\s+(\d+)\s*$`)

// replayTables classifies every table keyed to an account.
//
//nolint:gosec // the map values are prose, not credentials
var replayTables = map[string]string{
	"profiles":             "not replayed: an account created after T starts empty (FR-014); older ones are as at T",
	"profile_history":      "not replayed: profile edits after T are lost with the restore",
	"user_prefs":           "not replayed: preference edits after T are lost with the restore",
	"consents":             "replayed: copies of the records, then the withdrawal effects",
	"user_jobs":            "not replayed: saved and applied jobs after T are lost with the restore",
	"added_jobs":           "not replayed: jobs added after T are lost; a reset empties them via account.ResetData",
	"job_reports":          "not replayed: reports after T are lost with the restore",
	"ai_rankings":          "not replayed: a ranking made after T is lost; its usage rows are copied, ranking cleared",
	"ai_usage":             "replayed: copies of the ledger rows",
	"cv_contents":          "replayed: deleted by a withdrawal of the AI-run purpose (DeleteCVContents)",
	"tailorings":           "replayed: deleted by a withdrawal of the tailoring purpose (DeleteTailorings)",
	"service_reviews":      "not replayed: reviews written after T are lost with the restore",
	"review_prompts":       "not replayed: prompts after T are lost with the restore",
	"oauth_requests":       "not replayed: pending authorisations expire in minutes",
	"api_tokens":           "replayed: revocations, bans and OAuth rotations",
	"admin_audit":          "replayed: copies of the rows, and the replay record",
	"ai_grants":            "replayed: revocations (a grant given after T is not added back)",
	"admin_second_factors": "replayed: OLD's row wins for admins on both sides",
	"rate_counters":        "not replayed: limit windows expire within 48 hours",
	"user_active_days":     "not replayed: usage counters after T are lost with the restore",
	"user_channel_days":    "not replayed: usage counters after T are lost with the restore",
	"cost_ceiling_trips":   "not replayed: a trip after T is gone; the runbook says to keep the manual pause on",
}

// replayCmd runs `admin restore-replay` with args and returns the exit code and what it printed.
func replayCmd(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()

	o, e := capture(t)
	code = run(context.Background(), append([]string{"restore-replay"}, args...))

	return code, o.String(), e.String()
}

// printedCounts reads the count of every kind from the output.
func printedCounts(t *testing.T, out string) map[string]int {
	t.Helper()

	got := map[string]int{}

	for _, m := range countLine.FindAllStringSubmatch(out, -1) {
		if slices.Contains(replayKindKeys, m[1]) {
			n, _ := strconv.Atoi(m[2])
			got[m[1]] = n
		}
	}

	return got
}

// expectArg is the --expect value for these counts.
func expectArg(counts map[string]int) string {
	parts := make([]string, 0, len(replayKindKeys))
	for _, k := range replayKindKeys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, counts[k]))
	}

	return strings.Join(parts, ",")
}

// withDeletions is an --expect value with the count of deletions replaced.
func withDeletions(expect, count string) string {
	return strings.Replace(expect, "deletions=1", "deletions="+count, 1)
}

// requireNoValues fails when any seeded id, address, hash, canary or driver phrase is in the output of a path.
func requireNoValues(t *testing.T, rig *replayRig, out string) {
	t.Helper()

	secrets := []string{
		canaryEmail, canaryText, canaryJSON, canaryHash, canarySealed, "example.invalid", "sub-", "user-", "canaryPW",
		"violates", "constraint", "Key (", "foreign key", "restrict", "duplicate key", "connect", "password",
	}

	for _, n := range []string{"admin", "del", "reset", "wd", "ban", "newbanned", "newadmin", "tok-ban", "oauth-rot",
		"audit-reset", "usage-1", "consent-wd-ai-w"} {
		secrets = append(secrets, rid(n).String())
	}

	for _, dsn := range []string{rig.oldDSN, rig.restDSN} {
		if u, err := url.Parse(dsn); err == nil {
			secrets = append(secrets, strings.TrimPrefix(u.Path, "/"), u.Host)
		}
	}

	requireNoLeak(t, out, secrets...)
}

// The kinds the command prints are exactly the pinned table, in order.
func TestReplay_KindNamesArePinned(t *testing.T) {
	if got := replayKindNames(); !slices.Equal(got, replayKindKeys) {
		t.Errorf("kinds %v, want %v", got, replayKindKeys)
	}
}

// Test 1 (SC-001, FR-001): the dry run prints the expected count for every kind, under the pinned kind names, and
// the command writes nothing.
func TestReplay_DryRunPrintsEveryKindAndWritesNothing(t *testing.T) {
	rig := newReplayRig(t, true)
	oldBefore, newBefore := checksums(t, rig.old), checksums(t, rig.restored)

	code, out, errOut := replayCmd(t, "--since", replayTStr)
	if code != exitOK {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}

	got := printedCounts(t, out)
	for _, k := range replayKindKeys {
		want, ok := replayWant[k]
		if !ok {
			t.Fatalf("the fixture has no expected count for kind %q", k)
		}

		if g, found := got[k]; !found || g != want {
			t.Errorf("kind %s: printed %d (found %v), want %d", k, g, found, want)
		}
	}

	if len(replayWant) != len(replayKindKeys) {
		t.Errorf("the fixture expects %d kinds, the pinned table has %d", len(replayWant), len(replayKindKeys))
	}

	if m := regexp.MustCompile(`--expect (\S+)`).FindStringSubmatch(out); m == nil || m[1] != expectArg(replayWant) {
		t.Errorf("the output does not give the --expect value %q:\n%s", expectArg(replayWant), out)
	}

	requireNoValues(t, rig, out+errOut)
	requireSameChecksums(t, "OLD after a dry run", oldBefore, checksums(t, rig.old))
	requireSameChecksums(t, "NEW after a dry run", newBefore, checksums(t, rig.restored))
}

// Test 2 (FR-002): both read-only guards on both sides. The runtime parameter alone refuses a write on the pool the
// dry run opens, and the transaction option alone refuses one on a read-write pool.
func TestReplay_DryRunSidesRefuseAWrite(t *testing.T) {
	rig := newReplayRig(t, true)
	ctx := context.Background()
	insert := `INSERT INTO users (id, email, status)
		VALUES (gen_random_uuid(), gen_random_uuid() || '@example.invalid', 'active')`

	for name, apply := range map[string]bool{"dry run": false, "apply": true} {
		t.Run("OLD in "+name, func(t *testing.T) {
			sides, code := openReplaySides(ctx, apply)
			if code != exitOK {
				t.Fatalf("exit %d", code)
			}

			defer sides.close()

			_, err := sides.old.Exec(ctx, insert)
			requireReadOnlyRefusal(t, err)
		})
	}

	t.Run("NEW in dry run", func(t *testing.T) {
		sides, code := openReplaySides(ctx, false)
		if code != exitOK {
			t.Fatalf("exit %d", code)
		}

		defer sides.close()

		_, err := sides.restored.Exec(ctx, insert)
		requireReadOnlyRefusal(t, err)
	})

	t.Run("transaction option alone", func(t *testing.T) {
		pool, err := openPool(ctx, rig.restDSN, false)
		if err != nil {
			t.Fatal(err)
		}

		defer pool.Close()

		tx, err := beginSnapshot(ctx, pool, false)
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = tx.Rollback(ctx) }()

		_, err = tx.Exec(ctx, insert)
		requireReadOnlyRefusal(t, err)
	})

	t.Run("transactions alone", func(t *testing.T) {
		// pools without the connection's own guard: only the transactions refuse a write
		oldPool, err := openPool(ctx, rig.oldDSN, false)
		if err != nil {
			t.Fatal(err)
		}

		defer oldPool.Close()

		restPool, err := openPool(ctx, rig.restDSN, false)
		if err != nil {
			t.Fatal(err)
		}

		defer restPool.Close()

		sides := replaySides{old: oldPool, restored: restPool}

		for _, apply := range []bool{false, true} {
			txs, rollback, code := beginReplayTxs(ctx, sides, apply)
			if code != exitOK {
				t.Fatalf("exit %d", code)
			}

			_, err = txs.old.Exec(ctx, insert)
			requireReadOnlyRefusal(t, err)
			rollback()

			txs, rollback, _ = beginReplayTxs(ctx, sides, apply)
			_, err = txs.restored.Exec(ctx, insert)

			if apply && err != nil {
				t.Errorf("an apply's restored transaction refused a write: %v", err)
			}

			if !apply {
				requireReadOnlyRefusal(t, err)
			}

			rollback()
		}
	})

	if n := mustCount(t, rig.restored, `SELECT count(*) FROM users`); n != len(worldUsers)+1 {
		t.Errorf("%d users on NEW after the refused writes, want %d", n, len(worldUsers)+1)
	}
}

// Test 3 (SC-001, FR-003): an apply with the printed counts re-applies every kind; a second dry run reports 0 for every
// kind; OLD is untouched.
func TestReplay_ApplyReappliesEveryKind(t *testing.T) {
	rig := newReplayRig(t, true)
	oldBefore := checksums(t, rig.old)

	code, out, errOut := replayCmd(t, "--since", replayTStr, "--apply", "--expect", expectArg(replayWant))
	if code != exitOK || !strings.Contains(out, "applied") {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}

	requireNoValues(t, rig, out+errOut)
	requireSameChecksums(t, "OLD after an apply", oldBefore, checksums(t, rig.old))
	requireApplied(t, rig)

	code, out, errOut = replayCmd(t, "--since", replayTStr)
	if code != exitOK {
		t.Fatalf("second dry run: exit %d, stderr %q\n%s", code, errOut, out)
	}

	if !strings.Contains(out, "already applied") {
		t.Errorf("the second dry run does not say the replay was applied:\n%s", out)
	}

	got := printedCounts(t, out)
	for _, k := range replayKindKeys {
		if g, found := got[k]; !found || g != 0 {
			t.Errorf("second dry run, kind %s: %d (found %v), want 0", k, g, found)
		}
	}
}

// requireApplied is one group of assertions per kind on NEW after the apply.
func requireApplied(t *testing.T, rig *replayRig) {
	t.Helper()

	n := func(sql string, args ...any) int { return mustCount(t, rig.restored, sql, args...) }

	// deletions: the account and what cascades from it are gone, its tombstone is there
	if n(`SELECT count(*) FROM users WHERE id = $1`, rid("del")) != 0 ||
		n(`SELECT count(*) FROM users`) != len(worldUsers)+2 ||
		n(`SELECT count(*) FROM users WHERE id = $1`, rid("postsignup")) != 1 {
		t.Errorf("deletions: the deleted account is still on NEW, or the others changed")
	}

	if n(
		`SELECT count(*) FROM deleted_subjects WHERE cognito_sub = 'sub-del' AND deleted_at = $1`,
		at(time.Hour),
	) != 1 {
		t.Errorf("tombstones: sub-del is not on NEW with OLD's time")
	}

	// resets: the data went, the account stayed, the consent given after the reset came back
	if n(`SELECT count(*) FROM cv_contents WHERE user_id = $1`, rid("reset")) != 0 ||
		n(`SELECT count(*) FROM users WHERE id = $1`, rid("reset")) != 1 ||
		n(`SELECT count(*) FROM consents WHERE user_id = $1`, rid("reset")) != 1 {
		t.Errorf("resets: the reset account kept data, lost its row or lost its later consent")
	}

	// withdrawals: AI-run and tailoring data deleted, also for the withdraw-then-regrant person; CV statistics keeps
	// its data
	if n(`SELECT count(*) FROM cv_contents WHERE user_id = ANY($1)`, []uuid.UUID{rid("wd"), rid("regrant")}) != 0 ||
		n(`SELECT count(*) FROM tailorings WHERE user_id = $1`, rid("wd")) != 0 {
		t.Errorf("withdrawal_effects: CV content or tailorings of a withdrawn purpose are still on NEW")
	}

	if n(`SELECT count(*) FROM cv_contents WHERE user_id = ANY($1)`, []uuid.UUID{rid("stats"), rid("plain")}) != 2 {
		t.Errorf("withdrawal_effects: a person with no withdrawn data purpose lost CV content")
	}

	// consents: every record after T is copied, once
	if n(`SELECT count(*) FROM consents WHERE created_at > $1`, replayT) != 7 ||
		n(`SELECT count(*) FROM consents WHERE user_id = $1`, rid("regrant")) != 3 {
		t.Errorf("consents: the records after T are not all on NEW exactly once")
	}

	requireAppliedRecords(t, rig)
	requireAppliedProtections(t, rig)
}

func requireAppliedRecords(t *testing.T, rig *replayRig) {
	t.Helper()

	n := func(sql string, args ...any) int { return mustCount(t, rig.restored, sql, args...) }

	// ai_usage: all three rows, a user and a ranking NEW lacks cleared
	if n(`SELECT count(*) FROM ai_usage`) != 6 ||
		n(`SELECT count(*) FROM ai_usage WHERE id = $1 AND user_id = $2`, rid("usage-4"), rid("newbanned")) != 1 ||
		n(`SELECT count(*) FROM ai_usage WHERE id = $1 AND user_id IS NULL`, rid("usage-2")) != 1 ||
		n(
			`SELECT count(*) FROM ai_usage WHERE id = $1 AND user_id = $2 AND ai_ranking_id IS NULL`,
			rid("usage-3"),
			rid("wd"),
		) != 1 {
		t.Errorf("ai_usage: rows missing, or a missing user or ranking was not cleared")
	}

	// admin_audit: five copied rows and the one replay record
	for _, id := range []string{"audit-reset", "audit-refresh", "audit-ban", "audit-letin", "audit-sf"} {
		if n(`SELECT count(*) FROM admin_audit WHERE id = $1`, rid(id)) != 1 {
			t.Errorf("admin_audit: row %s is not on NEW", id)
		}
	}

	if n(
		`SELECT count(*) FROM admin_audit
		 WHERE action = 'database.restore_replay' AND actor LIKE 'cli:_%' AND target_id = $1`,
		replayTStr,
	) != 1 {
		t.Errorf("admin_audit: not exactly one replay record for T")
	}

	if n(`SELECT count(*) FROM consent_receipts WHERE kept_at > $1`, replayT) != 2 {
		t.Errorf("consent_receipts: the two receipts after T are not on NEW exactly once")
	}

	// account_rows: only the two accounts FR-014 allows, and only their listed columns
	if n(
		`SELECT count(*) FROM users WHERE id = ANY($1) AND status IN ('banned', 'active')`,
		[]uuid.UUID{
			rid("newbanned"),
			rid("newadmin"),
		},
	) != 2 || n(`SELECT count(*) FROM users WHERE id = $1`, rid("newplain")) != 0 {
		t.Errorf("account_rows: the accounts created after T are not exactly the banned one and the admin")
	}

	if n(
		`SELECT count(*) FROM users
		 WHERE id = $1 AND status = 'banned' AND banned_at = $2 AND status_before_ban = 'active'`,
		rid("newbanned"),
		at(2*time.Hour),
	) != 1 {
		t.Errorf("account_rows: the banned account did not come back banned with OLD's time")
	}
}

func requireAppliedProtections(t *testing.T, rig *replayRig) {
	t.Helper()

	n := func(sql string, args ...any) int { return mustCount(t, rig.restored, sql, args...) }

	if n(
		`SELECT count(*) FROM users WHERE id = $1 AND status = 'banned' AND status_before_ban = 'active'`,
		rid("ban"),
	) != 1 ||
		n(`SELECT count(*) FROM api_tokens WHERE user_id = $1 AND revoked_at IS NULL`, rid("ban")) != 0 {
		t.Errorf("bans: the account is not banned again with its tokens revoked")
	}

	if n(`SELECT count(*) FROM users WHERE id = $1 AND status = 'paused'`, rid("pause")) != 1 {
		t.Errorf("pauses: the person's own pause was not redone")
	}

	if n(`SELECT count(*) FROM api_tokens WHERE id = $1 AND revoked_at = $2`, rid("tok-rev"), at(3*time.Hour)) != 1 ||
		n(`SELECT count(*) FROM api_tokens WHERE id = $1 AND revoked_at = $2`, rid("oauth-rev"), at(3*time.Hour)) != 1 {
		t.Errorf("token_revocations: a token is not revoked again with OLD's time")
	}

	var oldH, oldR, newH, newR string

	q := `SELECT hash, refresh_hash FROM api_tokens WHERE id = $1`
	if err := rig.old.QueryRow(context.Background(), q, rid("oauth-rot")).Scan(&oldH, &oldR); err != nil {
		t.Fatal(err)
	}

	if err := rig.restored.QueryRow(context.Background(), q, rid("oauth-rot")).Scan(&newH, &newR); err != nil {
		t.Fatal(err)
	}

	if oldH != newH || oldR != newR || !strings.HasSuffix(newH, "rotated") {
		t.Errorf("oauth_rotations: NEW does not hold OLD's rotated hashes")
	}

	if n(
		`SELECT count(*) FROM company_overrides WHERE source = 'greenhouse' AND board = 'acme' AND NOT enabled`,
	) != 1 ||
		n(`SELECT count(*) FROM company_overrides WHERE source = 'lever'`) != 0 ||
		n(`SELECT count(*) FROM source_overrides WHERE source = 'ashby' AND NOT enabled`) != 1 {
		t.Errorf("overrides: NEW's overrides are not OLD's")
	}

	if n(`SELECT count(*) FROM admin_second_factors WHERE user_id = $1`, rid("factorreset")) != 0 ||
		n(`SELECT count(*) FROM admin_second_factors WHERE user_id = $1 AND failed_count = 3 AND locked_until = $2`,
			rid("factorlock"), at(5*time.Hour)) != 1 {
		t.Errorf("second_factors: the reset and the lockout are not on NEW")
	}

	if n(`SELECT count(*) FROM ai_grants WHERE user_id = $1`, rid("aigrant")) != 0 {
		t.Errorf("ai_grant_revocations: the revoked grant is back")
	}

	if n(`SELECT count(*) FROM users WHERE id = $1 AND status = 'active'`, rid("benign")) != 1 {
		t.Errorf("an account OLD did not change was changed")
	}
}

// Test 4: any one kind off by one refuses, with nothing written; so does a missing, unknown or repeated kind.
func TestReplay_ApplyWithWrongCountsIsRefused(t *testing.T) {
	rig := newReplayRig(t, true)
	before := checksums(t, rig.restored)

	for _, k := range replayKindKeys {
		t.Run(k, func(t *testing.T) {
			counts := map[string]int{}
			for key, v := range replayWant {
				counts[key] = v
			}

			counts[k]++

			code, out, errOut := replayCmd(t, "--since", replayTStr, "--apply", "--expect", expectArg(counts))
			if code != exitReplayExpect {
				t.Errorf("exit %d, want %d\n%s%s", code, exitReplayExpect, out, errOut)
			}

			requireNoValues(t, rig, out+errOut)
			requireSameChecksums(t, "NEW after a refused apply", before, checksums(t, rig.restored))
		})
	}
}

// Test 5 (FR-013): a second apply says "already applied" and writes nothing, even with the counts of a second dry run,
// and a replay for another T is refused with its own exit code.
func TestReplay_SecondApplyAndAnotherTAreRefused(t *testing.T) {
	rig := newReplayRig(t, true)

	if code, out, errOut := replayCmd(
		t,
		"--since",
		replayTStr,
		"--apply",
		"--expect",
		expectArg(replayWant),
	); code != exitOK {
		t.Fatalf("first apply: exit %d, stderr %q\n%s", code, errOut, out)
	}

	after := checksums(t, rig.restored)
	zero := expectArg(map[string]int{})

	for name, expect := range map[string]string{"the first counts": expectArg(replayWant), "zero counts": zero} {
		code, out, errOut := replayCmd(t, "--since", replayTStr, "--apply", "--expect", expect)
		if code != exitOK || !strings.Contains(out, "already applied") {
			t.Errorf("%s: exit %d, want 0 and 'already applied'\n%s%s", name, code, out, errOut)
		}

		requireNoValues(t, rig, out+errOut)
		requireSameChecksums(t, "NEW after a second apply with "+name, after, checksums(t, rig.restored))
	}

	if n := mustCount(
		t,
		rig.restored,
		`SELECT count(*) FROM admin_audit WHERE action = 'database.restore_replay'`,
	); n != 1 {
		t.Errorf("%d replay records, want 1", n)
	}

	for _, other := range []string{"2026-01-10T11:00:00Z", "2026-01-10T13:00:00Z"} {
		code, out, errOut := replayCmd(t, "--since", other, "--apply", "--expect", zero)
		if code == exitOK {
			t.Errorf("a replay for %s after one for T: exit 0\n%s%s", other, out, errOut)
		}

		requireSameChecksums(t, "NEW after a replay for "+other, after, checksums(t, rig.restored))
	}

	code, _, _ := replayCmd(t, "--since", "2026-01-10T11:00:00Z")
	if code != exitReplayOtherT {
		t.Errorf("a dry run for an earlier T after an apply: exit %d, want %d", code, exitReplayOtherT)
	}
}

// Test 6: every guard refuses with its own exit code and writes nothing, whatever mode is asked.
func TestReplay_GuardsRefuse(t *testing.T) {
	zero := expectArg(map[string]int{})

	cases := []struct {
		name  string
		setup func(t *testing.T, rig *replayRig)
		since string
		want  int
	}{
		{"empty OLD", func(t *testing.T, rig *replayRig) {
			resetEmpty(t, rig.old)
		}, replayTStr, exitReplayLineage},
		{"OLD is a copy of NEW at T", func(t *testing.T, rig *replayRig) {
			resetEmpty(t, rig.old)
			seedWorld(t, rig.old)
		}, replayTStr, exitReplayNotBackup},
		{"OLD and NEW swapped", func(t *testing.T, rig *replayRig) {
			setAddresses(t, rig.restDSN, rig.oldDSN)
		}, replayTStr, exitReplayLineage}, // the accounts and consents the backup lost show first
		{"OLD and NEW swapped, nothing lost on the backup", func(t *testing.T, rig *replayRig) {
			// make the restored side hold no row the backup lacks, so only the audit direction can tell them apart
			mustExec(t, rig.restored, `DELETE FROM users WHERE id = $1`, rid("del"))
			mustExec(t, rig.restored, `DELETE FROM consents WHERE id = $1`, rid("consent-reset"))
			setAddresses(t, rig.restDSN, rig.oldDSN)
		}, replayTStr, exitReplaySwapped},
		{"T 20 minutes late, quiet gap", func(t *testing.T, rig *replayRig) {
			// a withdrawal and the delete it caused, between the real T and the late one, with no audit row in the gap
			seedConsent(t, rig.old, "consent-gap", "plain", "ai_run", false, at(10*time.Minute))
			mustExec(t, rig.old, `DELETE FROM cv_contents WHERE user_id = $1`, rid("plain"))
		}, "2026-01-10T12:20:00Z", exitReplayLineage},
		{"only the AI usage records differ", func(t *testing.T, rig *replayRig) {
			mustExec(t, rig.old, `DELETE FROM ai_usage WHERE id = $1`, rid("usage-pre-1"))
		}, replayTStr, exitReplayLineage},
		{"T an hour too early", nil, "2026-01-10T11:00:00Z", exitReplayWrongT},
		{"T an hour too late", nil, "2026-01-10T13:00:00Z", exitReplayLineage},
		{"schema versions differ", func(t *testing.T, rig *replayRig) {
			migrateDown(t, rig.restDSN)
		}, replayTStr, exitSchemaDiffers},
		{"both not the newest migration", func(t *testing.T, rig *replayRig) {
			migrateDown(t, rig.restDSN)
			migrateDown(t, rig.oldDSN)
		}, replayTStr, exitSchemaDiffers},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rig := newReplayRig(t, true)
			if tc.setup != nil {
				tc.setup(t, rig)
			}

			oldBefore, newBefore := checksums(t, rig.old), checksums(t, rig.restored)

			for _, args := range [][]string{
				{"--since", tc.since},
				{"--since", tc.since, "--apply", "--expect", zero},
			} {
				code, out, errOut := replayCmd(t, args...)
				if code != tc.want {
					t.Errorf("%v: exit %d, want %d\n%s%s", args, code, tc.want, out, errOut)
				}

				requireNoValues(t, rig, out+errOut)
			}

			requireSameChecksums(t, "OLD after a refusal", oldBefore, checksums(t, rig.old))
			requireSameChecksums(t, "NEW after a refusal", newBefore, checksums(t, rig.restored))
		})
	}
}

// resetEmpty drops the schema of a test database and migrates it again: a database with no rows.
func resetEmpty(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	tables := []string{"admin_audit", "ai_usage", "users", "consents", "consent_receipts", "deleted_subjects"}
	for _, table := range append(tables, "company_overrides", "oauth_clients") {
		mustExec(t, pool, "TRUNCATE "+table+" CASCADE")
	}
}

// Test 6 (continued, FR-004): a restored database that is not paused refuses an apply, but the dry run still prints
// the counts and says what the apply would do.
func TestReplay_NotPausedRefusesOnlyTheApply(t *testing.T) {
	rig := newReplayRig(t, false)
	before := checksums(t, rig.restored)

	code, out, errOut := replayCmd(t, "--since", replayTStr, "--apply", "--expect", expectArg(replayWant))
	if code != exitReplayNotPaused {
		t.Errorf("apply: exit %d, want %d\n%s%s", code, exitReplayNotPaused, out, errOut)
	}

	requireSameChecksums(t, "NEW after a refused apply", before, checksums(t, rig.restored))

	code, out, errOut = replayCmd(t, "--since", replayTStr)
	if code != exitOK || !strings.Contains(out, "would be refused") {
		t.Errorf("dry run: exit %d, want 0 and a note that the apply would be refused\n%s%s", code, out, errOut)
	}

	if got := printedCounts(t, out); got["deletions"] != 1 || got["bans"] != 1 {
		t.Errorf("the dry run does not print the counts: %v", got)
	}
}

// Test 6 (continued): a pooled address and bad flags are usage errors that write nothing.
func TestReplay_UsageErrors(t *testing.T) {
	rig := newReplayRig(t, true)
	before := checksums(t, rig.restored)
	full := expectArg(replayWant)

	for name, args := range map[string][]string{
		"no since":             {},
		"bad since":            {"--since", "yesterday"},
		"unknown flag":         {"--since", replayTStr, "--nope"},
		"extra argument":       {"--since", replayTStr, "extra"},
		"apply without expect": {"--since", replayTStr, "--apply"},
		"expect without apply": {"--since", replayTStr, "--expect", full},
		"missing kind":         {"--since", replayTStr, "--apply", "--expect", "deletions=1"},
		"unknown kind":         {"--since", replayTStr, "--apply", "--expect", full + ",nope=1"},
		"repeated kind":        {"--since", replayTStr, "--apply", "--expect", full + ",deletions=1"},
		"negative count":       {"--since", replayTStr, "--apply", "--expect", withDeletions(full, "-1")},
		"not a number":         {"--since", replayTStr, "--apply", "--expect", withDeletions(full, "x")},
	} {
		t.Run(name, func(t *testing.T) {
			if code, out, errOut := replayCmd(t, args...); code != exitUsageError {
				t.Errorf("exit %d, want 64\n%s%s", code, out, errOut)
			}
		})
	}

	t.Run("pooled address", func(t *testing.T) {
		//nolint:gosec // a canary password in a fake address, not a credential
		const pooled = "postgres://u:pooledPW123@ep-cool-name-123456-pooler.us-east-2.aws.example.invalid/db"

		setAddresses(t, pooled, rig.restDSN)

		code, out, errOut := replayCmd(t, "--since", replayTStr)
		if code != exitUsageError || !strings.Contains(errOut, "RESTORE_CURRENT_DATABASE_URL") {
			t.Errorf("exit %d, stderr %q; want 64 naming the variable", code, errOut)
		}

		requireNoLeak(t, out+errOut, "pooledPW123", "ep-cool-name", "us-east-2")
	})

	requireSameChecksums(t, "NEW after usage errors", before, checksums(t, rig.restored))
}

// Test 7 (edge): a row dated inside T minus the margin that exists only on OLD (its transaction began before T and
// committed after it) is copied; one dated the same on both is not.
func TestReplay_ARowInsideTheMarginOnOnlyOldIsCopied(t *testing.T) {
	rig := newReplayRig(t, true)
	seedConsent(t, rig.old, "consent-edge", "plain", "ai_run", true, at(-time.Minute))

	code, out, errOut := replayCmd(t, "--since", replayTStr)
	if code != exitOK {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}

	if got := printedCounts(t, out)["consents"]; got != replayWant["consents"]+1 {
		t.Errorf("consents %d, want %d (the edge row on top, the benign row dated T-30m on both not counted)", got,
			replayWant["consents"]+1)
	}

	// the apply copies it, and only once
	counts := map[string]int{}
	for k, v := range replayWant {
		counts[k] = v
	}

	counts["consents"]++

	if code, out, errOut = replayCmd(
		t,
		"--since",
		replayTStr,
		"--apply",
		"--expect",
		expectArg(counts),
	); code != exitOK {
		t.Fatalf("apply: exit %d, stderr %q\n%s", code, errOut, out)
	}

	if n := mustCount(t, rig.restored, `SELECT count(*) FROM consents WHERE id = $1`, rid("consent-edge")); n != 1 {
		t.Errorf("the edge row is on NEW %d times, want 1", n)
	}
}

// Test 8 (NFR-002): a constraint error during the apply (an account to delete that an audit row names, which the schema
// refuses to delete) rolls everything back and prints the step, the SQLSTATE and no value, no driver text.
func TestReplay_AConstraintErrorRollsBackAndPrintsNoValue(t *testing.T) {
	rig := newReplayRig(t, true)

	// an account only NEW has, named by an audit row only NEW has (dated now, as a post-promotion write is)
	mustExec(t, rig.restored, `INSERT INTO users (id, cognito_sub, email, status, created_at)
		VALUES ($1, 'sub-ghost', 'ghost@example.invalid', 'active', $2)`, rid("ghost"), at(-time.Hour))
	mustExec(t, rig.restored, `INSERT INTO admin_audit (id, admin_user_id, actor, action, target_type, reason)
		VALUES ($1, $2, 'cli:x', 'user.ban', 'user', 'r')`, rid("audit-ghost"), rid("ghost"))

	before := checksums(t, rig.restored)

	counts := map[string]int{}
	for k, v := range replayWant {
		counts[k] = v
	}

	counts["deletions"] = 2

	code, out, errOut := replayCmd(t, "--since", replayTStr, "--apply", "--expect", expectArg(counts))
	if code != exitFailed {
		t.Fatalf("exit %d, want %d\n%s%s", code, exitFailed, out, errOut)
	}

	if !regexp.MustCompile(`SQLSTATE 23\d{3}`).MatchString(errOut) {
		t.Errorf("stderr has no SQLSTATE:\n%s", errOut)
	}

	requireNoValues(t, rig, out+errOut)
	requireNoLeak(t, out+errOut, rid("ghost").String(), "ghost@example.invalid", "sub-ghost")
	requireSameChecksums(t, "NEW after a failed apply", before, checksums(t, rig.restored))
}

// Every table with a foreign key to users is decided: replayed (and how) or not replayed (and why). A new table fails
// here until someone decides (FR-016).
func TestReplay_EveryTableKeyedToUsersIsDecided(t *testing.T) {
	pool := freshDatabase(t)

	rows, err := pool.Query(context.Background(), `SELECT DISTINCT c.conrelid::regclass::text FROM pg_constraint c
		WHERE c.contype = 'f' AND c.confrelid = 'users'::regclass AND c.conrelid <> 'users'::regclass`)
	if err != nil {
		t.Fatal(err)
	}

	defer rows.Close()

	seen := map[string]bool{}

	for rows.Next() {
		var table string
		if err = rows.Scan(&table); err != nil {
			t.Fatal(err)
		}

		seen[table] = true

		if _, ok := replayTables[table]; !ok {
			t.Errorf(
				"table %s has a foreign key to users but is not classified in replayTables: add it as replayed (and "+
					"the step that redoes it) or as not replayed (and why)",
				table,
			)
		}
	}

	for table, why := range replayTables {
		if !seen[table] {
			t.Errorf("replayTables lists %s, which has no foreign key to users", table)
		}

		if !strings.HasPrefix(why, "replayed: ") && !strings.HasPrefix(why, "not replayed: ") {
			t.Errorf("replayTables[%s] = %q: say 'replayed: <step>' or 'not replayed: <reason>'", table, why)
		}
	}
}

// Every consent purpose the schema allows maps to a withdrawal effect: a function that deletes the purpose's stored
// data, or nil when the purpose stores none (FR-009, FR-016).
func TestReplay_EveryConsentPurposeHasAWithdrawalEffect(t *testing.T) {
	pool := freshDatabase(t)

	var def string

	err := pool.QueryRow(context.Background(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint
		WHERE conrelid = 'consents'::regclass AND contype = 'c'
		  AND pg_get_constraintdef(oid) LIKE '%purpose%'`).Scan(&def)
	if err != nil {
		t.Fatal(err)
	}

	purposes := regexp.MustCompile(`'([a-z_]+)'::text`).FindAllStringSubmatch(def, -1)
	if len(purposes) == 0 {
		t.Fatalf("no purposes found in %q", def)
	}

	for _, m := range purposes {
		if _, ok := withdrawalEffects[m[1]]; !ok {
			t.Errorf(
				"consent purpose %s has no entry in withdrawalEffects: add the statement that deletes its data, "+
					"or nil "+
					"with the reason it stores none",
				m[1],
			)
		}
	}

	for purpose := range withdrawalEffects {
		if !strings.Contains(def, "'"+purpose+"'") {
			t.Errorf("withdrawalEffects has %s, which the schema does not allow", purpose)
		}
	}
}

// Re-reading the one error path: a database error is never the thing printed. A read failure (an address that cannot be
// reached) names the variable and prints nothing of the address.
func TestReplay_AnUnreachableDatabasePrintsOnlyTheVariable(t *testing.T) {
	rig := newReplayRig(t, true)

	setAddresses(t, unreachableAddress, rig.restDSN)

	code, out, errOut := replayCmd(t, "--since", replayTStr)
	if code != exitFailed || !strings.Contains(errOut, "RESTORE_CURRENT_DATABASE_URL") {
		t.Errorf("exit %d, stderr %q; want 1 naming the variable", code, errOut)
	}

	requireNoLeak(t, out+errOut, "canaryPW123", "127.0.0.1:1", "canarydb", "refused")
}

// NFR-001 (analysis C1): one timed apply over about a thousand changes after T. The time is logged; the limit is the
// spec's 60 seconds.
func TestReplay_ApplyOverAThousandChangesIsTimed(t *testing.T) {
	rig := newReplayRig(t, true)

	mustExec(t, rig.old, `INSERT INTO consents (id, user_id, purpose, granted, text_version, created_at)
		SELECT gen_random_uuid(), $1, 'cv_statistics', n % 2 = 0, 'v1', $2::timestamptz + n * interval '1 second'
		FROM generate_series(1, 400) n`, rid("benign"), at(7*time.Hour))
	mustExec(t, rig.old, `INSERT INTO ai_usage (id, user_id, purpose, model, created_at)
		SELECT gen_random_uuid(), $1, 'cv_read', 'm', $2::timestamptz + n * interval '1 second'
		FROM generate_series(1, 300) n`, rid("benign"), at(8*time.Hour))
	mustExec(t, rig.old, `INSERT INTO admin_audit (id, actor, action, target_type, reason, created_at)
		SELECT gen_random_uuid(), 'cli:x', 'user.letin', 'user', 'r', $1::timestamptz + n * interval '1 second'
		FROM generate_series(1, 300) n`, at(9*time.Hour))

	code, out, errOut := replayCmd(t, "--since", replayTStr)
	if code != exitOK {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}

	counts := printedCounts(t, out)
	if counts["consents"] != 407 || counts["ai_usage"] != 304 || counts["admin_audit"] != 305 {
		t.Fatalf("counts %v do not show the thousand extra changes", counts)
	}

	start := time.Now()

	code, out, errOut = replayCmd(t, "--since", replayTStr, "--apply", "--expect", expectArg(counts))
	elapsed := time.Since(start)

	if code != exitOK {
		t.Fatalf("apply: exit %d, stderr %q\n%s", code, errOut, out)
	}

	t.Logf("apply over %d changes took %s", counts["consents"]+counts["ai_usage"]+counts["admin_audit"], elapsed)

	if elapsed > time.Minute {
		t.Errorf("the apply took %s, the limit is 1m", elapsed)
	}
}

// Reviewer finding 2: a person who withdrew AI-run consent after T and consented again later still has the CV content
// from before the withdrawal deleted: any withdrawal after T counts, not only the latest consent row.
func TestReplay_WithdrawThenRegrantStillDeletesTheCV(t *testing.T) {
	rig := newReplayRig(t, true)

	if n := mustCount(t, rig.restored, `SELECT count(*) FROM cv_contents WHERE user_id = $1`, rid("regrant")); n != 1 {
		t.Fatalf("the fixture's restored side has %d CV rows for the account, want 1", n)
	}

	code, out, errOut := replayCmd(t, "--since", replayTStr, "--apply", "--expect", expectArg(replayWant))
	if code != exitOK {
		t.Fatalf("exit %d, stderr %q\n%s", code, errOut, out)
	}

	if n := mustCount(t, rig.restored, `SELECT count(*) FROM cv_contents WHERE user_id = $1`, rid("regrant")); n != 0 {
		t.Errorf("the CV content of a person who withdrew and consented again is still there (%d rows)", n)
	}
}

// dryCounts runs the dry run and returns the counts it printed.
func dryCounts(t *testing.T) map[string]int {
	t.Helper()

	code, out, errOut := replayCmd(t, "--since", replayTStr)
	if code != exitOK {
		t.Fatalf("dry run: exit %d, stderr %q\n%s", code, errOut, out)
	}

	return printedCounts(t, out)
}

// applyPrinted applies with the counts a dry run just printed.
func applyPrinted(t *testing.T) {
	t.Helper()

	counts := dryCounts(t)

	if code, out, errOut := replayCmd(
		t,
		"--since",
		replayTStr,
		"--apply",
		"--expect",
		expectArg(counts),
	); code != exitOK {
		t.Fatalf("apply: exit %d, stderr %q\n%s", code, errOut, out)
	}
}

// Review round 1, item 1(b): bans and token revocations are decided by state (banned on OLD and not on NEW, revoked on
// OLD and live on NEW), never by their time. A ban or revocation dated long before T that only OLD has is redone.
func TestReplay_StateNotTimeDecidesBansAndRevocations(t *testing.T) {
	rig := newReplayRig(t, true)

	for _, pool := range []*pgxpool.Pool{rig.old, rig.restored} {
		mustExec(t, pool, `INSERT INTO api_tokens (id, user_id, name, hash, created_at) VALUES ($1, $2, 'n', $3, $4)`,
			rid("tok-early"), rid("tok"), canaryHash+"early", at(-3*time.Hour))
	}

	mustExec(
		t,
		rig.old,
		`UPDATE users SET status = 'banned', status_before_ban = 'active', banned_at = $2 WHERE id = $1`,
		rid("benign"),
		at(-time.Hour),
	)
	mustExec(t, rig.old, `UPDATE api_tokens SET revoked_at = $2 WHERE id = $1`, rid("tok-early"), at(-time.Hour))

	counts := dryCounts(t)
	if counts["bans"] != replayWant["bans"]+1 || counts["token_revocations"] != replayWant["token_revocations"]+1 {
		t.Fatalf("bans %d, revocations %d; want one more of each than %d and %d", counts["bans"],
			counts["token_revocations"], replayWant["bans"], replayWant["token_revocations"])
	}

	applyPrinted(t)

	if mustCount(
		t,
		rig.restored,
		`SELECT count(*) FROM users WHERE id = $1 AND status = 'banned'`,
		rid("benign"),
	) != 1 ||
		mustCount(t, rig.restored, `SELECT count(*) FROM api_tokens WHERE id = $1 AND revoked_at = $2`,
			rid("tok-early"), at(-time.Hour)) != 1 {
		t.Errorf("an early ban or revocation that only OLD has was not redone")
	}
}

// factorState is the three values of a second factor that an admin's sign-ins move.
func factorState(
	t *testing.T,
	pool *pgxpool.Pool,
) (secret string, lastStep int64, failed int, locked *time.Time) {
	t.Helper()

	err := pool.QueryRow(context.Background(),
		`SELECT convert_from(secret_sealed, 'UTF8'), last_step, failed_count, locked_until
		 FROM admin_second_factors WHERE user_id = $1`, rid("factorlock")).Scan(&secret, &lastStep, &failed, &locked)
	if err != nil {
		t.Fatal(err)
	}

	return secret, lastStep, failed, locked
}

// Review round 1, item 2: with the same secret, a higher last_step, failed count or lock on the restored side (an admin
// signed in after the restore) is kept; the backup's lower value never rewinds it. A second dry run still prints 0.
func TestReplay_SecondFactorKeepsTheHigherValuesOfNEW(t *testing.T) {
	t.Run("last_step higher on NEW", func(t *testing.T) {
		rig := newReplayRig(t, true)
		mustExec(
			t,
			rig.restored,
			`UPDATE admin_second_factors SET last_step = 99 WHERE user_id = $1`,
			rid("factorlock"),
		)
		applyPrinted(t)

		_, step, failed, locked := factorState(t, rig.restored)
		if step != 99 || failed != 3 || locked == nil || !locked.Equal(at(5*time.Hour)) {
			t.Errorf(
				"last_step %d failed %d locked %v; want 99 kept, and the backup's lockout (3, T+5h)",
				step,
				failed,
				locked,
			)
		}

		if got := dryCounts(t)["second_factors"]; got != 0 {
			t.Errorf("second dry run prints %d second-factor changes, want 0", got)
		}
	})

	t.Run("failed count and lock higher on NEW", func(t *testing.T) {
		rig := newReplayRig(t, true)
		mustExec(t, rig.restored, `UPDATE admin_second_factors SET last_step = 8, failed_count = 5, locked_until = $2
			WHERE user_id = $1`, rid("factorlock"), at(9*time.Hour))

		if got := dryCounts(t)["second_factors"]; got != replayWant["second_factors"]-1 {
			t.Errorf("second_factors %d, want %d: a row at least as advanced as OLD's is not a change", got,
				replayWant["second_factors"]-1)
		}

		applyPrinted(t)

		_, step, failed, locked := factorState(t, rig.restored)
		if step != 8 || failed != 5 || locked == nil || !locked.Equal(at(9*time.Hour)) {
			t.Errorf("last_step %d failed %d locked %v; want NEW's 8, 5 and T+9h kept", step, failed, locked)
		}
	})

	t.Run("a lower step but a higher failed count and lock on NEW", func(t *testing.T) {
		rig := newReplayRig(t, true)
		mustExec(t, rig.restored, `UPDATE admin_second_factors SET last_step = 5, failed_count = 5, locked_until = $2
			WHERE user_id = $1`, rid("factorlock"), at(9*time.Hour))
		applyPrinted(t)

		_, step, failed, locked := factorState(t, rig.restored)
		if step != 7 || failed != 5 || locked == nil || !locked.Equal(at(9*time.Hour)) {
			t.Errorf(
				"last_step %d failed %d locked %v; want OLD's 7 and NEW's 5 and T+9h (each the greater)",
				step,
				failed,
				locked,
			)
		}

		if got := dryCounts(t)["second_factors"]; got != 0 {
			t.Errorf("second dry run prints %d second-factor changes, want 0", got)
		}
	})

	t.Run("another secret on OLD wins whole", func(t *testing.T) {
		rig := newReplayRig(t, true)
		mustExec(t, rig.old, `UPDATE admin_second_factors SET secret_sealed = $2 WHERE user_id = $1`,
			rid("factorlock"), []byte("re-enrolled"))
		mustExec(
			t,
			rig.restored,
			`UPDATE admin_second_factors SET last_step = 99 WHERE user_id = $1`,
			rid("factorlock"),
		)
		applyPrinted(t)

		sealed, step, failed, _ := factorState(t, rig.restored)
		if sealed != "re-enrolled" || step != 7 || failed != 3 {
			t.Errorf(
				"secret %q last_step %d failed %d; want OLD's row whole (re-enrolled, 7, 3)",
				sealed,
				step,
				failed,
			)
		}

		if got := dryCounts(t)["second_factors"]; got != 0 {
			t.Errorf("second dry run prints %d second-factor changes, want 0", got)
		}
	})
}

// Review round 1, item 4: an apply holds the account-creation lock from before its snapshot until its end, and every
// way out releases it; a dry run takes none.
func TestReplay_ApplyHoldsTheCreationLockAndReleasesIt(t *testing.T) {
	rig := newReplayRig(t, true)
	ctx := context.Background()

	free := func() bool {
		conn, err := rig.restored.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}

		defer conn.Release()

		var got bool
		if err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, auth.CreateLockKey).Scan(&got); err != nil {
			t.Fatal(err)
		}

		if got {
			_, _ = conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, auth.CreateLockKey)
		}

		return got
	}

	oldPool, err := openPool(ctx, rig.oldDSN, true)
	if err != nil {
		t.Fatal(err)
	}

	defer oldPool.Close()

	restPool, err := openPool(ctx, rig.restDSN, false)
	if err != nil {
		t.Fatal(err)
	}

	defer restPool.Close()

	sides := replaySides{old: oldPool, restored: restPool}

	_, rollback, code := beginReplayTxs(ctx, sides, false)
	if code != exitOK || !free() {
		t.Errorf("a dry run's transactions (exit %d) hold the creation lock", code)
	}

	rollback()

	_, rollback, code = beginReplayTxs(ctx, sides, true)
	if code != exitOK || free() {
		t.Errorf("an apply's transactions (exit %d) do not hold the creation lock", code)
	}

	rollback()

	if !free() {
		t.Fatalf("the creation lock is still held after the transactions ended") // a later apply would wait on it
	}

	// the commands: a refused apply, a failed apply and a finished one all end with the lock free
	zero := expectArg(map[string]int{})
	if code, _, _ := replayCmd(
		t,
		"--since",
		replayTStr,
		"--apply",
		"--expect",
		zero,
	); code != exitReplayExpect ||
		!free() {
		t.Errorf("after a refused apply (exit %d) the lock is held", code)
	}

	applyPrinted(t)

	if !free() {
		t.Errorf("after a finished apply the lock is held")
	}
}
