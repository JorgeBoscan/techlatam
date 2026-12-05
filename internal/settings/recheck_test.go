// Tests for recheck.go (WP07 folded T035-T038): when a settings set becomes
// active, every open stored job is judged again by its skip settings, inside
// the activation transaction, from what is stored (the excerpt, never the full
// text), with no network call.
package settings_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/settings"
)

const internReason = `{"setting":"exclude_title_keywords","layer":"job site","value":"intern"}`

var recheckNow = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)

// recheckWorld is a database with one active set (A) and the means to store
// jobs under it and to make another set active.
type recheckWorld struct {
	t     *testing.T
	ctx   context.Context
	store *settings.Store
	pool  *pgxpool.Pool
	set   *settings.Set
	id    pgtype.UUID
	// pending is what the last activate's own re-check found (Activate re-checks in its transaction);
	// recheck adds it to a fresh pass, which then finds nothing more.
	pending settings.RecheckResult
}

// withLever is the sample with its Lever job-site file replaced.
func withLever(t *testing.T, lever string) fstest.MapFS {
	t.Helper()
	m := sampleFS(t)
	m["settings/sites/lever.yaml"] = &fstest.MapFile{Data: []byte(`key: lever
kind: ats
host: api.lever.co
rate: { requests: 10, per: 1s }
` + lever)}
	return m
}

func newRecheckWorld(t *testing.T, lever string) *recheckWorld {
	t.Helper()
	s, pool := storeFor(t)
	w := &recheckWorld{t: t, ctx: context.Background(), store: s, pool: pool}
	w.activate(lever)
	if _, err := pool.Exec(w.ctx, `INSERT INTO companies (id, name, source, board, status)
		VALUES ('00000000-0000-4000-8000-000000000001', 'Acme Co', 'lever', 'acme', 'active')`); err != nil {
		t.Fatal(err)
	}
	return w
}

// activate stores lever's site file as the next set and makes it the one the
// world holds, without re-checking anything (the test calls recheck itself).
func (w *recheckWorld) activate(lever string) {
	w.t.Helper()
	res, err := w.store.Activate(w.ctx, withLever(w.t, lever), "local:test", "cli:test", "settings.load")
	if err != nil {
		w.t.Fatalf("activate: %v", err)
	}
	w.pending = settings.RecheckResult{
		JobsSkipped: res.JobsSkipped, JobsUnskipped: res.JobsUnskipped, UnusedJobIDs: res.UnusedJobIDs,
	}
	if w.set, w.id, err = w.store.Active(w.ctx); err != nil {
		w.t.Fatal(err)
	}
}

// job stores an open Lever job with the eligibility a parse would have left.
func (w *recheckWorld) job(n int, title, summary, mode string, skip string) {
	w.t.Helper()
	url := fmt.Sprintf("https://example.test/lever/%d", n)
	var reason any
	if skip != "" {
		reason = skip
	}
	_, err := w.pool.Exec(w.ctx, `
		WITH j AS (
		  INSERT INTO jobs (id, company_id, source, external_id, url, title, summary, status, skip_reason)
		  VALUES (gen_random_uuid(), '00000000-0000-4000-8000-000000000001', 'lever', $1, $2, $3, $4, 'open', $5::jsonb)
		  RETURNING id)
		INSERT INTO job_features (job_id, sources_json, eligibility_json)
		SELECT id, '{}', jsonb_build_object('countries', '[]'::jsonb, 'regions', '[]'::jsonb, 'work_mode', $6::text,
		                                    'status', 'unknown', 'reasons', '[]'::jsonb)
		FROM j`, fmt.Sprintf("ext-%d", n), url, title, summary, reason, mode)
	if err != nil {
		w.t.Fatalf("store job %d: %v", n, err)
	}
}

func (w *recheckWorld) recheck() settings.RecheckResult {
	w.t.Helper()
	tx, err := w.pool.Begin(w.ctx)
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(w.ctx) }()
	res, err := settings.Recheck(w.ctx, tx, w.set, w.id, recheckNow)
	if err != nil {
		w.t.Fatalf("Recheck: %v", err)
	}
	if err := tx.Commit(w.ctx); err != nil {
		w.t.Fatal(err)
	}
	res.JobsSkipped += w.pending.JobsSkipped
	res.JobsUnskipped += w.pending.JobsUnskipped
	res.UnusedJobIDs = w.pending.UnusedJobIDs // both passes name the same ids
	w.pending = settings.RecheckResult{}
	return res
}

func (w *recheckWorld) verdict(n int) (reason string, setID string) {
	w.t.Helper()
	var r pgtype.Text
	var id pgtype.UUID
	err := w.pool.QueryRow(w.ctx, `SELECT skip_reason::text, settings_set_id FROM jobs WHERE url = $1`,
		fmt.Sprintf("https://example.test/lever/%d", n)).Scan(&r, &id)
	if err != nil {
		w.t.Fatal(err)
	}
	return r.String, id.String()
}

// US2 #4: a job skipped under set A is visible again when set B drops the
// setting, and a job that was never skipped is left alone (counts 0 and 1).
func TestRecheck_RemovingASettingShowsTheJobAgain(t *testing.T) {
	w := newRecheckWorld(t, "exclude_title_keywords: [intern]\n")
	w.job(1, "Intern", "An invented posting.", "remote", internReason)
	w.job(2, "Engineer", "An invented posting.", "remote", "")
	w.activate("")

	res := w.recheck()
	if res.JobsSkipped != 0 || res.JobsUnskipped != 1 {
		t.Errorf("skipped, unskipped = %d, %d; want 0, 1", res.JobsSkipped, res.JobsUnskipped)
	}
	for _, n := range []int{1, 2} {
		if reason, set := w.verdict(n); reason != "" || set != w.id.String() {
			t.Errorf("job %d: skip_reason %q, set %s; want none, %s", n, reason, set, w.id)
		}
	}
}

// The reverse: a keyword added in set B skips an open job at once, with no
// ingest run, and the job it does not match is a control.
func TestRecheck_AddingASettingSkipsAnOpenJobAtOnce(t *testing.T) {
	w := newRecheckWorld(t, "")
	w.job(1, "DevOps Engineer", "An invented posting.", "remote", "")
	w.job(2, "Designer", "An invented posting.", "remote", "")
	w.activate("exclude_title_keywords: [devops]\n")

	res := w.recheck()
	if res.JobsSkipped != 1 || res.JobsUnskipped != 0 {
		t.Errorf("skipped, unskipped = %d, %d; want 1, 0", res.JobsSkipped, res.JobsUnskipped)
	}
	reason, set := w.verdict(1)
	for _, want := range []string{`"exclude_title_keywords"`, `"job site"`, `"devops"`, w.id.String()} {
		if !strings.Contains(reason, want) {
			t.Errorf("skip_reason %s lacks %s", reason, want)
		}
	}
	if set != w.id.String() {
		t.Errorf("settings_set_id = %s, want %s", set, w.id)
	}
	if reason, _ := w.verdict(2); reason != "" {
		t.Errorf("the unrelated job was skipped: %s", reason)
	}
}

// The stored work mode and countries count: an onsite job under a remote-only
// set is skipped (the re-check reads the stored eligibility, it does not
// recompute places).
func TestRecheck_ReadsTheStoredWorkMode(t *testing.T) {
	w := newRecheckWorld(t, "")
	w.job(1, "Engineer", "An invented posting.", "onsite", "")
	w.job(2, "Engineer", "An invented posting.", "remote", "")
	w.activate("allowed_work_modes: [remote]\n")

	w.recheck()
	if reason, _ := w.verdict(1); !strings.Contains(reason, "allowed_work_modes") {
		t.Errorf("onsite job: skip_reason %q", reason)
	}
	if reason, _ := w.verdict(2); reason != "" {
		t.Errorf("remote job skipped: %s", reason)
	}
}

// FR-022: a description keyword that only the full text holds is not found by
// the re-check, which reads the excerpt alone; the match in the excerpt is.
func TestRecheck_DescriptionKeywordsReadOnlyTheExcerpt(t *testing.T) {
	w := newRecheckWorld(t, "")
	w.job(1, "Engineer", "A short excerpt of the posting.", "remote", "")
	w.job(2, "Engineer", "An excerpt that says sponsorship is not offered.", "remote", "")
	w.activate("exclude_description_keywords: [sponsorship]\n")

	w.recheck()
	if reason, _ := w.verdict(1); reason != "" {
		t.Errorf("a job whose excerpt has no keyword was skipped: %s", reason)
	}
	if reason, _ := w.verdict(2); !strings.Contains(reason, "exclude_description_keywords") {
		t.Errorf("a job whose excerpt has the keyword: skip_reason %q", reason)
	}
}

// A closed job is left as it is.
func TestRecheck_ClosedJobsAreNotTouched(t *testing.T) {
	w := newRecheckWorld(t, "")
	w.job(1, "DevOps Engineer", "An invented posting.", "remote", "")
	if _, err := w.pool.Exec(w.ctx, `UPDATE jobs SET status = 'closed'`); err != nil {
		t.Fatal(err)
	}
	w.activate("exclude_title_keywords: [devops]\n")
	if res := w.recheck(); res.JobsSkipped != 0 {
		t.Errorf("skipped %d closed jobs", res.JobsSkipped)
	}
}

// exclude_job_ids that name no stored job of their site are reported, as
// "site:id"; the ids that exist are not.
func TestRecheck_ReportsUnusedJobIDs(t *testing.T) {
	w := newRecheckWorld(t, "")
	w.job(1, "Engineer", "An invented posting.", "remote", "")
	w.activate("exclude_job_ids: [ext-1, ghost-9]\n")

	res := w.recheck()
	if len(res.UnusedJobIDs) != 1 || res.UnusedJobIDs[0] != "lever:ghost-9" {
		t.Errorf("unused = %v, want [lever:ghost-9]", res.UnusedJobIDs)
	}
	if reason, _ := w.verdict(1); !strings.Contains(reason, "exclude_job_ids") {
		t.Errorf("the listed job was not skipped: %q", reason)
	}
}

// A failure inside the re-check is an error to the caller, which rolls the
// activation back with it.
func TestRecheck_ADeadTransactionIsAnError(t *testing.T) {
	w := newRecheckWorld(t, "")
	w.job(1, "Engineer", "An invented posting.", "remote", "")
	tx, err := w.pool.Begin(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(w.ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Recheck(w.ctx, tx, w.set, w.id, recheckNow); err == nil {
		t.Error("Recheck on a closed transaction returned no error")
	}
}

// NFR-001: 5,000 open jobs are judged again well inside the minute.
func TestRecheck_FiveThousandJobsAreFast(t *testing.T) {
	w := newRecheckWorld(t, "")
	_, err := w.pool.Exec(w.ctx, `
		WITH j AS (
		  INSERT INTO jobs (id, company_id, source, external_id, url, title, summary, status)
		  SELECT gen_random_uuid(), '00000000-0000-4000-8000-000000000001', 'lever', 'e' || g,
		         'https://example.test/bulk/' || g, CASE WHEN g % 10 = 0 THEN 'DevOps Engineer' ELSE 'Engineer' END,
		         'An invented posting.', 'open'
		  FROM generate_series(1, 5000) g
		  RETURNING id)
		INSERT INTO job_features (job_id, sources_json, eligibility_json)
		SELECT id, '{}', '{"countries":[],"regions":[],"work_mode":"remote","status":"unknown","reasons":[]}' FROM j`)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	w.activate("exclude_title_keywords: [devops]\n")
	res := w.recheck()
	took := time.Since(start)
	t.Logf("re-checked 5000 open jobs in %s (skipped %d)", took, res.JobsSkipped)
	if res.JobsSkipped != 500 {
		t.Errorf("skipped %d, want 500", res.JobsSkipped)
	}
	if took > 30*time.Second {
		t.Errorf("the re-check took %s, want under 30 s", took)
	}
}

// The re-check reads what is stored and nothing else: no network, no added_jobs
// (C-009).
func TestRecheck_ImportsNoNetworkAndTouchesNoAddedJobs(t *testing.T) {
	for _, f := range []string{"recheck.go", "../store/queries/12_recheck.sql"} {
		raw, err := os.ReadFile(f) //nolint:gosec // fixed paths
		if err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{"net/http", "added_jobs"} {
			if strings.Contains(string(raw), banned) {
				t.Errorf("%s mentions %q", f, banned)
			}
		}
	}
}

// Making a set active runs the re-check in the same transaction: the result
// of Activate carries the counts and the job is judged by the time it returns.
func TestActivate_RechecksTheOpenJobs(t *testing.T) {
	w := newRecheckWorld(t, "")
	w.job(1, "DevOps Engineer", "An invented posting.", "remote", "")
	res, err := w.store.Activate(
		w.ctx,
		withLever(t, "exclude_title_keywords: [devops]\n"),
		"local:b",
		"cli:test",
		"settings.load",
	)
	if err != nil {
		t.Fatal(err)
	}
	if res.JobsSkipped != 1 || res.JobsUnskipped != 0 {
		t.Errorf("Activate counts = %d, %d; want 1, 0", res.JobsSkipped, res.JobsUnskipped)
	}
	if reason, _ := w.verdict(1); !strings.Contains(reason, "exclude_title_keywords") {
		t.Errorf("skip_reason %q after Activate", reason)
	}
}

// A Get on Board company entry matches the employer's id (`getonbrd: <id>`), which is stored
// beside the job: the re-check skips that employer's jobs and no one else's, even with the
// same company name.
func TestRecheck_ABoardCompanyEntryMatchesTheStoredEmployerID(t *testing.T) {
	w := newRecheckWorld(t, "")
	const company = "00000000-0000-4000-8000-000000000002"
	if _, err := w.pool.Exec(w.ctx, `INSERT INTO companies (id, name, source, board, status)
		VALUES ($1, 'Some Name', 'getonbrd', 'Some Name', 'discovered')`, company); err != nil {
		t.Fatal(err)
	}
	for n, employer := range []string{"7001", "7002"} {
		_, err := w.pool.Exec(w.ctx, `
			WITH j AS (
			  INSERT INTO jobs (id, company_id, source, external_id, url, title, summary, status, employer_id)
			  VALUES (gen_random_uuid(), $1, 'getonbrd', $2, $3, 'Engineer', 'An invented posting.', 'open', $4)
			  RETURNING id)
			INSERT INTO job_features (job_id, sources_json, eligibility_json)
			SELECT id, '{}', '{"countries":[],"regions":[],"work_mode":"remote","status":"unknown","reasons":[]}'
			FROM j`, company, fmt.Sprintf("gob-%d", n), fmt.Sprintf("https://example.test/gob/%d", n), employer)
		if err != nil {
			t.Fatal(err)
		}
	}
	files := sampleFS(t)
	files["settings/companies/paused.yaml"] = &fstest.MapFile{Data: []byte(
		"- name: Paused Co\n  match: [{ site: getonbrd, id: \"7001\" }]\n  enabled: false\n")}

	res, err := w.store.Activate(w.ctx, files, "local:employer", "cli:test", "settings.load")
	if err != nil || res.JobsSkipped != 1 {
		t.Fatalf("Activate = %+v, %v; want exactly one job skipped", res, err)
	}
	var skipped []string
	rows, err := w.pool.Query(w.ctx, `SELECT employer_id FROM jobs WHERE skip_reason IS NOT NULL`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		skipped = append(skipped, id)
	}
	if len(skipped) != 1 || skipped[0] != "7001" {
		t.Errorf("skipped employers = %v, want [7001]", skipped)
	}
}
