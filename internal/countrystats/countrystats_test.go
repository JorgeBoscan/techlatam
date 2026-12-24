package countrystats_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/countrystats"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const sampleDir = "../../data-sample"

// Two countries, thresholds low enough to seed by hand.
const (
	countriesYAML = `- {iso2: MX, names: {en: Mexico, es: México, pt: México},
   slugs: {en: mexico, es: mexico, pt: mexico}}
- {iso2: CL, names: {en: Chile, es: Chile, pt: Chile}, slugs: {en: chile, es: chile, pt: chile}}
`
	thresholds = "\ncountry_pages: {min_jobs: 3, min_salaried_jobs: 3}\n"
)

var today = time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)

// fakeActive stands in for the settings store: the set, or the error when none is loaded.
type fakeActive struct {
	set *settings.Set
	err error
}

type seeder struct {
	t    *testing.T
	pool *pgxpool.Pool
}

func migratedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := testdb.Fresh(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func validator(t testing.TB) *schema.Validator {
	t.Helper()
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// sampleFS is /data-sample with geo/countries.yaml and the thresholds replaced by the test's.
func sampleFS(t testing.TB) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	sample := os.DirFS(sampleDir)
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
	global := strings.Replace(string(m["settings/global.yaml"].Data), "country_pages:", "sample_country_pages:", 1)
	global = global[:strings.Index(global, "sample_country_pages:")] + thresholds
	m["settings/global.yaml"] = &fstest.MapFile{Data: []byte(global)}
	m[countrystats.CountriesFile] = &fstest.MapFile{Data: []byte(countriesYAML)}
	return m
}

func sampleSet(t testing.TB) *settings.Set {
	t.Helper()
	set, err := settings.Load(sampleFS(t), validator(t))
	if err != nil {
		t.Fatalf("settings.Load: %v", err)
	}
	return set
}

func (s seeder) company(name, status string) string {
	s.t.Helper()
	var id string
	err := s.pool.QueryRow(context.Background(),
		`INSERT INTO companies (id, name, source, board, status) VALUES (gen_random_uuid(), $1, 'greenhouse', $1, $2)
		 RETURNING id::text`, name, status).Scan(&id)
	if err != nil {
		s.t.Fatal(err)
	}
	return id
}

// job inserts one job of company with its eligibility and features; missed and skip set its visibility.
func (s seeder) job(company, eligibility, features string, missed int, skip any) {
	s.t.Helper()
	ctx := context.Background()
	var id string
	err := s.pool.QueryRow(ctx, `INSERT INTO jobs
		(id, company_id, source, url, title, summary, missed_runs, skip_reason)
		VALUES (gen_random_uuid(), $1::uuid, 'greenhouse', 'https://jobs.example.test/' || gen_random_uuid(),
		'A secret title', 'A secret summary', $2, $3::jsonb) RETURNING id::text`, company, missed, skip).
		Scan(&id)
	if err != nil {
		s.t.Fatal(err)
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO job_features (job_id, eligibility_json, features_json, sources_json)
		VALUES ($1::uuid, $2::jsonb, $3::jsonb, '[]')`, id, eligibility, features)
	if err != nil {
		s.t.Fatal(err)
	}
}

func eligible(mode string, countries ...string) string {
	raw, _ := json.Marshal(map[string]any{"status": "eligible", "work_mode": mode, "countries": countries})
	return string(raw)
}

// features gives a job a monthly USD salary (0 for none), English required or not, and an engagement.
func features(salary float64, english bool, engagement string) string {
	f := map[string]any{
		"languages":    []any{map[string]any{"lang": "en", "required": english, "origin": "rule:x"}},
		"hiring_model": map[string]any{"engagement": engagement, "eor": false, "pay_currency": "unknown"},
		"salary": map[string]any{
			"min":      nil,
			"max":      nil,
			"currency": "unknown",
			"period":   "unknown",
			"basis":    "unknown",
		},
	}
	if salary > 0 {
		f["salary"] = map[string]any{
			"min": salary, "max": salary, "currency": "USD", "period": "month", "basis": "gross", "origin": "rule:x",
		}
	}
	raw, _ := json.Marshal(f)
	return string(raw)
}

// seed: Mexico has 4 counted jobs (3 salaried) and Chile 2 (below min_jobs: 3), plus jobs that must not count.
func seed(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	s := seeder{t, pool}
	acme, globex := s.company("Acme", "active"), s.company("Globex", "active")
	off := s.company("Disabled Co", "disabled")

	s.job(acme, eligible("remote", "MX", "CL"), features(3000, true, "employee"), 0, nil)
	s.job(acme, eligible("remote", "MX"), features(1000, false, "contractor"), 0, nil)
	s.job(globex, eligible("hybrid", "MX"), features(5000, true, "contractor"), 0, nil)
	s.job(acme, eligible("onsite", "MX", "CL"), features(0, false, "unknown"), 0, nil)

	// Left out: hidden after a missed run, skipped by a rule, a disabled company, not eligible.
	s.job(acme, eligible("remote", "MX"), features(9000, true, "employee"), 1, nil)
	s.job(acme, eligible("remote", "MX"), features(9000, true, "employee"), 0, `{"rule":"title","layer":"global"}`)
	s.job(off, eligible("remote", "MX"), features(9000, true, "employee"), 0, nil)
	s.job(acme, `{"status":"restricted","work_mode":"remote","countries":[]}`, features(9000, true, "employee"), 0, nil)
}

func TestBuild_AggregatesTheCountedJobsPerCountry(t *testing.T) {
	pool := migratedPool(t)
	seed(t, pool)
	f, err := countrystats.Build(context.Background(), store.New(pool), sampleSet(t), today)
	if err != nil {
		t.Fatal(err)
	}
	if f.Config != (countrystats.Config{MinJobs: 3, MinSalariedJobs: 3}) || f.Generated != "2026-12-05" {
		t.Fatalf("config %+v, generated %s", f.Config, f.Generated)
	}
	if len(f.Countries) != 2 || f.Countries[0].ISO2 != "MX" || f.Countries[1].ISO2 != "CL" {
		t.Fatalf("countries = %+v, want MX then CL, in the data file's order", f.Countries)
	}

	mx := f.Countries[0]
	if mx.EligibleJobs != 4 {
		t.Errorf("MX eligible_jobs = %d, want 4: hidden, skipped, disabled-company and restricted jobs are left out",
			mx.EligibleJobs)
	}
	if mx.ByWorkMode != (countrystats.WorkModes{Remote: 2, Hybrid: 1, Onsite: 1}) {
		t.Errorf("MX by_work_mode = %+v", mx.ByWorkMode)
	}
	wantTop := []countrystats.Company{{Name: "Acme", Count: 3}, {Name: "Globex", Count: 1}}
	if len(mx.TopCompanies) != 2 || mx.TopCompanies[0] != wantTop[0] || mx.TopCompanies[1] != wantTop[1] {
		t.Errorf("MX top_companies = %+v, want %+v", mx.TopCompanies, wantTop)
	}
	if mx.SalariedJobs != 3 {
		t.Errorf("MX salaried_jobs = %d, want 3", mx.SalariedJobs)
	}
	wantRanges := countrystats.SalaryRanges{Currency: "USD", P25: 1000, P50: 3000, P75: 5000}
	if mx.SalaryRanges == nil || *mx.SalaryRanges != wantRanges {
		t.Errorf("MX salary_ranges = %+v, want %+v", mx.SalaryRanges, wantRanges)
	}
	if mx.EnglishRequiredShare != 0.5 {
		t.Errorf("MX english_required_share = %v, want 0.5", mx.EnglishRequiredShare)
	}
	if mx.EmploymentSplit != (countrystats.EmploymentSplit{Employee: 1, Contractor: 2}) {
		t.Errorf("MX employment_split = %+v", mx.EmploymentSplit)
	}

	cl := f.Countries[1]
	if cl.EligibleJobs != 2 || cl.SalariedJobs != 1 || cl.SalaryRanges != nil {
		t.Errorf("CL = %+v: want 2 jobs, 1 salaried and no salary ranges below min_salaried_jobs", cl)
	}
}

func TestWrite_WritesAValidFileWithoutJobTextAndAnEmptyOneWithoutSettings(t *testing.T) {
	pool := migratedPool(t)
	seed(t, pool)
	f, err := countrystats.Build(context.Background(), store.New(pool), sampleSet(t), today)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "countries.json")
	if err = countrystats.Write(out, f, validator(t)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out) //nolint:gosec // a path in the test's own temp dir
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"secret", "https://", "title", "summary"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("countries.json contains %q: no job text on public pages (F19)", leak)
		}
	}

	empty := filepath.Join(t.TempDir(), "empty.json")
	if err := countrystats.Write(empty, countrystats.Empty(today), validator(t)); err != nil {
		t.Fatalf("the empty file must be valid: %v", err)
	}
}

func TestWrite_RefusesAnInvalidFileAndWritesNothing(t *testing.T) {
	f := countrystats.Empty(today)
	f.Countries = []countrystats.Country{{ISO2: "mexico"}}
	out := filepath.Join(t.TempDir(), "countries.json")
	if err := countrystats.Write(out, f, validator(t)); err == nil {
		t.Fatal("an invalid file was accepted")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("something was written: %v", err)
	}
}

func TestAggregate_SalaryNeedsAPeriodItCanMakeMonthlyAndTakesTheCommonestCurrency(t *testing.T) {
	salary := func(amount float64, currency, period string) countrystats.Job {
		var j countrystats.Job
		j.Eligibility.Countries = []string{"MX"}
		_ = json.Unmarshal([]byte(`{"salary":{"min":`+jsonNum(amount)+`,"max":null,"currency":"`+currency+
			`","period":"`+period+`"}}`), &j.Features)
		return j
	}
	jobs := []countrystats.Job{
		salary(36000, "USD", "year"), // 3000 a month
		salary(1000, "USD", "week"),  // 4333 a month
		salary(2000, "USD", "month"),
		salary(50, "USD", "hour"), // no hours worked: not usable for a range, still publishes a salary
		salary(90000, "MXN", "month"),
	}
	place := countrystats.Place{ISO2: "MX"}
	f := countrystats.Aggregate(
		[]countrystats.Place{place},
		jobs,
		countrystats.Config{MinJobs: 1, MinSalariedJobs: 3},
		countrystats.Taxonomy{},
		today,
	)
	c := f.Countries[0]
	if c.SalariedJobs != 5 {
		t.Errorf("salaried_jobs = %d, want 5", c.SalariedJobs)
	}
	want := countrystats.SalaryRanges{Currency: "USD", P25: 2000, P50: 3000, P75: 4333}
	if c.SalaryRanges == nil || *c.SalaryRanges != want {
		t.Errorf("salary_ranges = %+v, want %+v", c.SalaryRanges, want)
	}
}

func jsonNum(f float64) string {
	raw, _ := json.Marshal(f)
	return string(raw)
}

// The website validates the same file against its own copy of the schema (web/schemas, which its build imports); the
// two must not drift.
func TestSchema_TheWebsiteCopyIsIdentical(t *testing.T) {
	ours, err := os.ReadFile("../../schemas/countries.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	web, err := os.ReadFile("../../web/schemas/countries.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	if string(ours) != string(web) {
		t.Fatal("schemas/countries.v1.json and web/schemas/countries.v1.json differ: copy one onto the other")
	}
}

// A job board an admin switched off on the Companies page leaves the country counts at once, like the Coverage page.
func TestBuild_ABoardSwitchedOffByAnAdminIsNotCounted(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	s := seeder{t, pool}
	acme := s.company("Acme", "active")
	s.job(acme, eligible("remote", "MX"), features(0, false, "unknown"), 0, nil)

	var board string
	if err := pool.QueryRow(ctx, `INSERT INTO companies (id, name, source, board, status)
		VALUES (gen_random_uuid(), 'Employer', 'getonbrd', 'employer', 'discovered')
		RETURNING id::text`).Scan(&board); err != nil {
		t.Fatal(err)
	}
	var job string
	if err := pool.QueryRow(ctx, `INSERT INTO jobs (id, company_id, source, url)
		VALUES (gen_random_uuid(), $1::uuid, 'getonbrd', 'https://jobs.example.test/board')
		RETURNING id::text`, board).Scan(&job); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO job_features (job_id, eligibility_json, features_json, sources_json)
		VALUES ($1::uuid, $2::jsonb, $3::jsonb, '[]')`,
		job, eligible("remote", "MX"), features(0, false, "unknown")); err != nil {
		t.Fatal(err)
	}

	mx := func() int {
		f, err := countrystats.Build(ctx, store.New(pool), sampleSet(t), today)
		if err != nil {
			t.Fatal(err)
		}
		return f.Countries[0].EligibleJobs
	}

	if got := mx(); got != 2 {
		t.Fatalf("before the switch MX counts %d jobs, want 2 (the ATS job and the board's)", got)
	}
	if _, err := pool.Exec(
		ctx,
		`INSERT INTO source_overrides (source, enabled, updated_by) VALUES ('getonbrd', false, gen_random_uuid())`,
	); err != nil {
		t.Fatal(err)
	}
	if got := mx(); got != 1 {
		t.Errorf("after the switch MX counts %d jobs, want 1 (the board's job left)", got)
	}
}

// An ATS source an admin switched off, or one company an admin disabled, leaves the country counts at once too.
func TestBuild_AnATSSourceOrCompanySwitchedOffByAnAdminIsNotCounted(t *testing.T) {
	for name, sql := range map[string]string{
		"source": `INSERT INTO source_overrides (source, enabled, updated_by)
			VALUES ('greenhouse', false, gen_random_uuid())`,
		"company": `INSERT INTO company_overrides (source, board, enabled, updated_by)
			VALUES ('greenhouse', 'Acme', false, gen_random_uuid())`,
	} {
		t.Run(name, func(t *testing.T) {
			pool := migratedPool(t)
			ctx := context.Background()
			s := seeder{t, pool}
			s.job(s.company("Acme", "active"), eligible("remote", "MX"), features(0, false, "unknown"), 0, nil)

			mx := func() int {
				f, err := countrystats.Build(ctx, store.New(pool), sampleSet(t), today)
				if err != nil {
					t.Fatal(err)
				}
				return f.Countries[0].EligibleJobs
			}
			if got := mx(); got != 1 {
				t.Fatalf("before the change MX counts %d jobs, want 1", got)
			}
			if _, err := pool.Exec(ctx, sql); err != nil {
				t.Fatal(err)
			}
			if got := mx(); got != 0 {
				t.Errorf("after the change MX counts %d jobs, want 0", got)
			}
		})
	}
}

func (a fakeActive) Active(context.Context) (*settings.Set, pgtype.UUID, error) {
	return a.set, pgtype.UUID{}, a.err
}

// Current dates the file by the UTC day the last ingest run that went well finished (maintainer, 2026-12-24), so a
// figure never claims to be fresher than its data; with no run it is the day of now.
func TestCurrent_IsDatedByTheLastIngestRunNotByNow(t *testing.T) {
	pool := migratedPool(t)
	seed(t, pool)
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	q, active := store.New(pool), fakeActive{set: sampleSet(t)}

	f, err := countrystats.Current(context.Background(), q, active, now)
	if err != nil || f.Generated != "2026-12-24" {
		t.Fatalf("no run yet: generated %q, %v; want today, 2026-12-24", f.Generated, err)
	}

	// A failed run does not count; the ok one finished on the 20th at 23:30 UTC (the 21st in UTC+2).
	for _, run := range [][2]string{{"lever", "failed"}, {"greenhouse", "ok"}} {
		finished, outcome := "2026-12-22T10:00:00Z", run[1]
		if outcome == "ok" {
			finished = "2026-12-20T23:30:00Z"
		}
		_, err = pool.Exec(
			context.Background(),
			`INSERT INTO source_runs (source, started_at, finished_at, outcome, error)
			VALUES ($1, $2::timestamptz - interval '5 minutes', $2::timestamptz, $3,
			        CASE WHEN $3 = 'ok' THEN NULL ELSE 'x' END)`,
			run[0],
			finished,
			outcome,
		)
		if err != nil {
			t.Fatal(err)
		}
	}

	f, err = countrystats.Current(context.Background(), q, active, now)
	if err != nil || f.Generated != "2026-12-20" {
		t.Fatalf("after a run: generated %q, %v; want the run's UTC day, 2026-12-20", f.Generated, err)
	}
	if f.Countries[0].Updated != "2026-12-20" {
		t.Errorf("country updated = %q, want the same day", f.Countries[0].Updated)
	}
}

// With no settings set loaded yet, the answer is the valid empty document, not an error.
func TestCurrent_WithoutASettingsSetIsTheValidEmptyDocument(t *testing.T) {
	pool := migratedPool(t)
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

	f, err := countrystats.Current(context.Background(), store.New(pool), fakeActive{err: settings.ErrNoActiveSet}, now)
	if err != nil || len(f.Countries) != 0 {
		t.Fatalf("Current = %+v, %v; want an empty document", f, err)
	}
	if _, err = countrystats.Marshal(f, validator(t)); err != nil {
		t.Fatalf("the empty document must be valid: %v", err)
	}

	boom := errors.New("database down")
	if _, err = countrystats.Current(
		context.Background(),
		store.New(pool),
		fakeActive{err: boom},
		now,
	); !errors.Is(
		err,
		boom,
	) {
		t.Errorf("another error must stop the build, got %v", err)
	}
}
