package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"
	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const sampleData = "../../data-sample"

var sourceHosts = []string{
	"boards-api.greenhouse.io", "api.lever.co", "api.ashbyhq.com", "www.getonbrd.com",
	"api.gem.com", "careers.ceiba-studio.example", "arrayan.wd5.myworkdayjobs.com",
}

// freshPool resets TEST_DATABASE_URL to an empty schema with every migration applied, like the other packages'
// integration tests do (make test runs packages one at a time).
func freshPool(t *testing.T) *pgxpool.Pool {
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
	for _, sql := range []string{"DROP SCHEMA public CASCADE", "CREATE SCHEMA public"} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatalf("reset schema: %v", err)
		}
	}
	//nolint:gosec // dsn is TEST_DATABASE_URL, a developer-controlled setting
	goose := exec.CommandContext(
		ctx,
		"go",
		"tool",
		"goose",
		"-dir",
		"../../internal/store/migrations",
		"postgres",
		dsn,
		"up",
	)
	if out, err := goose.CombinedOutput(); err != nil {
		t.Fatalf("apply migrations: %v\n%s", err, out)
	}
	return pool
}

// countingSources answers every source's host from one local server, with an empty list of jobs, and counts the
// requests. Outbound traffic to any other host is refused.
func countingSources(t *testing.T) *atomic.Int64 {
	t.Helper()
	var requests atomic.Int64
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch {
		case strings.HasPrefix(r.URL.Path, "/v0/postings/"):
			_, _ = fmt.Fprint(w, `[]`)
		case strings.HasPrefix(r.URL.Path, "/api/"):
			_, _ = fmt.Fprint(w, `{"data":[],"meta":{"page":1,"per_page":100,"total_pages":1}}`)
		case strings.HasPrefix(r.URL.Path, "/posting-api/"):
			_, _ = fmt.Fprint(w, `{"jobs":[]}`)
		case strings.HasPrefix(r.URL.Path, "/job_board/"):
			_, _ = fmt.Fprint(w, `[]`)
		case r.URL.Path == "/jobs.rss":
			_, _ = fmt.Fprint(w, `<rss version="2.0"><channel></channel></rss>`)
		case strings.HasPrefix(r.URL.Path, "/wday/"):
			_, _ = fmt.Fprint(w, `{"total":0,"jobPostings":[]}`)
		default:
			_, _ = fmt.Fprint(w, `{"jobs":[],"meta":{"total":0}}`)
		}
	}))
	t.Cleanup(srv.Close)
	addr := srv.Listener.Addr().String()
	original := http.DefaultTransport
	http.DefaultTransport = &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // test-only, local loopback server
		DialContext: func(ctx context.Context, network, host string) (net.Conn, error) {
			name, _, err := net.SplitHostPort(host)
			if err != nil || !contains(sourceHosts, name) {
				return nil, fmt.Errorf("no route for %q: outbound network is blocked in this test", name)
			}
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}
	t.Cleanup(func() { http.DefaultTransport = original })
	return &requests
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

// sampleFS reads the sample data into memory, so that a test can change a file before it becomes the active set.
func sampleFS(t *testing.T) fstest.MapFS {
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
	return m
}

// sampleWith is the sample data with one change to one file.
func sampleWith(t *testing.T, rel, old, replacement string) fstest.MapFS {
	t.Helper()
	m := sampleFS(t)
	if strings.Count(string(m[rel].Data), old) != 1 {
		t.Fatalf("%s: the text to change is not there exactly once", rel)
	}
	m[rel] = &fstest.MapFile{Data: []byte(strings.Replace(string(m[rel].Data), old, replacement, 1))}
	return m
}

// activate makes files the active settings set the way "admin load-data" does, so they must be valid.
func activate(t *testing.T, pool *pgxpool.Pool, files fs.FS) {
	t.Helper()
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	res, err := settings.NewStore(pool, v).
		Activate(context.Background(), files, "local:test", "cli:test", "settings.load")
	if err != nil || res.Outcome != settings.OutcomeActivated {
		t.Fatalf("activating the set: %+v, %v", res, err)
	}
}

// storeActive makes files the active set without validating them: a set stored before a rule
// changed, which the command's own loaders must still refuse (nothing can be activated that Activate refuses).
func storeActive(t *testing.T, pool *pgxpool.Pool, files fs.FS) {
	t.Helper()
	stored := map[string]json.RawMessage{}
	err := fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".yaml") {
			return err
		}
		raw, readErr := fs.ReadFile(files, p)
		if readErr != nil {
			return readErr
		}
		var v any
		if yamlErr := yaml.Unmarshal(raw, &v); yamlErr != nil {
			return yamlErr
		}
		stored[p], err = json.Marshal(v)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	q := store.New(pool)
	id, err := q.InsertSettingsSet(ctx, store.InsertSettingsSetParams{
		Origin: "local:test", Files: raw, LoadedBy: "cli:test", ContentHash: fmt.Sprintf("test-%d", len(raw)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := q.DeactivateSettingsSets(ctx); err != nil {
		t.Fatal(err)
	}
	if err := q.ActivateSettingsSet(ctx, id); err != nil {
		t.Fatal(err)
	}
}

// Bad rules, bad places or a broken file stop the command with exit code 2 before any request, and the error never
// quotes the file.
func TestExecute_BadDataMakesNoRequest(t *testing.T) {
	const secret = "SECRET-FILE-CONTENT"
	cases := map[string]struct{ rel, old, replacement string }{
		"pattern that does not compile": {"parsing/rules.yaml", "(?i)fully remote", "(?i)(" + secret},
		"output the field does not allow": {
			"parsing/rules.yaml",
			"output: remote\n- kind: work_mode\n  lang: en\n  pattern: \"(?i)\\\\bhybrid",
			"output: " + secret + "\n- kind: work_mode\n  lang: en\n  pattern: \"(?i)\\\\bhybrid",
		},
		"schema error": {
			"parsing/rules.yaml",
			"kind: seniority\n  lang: en\n  pattern: \"(?i)junior\"",
			"kind: seniority\n  lang: " + secret + "\n  pattern: \"(?i)junior\"",
		},
		"places broken": {
			"geo/regions.yaml",
			"- name: LATAM\n  countries: [MX, CO, AR, BR, CL]",
			"- name: LATAM\n  countries: [" + secret + "]",
		},
		"red flag broken": {"parsing/red_flags.yaml", "lang: pt\n", "lang: " + secret + "\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			pool := freshPool(t)
			requests := countingSources(t)
			storeActive(t, pool, sampleWith(t, c.rel, c.old, c.replacement))

			err := execute(context.Background(), pool, &bytes.Buffer{})

			if err == nil || exitCode(err) != exitStartupFailed {
				t.Fatalf("exit code %d for %v, want %d", exitCode(err), err, exitStartupFailed)
			}
			if strings.Contains(err.Error(), secret) {
				t.Error("the error quotes the file")
			}
			if n := requests.Load(); n != 0 {
				t.Errorf("%d requests were made before the data was checked", n)
			}
		})
	}
}

// LATAM missing from the data is not a startup problem: the run starts, and the jobs that name it are unknown.
func TestExecute_MissingLatamStillStarts(t *testing.T) {
	pool := freshPool(t)
	requests := countingSources(t)
	storeActive(t, pool, sampleWith(t, "geo/regions.yaml", "- name: LATAM\n  countries: [MX, CO, AR, BR, CL]\n", ""))

	err := execute(context.Background(), pool, &bytes.Buffer{})

	var start *startupError
	if errors.As(err, &start) {
		t.Fatalf("the command refused to start: %v", err)
	}
	if requests.Load() == 0 {
		t.Error("control: the run made no request, so it did not start")
	}
}

// A database error can quote a value; the command's error never does. The trigger makes the company upsert fail
// with the company's name in the database's own message.
func TestExecute_DatabaseTextNeverReachesTheError(t *testing.T) {
	const quoted = "QUOTED-COMPANY-NAME-MARKER"
	pool := freshPool(t)
	requests := countingSources(t)
	for _, sql := range []string{
		`CREATE FUNCTION refuse_company() RETURNS trigger LANGUAGE plpgsql AS
			$$ BEGIN RAISE EXCEPTION 'cannot store %', NEW.name; END $$`,
		`CREATE TRIGGER refuse_company BEFORE INSERT ON companies FOR EACH ROW EXECUTE FUNCTION refuse_company()`,
	} {
		if _, err := pool.Exec(context.Background(), sql); err != nil {
			t.Fatal(err)
		}
	}
	activate(t, pool, sampleWith(t, "settings/companies/sample.yaml", "name: Northwind Software", "name: "+quoted))

	err := execute(context.Background(), pool, &bytes.Buffer{})

	if err == nil || exitCode(err) != exitStartupFailed {
		t.Fatalf("exit code %d for %v, want %d", exitCode(err), err, exitStartupFailed)
	}
	if strings.Contains(err.Error(), quoted) {
		t.Error("the database's text reached the error")
	}
	if !strings.Contains(err.Error(), "error type") || requests.Load() != 0 {
		t.Errorf("error %q, requests %d", err, requests.Load())
	}
}

// A set that lists one company twice is a startup error that names the step and never an entry: a duplicate
// entry's own message quotes the company's board. Such a set cannot be activated, so it is stored directly, as a
// set stored before the rule existed would be.
func TestExecute_CompanyNameNeverReachesTheError(t *testing.T) {
	const quoted = "QUOTED-COMPANY-NAME-MARKER"
	pool := freshPool(t)
	requests := countingSources(t)
	storeActive(t, pool, sampleWith(t, "settings/companies/sample.yaml",
		"name: Quetzal Labs\n  match: [{ site: lever, id: quetzal-labs }]",
		"name: "+quoted+"\n  match: [{ site: greenhouse, id: northwind-software }]"))

	err := execute(context.Background(), pool, &bytes.Buffer{})

	if err == nil || exitCode(err) != exitStartupFailed {
		t.Fatalf("exit code %d for %v, want %d", exitCode(err), err, exitStartupFailed)
	}
	if strings.Contains(err.Error(), quoted) {
		t.Errorf("the company's name reached the error: %q", err)
	}
	if !strings.Contains(err.Error(), "building the tasks") || requests.Load() != 0 {
		t.Errorf("error %q, requests %d", err, requests.Load())
	}
}

// With no active set the command stops with the startup code and the words that say what to run, before it
// creates the HTTP client: not one request reaches a source (US4).
func TestExecute_NoActiveSetStopsBeforeAnyRequest(t *testing.T) {
	pool := freshPool(t)
	requests := countingSources(t)

	err := execute(context.Background(), pool, &bytes.Buffer{})

	if err == nil || exitCode(err) != exitStartupFailed {
		t.Fatalf("exit code %d for %v, want %d", exitCode(err), err, exitStartupFailed)
	}
	const want = `no active settings set: run "admin load-data <dir>" or "admin refresh-config"`
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q lacks %q", err, want)
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("%d requests were made with no active set", n)
	}
}

// SC-005: with an active set and no data folder setting at all (the command reads none), it collects from the
// set. The control of the test above: the same server does receive requests here, so zero there is not a broken
// server.
func TestExecute_RunsFromTheActiveSetWithNoDataDir(t *testing.T) {
	pool := freshPool(t)
	requests := countingSources(t)
	activate(t, pool, sampleFS(t))

	err := execute(context.Background(), pool, &bytes.Buffer{})

	if err != nil {
		t.Fatalf("execute() = %v, want nil", err)
	}
	if requests.Load() == 0 {
		t.Error("the run made no request: it did not collect from the set")
	}
}

// The whole run uses the one set read at start (US4 #3): the Deps carry it and its id, and a set activated
// afterwards changes nothing in them.
func TestLoadDeps_CarriesTheSetAndItsID(t *testing.T) {
	pool := freshPool(t)
	activate(t, pool, sampleFS(t))
	set, id, err := activeSet(context.Background(), pool)
	if err != nil {
		t.Fatal(err)
	}

	deps, _, err := loadDeps(set, id, pool)

	if err != nil {
		t.Fatal(err)
	}
	if deps.Settings != set || deps.SettingsSetID != id || !id.Valid {
		t.Errorf(
			"Deps.Settings, Deps.SettingsSetID = %p, %v; want the set read at start and its id %v",
			deps.Settings,
			deps.SettingsSetID,
			id,
		)
	}
}

// A set with nothing to collect (no enabled job site) is refused at start, not run as "nothing to do".
func TestExecute_NothingToCollectIsAStartupError(t *testing.T) {
	pool := freshPool(t)
	requests := countingSources(t)
	m := sampleFS(t)
	for _, site := range []string{
		"ashby", "gem", "getonbrd", "greenhouse", "himalayas", "jobicy", "lever", "remoteok", "teamtailor", "workday",
	} {
		m["settings/sites/"+site+".yaml"] = &fstest.MapFile{
			Data: append(m["settings/sites/"+site+".yaml"].Data, []byte("enabled: false\n")...),
		}
	}
	m["settings/companies/sample.yaml"] = &fstest.MapFile{Data: []byte("[]\n")}
	m["settings/companies/career-sites.yaml"] = &fstest.MapFile{Data: []byte("[]\n")}
	storeActive(t, pool, m)

	err := execute(context.Background(), pool, &bytes.Buffer{})

	if err == nil || exitCode(err) != exitStartupFailed || !strings.Contains(err.Error(), "nothing to collect") {
		t.Fatalf("exit code %d for %v, want %d and \"nothing to collect\"", exitCode(err), err, exitStartupFailed)
	}
	if requests.Load() != 0 {
		t.Error("requests were made")
	}
}
