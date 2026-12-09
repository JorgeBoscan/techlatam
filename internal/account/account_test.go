// Integration tests for the account rights against TEST_DATABASE_URL. The tables a user owns are found from the
// foreign keys in the database itself (pg_constraint), never from a list written here, so a table added later
// fails these tests until it has a seed.
package account

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/platform/mailer"
)

const (
	restrictDel = "r" // pg_constraint.confdeltype for ON DELETE RESTRICT
	secretHash  = "secret-token-hash-"
	secretState = "secret-oauth-state" //nolint:gosec // a fake marker string for the export test, not a credential
)

var migrateOnce sync.Once

// seeds holds one insert per user-keyed table: $1 the user, $2 a job, $3 a ranking id. A table the catalogue finds
// with no entry here fails seedUser, so adding a table forces adding its seed (and its cascade check).
var seeds = map[string]string{
	"api_tokens": "INSERT INTO api_tokens (id, user_id, name, hash, refresh_hash, previous_refresh_hash) " +
		"VALUES (gen_random_uuid(), $1, 'n', '" + secretHash + "' || $1::text, '" + secretHash + "r' || $1::text, '" +
		secretHash + "p' || $1::text)",
	"oauth_requests": "WITH c AS (INSERT INTO oauth_clients (id, name, redirect_uris) " +
		"VALUES ('tlc_' || gen_random_uuid()::text, 'c', ARRAY['https://c.test/cb']) RETURNING id) " +
		"INSERT INTO oauth_requests (id, client_id, redirect_uri, code_challenge, state, scope, resource, " +
		"expires_at, user_id, code_hash) SELECT gen_random_uuid(), c.id, 'https://c.test/cb', 'ch', '" +
		secretState + "', 'mcp', " +
		"'https://mcp.test/mcp', now(), $1, '" + secretHash + "c' || $1::text FROM c",
	"profiles": "INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version) " +
		"VALUES ($1, '{}', '{}', '1')",
	"profile_history": "INSERT INTO profile_history (id, user_id, cv_json, schema_version) " +
		"VALUES (gen_random_uuid(), $1, '{}', '1')",
	"user_prefs": "INSERT INTO user_prefs (user_id) VALUES ($1)",
	"consents": "INSERT INTO consents (id, user_id, purpose, granted, text_version) " +
		"VALUES (gen_random_uuid(), $1, 'ai_run', true, 'v1')",
	"user_jobs": "INSERT INTO user_jobs (user_id, job_id) VALUES ($1, $2)",
	// Every column filled (F18), so the export and the deletion are checked on all of them, discard_reason included.
	"added_jobs": "INSERT INTO added_jobs (id, user_id, url, site_domain, company, title, location_text, " +
		"salary_text, notes, features_json, eligibility_json, status, discard_reason) VALUES (gen_random_uuid(), $1, " +
		"'https://example.test/x', 'example.test', 'Acme', 'Engineer', 'Remote', 'USD 1', 'a note', '{}', '{}', " +
		"'discarded', 'pays too little')",
	"job_reports": "INSERT INTO job_reports (id, user_id, job_id, problem) " +
		"VALUES (gen_random_uuid(), $1, $2, 'broken')",
	"ai_rankings": "INSERT INTO ai_rankings (id, user_id, month, input_job_ids, output_json, model) " +
		"VALUES ($3, $1, '2026-12-01', '{}', '{}', 'm')",
	"ai_usage":    "INSERT INTO ai_usage (id, user_id, purpose, model) VALUES (gen_random_uuid(), $1, 'p', 'm')",
	"cv_contents": "INSERT INTO cv_contents (user_id, content_json, schema_version) VALUES ($1, '{}', '1')",
	"tailorings":  "INSERT INTO tailorings (id, user_id, content_hash) VALUES (gen_random_uuid(), $1, 'h')",
	"service_reviews": "INSERT INTO service_reviews (id, user_id, ai_ranking_id, stars) " +
		"VALUES (gen_random_uuid(), $1, $3, 5)",
	"review_prompts": "INSERT INTO review_prompts (user_id, ai_ranking_id) VALUES ($1, $3)",
	// Seeded only by the tests that mean it: a row here makes the account undeletable by design.
	"admin_audit": "INSERT INTO admin_audit (id, admin_user_id, action, target_type, reason) " +
		"VALUES (gen_random_uuid(), $1, 'a', 't', 'r')",
}

// seedOrder puts the tables other tables point to first.
var seedOrder = []string{"ai_rankings"}

// fakeDeleter records the user names it was asked to delete and fails when err is set.
type fakeDeleter struct {
	calls []string
	err   error
}

type fakeMailer struct {
	sent []mailer.Message
	err  error
}

type rig struct {
	pool    *pgxpool.Pool
	svc     *Service
	deleter *fakeDeleter
	mail    *fakeMailer
	logs    *bytes.Buffer
}

type testUser struct {
	id               uuid.UUID
	sub, name, email string
}

// userFK is one foreign key to users(id), read from pg_constraint.
type userFK struct{ Table, Column, OnDelete string }

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	migrateOnce.Do(func() {
		for _, q := range []string{"DROP SCHEMA public CASCADE", "CREATE SCHEMA public"} {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}

		// #nosec G204 G702 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
		cmd := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "../store/migrations", "postgres", dsn, "up")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("apply migrations: %v\n%s", err, out)
		}
	})

	if _, err := pool.Exec(ctx, "TRUNCATE users, deleted_subjects, companies, jobs CASCADE"); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	return pool
}

func (f *fakeDeleter) DeleteIdentity(_ context.Context, username string) error {
	f.calls = append(f.calls, username)

	return f.err
}

func (f *fakeMailer) Send(_ context.Context, m mailer.Message) error {
	f.sent = append(f.sent, m)

	return f.err
}

func newRig(t *testing.T) *rig {
	t.Helper()

	r := &rig{pool: testPool(t), deleter: &fakeDeleter{}, mail: &fakeMailer{}, logs: &bytes.Buffer{}}
	r.svc = New(Config{
		Pool: r.pool, Deleter: r.deleter, Mailer: r.mail, MailFrom: "hola@example.test", TombstoneTTLMinutes: 60,
		Log: slog.New(slog.NewJSONHandler(r.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})

	return r
}

func (r *rig) addUser(t *testing.T, status, locale string) testUser {
	t.Helper()

	id := uuid.New()
	u := testUser{id: id, sub: "sub-" + id.String(), name: "name-" + id.String(), email: id.String() + "@example.test"}
	r.exec(t, "INSERT INTO users (id, cognito_sub, email, status, locale) VALUES ($1, $2, $3, $4, $5)",
		u.id, u.sub, u.email, status, locale)

	return u
}

func (u testUser) identity() auth.Identity {
	return auth.Identity{UserID: u.id, Subject: u.sub, Username: u.name, Method: auth.MethodSession, Status: "active"}
}

func (r *rig) exec(t *testing.T, sql string, args ...any) {
	t.Helper()

	if _, err := r.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func catalogue(t *testing.T, pool *pgxpool.Pool) []userFK {
	t.Helper()

	rows, err := pool.Query(context.Background(), `
		SELECT c.conrelid::regclass::text, a.attname, c.confdeltype::text
		FROM pg_constraint c
		JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY (c.conkey)
		WHERE c.contype = 'f' AND c.confrelid = 'users'::regclass
		ORDER BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}

	fks, err := pgx.CollectRows(rows, pgx.RowToStructByPos[userFK])
	if err != nil {
		t.Fatal(err)
	}

	if len(fks) < 10 {
		t.Fatalf("catalogue found only %d foreign keys to users; the query is wrong", len(fks))
	}

	return fks
}

// seedUser puts at least one row in every table the catalogue finds for u, skipping ON DELETE RESTRICT tables unless
// restrict is set.
func (r *rig) seedUser(t *testing.T, u testUser, job uuid.UUID, restrict bool) {
	t.Helper()

	need := map[string]bool{}

	for _, fk := range catalogue(t, r.pool) {
		if fk.OnDelete == restrictDel && !restrict {
			continue
		}

		if _, ok := seeds[fk.Table]; !ok {
			t.Fatalf("table %s has a foreign key to users but no seed in account_test.go: add one", fk.Table)
		}

		need[fk.Table] = true
	}

	ranking := uuid.New()

	for _, table := range append(append([]string{}, seedOrder...), keys(need)...) {
		if need[table] {
			// The ids are fresh UUIDs, so substituting them is safe in a test.
			r.exec(t, strings.NewReplacer("$1", "'"+u.id.String()+"'", "$2", "'"+job.String()+"'",
				"$3", "'"+ranking.String()+"'").Replace(seeds[table]))
			delete(need, table)
		}
	}
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}

	return out
}

func (r *rig) addJob(t *testing.T) uuid.UUID {
	t.Helper()

	company, job := uuid.New(), uuid.New()
	r.exec(t, "INSERT INTO companies (id, name, source, board) VALUES ($1, 'Acme', 'greenhouse', $2)",
		company, company.String())
	r.exec(t, `INSERT INTO jobs (id, company_id, source, external_id, url, title, status)
		VALUES ($1, $2, 'greenhouse', $3, $4, 't', 'open')`,
		job, company, job.String(), "https://example.test/"+job.String())

	return job
}

func (r *rig) countWhere(t *testing.T, fk userFK, id uuid.UUID) int {
	t.Helper()

	var n int

	q := fmt.Sprintf("SELECT count(*) FROM %s WHERE %s = $1",
		pgx.Identifier{fk.Table}.Sanitize(), pgx.Identifier{fk.Column}.Sanitize())
	if err := r.pool.QueryRow(context.Background(), q, id).Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

// snapshot is every row of the user in every user table, as text, in a stable order.
func (r *rig) snapshot(t *testing.T, id uuid.UUID) string {
	t.Helper()

	var b strings.Builder

	var user string
	if err := r.pool.QueryRow(
		context.Background(),
		"SELECT coalesce(json_agg(row_to_json(u))::text, '') FROM users u WHERE u.id = $1",
		id,
	).Scan(&user); err != nil {
		t.Fatal(err)
	}

	b.WriteString(user)

	for _, fk := range catalogue(t, r.pool) {
		var rows string

		q := fmt.Sprintf(
			"SELECT coalesce(json_agg(row_to_json(t) ORDER BY row_to_json(t)::text)::text, '') FROM %s t WHERE %s = $1",
			pgx.Identifier{fk.Table}.Sanitize(),
			pgx.Identifier{fk.Column}.Sanitize(),
		)
		if err := r.pool.QueryRow(context.Background(), q, id).Scan(&rows); err != nil {
			t.Fatal(err)
		}

		b.WriteString("|" + fk.Table + ":" + rows)
	}

	return b.String()
}

func TestDelete_RemovesEveryRowOfTheUserAndNoneOfAnother(t *testing.T) {
	r := newRig(t)
	job := r.addJob(t)
	a, b := r.addUser(t, "active", "en"), r.addUser(t, "active", "en")
	r.seedUser(t, a, job, false)
	r.seedUser(t, b, job, false)

	beforeA, beforeB := r.snapshot(t, a.id), r.snapshot(t, b.id)
	if !strings.Contains(beforeA, "profiles") || len(beforeA) < 500 {
		t.Fatalf("the seed looks empty: %.200s", beforeA)
	}

	if err := r.svc.Delete(context.Background(), a.identity()); err != nil {
		t.Fatalf("Delete = %v", err)
	}

	// Completeness: no row keyed to A survives, in any table the database says points at users(id).
	var users int
	if err := r.pool.QueryRow(context.Background(), "SELECT count(*) FROM users WHERE id = $1", a.id).
		Scan(&users); err != nil ||
		users != 0 {
		t.Fatalf("users row left: %d (%v)", users, err)
	}

	for _, fk := range catalogue(t, r.pool) {
		if n := r.countWhere(t, fk, a.id); n != 0 {
			t.Errorf("%s.%s: %d rows of the deleted user remain", fk.Table, fk.Column, n)
		}
	}

	// Isolation: B is byte-identical.
	if got := r.snapshot(t, b.id); got != beforeB {
		t.Errorf("another user's rows changed:\nbefore %s\nafter  %s", beforeB, got)
	}

	if beforeA == r.snapshot(t, a.id) {
		t.Error("A's snapshot did not change")
	}
}

func TestDelete_AdminIsRefusedAndNothingChanges(t *testing.T) {
	r := newRig(t)
	job := r.addJob(t)
	a := r.addUser(t, "active", "en")
	r.seedUser(t, a, job, false)
	before := r.snapshot(t, a.id)

	id := a.identity()
	id.Admin = true

	if err := r.svc.Delete(context.Background(), id); !errors.Is(err, ErrAdmin) {
		t.Fatalf("Delete(admin) = %v, want ErrAdmin", err)
	}

	if got := r.snapshot(t, a.id); got != before || len(r.deleter.calls) != 0 {
		t.Errorf("an admin refusal changed something (calls %v)", r.deleter.calls)
	}
}

// A former admin (the session no longer says admin) still has admin_audit rows: RESTRICT refuses, nothing changes.
func TestDelete_UserWithAdminAuditRowsIsRefusedAndRolledBack(t *testing.T) {
	r := newRig(t)
	job := r.addJob(t)
	a := r.addUser(t, "active", "en")
	r.seedUser(t, a, job, true) // admin_audit included

	before := r.snapshot(t, a.id)

	if err := r.svc.Delete(context.Background(), a.identity()); !errors.Is(err, ErrAdmin) {
		t.Fatalf("Delete = %v, want ErrAdmin", err)
	}

	if got := r.snapshot(t, a.id); got != before {
		t.Error("the refused deletion changed the account's rows")
	}

	var tomb int
	if err := r.pool.QueryRow(context.Background(), "SELECT count(*) FROM deleted_subjects").
		Scan(&tomb); err != nil ||
		tomb != 0 {
		t.Errorf("tombstones = %d (%v), want 0 after a rollback", tomb, err)
	}

	if len(r.deleter.calls) != 0 {
		t.Errorf("identity delete called %v after a refused deletion", r.deleter.calls)
	}
}

func TestDelete_RetryAfterAnIdentityFailureFinishesTheJob(t *testing.T) {
	r := newRig(t)
	a := r.addUser(t, "active", "en")
	r.deleter.err = errors.New("provider says: " + a.name + " " + a.email)

	if err := r.svc.Delete(context.Background(), a.identity()); !errors.Is(err, ErrIncomplete) {
		t.Fatalf("Delete = %v, want ErrIncomplete", err)
	}

	var users int
	if err := r.pool.QueryRow(context.Background(), "SELECT count(*) FROM users WHERE id = $1", a.id).
		Scan(&users); err != nil ||
		users != 0 {
		t.Fatalf("the rows should already be gone: %d (%v)", users, err)
	}

	if len(r.mail.sent) != 0 {
		t.Error("a note was sent although the identity is still there")
	}

	for _, secret := range []string{a.name, a.email, a.sub} {
		if strings.Contains(r.logs.String(), secret) {
			t.Fatalf("the logs hold %q: %s", secret, r.logs)
		}
	}

	// The retry arrives with a Deleted identity (no UserID): it must call the deleter again and succeed.
	r.deleter.err = nil
	retry := auth.Identity{Subject: a.sub, Username: a.name, Method: auth.MethodSession, Deleted: true}

	if err := r.svc.Delete(context.Background(), retry); err != nil {
		t.Fatalf("retry = %v, want nil", err)
	}

	if len(r.deleter.calls) != 2 || r.deleter.calls[1] != a.name {
		t.Errorf("deleter calls = %v, want two for %s", r.deleter.calls, a.name)
	}

	if len(r.mail.sent) != 0 {
		t.Error("a note was sent on the retry, when the address is gone")
	}

	// A third call stays a success: the identity is already gone.
	if err := r.svc.Delete(context.Background(), retry); err != nil {
		t.Fatalf("second retry = %v, want nil", err)
	}
}

func TestDelete_WaitlistedUserMovesTheNextOneUp(t *testing.T) {
	r := newRig(t)
	first := r.addUser(t, "waitlist", "en")
	second := r.addUser(t, "waitlist", "en")
	position := func(u testUser) int {
		var n int
		err := r.pool.QueryRow(context.Background(), `SELECT count(*) + 1 FROM users w, users me
			WHERE me.id = $1 AND w.status = 'waitlist'
			AND (w.created_at, w.id) < (me.created_at, me.id)`, u.id).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}

		return n
	}

	before := position(second)

	id := first.identity()
	id.Status = auth.StatusWaitlist

	if err := r.svc.Delete(context.Background(), id); err != nil {
		t.Fatalf("Delete = %v", err)
	}

	if after := position(second); after != before-1 {
		t.Errorf("position %d -> %d, want one place up", before, after)
	}
}

func TestDelete_TombstoneHoldsTheSubjectAndNoEmail(t *testing.T) {
	r := newRig(t)
	a := r.addUser(t, "active", "en")

	if err := r.svc.Delete(context.Background(), a.identity()); err != nil {
		t.Fatalf("Delete = %v", err)
	}

	// Every text column of the table, whatever it is called, so a column added later is checked too.
	rows, err := r.pool.Query(context.Background(), "SELECT to_jsonb(d) FROM deleted_subjects d")
	if err != nil {
		t.Fatal(err)
	}

	docs, err := pgx.CollectRows(rows, pgx.RowTo[map[string]any])
	if err != nil || len(docs) != 1 {
		t.Fatalf("tombstones = %v (%v), want exactly one", docs, err)
	}

	for col, v := range docs[0] {
		if s, ok := v.(string); ok && strings.Contains(s, "@") {
			t.Errorf("deleted_subjects.%s holds an address-like value", col)
		}
	}

	if docs[0]["cognito_sub"] != a.sub {
		t.Errorf("tombstone = %v, want the subject %s", docs[0], a.sub)
	}
}

func TestDelete_NoteIsSentInTheUsersLocaleAndFailuresAreHarmless(t *testing.T) {
	r := newRig(t)
	a := r.addUser(t, "active", "es")
	r.mail.err = errors.New("smtp down for " + a.email)

	if err := r.svc.Delete(context.Background(), a.identity()); err != nil {
		t.Fatalf("a mail failure must not fail the deletion: %v", err)
	}

	if len(r.mail.sent) != 1 || r.mail.sent[0].To[0] != a.email ||
		!strings.Contains(r.mail.sent[0].Subject, "eliminada") {
		t.Fatalf("sent = %+v, want one Spanish note to the user", r.mail.sent)
	}

	if strings.Contains(r.logs.String(), a.email) {
		t.Errorf("the address reached the logs: %s", r.logs)
	}
}

func TestExport_HoldsTheUsersRowsAndNoOtherUsersNoTokenHash(t *testing.T) {
	r := newRig(t)
	job := r.addJob(t)
	a, b := r.addUser(t, "active", "en"), r.addUser(t, "active", "en")
	r.seedUser(t, a, job, true) // admin_audit rows are exported too
	r.seedUser(t, b, job, true)

	raw, err := r.svc.Export(context.Background(), a.id)
	if err != nil {
		t.Fatalf("Export = %v", err)
	}

	var doc map[string]json.RawMessage
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("not JSON: %v", err)
	}

	for _, key := range []string{"exported_at", "user"} {
		if _, ok := doc[key]; !ok {
			t.Errorf("document has no %q", key)
		}
	}

	seen := map[string]bool{}

	for _, fk := range catalogue(t, r.pool) {
		if seen[fk.Table] {
			continue
		}

		seen[fk.Table] = true

		var rows []map[string]any
		if err = json.Unmarshal(doc[fk.Table], &rows); err != nil || len(rows) == 0 {
			t.Errorf("table %s: %d rows exported (%v), want A's rows", fk.Table, len(rows), err)
		}
	}

	if strings.Contains(string(raw), b.id.String()) || strings.Contains(string(raw), b.email) {
		t.Error("another user's data is in the export")
	}

	assertAddedJobExportedWholly(t, r, doc["added_jobs"])

	if !strings.Contains(string(raw), a.email) {
		t.Error("the user's own row is not in the export")
	}

	// No hash ever leaves the database (access, refresh, previous refresh, authorization code), nor the OAuth state:
	// neither the values nor the columns.
	for _, secret := range []string{
		secretHash, secretState, `"hash"`, `"refresh_hash"`, `"previous_refresh_hash"`, `"code_hash"`, `"state"`,
	} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("%s is in the export: %s %s", secret, doc["api_tokens"], doc["oauth_requests"])
		}
	}
}

// Export finds its tables the same way the catalogue test does: the two lists must agree.
func TestExport_CatalogueMatchesPgConstraint(t *testing.T) {
	r := newRig(t)

	tx, err := r.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = tx.Rollback(context.Background()) }()

	got, err := userKeyedColumns(context.Background(), tx)
	if err != nil {
		t.Fatal(err)
	}

	want := make([]string, 0, 16)
	for _, fk := range catalogue(t, r.pool) {
		want = append(want, fk.Table+"."+fk.Column)
	}

	have := make([]string, 0, len(got))
	for _, c := range got {
		have = append(have, c.table+"."+c.column)
	}

	if strings.Join(have, ",") != strings.Join(want, ",") {
		t.Errorf("export finds %v, pg_constraint finds %v", have, want)
	}

}

// An added job with every column filled is exported with every column, discard_reason (migration 00017) included;
// the deletion test above checks the row is gone.
func assertAddedJobExportedWholly(t *testing.T, r *rig, raw json.RawMessage) {
	t.Helper()

	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 1 {
		t.Fatalf("added_jobs export = %s (%v), want the user's one row", raw, err)
	}

	cols, err := r.pool.Query(
		context.Background(),
		"SELECT column_name FROM information_schema.columns "+
			"WHERE table_name = 'added_jobs' AND table_schema = 'public'",
	)
	if err != nil {
		t.Fatal(err)
	}
	defer cols.Close()

	n := 0

	for cols.Next() {
		var name string
		if err = cols.Scan(&name); err != nil {
			t.Fatal(err)
		}

		n++

		if rows[0][name] == nil {
			t.Errorf("added_jobs.%s is missing or empty in the export: %v", name, rows[0])
		}
	}

	if _, ok := rows[0]["discard_reason"]; !ok || n != 15 {
		t.Errorf("export has %d columns checked, discard_reason present = %v; want all 15 columns", n, ok)
	}
}

// F21: a user's job reports leave with the export, with their snapshot of the job and their dates, and no other
// user's report does.
func TestExport_HoldsTheUsersJobReportsWithTheirSnapshots(t *testing.T) {
	r := newRig(t)
	job := r.addJob(t)
	a, b := r.addUser(t, "active", "en"), r.addUser(t, "active", "en")

	for _, u := range []testUser{a, b} {
		r.exec(t, `INSERT INTO job_reports
			(id, user_id, job_id, problem, note, parsed_snapshot_json, status, resolved_at)
			VALUES (gen_random_uuid(), '`+u.id.String()+`', '`+job.String()+`', 'salary', 'note of `+u.email+`',
			'{"title":"Snapshot title of `+u.email+`"}', 'resolved', now())`)
	}

	raw, err := r.svc.Export(context.Background(), a.id)
	if err != nil {
		t.Fatalf("Export = %v", err)
	}

	var doc struct {
		Reports []map[string]any `json:"job_reports"`
	}
	if err = json.Unmarshal(raw, &doc); err != nil || len(doc.Reports) != 1 {
		t.Fatalf("job_reports = %v, %v; want the user's one report", doc.Reports, err)
	}

	rep := doc.Reports[0]
	for _, key := range []string{"id", "job_id", "problem", "note", "status", "created_at", "resolved_at"} {
		if rep[key] == nil {
			t.Errorf("the exported report has no %q: %v", key, rep)
		}
	}

	if snap, _ := rep["parsed_snapshot_json"].(map[string]any); snap["title"] != "Snapshot title of "+a.email {
		t.Errorf("snapshot = %v", rep["parsed_snapshot_json"])
	}

	if strings.Contains(string(raw), b.email) {
		t.Error("another user's report is in the export")
	}
}
