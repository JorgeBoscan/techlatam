// Tests for skip_store.go (WP07 T029-T034): a job a setting removes is stored
// with its reason, never dropped, and every later read of it follows from that.
//
// Integration tests against TEST_DATABASE_URL. The settings sets are invented;
// every job is judged by Upsert with the real settings loader, a parser that
// reads the work mode the source sent, and an evaluator that makes a job open
// to the country codes the source sent. Each skip is paired with a job from
// the same fixture that is not skipped.
package ingest_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const skipLimitsHead = `
run:
  global_concurrency: 20
  per_host_concurrency: 5
  request_timeout: 30s
  task_timeout: 2m
  max_attempts: 3
  excerpt_max_chars: 1200
  user_agent_contact: hola@techlatam.dev
sources:
`

// skipEnv is one test's world: a fresh database, an active settings set, and
// the parsing that reads the facts a test's jobs carry.
type skipEnv struct {
	t       *testing.T
	ctx     context.Context
	q       *store.Queries
	pool    *pgxpool.Pool
	v       *schema.Validator
	set     *settings.Set
	setID   pgtype.UUID
	lim     source.Limits
	parsing ingest.Parsing
	now     time.Time
}

// skipState is a job's stored verdict.
type skipState struct {
	Reason     *settings.Reason
	SetID      string
	Department string
	Language   string
	SetInRow   string // settings_set_id inside the skip_reason document
}

// eligibility is a stored job's work mode, countries and reasons.
type eligibilityRow struct {
	WorkMode  string   `json:"work_mode"`
	Countries []string `json:"countries"`
	Reasons   []string `json:"reasons"`
}

// skipLimits is a limits file with three job sites; each argument is the YAML
// lines (indented four spaces) of that job site's own settings (Get on Board takes none).
func skipLimits(greenhouse, lever string) string {
	return skipLimitsHead + `
  - key: greenhouse
    kind: ats
    host: boards-api.greenhouse.io
    rate: { requests: 10, per: 1s }
` + greenhouse + `
  - key: lever
    kind: ats
    host: api.lever.co
    rate: { requests: 10, per: 1s }
` + lever + `
  - key: getonbrd
    kind: board
    host: www.getonbrd.com
    rate: { requests: 20, per: 5s }
    attribution: Get on Board
`
}

func newSkipEnv(t *testing.T, companiesYAML, limitsYAML string) *skipEnv {
	t.Helper()
	ctx := context.Background()
	q, pool := upsertFreshSchema(ctx, t)
	e := &skipEnv{
		t:    t,
		ctx:  ctx,
		q:    q,
		pool: pool,
		v:    upsertValidator(t),
		now:  time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC),
	}
	e.activate(companiesYAML, limitsYAML)
	return e
}

// parserWithFacts reads the work mode the source sent, and makes a job open to
// the country codes it sent.
func skipParsing(t *testing.T) ingest.Parsing {
	t.Helper()
	p := parsingSample(t)
	p.Parser = fakeParser{version: "skip-parser", parse: func(in parse.Input) parse.Features {
		work := parse.Field{Value: "unknown"}
		if in.WorkMode != "" {
			work = parse.Field{Value: in.WorkMode, Origin: "api"}
		}
		feats := (*parse.Parser)(nil).Parse(parse.Input{}) // every part unknown, no list nil
		feats.WorkMode = work
		return feats
	}}
	p.Evaluator = evaluatorFunc("skip-evaluator", func(in geo.Input) geo.Result {
		if len(in.CountryCodes) == 0 {
			return geo.Result{Eligibility: geo.Eligibility{Status: geo.StatusUnknown, Reasons: []string{"no_place"}}}
		}
		return geo.Result{Eligibility: geo.Eligibility{
			Countries: in.CountryCodes, Status: geo.StatusEligible, Reasons: []string{"place"},
		}}
	})
	return p
}

// skipFS is the settings files of one set: /data-sample's data files, the
// run block and one job-site file per source of limitsYAML, and the company
// entries.
func skipFS(t *testing.T, companiesYAML, limitsYAML string, edits ...func(global map[string]any)) fstest.MapFS {
	t.Helper()
	var old struct {
		Run     map[string]any   `yaml:"run"`
		Sources []map[string]any `yaml:"sources"`
	}
	if err := yaml.Unmarshal([]byte(limitsYAML), &old); err != nil {
		t.Fatalf("limits fixture: %v", err)
	}
	m := runSampleFS(t)
	var global map[string]any
	if err := yaml.Unmarshal(runSampleFile(t, "settings/global.yaml"), &global); err != nil {
		t.Fatal(err)
	}
	global["run"] = old.Run
	for _, edit := range edits {
		edit(global)
	}
	runPutYAML(t, m, "settings/global.yaml", global)
	for _, site := range old.Sources {
		key, _ := site["key"].(string)
		runPutYAML(t, m, "settings/sites/"+key+".yaml", site)
	}
	if strings.TrimSpace(companiesYAML) != "" {
		m["settings/companies/fixture.yaml"] = &fstest.MapFile{Data: []byte(companiesYAML)}
	}
	return m
}

// activate stores the files as a new active settings set and makes it the one
// the env judges by.
func (e *skipEnv) activate(companiesYAML, limitsYAML string, edits ...func(global map[string]any)) settings.Result {
	e.t.Helper()
	s := settings.NewStore(e.pool, e.v)
	res, err := s.Activate(
		e.ctx,
		skipFS(e.t, companiesYAML, limitsYAML, edits...),
		"local:skip-test",
		"cli:test",
		"settings.load",
	)
	if err != nil {
		e.t.Fatalf("activate: %v", err)
	}
	e.set, e.setID, err = s.Active(e.ctx)
	if err != nil {
		e.t.Fatalf("active: %v", err)
	}
	if e.lim, err = source.LimitsFrom(e.set); err != nil {
		e.t.Fatalf("limits: %v", err)
	}
	e.parsing = skipParsing(e.t)
	return res
}

func (e *skipEnv) company(src, board string) pgtype.UUID {
	e.t.Helper()
	if src == "getonbrd" {
		c, err := ingest.RecordBoardEmployer(e.ctx, e.q, src, board)
		if err != nil {
			e.t.Fatal(err)
		}
		return c.ID
	}
	id := ingest.CompanyID(src, board)
	err := e.q.UpsertCompany(e.ctx, store.UpsertCompanyParams{
		ID: id, Name: "Co " + board, Source: src, Board: board, Status: "discovered",
		DiscoveredVia: pgtype.Text{String: "manual", Valid: true},
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

// job is a posting with a work mode and a title.
func skipJob(src, id, title, mode string) source.RawJob {
	return source.RawJob{
		SourceKey: src, ExternalID: id, URL: "https://example.test/" + src + "/" + id, Title: title,
		RawDescription: "An invented posting.", PostedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		EmployerName: map[bool]string{true: "Employer " + id, false: ""}[src == "getonbrd"],
		Attribution: source.Attribution{
			Name: "Invented", Type: "ats_board", URL: "https://example.test/" + src + "/" + id,
			Credit: "", RetrievedAt: time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC),
		},
		Facts: source.Facts{WorkMode: mode, CountryCodes: []string{"CO"}},
	}
}

func (e *skipEnv) upsert(src, board string, raw source.RawJob) ingest.Result {
	e.t.Helper()
	res, err := ingest.Upsert(e.ctx, e.pool, e.v, e.company(src, board), raw, e.lim, e.parsing,
		ingest.WithSettings(e.set, e.setID, e.now))
	if err != nil {
		e.t.Fatalf("Upsert(%s): %v", raw.URL, err)
	}
	return res
}

func (e *skipEnv) state(url string) skipState {
	e.t.Helper()
	var raw []byte
	var setID pgtype.UUID
	var dept, lang pgtype.Text
	err := e.pool.QueryRow(e.ctx,
		`SELECT skip_reason, settings_set_id, department, language FROM jobs WHERE url = $1`, url,
	).Scan(&raw, &setID, &dept, &lang)
	if err != nil {
		e.t.Fatalf("read verdict of %s: %v", url, err)
	}
	s := skipState{SetID: setID.String(), Department: dept.String, Language: lang.String}
	if raw != nil {
		var doc struct {
			settings.Reason
			SetID string `json:"settings_set_id"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			e.t.Fatalf("skip_reason of %s: %v", url, err)
		}
		s.Reason, s.SetInRow = &doc.Reason, doc.SetID
	}
	return s
}

func (e *skipEnv) wantSkipped(url, setting string, layer settings.Layer) {
	e.t.Helper()
	st := e.state(url)
	if st.Reason == nil {
		e.t.Fatalf("%s: not skipped, want %s from %s", url, setting, layer)
	}
	if st.Reason.Setting != setting || st.Reason.Layer != layer {
		e.t.Errorf("%s: reason = %+v, want %s from %s", url, *st.Reason, setting, layer)
	}
	if st.SetInRow != e.setID.String() || st.SetID != e.setID.String() {
		e.t.Errorf("%s: set ids = %q in the reason, %q in the row; want %s", url, st.SetInRow, st.SetID, e.setID)
	}
}

func (e *skipEnv) wantKept(url string) {
	e.t.Helper()
	if st := e.state(url); st.Reason != nil {
		e.t.Errorf("%s: skipped by %+v, want kept", url, *st.Reason)
	} else if st.SetID != e.setID.String() {
		e.t.Errorf("%s: judged by set %s, want %s", url, st.SetID, e.setID)
	}
}

// US1 #1 and #2: the site's list skips an onsite job, and a company's own list
// replaces the site's.
func TestSkip_WorkModeFromSiteAndCompanyReplacement(t *testing.T) {
	const companies = `
- name: Hybrid Co
  match: [{ site: lever, id: hybridco }]
  allowed_work_modes: [remote, hybrid]
`
	e := newSkipEnv(t, companies, skipLimits("", "    allowed_work_modes: [remote]\n"))

	onsite := e.upsert("lever", "plainco", skipJob("lever", "1", "Engineer", "onsite"))
	remote := e.upsert("lever", "plainco", skipJob("lever", "2", "Engineer", "remote"))
	hybridAtHybridCo := e.upsert("lever", "hybridco", skipJob("lever", "3", "Engineer", "hybrid"))
	hybridAtPlainCo := e.upsert("lever", "plainco", skipJob("lever", "4", "Engineer", "hybrid"))

	e.wantSkipped("https://example.test/lever/1", "allowed_work_modes", settings.LayerSite)
	e.wantKept("https://example.test/lever/2")
	e.wantKept("https://example.test/lever/3")
	e.wantSkipped("https://example.test/lever/4", "allowed_work_modes", settings.LayerSite)
	for name, r := range map[string]ingest.Result{"onsite": onsite, "hybridAtPlainCo": hybridAtPlainCo} {
		if !r.Skipped || r.Outcome != ingest.OutcomeStored {
			t.Errorf("%s: Skipped=%v Outcome=%q, want a stored job marked skipped", name, r.Skipped, r.Outcome)
		}
	}
	for name, r := range map[string]ingest.Result{"remote": remote, "hybridAtHybridCo": hybridAtHybridCo} {
		if r.Skipped {
			t.Errorf("%s: marked skipped", name)
		}
	}
}

// US1 #3 and #4: add_ appends to the site's list, a plain list replaces it.
func TestSkip_TitleKeywordsAddAndReplace(t *testing.T) {
	const companies = `
- name: Adds Co
  match: [{ site: greenhouse, id: addsco }]
  add_exclude_title_keywords: [manager]
- name: Replaces Co
  match: [{ site: greenhouse, id: replacesco }]
  exclude_title_keywords: [manager]
`
	e := newSkipEnv(t, companies, skipLimits("    exclude_title_keywords: [intern]\n", ""))

	e.upsert("greenhouse", "addsco", skipJob("greenhouse", "1", "Intern", "remote"))
	e.upsert("greenhouse", "addsco", skipJob("greenhouse", "2", "Engineering Manager", "remote"))
	e.upsert("greenhouse", "otherco", skipJob("greenhouse", "3", "Intern", "remote"))
	e.upsert("greenhouse", "otherco", skipJob("greenhouse", "4", "Engineering Manager", "remote"))
	e.upsert("greenhouse", "replacesco", skipJob("greenhouse", "5", "Intern", "remote"))

	e.wantSkipped("https://example.test/greenhouse/1", "exclude_title_keywords", settings.LayerSite)
	e.wantSkipped("https://example.test/greenhouse/2", "exclude_title_keywords", settings.LayerCompany)
	e.wantSkipped("https://example.test/greenhouse/3", "exclude_title_keywords", settings.LayerSite)
	e.wantKept("https://example.test/greenhouse/4")
	e.wantKept("https://example.test/greenhouse/5")
}

// US1 #5: one company entry matched on two job sites applies on both.
func TestSkip_MultiSiteCompanyAppliesOnBothSites(t *testing.T) {
	const companies = `
- name: Both Co
  match: [{ site: greenhouse, id: bothco }, { site: lever, id: bothco }]
  add_exclude_title_keywords: [manager]
`
	e := newSkipEnv(t, companies, skipLimits("", ""))

	e.upsert("greenhouse", "bothco", skipJob("greenhouse", "1", "Manager", "remote"))
	e.upsert("lever", "bothco", skipJob("lever", "2", "Manager", "remote"))
	e.upsert("lever", "elseco", skipJob("lever", "3", "Manager", "remote"))

	e.wantSkipped("https://example.test/greenhouse/1", "exclude_title_keywords", settings.LayerCompany)
	e.wantSkipped("https://example.test/lever/2", "exclude_title_keywords", settings.LayerCompany)
	e.wantKept("https://example.test/lever/3")
}

// US1 #6 and #7: an ATS board with no entry is not a target; Get on Board is
// still searched, so it has no per-company targets at all.
func TestSkip_TargetsFollowTheEntries(t *testing.T) {
	const companies = `
- name: Listed Co
  match: [{ site: greenhouse, id: listedco }, { site: getonbrd, id: "1234" }]
`
	e := newSkipEnv(t, companies, skipLimits("", ""))
	got := e.set.Targets("greenhouse")
	if len(got) != 1 || got[0].ID != "listedco" {
		t.Errorf("greenhouse targets = %+v, want only listedco", got)
	}
	if got := e.set.Targets("getonbrd"); len(got) != 0 {
		t.Errorf("getonbrd targets = %+v, want none (it is searched)", got)
	}
}

// US1 #8: a company with enabled: false has its Get on Board jobs skipped with
// reason enabled. A Get on Board company entry matches the employer's id
// (spec.md: `getonbrd: 1234`), not its name.
func TestSkip_DisabledCompanySkipsItsBoardJobs(t *testing.T) {
	const companies = `
- name: Paused Co
  match: [{ site: getonbrd, id: "1234" }]
  enabled: false
`
	e := newSkipEnv(t, companies, skipLimits("", ""))
	paused := skipJob("getonbrd", "1", "Engineer", "remote")
	paused.EmployerName, paused.EmployerID = "Some Name", "1234"
	other := skipJob("getonbrd", "2", "Engineer", "remote")
	other.EmployerName, other.EmployerID = "Some Name", "5678" // the same name, another employer

	e.upsert("getonbrd", "Some Name", paused)
	e.upsert("getonbrd", "Some Name", other)

	e.wantSkipped(paused.URL, "enabled", settings.LayerCompany)
	e.wantKept(other.URL)
}

// One reason is recorded when several settings match, by the fixed order of the
// rules (US2 #3): the work mode comes before the title.
func TestSkip_SeveralSettingsGiveTheFirstByOrder(t *testing.T) {
	site := "    allowed_work_modes: [remote]\n    exclude_title_keywords: [intern]\n"
	e := newSkipEnv(t, "", skipLimits("", site))
	for i := 0; i < 3; i++ { // the same every run
		e.upsert("lever", "co", skipJob("lever", "1", "Intern", "onsite"))
		e.wantSkipped("https://example.test/lever/1", "allowed_work_modes", settings.LayerSite)
	}
}

// The department and language the adapter reported are stored with the job.
func TestSkip_StoresDepartmentAndLanguage(t *testing.T) {
	e := newSkipEnv(t, "", skipLimits("    exclude_departments: [sales]\n", ""))
	raw := skipJob("greenhouse", "1", "Account Exec", "remote")
	raw.Facts.Department, raw.Facts.Language = "Sales", "es"
	e.upsert("greenhouse", "co", raw)

	e.wantSkipped(raw.URL, "exclude_departments", settings.LayerSite)
	if st := e.state(raw.URL); st.Department != "Sales" || st.Language != "es" {
		t.Errorf("department, language = %q, %q; want Sales, es", st.Department, st.Language)
	}
}

// A skipped job keeps its eligibility row (it does not change eligibility), and
// a posting the adapter or the store rejects is still rejected, not skipped.
func TestSkip_KeepsFeaturesAndRejectionStaysRejection(t *testing.T) {
	e := newSkipEnv(t, "", skipLimits("", "    allowed_work_modes: [remote]\n"))
	raw := skipJob("lever", "1", "Engineer", "onsite")
	res := e.upsert("lever", "co", raw)
	if !res.Skipped {
		t.Fatal("job not skipped")
	}
	var n int
	err := e.pool.QueryRow(e.ctx,
		`SELECT count(*) FROM job_features WHERE job_id = $1 AND eligibility_json IS NOT NULL`,
		res.JobID).
		Scan(&n)
	if err != nil || n != 1 {
		t.Errorf("eligibility rows of the skipped job = %d (%v), want 1", n, err)
	}

	bad := skipJob("lever", "2", "Engineer", "remote")
	bad.URL = ""
	rej := e.upsert("lever", "co", bad)
	if rej.Outcome != ingest.OutcomeRejected || rej.Skipped {
		t.Errorf(
			"a posting with no url: Outcome=%q Skipped=%v, want rejected and not skipped",
			rej.Outcome,
			rej.Skipped,
		)
	}
}

// T032: an unchanged posting is judged again under a new settings set, and only
// its verdict is rewritten; the posting stays as it was.
func TestSkip_UnchangedPostingFollowsANewSet(t *testing.T) {
	e := newSkipEnv(t, "", skipLimits("", "    allowed_work_modes: [remote]\n"))
	raw := skipJob("lever", "1", "Engineer", "onsite")
	e.upsert("lever", "co", raw)
	e.wantSkipped(raw.URL, "allowed_work_modes", settings.LayerSite)
	before := upsertReadJob(e.ctx, t, e.pool, raw.URL)

	// Set B drops the restriction: the same posting is no longer skipped.
	e.activate("", skipLimits("", ""))
	res := e.upsert("lever", "co", raw)
	if res.Skipped {
		t.Error("the job is still reported skipped under set B")
	}
	e.wantKept(raw.URL)
	after := upsertReadJob(e.ctx, t, e.pool, raw.URL)
	if after.ContentHash != before.ContentHash || after.Title != before.Title {
		t.Errorf("the posting was rewritten: %+v -> %+v", before, after)
	}

	// Set C skips it again, by the title.
	e.activate("", skipLimits("", "    exclude_title_keywords: [engineer]\n"))
	e.upsert("lever", "co", raw)
	e.wantSkipped(raw.URL, "exclude_title_keywords", settings.LayerSite)
}

// The same, with no parser configured: only the settings set changed.
func TestSkip_UnchangedPostingFollowsANewSetWithoutAParser(t *testing.T) {
	e := newSkipEnv(t, "", skipLimits("", "    exclude_title_keywords: [engineer]\n"))
	e.parsing = ingest.Parsing{}
	raw := skipJob("lever", "1", "Engineer", "remote")
	e.upsert("lever", "co", raw)
	e.wantSkipped(raw.URL, "exclude_title_keywords", settings.LayerSite)

	e.activate("", skipLimits("", ""))
	e.parsing = ingest.Parsing{}
	e.upsert("lever", "co", raw)
	e.wantKept(raw.URL)
}

// A skipped job that disappears from its site still closes (the closure
// queries do not look at the verdict).
func TestSkip_ASkippedJobStillClosesWhenItVanishes(t *testing.T) {
	e := newSkipEnv(t, "", skipLimits("", "    allowed_work_modes: [remote]\n"))
	raw := skipJob("lever", "1", "Engineer", "onsite")
	e.upsert("lever", "co", raw)
	for range 2 {
		if err := e.q.BumpMissedRuns(
			e.ctx,
			store.BumpMissedRunsParams{Source: "lever", SeenUrls: []string{}},
		); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.q.CloseMissedJobs(
		e.ctx,
		store.CloseMissedJobsParams{Source: "lever", ClosedAt: pgtype.Timestamptz{Time: e.now, Valid: true}},
	); err != nil {
		t.Fatal(err)
	}
	if row := upsertReadJob(e.ctx, t, e.pool, raw.URL); row.Status != "closed" {
		t.Errorf("status = %q, want closed", row.Status)
	}
}

// T030: a skipped job is never visible.
func TestVisible_SkippedIsNeverVisible(t *testing.T) {
	if !ingest.Visible("open", 0, false) {
		t.Error("Visible(open, 0, false) = false, want true")
	}
	if ingest.Visible("open", 0, true) {
		t.Error("Visible(open, 0, true) = true, want false")
	}
}

// C-009: nothing written for skipped jobs touches added_jobs.
func TestSkip_NeverTouchesAddedJobs(t *testing.T) {
	for _, f := range []string{
		"skip_store.go", "../store/queries/11_skipped.sql", "../store/queries/12_recheck.sql", "../settings/recheck.go",
	} {
		raw, err := os.ReadFile(f) //nolint:gosec // fixed paths
		if os.IsNotExist(err) {
			continue // a file a later part adds
		}
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if strings.Contains(string(raw), "added_jobs") {
			t.Errorf("%s mentions added_jobs (C-009)", f)
		}
	}
}

// FR-022, the ingest half: a description keyword that sits beyond the stored
// excerpt is found by the run, which reads the full text, though the re-check on
// activation (which reads the excerpt alone) cannot see it.
func TestSkip_DescriptionKeywordBeyondTheExcerptIsFoundByTheRun(t *testing.T) {
	e := newSkipEnv(t, "", skipLimits("    exclude_description_keywords: [sponsorship]\n", ""))
	long := skipJob("greenhouse", "1", "Engineer", "remote")
	long.RawDescription = strings.Repeat("An invented sentence about the work. ", 60) + " No sponsorship is offered."
	short := skipJob("greenhouse", "2", "Engineer", "remote")
	short.RawDescription = "An invented sentence about the work."
	e.upsert("greenhouse", "co", long)
	e.upsert("greenhouse", "co", short)

	e.wantSkipped(long.URL, "exclude_description_keywords", settings.LayerSite)
	e.wantKept(short.URL)
	var excerpt string
	if err := e.pool.QueryRow(e.ctx, `SELECT summary FROM jobs WHERE url = $1`, long.URL).Scan(&excerpt); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(excerpt, "sponsorship") {
		t.Fatal("the keyword is inside the excerpt: the fixture does not test what it says")
	}
}

// realParsing is the real parser and gazetteer over /data-sample with the real
// eligibility rules: what the places and work-type settings act on.
func realParsing(t *testing.T) ingest.Parsing {
	t.Helper()
	p := parsingSample(t)
	p.Evaluator = geo.Evaluate
	return p
}

func (e *skipEnv) eligibility(url string) eligibilityRow {
	e.t.Helper()
	var raw []byte
	err := e.pool.QueryRow(e.ctx, `SELECT jf.eligibility_json FROM job_features jf JOIN jobs j ON j.id = jf.job_id
		WHERE j.url = $1`, url).Scan(&raw)
	if err != nil {
		e.t.Fatalf("read eligibility of %s: %v", url, err)
	}
	var row eligibilityRow
	if err := json.Unmarshal(raw, &row); err != nil {
		e.t.Fatal(err)
	}
	return row
}

// US5 #3: the same posting, the same value from the source, two site entries:
// each site's work_mode_map decides the mode, and default_work_mode covers a
// value no map names.
func TestPlaces_WorkModeMapAndDefaultPerSite(t *testing.T) {
	greenhouse := "    work_mode_map: { Flexible: hybrid }\n"
	lever := "    work_mode_map: { Flexible: onsite }\n    default_work_mode: remote\n"
	e := newSkipEnv(t, "", skipLimits(greenhouse, lever))
	e.parsing = realParsing(t)

	flexible := func(src string) source.RawJob { return skipJob(src, "1", "Engineer", "Flexible") }
	other := func(src string) source.RawJob { return skipJob(src, "2", "Engineer", "Somewhere Else") }
	e.upsert("greenhouse", "co", flexible("greenhouse"))
	e.upsert("lever", "co", flexible("lever"))
	e.upsert("greenhouse", "co", other("greenhouse"))
	e.upsert("lever", "co", other("lever"))

	for _, c := range []struct{ url, want string }{
		{flexible("greenhouse").URL, "hybrid"}, {flexible("lever").URL, "onsite"},
		{other("greenhouse").URL, "unknown"}, {other("lever").URL, "remote"},
	} {
		if got := e.eligibility(c.url).WorkMode; got != c.want {
			t.Errorf("%s: work mode %q, want %q", c.url, got, c.want)
		}
	}
}

// US5 #4: excluded_countries on one site skips a job open only to that country;
// the same job on a site without the setting is kept.
func TestPlaces_ExcludedCountriesPerSite(t *testing.T) {
	e := newSkipEnv(t, "", skipLimits("", "    excluded_countries: [VE]\n"))
	e.parsing = realParsing(t)
	venezuela := func(src string) source.RawJob {
		raw := skipJob(src, "1", "Engineer", "remote")
		raw.Facts.Locations, raw.Facts.CountryCodes = []string{"Venezuela"}, nil
		return raw
	}
	e.upsert("lever", "co", venezuela("lever"))
	e.upsert("greenhouse", "co", venezuela("greenhouse"))

	e.wantSkipped(venezuela("lever").URL, "excluded_countries", settings.LayerSite)
	e.wantKept(venezuela("greenhouse").URL)
}

// US5 #5: a site that does not trust the source's country codes places its jobs
// from the text alone.
func TestPlaces_SourceCountryCodesCanBeIgnoredPerSite(t *testing.T) {
	e := newSkipEnv(t, "", skipLimits("", "    use_source_country_codes: false\n"))
	e.parsing = realParsing(t)
	job := func(src string) source.RawJob {
		raw := skipJob(src, "1", "Engineer", "remote")
		raw.Facts.Locations, raw.Facts.CountryCodes = []string{"Remote"}, []string{"CL"}
		return raw
	}
	e.upsert("greenhouse", "co", job("greenhouse"))
	e.upsert("lever", "co", job("lever"))

	if got := e.eligibility(job("greenhouse").URL).Countries; len(got) != 1 || got[0] != "CL" {
		t.Errorf("a site that trusts the codes: countries %v, want [CL]", got)
	}
	if got := e.eligibility(job("lever").URL).Countries; len(got) != 0 {
		t.Errorf("a site that ignores the codes: countries %v, want none", got)
	}
}

// Aliases of one site apply to its jobs only (US5, FR-006).
func TestPlaces_AliasesPerSite(t *testing.T) {
	e := newSkipEnv(t, "", skipLimits("", "    aliases: { Narnia: Chile }\n"))
	e.parsing = realParsing(t)
	job := func(src string) source.RawJob {
		raw := skipJob(src, "1", "Engineer", "remote")
		raw.Facts.Locations, raw.Facts.CountryCodes = []string{"Narnia"}, nil
		return raw
	}
	e.upsert("lever", "co", job("lever"))
	e.upsert("greenhouse", "co", job("greenhouse"))

	if got := e.eligibility(job("lever").URL).Countries; len(got) != 1 || got[0] != "CL" {
		t.Errorf("the site with the alias: countries %v, want [CL]", got)
	}
	if got := e.eligibility(job("greenhouse").URL).Countries; len(got) != 0 {
		t.Errorf("a site without it: countries %v, want none", got)
	}
}

// US5 #6: the remote words are the set's. Without "teletrabajo" among them, "Teletrabajo"
// is a place that does not resolve; with it in the set again, it is wording. The word is not "remoto" since v1-04:
// "Remoto" is also a work-mode word of the rules, and a part that is only a work-mode word is no place whatever the
// set's remote words say.
func TestPlaces_RemoteWordsComeFromTheSet(t *testing.T) {
	without := func(g map[string]any) {
		all, _ := g["words"].(map[string]any)
		words, _ := all["remote"].(map[string]any)
		for _, lang := range []string{"es", "pt"} {
			kept := []any{}
			list, _ := words[lang].([]any)
			for _, w := range list {
				if w != "teletrabajo" {
					kept = append(kept, w)
				}
			}
			words[lang] = kept
		}
	}
	job := skipJob("lever", "1", "Engineer", "remote")
	job.Facts.Locations, job.Facts.CountryCodes = []string{"Teletrabajo - Chile"}, nil

	e := newSkipEnv(t, "", skipLimits("", ""))
	e.activate("", skipLimits("", ""), without)
	e.parsing = realParsing(t)
	e.upsert("lever", "co", job)
	if got := e.eligibility(job.URL).Reasons; !contains(got, "unresolved_place") {
		t.Errorf("teletrabajo missing from the words: reasons %v, want unresolved_place", got)
	}

	e.activate("", skipLimits("", ""))
	e.parsing = realParsing(t)
	job.RawDescription = "A changed posting, so that it is read again."
	e.upsert("lever", "co", job)
	got := e.eligibility(job.URL)
	if contains(got.Reasons, "unresolved_place") || len(got.Countries) != 1 || got.Countries[0] != "CL" {
		t.Errorf("teletrabajo among the words: %+v, want [CL] and no unresolved place", got)
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// US5 #1 and #2 need new rule logic in the location rules (the maintainer's):
// see internal/geo/settings_test.go. They are listed here so the scenarios stay
// together.
func TestPlaces_DefaultCountryAndRemoteWithoutPlace(t *testing.T) {
	greenhouse := "    default_country: CO\n"
	lever := "    remote_without_place: worldwide\n    default_country: CO\n"
	e := newSkipEnv(t, "", skipLimits(greenhouse, lever))
	e.parsing = realParsing(t)
	placeless := func(src, mode string) source.RawJob {
		job := skipJob(src, "1", "Engineer", mode)
		job.Facts.Locations, job.Facts.CountryCodes = nil, nil
		return job
	}
	e.upsert("greenhouse", "co", placeless("greenhouse", "onsite"))
	e.upsert("lever", "co", placeless("lever", "remote"))

	// US5 #1: a job that names no place gets the site's default country, recorded as coming from the setting.
	got := e.eligibility(placeless("greenhouse", "onsite").URL)
	if !slices.Equal(got.Countries, []string{"CO"}) || !contains(got.Reasons, "default_country") {
		t.Errorf(
			"default_country CO: countries %v, reasons %v; want [CO] and default_country",
			got.Countries,
			got.Reasons,
		)
	}
	// US5 #2: a remote job with no place is open worldwide under remote_without_place: worldwide, even when the
	// same site also sets default_country (remote_without_place decides for a remote job).
	if got := e.eligibility(placeless("lever", "remote").URL); len(got.Countries) < 2 ||
		contains(got.Reasons, "default_country") {
		t.Errorf("worldwide: countries %v, reasons %v, want every country", got.Countries, got.Reasons)
	}
	// A place the job names beats the setting, and so does a usable source country code.
	named := placeless("greenhouse", "onsite")
	named.ExternalID, named.URL, named.Facts.Locations = "2", "https://example.test/greenhouse/2", []string{"Chile"}
	coded := placeless("greenhouse", "onsite")
	coded.ExternalID, coded.URL, coded.Facts.CountryCodes = "3", "https://example.test/greenhouse/3", []string{"AR"}
	e.upsert("greenhouse", "co", named)
	e.upsert("greenhouse", "co", coded)
	for _, tc := range []struct{ url, want string }{{named.URL, "CL"}, {coded.URL, "AR"}} {
		if got := e.eligibility(
			tc.url,
		); !slices.Equal(got.Countries, []string{tc.want}) ||
			contains(got.Reasons, "default_country") {
			t.Errorf(
				"%s: countries %v, reasons %v, want [%s] without default_country",
				tc.url,
				got.Countries,
				got.Reasons,
				tc.want,
			)
		}
	}
}
