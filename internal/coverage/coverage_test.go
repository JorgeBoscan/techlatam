package coverage_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/coverage"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const sampleDir = "../../data-sample"

var today = time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)

type seeder struct {
	t    *testing.T
	pool *pgxpool.Pool
}

// migratedPool resets this package's test database (internal/testdb) to an empty, fully migrated schema.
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

func validator(t *testing.T) *schema.Validator {
	t.Helper()
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// sampleSet loads /data-sample's settings; override replaces files in it.
func sampleSet(t *testing.T, override map[string]string) *settings.Set {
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
	for p, body := range override {
		m[p] = &fstest.MapFile{Data: []byte(body)}
	}
	set, err := settings.Load(m, validator(t))
	if err != nil {
		t.Fatalf("settings.Load: %v", err)
	}
	return set
}

func (s seeder) exec(sql string, args ...any) {
	s.t.Helper()
	if _, err := s.pool.Exec(context.Background(), sql, args...); err != nil {
		s.t.Fatalf("seed: %v\n%s", err, sql)
	}
}

func (s seeder) company(name, source, status string) string {
	s.t.Helper()
	var id string
	err := s.pool.QueryRow(context.Background(),
		`INSERT INTO companies (id, name, source, board, status) VALUES (gen_random_uuid(), $1, $2, $1, $3)
		 RETURNING id::text`, name, source, status).Scan(&id)
	if err != nil {
		s.t.Fatal(err)
	}
	return id
}

// jobs inserts n jobs of one company with the given state.
func (s seeder) jobs(company, source, status string, n int, missedRuns int, skip any) {
	s.t.Helper()
	for range n {
		s.exec(`INSERT INTO jobs (id, company_id, source, url, title, summary, status, missed_runs, skip_reason)
			VALUES (gen_random_uuid(), $1::uuid, $2, 'https://jobs.example.test/' || gen_random_uuid(),
			'A secret title', 'A secret summary', $3, $4, $5::jsonb)`,
			company, source, status, missedRuns, skip)
	}
}

// seedWorld seeds every case the exclusion proof names (T002).
func seedWorld(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	s := seeder{t, pool}
	// An active company on an ATS: 2 visible open jobs, plus a closed one,
	// one with a missed run and one a setting skipped. Only the 2 count.
	acme := s.company("Acme Robotics", "greenhouse", "active")
	s.jobs(acme, "greenhouse", "open", 2, 0, nil)
	s.jobs(acme, "greenhouse", "closed", 1, 0, nil)
	s.jobs(acme, "greenhouse", "open", 1, 1, nil)
	s.jobs(acme, "greenhouse", "open", 1, 0, `{"setting":"exclude_departments"}`)
	// A discovered board employer on an enabled board: counted under its source
	// and the total, never listed under companies.
	employer := s.company("Board Employer Co", "getonbrd", "discovered")
	s.jobs(employer, "getonbrd", "open", 2, 0, nil)
	// A board that is not enabled (no such site in the set): never counted.
	other := s.company("Other Board Employer", "arbeitnow", "discovered")
	s.jobs(other, "arbeitnow", "open", 3, 0, nil)
	// Disabled and discovered ATS companies with open jobs: never counted.
	s.jobs(s.company("Disabled Co", "lever", "disabled"), "lever", "open", 1, 0, nil)
	s.jobs(s.company("Discovered Co", "ashby", "discovered"), "ashby", "open", 1, 0, nil)
	// A user's added job (F18): never read.
	s.exec(`INSERT INTO users (id, email) VALUES ('11111111-1111-4111-8111-111111111111', 'a@example.test')`)
	s.exec(`INSERT INTO added_jobs (id, user_id, url, company, title, status)
		VALUES (gen_random_uuid(), '11111111-1111-4111-8111-111111111111', 'https://x.example.test/1',
		'Acme Robotics', 'Private role', 'open')`)
}

func TestBuild_CountsOnlyEnabledVisibleOpenJobs(t *testing.T) {
	pool := migratedPool(t)
	seedWorld(t, pool)

	got, err := coverage.Build(context.Background(), store.New(pool), sampleSet(t, nil), today)
	if err != nil {
		t.Fatal(err)
	}
	want := coverage.File{
		Version:       1,
		Generated:     "2026-12-05",
		TotalOpenJobs: 4,
		// Every source with a counted job, ATS sites included; Acme's jobs count
		// under greenhouse and under Acme, and once in the total.
		Boards:    []coverage.Board{{Key: "getonbrd", OpenJobs: 2}, {Key: "greenhouse", OpenJobs: 2}},
		Companies: []coverage.Company{{Name: "Acme Robotics", OpenJobs: 2}},
	}
	gotJSON, _ := json.Marshal(got)
	wantJSON, _ := json.Marshal(want)
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("coverage = %s\nwant       %s", gotJSON, wantJSON)
	}
}

// A board turned off in the settings is never listed or counted, even with
// open jobs from before it was turned off.
func TestBuild_ADisabledBoardAppearsNowhere(t *testing.T) {
	pool := migratedPool(t)
	seedWorld(t, pool)
	off := map[string]string{"settings/sites/getonbrd.yaml": "key: getonbrd\nkind: board\nhost: www.getonbrd.com\n" +
		"rate: { requests: 20, per: 5s }\nattribution: Get on Board\nenabled: false\n"}

	got, err := coverage.Build(context.Background(), store.New(pool), sampleSet(t, off), today)
	if err != nil {
		t.Fatal(err)
	}
	want := []coverage.Board{{Key: "greenhouse", OpenJobs: 2}}
	if !reflect.DeepEqual(got.Boards, want) || got.TotalOpenJobs != 2 || len(got.Companies) != 1 {
		t.Errorf("coverage = %+v, want only greenhouse as a source, total 2, one company", got)
	}
}

func TestBuild_NothingOpenGivesEmptyListsNotNull(t *testing.T) {
	pool := migratedPool(t)
	got, err := coverage.Build(context.Background(), store.New(pool), sampleSet(t, nil), today)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	if !strings.Contains(string(raw), `"boards":[]`) || !strings.Contains(string(raw), `"companies":[]`) {
		t.Errorf("empty file = %s, want empty arrays, not null", raw)
	}
	if err := coverage.Write(filepath.Join(t.TempDir(), "c.json"), got, validator(t)); err != nil {
		t.Errorf("empty file refused: %v", err)
	}
}

func TestWrite_WritesAValidFileAndRefusesAnInvalidOne(t *testing.T) {
	v := validator(t)
	dir := t.TempDir()
	good := coverage.File{
		Version: 1, Generated: "2026-12-05", TotalOpenJobs: 1,
		Boards:    []coverage.Board{},
		Companies: []coverage.Company{{Name: "Acme Robotics", OpenJobs: 1}},
	}
	path := filepath.Join(dir, "good.json")
	if err := coverage.Write(path, good, v); err != nil {
		t.Fatalf("valid file refused: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("valid file not written: %v", err)
	}

	bad := good
	bad.Companies = []coverage.Company{{Name: "Acme Robotics", OpenJobs: 0}}
	badPath := filepath.Join(dir, "bad.json")
	if err := coverage.Write(badPath, bad, v); err == nil {
		t.Error("a company with open_jobs 0 was accepted")
	}
	if _, err := os.Stat(badPath); err == nil {
		t.Error("an invalid file was still written")
	}
}

// A job board an admin switched off on the Companies page (a pending change the data repo does not hold yet) leaves
// the public counts at once (maintainer, 2026-12-18: a switched-off source is off everywhere).
func TestBuild_ABoardSwitchedOffByAnAdminAppearsNowhere(t *testing.T) {
	pool := migratedPool(t)
	seedWorld(t, pool)
	s := seeder{t, pool}
	s.exec(`INSERT INTO source_overrides (source, enabled, updated_by) VALUES ('getonbrd', false, gen_random_uuid())`)

	got, err := coverage.Build(context.Background(), store.New(pool), sampleSet(t, nil), today)
	if err != nil {
		t.Fatal(err)
	}
	want := []coverage.Board{{Key: "greenhouse", OpenJobs: 2}}
	if !reflect.DeepEqual(got.Boards, want) || got.TotalOpenJobs != 2 {
		t.Errorf("coverage = %+v, want only greenhouse as a source and a total of 2", got)
	}
}

// An ATS source an admin switched off, or one company an admin disabled, leaves the public counts at once too, though
// the company rows still say active (F2).
func TestBuild_AnATSSourceOrCompanySwitchedOffByAnAdminAppearsNowhere(t *testing.T) {
	for name, sql := range map[string]string{
		"source": `INSERT INTO source_overrides (source, enabled, updated_by)
			VALUES ('greenhouse', false, gen_random_uuid())`,
		"company": `INSERT INTO company_overrides (source, board, enabled, updated_by)
			VALUES ('greenhouse', 'Acme Robotics', false, gen_random_uuid())`,
	} {
		t.Run(name, func(t *testing.T) {
			pool := migratedPool(t)
			seedWorld(t, pool)
			seeder{t, pool}.exec(sql)

			got, err := coverage.Build(context.Background(), store.New(pool), sampleSet(t, nil), today)
			if err != nil {
				t.Fatal(err)
			}
			want := []coverage.Board{{Key: "getonbrd", OpenJobs: 2}}
			if !reflect.DeepEqual(got.Boards, want) || got.TotalOpenJobs != 2 || len(got.Companies) != 0 {
				t.Errorf("coverage = %+v, want only getonbrd, a total of 2 and no company", got)
			}
		})
	}
}
