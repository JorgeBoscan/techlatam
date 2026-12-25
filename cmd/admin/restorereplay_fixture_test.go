package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/account"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	replayTStr   = "2026-01-10T12:00:00Z"
	canaryHash   = "canary-hash-value-3318"
	canarySealed = "canary-sealed-value-9042"
)

var (
	replayNS = uuid.MustParse("6ba7b810-9dad-11d1-80b4-00c04fd430c8")
	replayT  = time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)

	// worldUsers exist at T on both sides. del is deleted after T; reset is reset; wd withdraws AI-run and tailoring;
	// regrant withdraws AI-run and consents again; stats withdraws CV statistics; plain only grants; ban is banned;
	// pause pauses itself; tok has a revoked token; oauth has a rotated and a revoked connection; factorreset and
	// factorlock are admins whose second factor is reset and locked; aigrant has its AI grant revoked.
	worldUsers = []string{
		"admin", "benign", "del", "reset", "wd", "regrant", "stats", "plain", "ban", "pause", "tok", "oauth",
		"factorreset", "factorlock", "aigrant",
	}
)

// replayWant is what the dry run must print for the fixture, one count per kind (keys in replayKindKeys).
var replayWant = map[string]int{
	"deletions": 1, "resets": 1, "account_rows": 2, "consents": 7, "ai_usage": 4, "admin_audit": 5,
	"consent_receipts": 2, "tombstones": 1, "withdrawal_effects": 3, "bans": 1, "pauses": 1, "token_revocations": 3,
	"oauth_rotations": 1, "overrides": 3, "second_factors": 2, "ai_grant_revocations": 1,
}

// replayRig is two migrated databases: old (the backup branch, with the writes after T) and restored (the world at T,
// paused). twoDatabases points the two address variables at them.
type replayRig struct {
	old, restored   *pgxpool.Pool
	oldDSN, restDSN string
}

// rid is the id of a named row.
func rid(name string) uuid.UUID { return uuid.NewSHA1(replayNS, []byte(name)) }

func pgid(name string) pgtype.UUID { return pgtype.UUID{Bytes: rid(name), Valid: true} }

// at is T plus d.
func at(d time.Duration) time.Time { return replayT.Add(d) }

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()

	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("seed: %v\n%s", err, sql)
	}
}

func mustCount(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()

	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v\n%s", err, sql)
	}

	return n
}

func userEmail(name string) string {
	if name == "del" {
		return canaryEmail
	}

	return name + "@example.invalid"
}

// seedWorld writes the state at T. The same call on both databases makes them identical.
func seedWorld(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	for _, name := range worldUsers {
		mustExec(t, pool, `INSERT INTO users (id, cognito_sub, email, status, created_at, cognito_username)
			VALUES ($1, $2, $3, 'active', $4, $5)`,
			rid(name), "sub-"+name, userEmail(name), at(-24*time.Hour), "user-"+name)
	}

	seedWorldRecords(t, pool)
	seedWorldPerUser(t, pool)
}

// seedWorldRecords is the append-only and shared state at T.
func seedWorldRecords(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	mustExec(
		t,
		pool,
		`INSERT INTO admin_audit (id, admin_user_id, actor, action, target_type, reason, details_json, created_at)
		VALUES ($1, $3, 'cli:setup', 'settings.load', 'settings_set', 'r', $4::jsonb, $5),
		       ($2, $3, 'cli:setup', 'user.ban', 'user', 'r', NULL, $6)`,
		rid(
			"audit-pre-1",
		),
		rid("audit-pre-2"),
		rid("admin"),
		`{"k":"`+canaryJSON+`"}`,
		at(-3*time.Hour),
		at(-2*time.Hour),
	)
	mustExec(t, pool, `INSERT INTO ai_usage (id, user_id, purpose, model, created_at) VALUES
		($1, $3, 'cv_read', 'm', $4), ($2, $3, 'cv_read', 'm', $5)`,
		rid("usage-pre-1"), rid("usage-pre-2"), rid("wd"), at(-4*time.Hour), at(-3*time.Hour))
	mustExec(t, pool, `INSERT INTO consent_receipts
		(subject_key, key_fingerprint, purpose, text_version, granted, consented_at, kept_at)
		VALUES ('\x0a0b', 'fp', 'ai_run', 'v1', true, $1, $1)`, at(-time.Hour))
	mustExec(t, pool, `INSERT INTO company_overrides (source, board, name, enabled, updated_by)
		VALUES ('lever', 'old', 'Old Co', false, $1)`, rid("admin"))
	mustExec(t, pool, `INSERT INTO oauth_clients (id, name, redirect_uris)
		VALUES ('c1', 'client', ARRAY['https://example.invalid/cb'])`)
}

// seedWorldPerUser is each account's own rows at T.
func seedWorldPerUser(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	for _, c := range []struct {
		id, user, purpose string
		at                time.Duration
	}{
		{"consent-wd-ai", "wd", "ai_run", -2 * time.Hour}, {"consent-wd-tail", "wd", "tailoring", -2 * time.Hour},
		{"consent-regrant", "regrant", "ai_run", -2 * time.Hour}, {"consent-reset", "reset", "ai_run", -2 * time.Hour},
		{"consent-stats", "stats", "cv_statistics", -2 * time.Hour},
		{"consent-benign", "benign", "ai_run", -30 * time.Minute},
	} {
		mustExec(t, pool, `INSERT INTO consents (id, user_id, purpose, granted, text_version, created_at)
			VALUES ($1, $2, $3, true, 'v1', $4)`, rid(c.id), rid(c.user), c.purpose, at(c.at))
	}

	for _, name := range []string{"wd", "regrant", "reset", "stats", "plain"} {
		mustExec(t, pool, `INSERT INTO cv_contents (user_id, content_json, schema_version)
			VALUES ($1, $2::jsonb, 'cv_content.v1')`, rid(name), `{"skills":["`+canaryText+`"]}`)
	}

	mustExec(t, pool, `INSERT INTO added_jobs (id, user_id, url) VALUES ($1, $2, 'https://example.invalid/job')`,
		rid("added-wd"), rid("wd"))
	mustExec(t, pool, `INSERT INTO tailorings (id, user_id, added_job_id, content_hash) VALUES ($1, $2, $3, 'h')`,
		rid("tailoring-wd"), rid("wd"), rid("added-wd"))

	for _, tok := range []struct{ id, user string }{{"tok-ban", "ban"}, {"tok-rev", "tok"}} {
		mustExec(t, pool, `INSERT INTO api_tokens (id, user_id, name, hash, created_at) VALUES ($1, $2, 'n', $3, $4)`,
			rid(tok.id), rid(tok.user), canaryHash+tok.id, at(-time.Hour))
	}

	for _, tok := range []string{"oauth-rot", "oauth-rev"} {
		mustExec(t, pool, `INSERT INTO api_tokens
			(id, user_id, name, hash, created_at, client_id, scope, expires_at, refresh_hash, refresh_expires_at)
			VALUES ($1, $2, 'n', $3, $4, 'c1', 'mcp', '2030-01-01', $5, '2030-01-01')`,
			rid(tok), rid("oauth"), canaryHash+tok, at(-time.Hour), canaryHash+"refresh-"+tok)
	}

	for _, u := range []string{"factorreset", "factorlock"} {
		mustExec(t, pool, `INSERT INTO admin_second_factors (user_id, secret_sealed, confirmed_at, last_step)
			VALUES ($1, $2, $3, 7)`, rid(u), []byte(canarySealed+u), at(-time.Hour))
	}

	mustExec(t, pool, `INSERT INTO ai_grants (user_id, granted_at) VALUES ($1, $2)`, rid("aigrant"), at(-time.Hour))
}

// seedAfterT writes, on OLD only, what the product did after T, with the product's own statements where there are
// some. The expected counts of each kind are in replayWant.
func seedAfterT(t *testing.T, old *pgxpool.Pool) {
	t.Helper()

	ctx := context.Background()
	q := store.New(old)

	must := func(err error) {
		t.Helper()

		if err != nil {
			t.Fatalf("seed after T: %v", err)
		}
	}

	seedAfterTAccounts(t, old)

	// a deletion (internal/account/delete.go): the account, then its tombstone
	_, err := q.DeleteUser(ctx, pgid("del"))
	must(err)
	must(q.InsertDeletedSubject(ctx, "sub-del"))
	mustExec(t, old, `UPDATE deleted_subjects SET deleted_at = $1`, at(time.Hour))

	// a reset (internal/account/reset.go): the data goes, an audit row stays, the person consents again
	must(account.ResetData(ctx, q, pgid("reset")))
	seedAudit(t, old, "audit-reset", "admin", "user.reset", rid("reset").String(), at(2*time.Hour))
	seedConsent(t, old, "consent-reset-2", "reset", "ai_run", true, at(2*time.Hour+10*time.Minute))

	// withdrawals (rank/consent.go, tailor/state.go, cvstats/consent.go): the record, then the product's delete
	seedConsent(t, old, "consent-wd-ai-w", "wd", "ai_run", false, at(3*time.Hour))
	seedConsent(t, old, "consent-wd-tail-w", "wd", "tailoring", false, at(3*time.Hour))
	seedConsent(t, old, "consent-regrant-w", "regrant", "ai_run", false, at(3*time.Hour))
	seedConsent(t, old, "consent-regrant-g", "regrant", "ai_run", true, at(4*time.Hour))
	seedConsent(t, old, "consent-stats-w", "stats", "cv_statistics", false, at(3*time.Hour))
	seedConsent(t, old, "consent-plain-g", "plain", "ai_run", true, at(3*time.Hour))
	// an account created after T is not on NEW (and not brought back): its consent is not copied
	seedConsent(t, old, "consent-newplain", "newplain", "ai_run", true, at(2*time.Hour))
	must(q.DeleteCVContents(ctx, pgid("wd")))
	must(q.DeleteTailorings(ctx, pgid("wd")))
	must(q.DeleteCVContents(ctx, pgid("regrant")))

	seedAfterTRecords(t, old)
	seedAfterTProtections(t, old)
}

// seedAfterTAccounts is three accounts created after T: one banned, one that is an admin on an audit row, one plain.
func seedAfterTAccounts(t *testing.T, old *pgxpool.Pool) {
	t.Helper()

	for _, name := range []string{"newbanned", "newadmin", "newplain"} {
		mustExec(t, old, `INSERT INTO users (id, cognito_sub, email, status, created_at, cognito_username)
			VALUES ($1, $2, $3, 'active', $4, $5)`,
			rid(name), "sub-"+name, userEmail(name), at(time.Hour), "user-"+name)
	}

	mustExec(t, old, `UPDATE users SET status = 'banned', status_before_ban = 'active', banned_at = $2 WHERE id = $1`,
		rid("newbanned"), at(2*time.Hour))
}

func seedConsent(t *testing.T, pool *pgxpool.Pool, id, user, purpose string, granted bool, when time.Time) {
	t.Helper()

	mustExec(t, pool, `INSERT INTO consents (id, user_id, purpose, granted, text_version, created_at)
		VALUES ($1, $2, $3, $4, 'v1', $5)`, rid(id), rid(user), purpose, granted, when)
}

// seedAudit writes one audit row by an admin (named), or by the command line when admin is empty.
func seedAudit(t *testing.T, pool *pgxpool.Pool, id, admin, action, target string, when time.Time) {
	t.Helper()

	var adminID any
	if admin != "" {
		adminID = rid(admin)
	}

	mustExec(
		t,
		pool,
		`INSERT INTO admin_audit (id, admin_user_id, actor, action, target_type, target_id, reason, created_at)
		VALUES ($1, $2, 'cli:x', $3, 'user', $4, 'r', $5)`,
		rid(id),
		adminID,
		action,
		target,
		when,
	)
}

// seedAfterTRecords is the append-only records written after T: AI usage, audit, receipts.
func seedAfterTRecords(t *testing.T, old *pgxpool.Pool) {
	t.Helper()

	mustExec(t, old, `INSERT INTO ai_rankings (id, user_id, month, input_job_ids, output_json, model, created_at)
		VALUES ($1, $2, '2026-01-01', '{}', '{}', 'm', $3)`, rid("rank-new"), rid("ban"), at(3*time.Hour))
	mustExec(t, old, `INSERT INTO ai_usage (id, user_id, purpose, model, ai_ranking_id, created_at) VALUES
		($1, $4, 'cv_read', 'm', NULL, $7), ($2, $5, 'cv_read', 'm', NULL, $7), ($3, $4, 'ai_rank', 'm', $6, $7)`,
		rid("usage-1"), rid("usage-2"), rid("usage-3"), rid("wd"), rid("newplain"), rid("rank-new"), at(3*time.Hour))

	// the usage of an account whose minimal row comes back (FR-014) keeps its user
	mustExec(
		t,
		old,
		`INSERT INTO ai_usage (id, user_id, purpose, model, created_at) VALUES ($1, $2, 'cv_read', 'm', $3)`,
		rid("usage-4"),
		rid("newbanned"),
		at(3*time.Hour),
	)

	seedAudit(t, old, "audit-refresh", "", "settings.refresh", "set", at(30*time.Minute))
	seedAudit(t, old, "audit-ban", "admin", "user.ban", rid("ban").String(), at(5*time.Hour))
	seedAudit(t, old, "audit-letin", "newadmin", "user.letin", rid("benign").String(), at(6*time.Hour))
	seedAudit(t, old, "audit-sf", "", "second_factor.reset", rid("factorreset").String(), at(4*time.Hour))

	mustExec(t, old, `INSERT INTO consent_receipts
		(subject_key, key_fingerprint, purpose, text_version, granted, consented_at, kept_at) VALUES
		('\x0c01', 'fp', 'ai_run', 'v1', false, $1, $1), ('\x0c02', 'fp', 'tailoring', 'v1', false, $1, $1)`,
		at(3*time.Hour))
}

// seedAfterTProtections is the protective changes made with the product's statements after T.
func seedAfterTProtections(t *testing.T, old *pgxpool.Pool) {
	t.Helper()

	ctx := context.Background()
	q := store.New(old)

	must := func(err error) {
		t.Helper()

		if err != nil {
			t.Fatalf("seed after T: %v", err)
		}
	}

	_, err := q.BanUser(ctx, pgid("ban"))
	must(err)
	_, err = q.RevokeAllTokensForUser(ctx, pgid("ban"))
	must(err)
	_, err = q.SetOwnStatus(ctx, store.SetOwnStatusParams{ID: pgid("pause"), FromStatus: "active", ToStatus: "paused"})
	must(err)
	must(q.RevokeTokenByID(ctx, store.RevokeTokenByIDParams{ID: pgid("tok-rev"), RevokedAt: tstz(at(3 * time.Hour))}))

	_, err = q.RotateOAuthRefresh(ctx, store.RotateOAuthRefreshParams{
		NewHash: canaryHash + "rotated", NewExpiresAt: tstz(at(24 * time.Hour)),
		NewRefreshHash:      pgtype.Text{String: canaryHash + "refresh-rotated", Valid: true},
		NewRefreshExpiresAt: tstz(at(48 * time.Hour)),
		OldRefreshHash:      pgtype.Text{String: canaryHash + "refresh-oauth-rot", Valid: true},
		ClientID:            pgtype.Text{String: "c1", Valid: true}, Now: tstz(at(3 * time.Hour)),
	})
	must(err)

	_, err = q.RevokeOAuthToken(ctx, store.RevokeOAuthTokenParams{
		Hash:      canaryHash + "oauth-rev",
		ClientID:  pgtype.Text{String: "c1", Valid: true},
		RevokedAt: tstz(at(3 * time.Hour)),
	})
	must(err)
	must(q.UpsertCompanyOverride(ctx, store.UpsertCompanyOverrideParams{
		Source: "greenhouse", Board: "acme", Enabled: false, UpdatedBy: pgid("admin"),
	}))
	must(
		q.UpsertSourceOverride(
			ctx,
			store.UpsertSourceOverrideParams{Source: "ashby", Enabled: false, UpdatedBy: pgid("admin")},
		),
	)
	must(q.DeleteCompanyOverride(ctx, store.DeleteCompanyOverrideParams{Source: "lever", Board: "old"}))

	mustExec(t, old, `DELETE FROM admin_second_factors WHERE user_id = $1`, rid("factorreset"))
	mustExec(t, old, `UPDATE admin_second_factors SET failed_count = 3, locked_until = $2 WHERE user_id = $1`,
		rid("factorlock"), at(5*time.Hour))

	_, err = q.DeleteAIGrant(ctx, pgid("aigrant"))
	must(err)
}

// newReplayRig builds the fixture. paused false leaves the restored database without an active paused settings set.
func newReplayRig(t *testing.T, paused bool) *replayRig {
	t.Helper()

	old, restored, oldDSN, restDSN := twoDatabases(t)
	seedWorld(t, old)
	seedWorld(t, restored)
	seedAfterT(t, old)

	if paused {
		loadPausedSet(t, restDSN, oldDSN)
	}

	// Written on the restored side only, after the restore: a sign-up (never deleted, it is newer than T) and a token
	// of the banned account that the backup does not know (the ban must revoke it, besides the revocations it copies).
	mustExec(t, restored, `INSERT INTO users (id, cognito_sub, email, status) VALUES ($1, 'sub-postsignup',
		'postsignup@example.invalid', 'active')`, rid("postsignup"))
	mustExec(t, restored, `INSERT INTO api_tokens (id, user_id, name, hash, created_at) VALUES ($1, $2, 'n', $3, $4)`,
		rid("tok-ban-extra"), rid("ban"), canaryHash+"extra", at(-time.Hour))

	// An activation clears the overlay, so the restored side holds an override only if someone made one after it.
	mustExec(t, restored, `INSERT INTO company_overrides (source, board, name, enabled, updated_by)
		VALUES ('lever', 'old', 'Old Co', false, $1) ON CONFLICT DO NOTHING`, rid("admin"))

	return &replayRig{old: old, restored: restored, oldDSN: oldDSN, restDSN: restDSN}
}

// loadPausedSet activates, on the database at dsn, a settings set whose global.yaml says paused: true, with the
// command a maintainer would use (load-data). It writes one settings.load audit row dated now, which is newer than
// everything seeded on OLD, as the settings refresh of the runbook's step 8 is.
func loadPausedSet(t *testing.T, dsn, backTo string) {
	t.Helper()

	dir := t.TempDir() + "/set"
	if err := os.CopyFS(dir, os.DirFS(sampleDir)); err != nil {
		t.Fatal(err)
	}

	path := dir + "/settings/global.yaml"

	raw, err := os.ReadFile(path) //nolint:gosec // a path inside the test's own temp directory
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(raw), "paused: false") {
		t.Fatal("the sample global.yaml has no 'paused: false' line to flip")
	}

	//nolint:gosec // a path inside the test's own temp directory
	if err = os.WriteFile(
		path,
		[]byte(strings.Replace(string(raw), "paused: false", "paused: true", 1)),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DATABASE_URL", dsn)
	out, errOut := capture(t)

	if code := run(context.Background(), []string{"load-data", dir}); code != exitOK {
		t.Fatalf("load-data: exit %d, stderr %q, stdout %q", code, errOut, out)
	}

	t.Setenv("DATABASE_URL", backTo)
}

// checksums is each public table's row count and a digest of its rows, so a test can prove a database did not change.
func checksums(t *testing.T, pool *pgxpool.Pool) map[string]string {
	t.Helper()

	ctx := context.Background()

	rows, err := pool.Query(ctx, `SELECT table_name FROM information_schema.tables
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY table_name`)
	if err != nil {
		t.Fatal(err)
	}

	var names []string

	for rows.Next() {
		var n string
		if err = rows.Scan(&n); err != nil {
			t.Fatal(err)
		}

		names = append(names, n)
	}

	rows.Close()

	out := map[string]string{}

	for _, n := range names {
		var sum string
		if err = pool.QueryRow(ctx, `SELECT count(*)::text || ':' ||
			coalesce(md5(string_agg(x::text, ',' ORDER BY x::text)), '')
			FROM "`+n+`" x`).
			Scan(&sum); err != nil {
			t.Fatal(err)
		}

		out[n] = sum
	}

	return out
}

func requireSameChecksums(t *testing.T, what string, before, after map[string]string) {
	t.Helper()

	for table, b := range before {
		if after[table] != b {
			t.Errorf("%s: table %s changed", what, table)
		}
	}
}
