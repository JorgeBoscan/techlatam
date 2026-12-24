package cvstats_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/cvstats"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const (
	adminEmail  = "boss-admin@example.test"
	testerEmail = "qa-tester@example.test"
	version     = "2026-12-stats-1"
)

// now follows the real clock (to the hour, so a run is stable within it): every date in the rig derives from it.
var now = time.Now().UTC().Truncate(time.Hour)

var errAudit = errors.New("audit insert refused")

// Consent histories, oldest row first (true = a grant).
var (
	granted     = []bool{true}
	never       = []bool(nil)
	withdrawn   = []bool{true, false}
	regranted   = []bool{true, false, true}
	onlyRefused = []bool{false}
)

// recordingStore wraps the real store, counts the figure reads and can fail the audit insert.
type recordingStore struct {
	*store.Queries
	reads    int
	audits   int
	auditErr error
}

// rig is the service over the lane database, emptied. Its excluded list is the admin and the test account.
type rig struct {
	pool *pgxpool.Pool
	rec  *recordingStore
	svc  *cvstats.Service
	job  uuid.UUID // the shared job every application is on
	n    int       // makes emails unique
	ver  string    // the consent text version in force; empty means unavailable
	k    int
	x    int // the most one person may make up of a group's applications, in percent
}

// person is one account: its consent history, profile and applications.
type person struct {
	email       string
	consent     []bool
	skills      []string
	roles       []string
	seniority   string
	statuses    []string // user_jobs statuses, one job each (the first on the shared job)
	tailored    bool     // a tailorings row on the first job
	tailorN     int      // a tailorings row on the first n jobs, instead
	addedStatus string   // an added_jobs row with this status, never to be read
	ago         time.Duration
	noDate      bool            // the jobs were tracked before applied_at existed: no date, so in no window
	consentAgo  []time.Duration // when each consent row was written, before now; default 10 h, 9 h, ... earlier first
}

func (r *recordingStore) CreateAdminAuditEntry(
	ctx context.Context, arg store.CreateAdminAuditEntryParams,
) (store.CreateAdminAuditEntryRow, error) {
	r.audits++
	if r.auditErr != nil {
		return store.CreateAdminAuditEntryRow{}, r.auditErr
	}

	return r.Queries.CreateAdminAuditEntry(ctx, arg)
}

func (r *recordingStore) CVStatisticsConsentingAt(
	ctx context.Context, arg store.CVStatisticsConsentingAtParams,
) (int64, error) {
	r.reads++

	return r.Queries.CVStatisticsConsentingAt(ctx, arg)
}

func (r *recordingStore) CVStatisticsUsers(ctx context.Context, excluded []string) (int64, error) {
	r.reads++

	return r.Queries.CVStatisticsUsers(ctx, excluded)
}

func (r *recordingStore) CVStatisticsApplications(
	ctx context.Context, arg store.CVStatisticsApplicationsParams,
) ([]store.CVStatisticsApplicationsRow, error) {
	r.reads++

	return r.Queries.CVStatisticsApplications(ctx, arg)
}

func newRig(t *testing.T) *rig {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), testdb.Migrated(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	r := &rig{pool: pool, rec: &recordingStore{Queries: store.New(pool)}, ver: version, k: 20, x: 50}
	r.exec(t, "TRUNCATE users, jobs CASCADE")
	r.job = r.newJob(t)

	validator, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	// The vocabulary is the sample data's, read the way the active settings set's is in a deployment.
	scoring, err := match.Load(os.DirFS("../../data-sample"), validator)
	if err != nil {
		t.Fatal(err)
	}

	r.svc, err = cvstats.New(cvstats.Config{
		Store:          r.rec,
		Version:        func(context.Context) string { return r.ver },
		Excluded:       func(context.Context) ([]string, error) { return []string{adminEmail, testerEmail}, nil },
		MinGroup:       func(context.Context) int { return r.k },
		MaxPersonShare: func(context.Context) int { return r.x },
		Vocabulary: func(context.Context) ([]string, []string, error) {
			families, levels := settings.VocabularyOf(scoring)

			return families, levels, nil
		},
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}

	return r
}

func (r *rig) exec(t *testing.T, sql string, args ...any) {
	t.Helper()

	if _, err := r.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
}

func (r *rig) newJob(t *testing.T) uuid.UUID {
	t.Helper()

	id := uuid.New()
	r.exec(
		t,
		"INSERT INTO jobs (id, source, url, status) VALUES ($1, 'getonbrd', $2, 'open')",
		id,
		"https://example.test/"+id.String(),
	)

	return id
}

// add inserts n accounts like p and returns their ids.
func (r *rig) add(t *testing.T, n int, p person) []uuid.UUID {
	t.Helper()

	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = r.addOne(t, p)
	}

	return ids
}

func (r *rig) addOne(t *testing.T, p person) uuid.UUID {
	t.Helper()

	r.n++

	id, email := uuid.New(), p.email
	if email == "" {
		email = fmt.Sprintf("person-%d@example.test", r.n)
	}

	r.exec(t, "INSERT INTO users (id, email) VALUES ($1, $2)", id, email)

	for i, g := range p.consent {
		at := now.Add(time.Duration(i-10) * time.Hour)
		if i < len(p.consentAgo) {
			at = now.Add(-p.consentAgo[i])
		}

		r.exec(t, `INSERT INTO consents (id, user_id, purpose, granted, text_version, created_at)
			VALUES ($1, $2, 'cv_statistics', $3, 'v', $4)`, uuid.New(), id, g, at)
	}

	skills := make([]map[string]any, len(p.skills))
	for i, s := range p.skills {
		skills[i] = map[string]any{"name": s}
	}

	cv, _ := json.Marshal(map[string]any{"skills": skills, "role_families": p.roles, "seniority": p.seniority})
	r.exec(t, "INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version) VALUES ($1, $2, '{}', 'x')", id, cv)

	jobs := make([]uuid.UUID, len(p.statuses))

	for i, st := range p.statuses {
		job := r.job
		if i > 0 {
			job = r.newJob(t)
		}

		jobs[i] = job

		// A job that was applied to has a date, whatever became of it since; one only saved has none.
		var appliedAt any
		if st != "saved" && !p.noDate {
			appliedAt = now.Add(-cmp.Or(p.ago, 24*time.Hour))
		}

		r.exec(t, "INSERT INTO user_jobs (user_id, job_id, status, applied_at, updated_at) VALUES ($1, $2, $3, $4, $5)",
			id, job, st, appliedAt, now.Add(-day))
	}

	for _, job := range jobs[:min(len(jobs), cmp.Or(p.tailorN, btoi(p.tailored)))] {
		r.exec(
			t,
			"INSERT INTO tailorings (id, user_id, job_id, content_hash) VALUES ($1, $2, $3, 'h')",
			uuid.New(),
			id,
			job,
		)
	}

	if p.addedStatus != "" {
		r.exec(t, "INSERT INTO added_jobs (id, user_id, url, status) VALUES ($1, $2, 'https://example.test/a', $3)",
			uuid.New(), id, p.addedStatus)
	}

	return id
}

// compute is the figures for a range of days ending at the rig's clock.
func btoi(b bool) int {
	if b {
		return 1
	}

	return 0
}

func (r *rig) compute(t *testing.T, days int) cvstats.Statistics {
	t.Helper()

	got, err := r.svc.Compute(context.Background(), cvstats.Query{
		Excluded: []string{adminEmail, testerEmail}, K: r.k, MaxShare: r.x, Days: days, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}

	return got
}

// body is the response as JSON, the way an admin receives it.
func body(t *testing.T, s cvstats.Statistics) string {
	t.Helper()

	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}

	return string(raw)
}
