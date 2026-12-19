// Integration tests for the admin Companies service against TEST_DATABASE_URL.
package companiesadmin_test

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/companiesadmin"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const sampleData = "../../data-sample"

// maxEventAge is the queue age the rigs use; the real value comes from INGEST_MAX_EVENT_AGE_SECONDS.
const maxEventAge = time.Hour

// fixedNow is the rigs' clock.
// It is the real time at start-up, because the audit rows a Check writes carry the database's own clock.
var fixedNow = time.Now().UTC().Truncate(time.Second)

type start struct{ source, board string }

// fakeStarter records every start, and can fail.
type fakeStarter struct {
	mu      sync.Mutex
	started []start
	err     error
}

type fakeSettings struct{ set *settings.Set }

type rig struct {
	pool    *pgxpool.Pool
	svc     *companiesadmin.Service
	starter *fakeStarter
	admin   uuid.UUID
	now     time.Time
	val     *schema.Validator
}

func (f *fakeStarter) Start(_ context.Context, source, board string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return f.err
	}

	f.started = append(f.started, start{source, board})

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

// siteDisabled turns a site off in the data.
func siteDisabled(site string) func(fstest.MapFS) {
	return func(m fstest.MapFS) {
		p := "settings/sites/" + site + ".yaml"
		m[p] = &fstest.MapFile{Data: append(m[p].Data, []byte("\nenabled: false\n")...)}
	}
}

func newRig(t *testing.T, set *settings.Set) *rig {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), testdb.Fresh(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	r := &rig{pool: pool, starter: &fakeStarter{}, admin: uuid.New(), now: fixedNow, val: v}
	r.exec(
		t,
		"INSERT INTO users (id, cognito_sub, email, status) VALUES ($1, 'sub-admin', 'admin@example.test', 'active')",
		r.admin,
	)

	svc, err := companiesadmin.New(companiesadmin.Config{
		Pool:          pool,
		Settings:      fakeSettings{set},
		Starter:       r.starter,
		Schemas:       v,
		IngestTimeout: 15 * time.Minute,
		MaxEventAge:   maxEventAge,
		Now:           func() time.Time { return r.now },
		Log:           slog.New(slog.NewTextHandler(&strings.Builder{}, nil)),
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

// company seeds a companies row.
func (r *rig) company(t *testing.T, site, board, name, via string, lastOK *time.Time, streak int) uuid.UUID {
	t.Helper()

	id := uuid.New()
	r.exec(t, `INSERT INTO companies (id, name, source, board, status, discovered_via, last_ok_at, fail_streak)
		VALUES ($1, $2, $3, $4, 'active', $5, $6, $7)`, id, name, site, board, via, lastOK, streak)

	return id
}

// job seeds one visible open job of a company, LATAM-eligible or not.
func (r *rig) job(t *testing.T, company uuid.UUID, eligible bool) {
	t.Helper()

	id := uuid.New()
	status := "not_eligible"

	if eligible {
		status = "eligible"
	}

	r.exec(
		t,
		`INSERT INTO jobs (id, company_id, source, url) VALUES ($1, $2, 'lever', $3)`,
		id,
		company,
		"https://x.test/"+id.String(),
	)
	r.exec(
		t,
		`INSERT INTO job_features (job_id, eligibility_json, sources_json)
		VALUES ($1, jsonb_build_object('status', $2::text), '[]')`,
		id,
		status,
	)
}

// count is a number from a query.
func (r *rig) count(t *testing.T, sql string, args ...any) int {
	t.Helper()

	var n int
	if err := r.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func (r *rig) audits(t *testing.T) int { return r.count(t, "SELECT count(*) FROM admin_audit") }

func (r *rig) auditsOf(t *testing.T, action string) int {
	return r.count(t, "SELECT count(*) FROM admin_audit WHERE action = $1", action)
}

func (r *rig) overrides(t *testing.T) int {
	return r.count(t, "SELECT (SELECT count(*) FROM company_overrides) + (SELECT count(*) FROM source_overrides)")
}

func (r *rig) list(t *testing.T) companiesadmin.Companies {
	t.Helper()

	got, err := r.svc.List(context.Background(), r.admin)
	if err != nil {
		t.Fatal(err)
	}

	return got
}

func find(t *testing.T, page companiesadmin.Companies, site, board string) companiesadmin.Company {
	t.Helper()

	for _, c := range page.Companies {
		if c.Source == site && c.Board == board {
			return c
		}
	}

	t.Fatalf("no row for %s/%s in %+v", site, board, page.Companies)

	return companiesadmin.Company{}
}

func conflictOf(t *testing.T, err error) *companiesadmin.ConflictError {
	t.Helper()

	var c *companiesadmin.ConflictError
	if !errors.As(err, &c) {
		t.Fatalf("error = %v, want a conflict", err)
	}

	return c
}
