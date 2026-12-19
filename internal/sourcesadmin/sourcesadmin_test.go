// Integration tests for the admin Sources tab's service against TEST_DATABASE_URL.
package sourcesadmin_test

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/sourcesadmin"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const sampleData = "../../data-sample"

// maxEventAge is the queue age the rigs use; the real value comes from INGEST_MAX_EVENT_AGE_SECONDS.
const maxEventAge = time.Hour

// fakeStarter records every start, and can fail or hold the caller briefly.
type fakeStarter struct {
	mu      sync.Mutex
	started []string
	err     error
	hold    time.Duration
}

type fakeSettings struct{ set *settings.Set }

type rig struct {
	pool    *pgxpool.Pool
	svc     *sourcesadmin.Service
	starter *fakeStarter
	admin   uuid.UUID
	logs    *strings.Builder
}

func (f *fakeStarter) Start(_ context.Context, source, board string) error {
	if board != "" {
		return errors.New("a source re-run passed a board")
	}

	time.Sleep(f.hold)

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return f.err
	}

	f.started = append(f.started, source)

	return nil
}

func (f *fakeStarter) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.started)
}

func (f fakeSettings) ActiveSet(context.Context) (*settings.Set, error) { return f.set, nil }

// loadSample is the sample set with edit applied to its files.
func loadSample(t *testing.T, edit func(fstest.MapFS)) *settings.Set {
	t.Helper()

	m := fstest.MapFS{}
	sample := os.DirFS(sampleData)

	err := fs.WalkDir(sample, ".", func(p string, d fs.DirEntry, err error) error {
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

	if edit != nil {
		edit(m)
	}

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	set, err := settings.Load(m, v)
	if err != nil {
		t.Fatalf("loading the sample set: %v", err)
	}

	return set
}

func newRig(t *testing.T, set *settings.Set) *rig { return newRigAt(t, set, nil) }

// newRigAt is newRig with the service's clock set (nil: the real one).
func newRigAt(t *testing.T, set *settings.Set, now func() time.Time) *rig {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), testdb.Fresh(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	r := &rig{pool: pool, starter: &fakeStarter{}, admin: uuid.New(), logs: &strings.Builder{}}
	r.exec(
		t,
		"INSERT INTO users (id, cognito_sub, email, status) VALUES ($1, 'sub-admin', 'admin@example.test', 'active')",
		r.admin,
	)

	svc, err := sourcesadmin.New(sourcesadmin.Config{
		Pool: pool, Settings: fakeSettings{set}, Starter: r.starter, IngestTimeout: 15 * time.Minute,
		MaxEventAge: maxEventAge, Now: now, Log: slog.New(slog.NewTextHandler(r.logs, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}

	r.svc = svc

	return r
}

func (r *rig) exec(t *testing.T, sql string, args ...any) {
	t.Helper()

	if _, err := r.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// audits counts the admin_audit rows of one action.
func (r *rig) audits(t *testing.T, action string) int {
	t.Helper()

	var n int
	if err := r.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM admin_audit WHERE action = $1", action).Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func withCooldown(hours string) func(fstest.MapFS) {
	return func(m fstest.MapFS) {
		raw := string(m["settings/global.yaml"].Data)
		m["settings/global.yaml"] = &fstest.MapFile{
			Data: []byte(
				strings.Replace(raw, "source_rerun_cooldown_hours: 6", "source_rerun_cooldown_hours: "+hours, 1),
			),
		}
	}
}

func conflictOf(t *testing.T, err error) *sourcesadmin.ConflictError {
	t.Helper()

	var c *sourcesadmin.ConflictError
	if !errors.As(err, &c) {
		t.Fatalf("error = %v, want a conflict", err)
	}

	return c
}

func TestRerun_StartsOnceAndAuditsOnce(t *testing.T) {
	r := newRig(t, loadSample(t, nil))

	next, err := r.svc.Rerun(context.Background(), r.admin, "lever")
	if err != nil {
		t.Fatal(err)
	}

	if r.starter.count() != 1 || r.starter.started[0] != "lever" {
		t.Errorf("starts = %v, want one start of lever", r.starter.started)
	}

	if n := r.audits(t, "source.rerun"); n != 1 {
		t.Errorf("source.rerun audit rows = %d, want 1", n)
	}

	var target, kind, reason, cooldown string
	if err = r.pool.QueryRow(
		context.Background(),
		`SELECT target_id, target_type, reason, details_json->>'cooldown_hours'
		FROM admin_audit WHERE action = 'source.rerun'`,
	).Scan(&target, &kind, &reason, &cooldown); err != nil {
		t.Fatal(err)
	}

	if target != "lever" || kind != "source" || reason != "manual re-run" || cooldown != "6" {
		t.Errorf("audit = %q %q %q cooldown %q", target, kind, reason, cooldown)
	}

	if next == nil || time.Until(*next) < 5*time.Hour+50*time.Minute || time.Until(*next) > 6*time.Hour+time.Minute {
		t.Errorf("next re-run at %v, want about six hours from now", next)
	}
}

func TestRerun_SecondCallIsACooldownWithTheRightTime(t *testing.T) {
	r := newRig(t, loadSample(t, nil))

	first, err := r.svc.Rerun(context.Background(), r.admin, "lever")
	if err != nil {
		t.Fatal(err)
	}

	_, err = r.svc.Rerun(context.Background(), r.admin, "lever")
	c := conflictOf(t, err)

	if c.Reason != "cooldown" || c.NextAt == nil || !c.NextAt.Equal(*first) {
		t.Errorf("conflict = %+v, want a cooldown ending when the first call said (%v)", c, first)
	}

	if r.starter.count() != 1 || r.audits(t, "source.rerun") != 1 {
		t.Errorf("starts %d, audit rows %d, want 1 and 1", r.starter.count(), r.audits(t, "source.rerun"))
	}

	// Another source has its own clock.
	if _, err = r.svc.Rerun(context.Background(), r.admin, "greenhouse"); err != nil {
		t.Errorf("a different source was refused: %v", err)
	}
}

func TestRerun_ACooldownThatHasPassedAllowsAnotherRun(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.exec(t, `INSERT INTO admin_audit (id, admin_user_id, action, target_type, target_id, reason, created_at)
		VALUES (gen_random_uuid(), $1, 'source.rerun', 'source', 'lever', 'manual re-run', now() - interval '7 hours')`,
		r.admin)

	if _, err := r.svc.Rerun(context.Background(), r.admin, "lever"); err != nil {
		t.Fatalf("a re-run after the cooldown was refused: %v", err)
	}
}

func TestRerun_RefusesASourceThatIsRunning(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.exec(
		t,
		`INSERT INTO source_runs (source, started_at, outcome) VALUES ('lever', now() - interval '1 minute', 'ok')`,
	)

	_, err := r.svc.Rerun(context.Background(), r.admin, "lever")

	if c := conflictOf(t, err); c.Reason != "running" {
		t.Errorf("reason = %q, want running", c.Reason)
	}

	if r.starter.count() != 0 || r.audits(t, "source.rerun") != 0 {
		t.Error("a refused re-run started or was audited")
	}
}

// A row that never finished but began longer ago than the ingest limit was killed: it is not running.
func TestRerun_AnInterruptedRowIsNotRunning(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.exec(
		t,
		`INSERT INTO source_runs (source, started_at, outcome) VALUES ('lever', now() - interval '2 hours', 'ok')`,
	)

	if _, err := r.svc.Rerun(context.Background(), r.admin, "lever"); err != nil {
		t.Fatalf("an interrupted source was refused: %v", err)
	}
}

// Mutation proof (key validation): skipping the check makes the first case start a run of a made-up key.
func TestRerun_UnknownOrUrlLikeKeysNeverStartOrAudit(t *testing.T) {
	r := newRig(t, loadSample(t, nil))

	for _, key := range []string{"nonesuch", "https://evil.example/x", "../x", "", "LEVER", "lever ", "lever\n"} {
		_, err := r.svc.Rerun(context.Background(), r.admin, key)
		if !errors.Is(err, sourcesadmin.ErrUnknownSource) {
			t.Errorf("key %q: error = %v, want ErrUnknownSource", key, err)
		}
	}

	if r.starter.count() != 0 {
		t.Errorf("%d runs started for keys that are not sources: %v", r.starter.count(), r.starter.started)
	}

	if r.audits(t, "source.rerun") != 0 {
		t.Error("a refused key was audited")
	}
}

func TestRerun_ADisabledSourceIsAConflict(t *testing.T) {
	set := loadSample(t, func(m fstest.MapFS) {
		m["settings/sites/lever.yaml"] = &fstest.MapFile{
			Data: append(m["settings/sites/lever.yaml"].Data, []byte("enabled: false\n")...),
		}
	})
	r := newRig(t, set)

	_, err := r.svc.Rerun(context.Background(), r.admin, "lever")

	if c := conflictOf(t, err); c.Reason != "disabled" {
		t.Errorf("reason = %q, want disabled", c.Reason)
	}

	if r.starter.count() != 0 || r.audits(t, "source.rerun") != 0 {
		t.Error("a disabled source started or was audited")
	}
}

func TestRerun_AStarterFailureLeavesNoAuditAndNoCooldown(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.starter.err = errors.New("ingestrun: the ingest function could not be invoked")

	_, err := r.svc.Rerun(context.Background(), r.admin, "lever")
	if !errors.Is(err, sourcesadmin.ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}

	if r.audits(t, "source.rerun") != 0 {
		t.Error("a run that did not start was audited")
	}

	r.starter.err = nil
	if _, err = r.svc.Rerun(context.Background(), r.admin, "lever"); err != nil {
		t.Errorf("the failed start consumed the cooldown: %v", err)
	}
}

func TestRerun_CooldownZeroLetsTwoCallsBothStart(t *testing.T) {
	r := newRig(t, loadSample(t, withCooldown("0")))

	for range 2 {
		next, err := r.svc.Rerun(context.Background(), r.admin, "lever")
		if err != nil {
			t.Fatal(err)
		}

		if next != nil {
			t.Errorf("next re-run at %v with no cooldown, want null", next)
		}
	}

	if r.starter.count() != 2 {
		t.Errorf("starts = %d, want 2", r.starter.count())
	}
}

// Two admins press the button together: the advisory lock lets exactly one through.
func TestRerun_ConcurrentCallsStartExactlyOnce(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.starter.hold = 200 * time.Millisecond

	var wg sync.WaitGroup

	var accepted, refused atomic.Int32

	for range 2 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			_, err := r.svc.Rerun(context.Background(), r.admin, "lever")

			var c *sourcesadmin.ConflictError

			switch {
			case err == nil:
				accepted.Add(1)
			case errors.As(err, &c) && c.Reason == "cooldown":
				refused.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}

	wg.Wait()

	if r.starter.count() != 1 || accepted.Load() != 1 || refused.Load() != 1 {
		t.Errorf("starts %d, accepted %d, refused %d; want 1, 1, 1", r.starter.count(), accepted.Load(), refused.Load())
	}
}

func TestList_EverySourceWithItsRunAndItsCooldown(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.exec(t, `INSERT INTO source_runs (source, started_at, finished_at, outcome)
		VALUES ('greenhouse', now() - interval '3 hours', now() - interval '2 hours', 'ok')`)

	if _, err := r.svc.Rerun(context.Background(), r.admin, "lever"); err != nil {
		t.Fatal(err)
	}

	got, err := r.svc.List(context.Background(), r.admin)
	if err != nil {
		t.Fatal(err)
	}

	if got.CooldownHours != 6 || len(got.Sources) < 2 {
		t.Fatalf("list = %+v, want cooldown 6 and the sample's sources", got)
	}

	by := map[string]sourcesadmin.Status{}
	for _, s := range got.Sources {
		by[s.Source] = s
	}

	if g := by["greenhouse"]; !g.Enabled || g.Run == nil || g.Run.Status != "ok" || g.NextRerunAt != nil {
		t.Errorf("greenhouse = %+v, want enabled, ok, re-runnable now", g)
	}

	if l := by["lever"]; l.NextRerunAt == nil || l.Run != nil {
		t.Errorf("lever = %+v, want a cooldown and no run row yet", l)
	}

	if r.audits(t, "sources.view") != 1 {
		t.Errorf("sources.view audit rows = %d, want 1", r.audits(t, "sources.view"))
	}
}

// An unaudited admin view is not allowed (ARCHITECTURE §16): when the audit cannot be written, nothing is returned.
func TestList_AFailedAuditRefusesTheView(t *testing.T) {
	r := newRig(t, loadSample(t, nil))

	if _, err := r.svc.List(context.Background(), uuid.New()); err == nil {
		t.Fatal("a view by an admin the audit cannot record was served")
	}
}
