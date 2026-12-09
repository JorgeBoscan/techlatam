package settings_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// storeFor resets TEST_DATABASE_URL to an empty, fully migrated schema and
// returns a Store on it.
func storeFor(t *testing.T) (*settings.Store, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for _, stmt := range []string{"DROP SCHEMA public CASCADE", "CREATE SCHEMA public"} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	goose := []string{"tool", "goose", "-dir", "../store/migrations", "postgres", dsn, "up"}
	cmd := exec.CommandContext(ctx, "go", goose...) //nolint:gosec // dsn is TEST_DATABASE_URL, set by the developer
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("migrations: %v\n%s", err, out)
	}
	return settings.NewStore(pool, validator(t)), pool
}

// sampleFS is the whole of /data-sample. noMaxUsers and withMaxUsers change
// one value so that two sets differ in content.
func sampleFS(t *testing.T) fstest.MapFS {
	t.Helper()
	m := baseFS(t)
	sample := os.DirFS(sampleDir)
	err := fs.WalkDir(sample, "settings", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, readErr := fs.ReadFile(sample, p)
		m[p] = &fstest.MapFile{Data: raw}
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func withMaxUsers(m fstest.MapFS, n int) fstest.MapFS {
	g := string(m["settings/global.yaml"].Data)
	out := fstest.MapFS{}
	for k, v := range m {
		out[k] = v
	}
	out["settings/global.yaml"] = &fstest.MapFile{Data: []byte(g + fmt.Sprintf("\nmax_active_users: %d\n", n))}
	return out
}

// noMaxUsers drops the sample's max_active_users, so withMaxUsers can set its own.
func noMaxUsers(m fstest.MapFS) fstest.MapFS {
	g := string(m["settings/global.yaml"].Data)
	var kept []string
	for _, l := range strings.Split(g, "\n") {
		if !strings.HasPrefix(l, "max_active_users:") {
			kept = append(kept, l)
		}
	}
	out := fstest.MapFS{}
	for k, v := range m {
		out[k] = v
	}
	out["settings/global.yaml"] = &fstest.MapFile{Data: []byte(strings.Join(kept, "\n"))}
	return out
}

func count(t *testing.T, pool *pgxpool.Pool, query string) (n int) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestStore_ActivateSample(t *testing.T) {
	s, pool := storeFor(t)
	ctx := context.Background()

	if _, _, err := s.Active(ctx); !errors.Is(err, settings.ErrNoActiveSet) {
		t.Fatalf("Active on an empty database: want ErrNoActiveSet, got %v", err)
	}
	res, err := s.Activate(ctx, sampleFS(t), "local:data-sample", "cli:maintainer", "settings.load")
	if err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if res.Outcome != "activated" || res.Origin != "local:data-sample" || res.SetID == "" || res.Files == 0 {
		t.Errorf("unexpected result %+v", res)
	}
	if n := count(t, pool, `SELECT count(*) FROM settings_sets WHERE active`); n != 1 {
		t.Errorf("want one active set, got %d", n)
	}

	set, id, err := s.Active(ctx)
	if err != nil {
		t.Fatalf("Active: %v", err)
	}
	if id.String() != res.SetID {
		t.Errorf("Active id %s, want %s", id.String(), res.SetID)
	}
	if got := strings.Join(
		set.EnabledSites(),
		",",
	); got != "ashby,gem,getonbrd,greenhouse,himalayas,jobicy,lever,remoteok,teamtailor,workday" {
		t.Errorf("the stored set decodes to sites %q", got)
	}
	if !set.IsAdminEmail("dev-admin@example.test") {
		t.Error("the stored set lost admin_emails")
	}

	var actor, action, outcome string
	var userID *string
	err = pool.QueryRow(ctx, `SELECT actor, action, admin_user_id::text, details_json->>'outcome' FROM admin_audit`).
		Scan(&actor, &action, &userID, &outcome)
	if err != nil {
		t.Fatalf("one audit row expected: %v", err)
	}
	if actor != "cli:maintainer" || action != "settings.load" || userID != nil || outcome != "activated" {
		t.Errorf("audit row: actor %q action %q user %v outcome %q", actor, action, userID, outcome)
	}
}

func TestStore_SameContentIsUnchangedButAudited(t *testing.T) {
	s, pool := storeFor(t)
	ctx := context.Background()
	first, err := s.Activate(ctx, sampleFS(t), "local:a", "cli:m", "settings.load")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Activate(ctx, sampleFS(t), "local:b", "cli:m", "settings.load")
	if err != nil {
		t.Fatal(err)
	}
	if second.Outcome != "unchanged" || second.SetID != first.SetID {
		t.Errorf("second load: %+v, first %+v", second, first)
	}
	if n := count(t, pool, `SELECT count(*) FROM settings_sets`); n != 1 {
		t.Errorf("want one set, got %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM admin_audit WHERE details_json->>'outcome' = 'unchanged'`); n != 1 {
		t.Errorf("the unchanged load must be audited, got %d rows", n)
	}
}

func TestStore_UnchangedFromAnotherOriginAuditsTheAttemptedOrigin(t *testing.T) {
	s, pool := storeFor(t)
	ctx := context.Background()
	if _, err := s.Activate(ctx, sampleFS(t), "local:a", "cli:m", "settings.load"); err != nil {
		t.Fatal(err)
	}
	res, err := s.Activate(ctx, sampleFS(t), "local:b", "cli:m", "settings.load")
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != "unchanged" || res.Origin != "local:b" {
		t.Errorf("result must report the attempted origin: %+v", res)
	}
	var target string
	var matched bool
	err = pool.QueryRow(ctx, `SELECT target_id, (details_json->>'matched_active_set')::boolean
		FROM admin_audit WHERE details_json->>'outcome' = 'unchanged'`).Scan(&target, &matched)
	if err != nil {
		t.Fatal(err)
	}
	if target != "local:b" || !matched {
		t.Errorf("audit target %q matched_active_set %v, want local:b true", target, matched)
	}
	var stored string
	if err := pool.QueryRow(ctx, `SELECT origin FROM settings_sets WHERE active`).
		Scan(&stored); err != nil ||
		stored != "local:a" {
		t.Errorf("the stored set keeps its own origin: %q %v", stored, err)
	}
}

func TestStore_FailedAuditWriteIsNotAValidationError(t *testing.T) {
	s, pool := storeFor(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DROP TABLE admin_audit`); err != nil {
		t.Fatal(err)
	}
	bad := withMaxUsers(noMaxUsers(sampleFS(t)), -5)

	_, err := s.Activate(ctx, bad, "local:bad", "cli:m", "settings.load")
	var verr *settings.ValidationError
	if err == nil || errors.As(err, &verr) {
		t.Fatalf("an audit failure is operational, not a *ValidationError: %v", err)
	}
	if !strings.Contains(err.Error(), "max_active_users") {
		t.Errorf("the validation problem must still be reported: %v", err)
	}
}

func TestStore_InvalidKeepsOldAndAuditsFailure(t *testing.T) {
	s, pool := storeFor(t)
	ctx := context.Background()
	first, err := s.Activate(ctx, sampleFS(t), "local:a", "cli:m", "settings.load")
	if err != nil {
		t.Fatal(err)
	}
	bad := withMaxUsers(noMaxUsers(sampleFS(t)), -5)

	res, err := s.Activate(ctx, bad, "local:bad", "cli:m", "settings.load")
	var verr *settings.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("want a *ValidationError, got %v", err)
	}
	if res.Outcome != "failed" {
		t.Errorf("outcome %q, want failed", res.Outcome)
	}
	_, id, err := s.Active(ctx)
	if err != nil || id.String() != first.SetID {
		t.Fatalf("the old set must stay active: %v %v", id, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM settings_sets`); n != 1 {
		t.Errorf("a failed load must store nothing, got %d sets", n)
	}
	var detail []byte
	err = pool.QueryRow(ctx, `SELECT details_json FROM admin_audit WHERE details_json->>'outcome' = 'failed'`).
		Scan(&detail)
	if err != nil {
		t.Fatalf("the failed attempt must be audited: %v", err)
	}
	var d struct {
		ErrorSummary string `json:"error_summary"`
	}
	if err := json.Unmarshal(detail, &d); err != nil || d.ErrorSummary == "" {
		t.Errorf("error_summary missing in %s", detail)
	}
	if strings.Contains(string(detail), "-5") {
		t.Errorf("audit detail must never carry a value from a file: %s", detail)
	}
}

func TestStore_ConcurrentActivationsLeaveOneActive(t *testing.T) {
	s, pool := storeFor(t)
	ctx := context.Background()
	if _, err := s.Activate(ctx, noMaxUsers(sampleFS(t)), "local:seed", "cli:m", "settings.load"); err != nil {
		t.Fatal(err)
	}
	const n = 6
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.Activate(ctx, withMaxUsers(noMaxUsers(sampleFS(t)), 100+i), fmt.Sprintf("local:c%d", i),
				"cli:m", "settings.load")
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("activation %d: %v", i, err)
		}
	}
	if got := count(t, pool, `SELECT count(*) FROM settings_sets WHERE active`); got != 1 {
		t.Errorf("want exactly one active set, got %d", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM settings_sets`); got != n+1 {
		t.Errorf("want %d sets, got %d", n+1, got)
	}
}

// FR-016, FR-022: the audit row of an activation carries the re-check's counts.
func TestActivate_AuditCarriesTheRecheckCounts(t *testing.T) {
	w := newRecheckWorld(t, "")
	w.job(1, "DevOps Engineer", "An invented posting.", "remote", "")
	res, err := w.store.Activate(
		w.ctx,
		withLever(t, "exclude_title_keywords: [devops]\n"),
		"local:b",
		"cli:test",
		"settings.load",
	)
	if err != nil || res.JobsSkipped != 1 {
		t.Fatalf("Activate = %+v, %v; want one job skipped", res, err)
	}
	var details string
	err = w.pool.QueryRow(w.ctx, `SELECT details_json::text FROM admin_audit ORDER BY created_at DESC, id LIMIT 1`).
		Scan(&details)
	if err != nil || !strings.Contains(details, `"jobs_skipped": 1`) {
		t.Errorf("audit details %q (%v), want jobs_skipped 1", details, err)
	}
}

// A failure inside the re-check rolls the whole activation back: the old set stays active.
func TestActivate_ARecheckFailureRollsBackTheActivation(t *testing.T) {
	w := newRecheckWorld(t, "")
	if _, err := w.pool.Exec(w.ctx, `ALTER TABLE jobs RENAME COLUMN skip_reason TO skip_reason_gone`); err != nil {
		t.Fatal(err)
	}
	audits := count(t, w.pool, `SELECT count(*) FROM admin_audit`)
	_, err := w.store.Activate(
		w.ctx,
		withLever(t, "exclude_title_keywords: [devops]\n"),
		"local:b",
		"cli:test",
		"settings.load",
	)
	if err == nil {
		t.Fatal("Activate succeeded although the re-check could not run")
	}
	var origin string
	var n int
	if err := w.pool.QueryRow(w.ctx, `SELECT count(*), max(origin) FILTER (WHERE active) FROM settings_sets`).
		Scan(&n, &origin); err != nil {
		t.Fatal(err)
	}
	if n != 1 || origin != "local:test" {
		t.Errorf("%d sets, active origin %q; want the old set only", n, origin)
	}
	// A failure after validation rolls the audit row back with the rest
	// (recordFailure audits validation failures only).
	if got := count(t, w.pool, `SELECT count(*) FROM admin_audit`); got != audits {
		t.Errorf("admin_audit rows %d -> %d; want none written by the failed activation", audits, got)
	}
}

// A re-check that fails without any SQL error (a job's stored countries are
// not a list) rolls the activation back too, audit row included.
func TestActivate_ARecheckDataFailureRollsBackTheActivation(t *testing.T) {
	w := newRecheckWorld(t, "")
	w.job(1, "Backend Engineer", "Go", "remote", "")
	if _, err := w.pool.Exec(w.ctx,
		`UPDATE job_features SET eligibility_json = jsonb_set(eligibility_json, '{countries}', '"CO"')`); err != nil {
		t.Fatal(err)
	}
	audits := count(t, w.pool, `SELECT count(*) FROM admin_audit`)
	_, err := w.store.Activate(
		w.ctx,
		withLever(t, "exclude_title_keywords: [devops]\n"),
		"local:b",
		"cli:test",
		"settings.load",
	)
	if err == nil {
		t.Fatal("Activate succeeded although a job's countries could not be read")
	}
	if n := count(t, w.pool, `SELECT count(*) FROM settings_sets WHERE origin = 'local:b'`); n != 0 {
		t.Errorf("%d sets from the failed activation stored, want none", n)
	}
	if got := count(t, w.pool, `SELECT count(*) FROM admin_audit`); got != audits {
		t.Errorf("admin_audit rows %d -> %d; want none written by the failed activation", audits, got)
	}
}

// data-model.md: CLI rows have no user id; an HTTP actor "user:<uuid>" writes the uuid; a malformed
// one is never written as an id and the row keeps its actor text.
func TestActivate_AuditUserIDComesFromAnHTTPActor(t *testing.T) {
	const admin = "33333333-3333-4333-8333-333333333333"
	s, pool := storeFor(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, email) VALUES ($1, 'admin@example.test')`, admin); err != nil {
		t.Fatal(err)
	}
	for _, actor := range []string{"cli:ops", "user:" + admin, "user:not-a-uuid", "user:"} {
		if _, err := s.Activate(ctx, sampleFS(t), "local:"+actor, actor, "settings.refresh"); err != nil {
			t.Fatalf("%s: %v", actor, err)
		}
	}
	rows, err := pool.Query(ctx, `SELECT actor, admin_user_id::text FROM admin_audit ORDER BY created_at, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	want := map[string]string{"cli:ops": "", "user:" + admin: admin, "user:not-a-uuid": "", "user:": ""}
	got := 0
	for rows.Next() {
		var actor string
		var id *string
		if err := rows.Scan(&actor, &id); err != nil {
			t.Fatal(err)
		}
		if w, ok := want[actor]; !ok || (id == nil && w != "") || (id != nil && *id != w) {
			t.Errorf("actor %q: admin_user_id %v, want %q", actor, id, want[actor])
		}
		got++
	}
	if got == 0 {
		t.Error("no audit rows")
	}
}
