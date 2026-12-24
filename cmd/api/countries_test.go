package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/countrystats"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// lastRunDay is the day the fixture's last ingest run finished: well before the day the tests run.
const lastRunDay = "2026-12-20"

// Markers: each is unique, so finding one in the answer means that field leaked.
const (
	markTitle   = "MARK-TITLE-7f3a"
	markURL     = "MARK-URL-7f3a"
	markSummary = "MARK-SUMMARY-7f3a"
	markLink    = "MARK-LINK-7f3a"
	markNote    = "MARK-NOTE-7f3a"
	markEmail   = "mark-email-7f3a@example.test"
	markCV      = "MARK-CV-7f3a"
	markAdded   = "MARK-ADDED-7f3a"
)

// lowThresholds is /data-sample with two countries and thresholds low enough to seed by hand.
func lowThresholds(t *testing.T) fstest.MapFS {
	t.Helper()

	m := fstest.MapFS{}
	sample := os.DirFS("../../data-sample")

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
	global = global[:strings.Index(global, "sample_country_pages:")] +
		"\ncountry_pages: {min_jobs: 3, min_salaried_jobs: 3}\n"
	m["settings/global.yaml"] = &fstest.MapFile{Data: []byte(global)}
	m[countrystats.CountriesFile] = &fstest.MapFile{Data: []byte(
		"- {iso2: MX, names: {en: Mexico, es: México, pt: México}, slugs: {en: mexico, es: mexico, pt: mexico}}\n")}

	return m
}

func sql(t *testing.T, pool *pgxpool.Pool, query string, args ...any) {
	t.Helper()

	if _, err := pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// seedCountries loads the settings, one company with four counted Mexican jobs whose every text field carries a
// marker, a finished ingest run, and a user with a profile, an email and an added job.
func seedCountries(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	if _, err = settings.NewStore(pool, v).Activate(context.Background(), lowThresholds(t), "local:test", "cli:test",
		"settings.load"); err != nil {
		t.Fatalf("activate: %v", err)
	}

	sql(t, pool, `INSERT INTO companies (id, name, source, board, status, note)
		VALUES ('00000000-0000-0000-0000-0000000000c1', 'Acme', 'greenhouse', 'acme', 'active', $1)`, markNote)

	elig := `{"status":"eligible","work_mode":"remote","countries":["MX"]}`
	feat := `{"languages":[],"hiring_model":{"engagement":"employee","eor":false,"pay_currency":"unknown"},
		"salary":{"min":3000,"max":3000,"currency":"USD","period":"month","basis":"gross","origin":"rule:x"}}`

	for i := range 4 {
		sql(t, pool, `INSERT INTO jobs (id, company_id, source, url, title, summary)
			VALUES ($1::uuid, '00000000-0000-0000-0000-0000000000c1', 'greenhouse', $2, $3, $4)`,
			fmt.Sprintf("00000000-0000-0000-0000-00000000010%d", i),
			fmt.Sprintf("https://jobs.example.test/%s/%d", markURL, i), fmt.Sprintf("%s %d", markTitle, i), markSummary)
		sql(t, pool, `INSERT INTO job_features (job_id, eligibility_json, features_json, sources_json)
			VALUES ($1::uuid, $2::jsonb, $3::jsonb, $4::jsonb)`,
			fmt.Sprintf("00000000-0000-0000-0000-00000000010%d", i), elig, feat,
			fmt.Sprintf(`[{"link":"https://%s.example.test"}]`, markLink))
	}

	uid := "00000000-0000-0000-0000-0000000000a1"
	sql(t, pool, `INSERT INTO users (id, email) VALUES ($1::uuid, $2)`, uid, markEmail)
	sql(t, pool, `INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version)
		VALUES ($1::uuid, $2::jsonb, '{}', 'v1')`, uid, fmt.Sprintf(`{"summary":"%s"}`, markCV))
	sql(t, pool, `INSERT INTO added_jobs (id, user_id, url, company, title, eligibility_json)
		VALUES (gen_random_uuid(), $1::uuid, $2, $3, $3, $4::jsonb)`,
		uid, "https://"+markAdded+".example.test", markAdded, elig)

	sql(t, pool, `INSERT INTO source_runs (source, started_at, finished_at, outcome)
		VALUES ('greenhouse', $1::timestamptz, $1::timestamptz + interval '10 minutes', 'ok')`,
		lastRunDay+"T03:00:00Z")
}

// fetchCountries starts the real API on the test database and reads the public countries route.
func fetchCountries(t *testing.T, dsn string) (status int, cacheControl string, body []byte) {
	t.Helper()

	return fetchPublic(t, dsn, "/v1/public/countries")
}

// fetchPublic starts the real API on the test database and reads a public route: status, headers and body.
func fetchPublic(t *testing.T, dsn, path string) (status int, cacheControl string, body []byte) {
	t.Helper()

	port, _, _ := startForAuth(t, map[string]string{"DATABASE_URL": dsn})
	_ = waitForHealth(t, port).Body.Close()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		fmt.Sprintf("http://127.0.0.1:%d%s", port, path), nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = resp.Body.Close() }()

	body, _ = io.ReadAll(resp.Body)

	return resp.StatusCode, resp.Header.Get("Cache-Control"), body
}

func openPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	return pool
}

// Parity (FR-001): the bytes the HTTP route answers are the bytes `stats countries` writes to its file, from the same
// database, and both are dated by the day the last ingest run finished, not by today.
func TestPublicCountries_AnswersTheBytesStatsCountriesWritesDatedByTheLastRun(t *testing.T) {
	dsn := migratedTestDB(t)
	pool := openPool(t, dsn)
	seedCountries(t, pool)

	status, cacheControl, body := fetchCountries(t, dsn)
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}

	if got := cacheControl; got != "public, max-age=21600" {
		t.Errorf("Cache-Control = %q, want public, max-age=21600", got)
	}

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	f, err := countrystats.Current(context.Background(), store.New(pool), settings.NewStore(pool, v), time.Now())
	if err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "countries.json")
	if err = countrystats.Write(out, f, v); err != nil {
		t.Fatal(err)
	}

	want, err := os.ReadFile(out) //nolint:gosec // a path in the test's own temp dir
	if err != nil {
		t.Fatal(err)
	}

	if string(body) != string(want) {
		t.Fatalf("the route and the file differ:\nroute: %s\nfile:  %s", body, want)
	}

	var doc countrystats.File
	if err = json.Unmarshal(body, &doc); err != nil || doc.Generated != lastRunDay ||
		len(doc.Countries) != 1 || doc.Countries[0].EligibleJobs != 4 {
		t.Errorf("answer = %+v, %v; want generated %s and 4 Mexican jobs", doc, err, lastRunDay)
	}
}

// FR-002 (FULL): the answer carries no job title, link, summary, company link, user email, profile text or added job.
// The fixture's jobs and user carry unique markers in every such field; none may appear in the bytes.
func TestPublicCountries_CarriesNoUserDataAndNoJobText(t *testing.T) {
	dsn := migratedTestDB(t)
	seedCountries(t, openPool(t, dsn))

	status, _, body := fetchCountries(t, dsn)
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}

	if !strings.Contains(string(body), "Acme") {
		t.Fatalf("the control failed: the answer has no figures to check: %s", body)
	}

	for _, leak := range []string{
		markTitle, markURL, markSummary, markLink, markNote, markEmail, markCV, markAdded,
		"00000000-0000-0000-0000-0000000000a1", "https://",
	} {
		if strings.Contains(string(body), leak) {
			t.Errorf("the public answer contains %q", leak)
		}
	}
}
