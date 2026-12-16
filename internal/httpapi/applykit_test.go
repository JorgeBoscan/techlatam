package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/applykit"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/reports"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

const (
	adminBearer  = "dev-admin"
	examplePlace = "example-owner/example-data"
)

type fixedGlobal struct{ g settings.Global }

// kitFixture is the real handler chain with the Apply kit and the report routes, and a twin handler where a
// personal token of a real user stands in for authentication.
type kitFixture struct {
	*apiFixture
	token    http.Handler // the personal token's handler
	tokenID  uuid.UUID
	adminTok http.Handler // a personal token that claims admin
}

func (f fixedGlobal) ActiveGlobal(context.Context) (settings.Global, error) { return f.g, nil }

func newKitFixture(t *testing.T, perDay int, rulesURL string) *kitFixture {
	t.Helper()

	f := newAPI(t, 24*time.Hour)

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	ranker, err := match.Load(os.DirFS("../../data-sample"), v)
	if err != nil {
		t.Fatal(err)
	}

	profiles := profile.NewService(f.pool, v, testCooldown, 24*time.Hour)
	jobsSvc := jobs.NewService(queries(f.pool), profiles, jobs.FixedScoring(ranker))
	global := fixedGlobal{settings.Global{
		ReportsPerDay:  perDay,
		ApplyChecklist: []settings.Step{{EN: "Read the posting", ES: "Lee la oferta", PT: "Leia a vaga"}},
	}}

	build := func(authn MiddlewareFunc) http.Handler {
		srv := NewServer(queries(f.pool), WithProfiles(profiles), WithJobs(jobsSvc),
			WithApplyKit(applykit.NewService(jobsSvc, global)),
			WithReports(reports.NewService(f.pool, jobsSvc, global), rulesURL))
		h, _ := NewHandler(srv, MiddlewaresWithPause(authn, nil, verifiedStates{})...)

		return h
	}

	f.h = build(realAuth(f.pool, auth.Uncapped{}))

	tokenUser := uuid.New()
	if _, err = f.pool.Exec(context.Background(), "INSERT INTO users (id, email) VALUES ($1, $2)", tokenUser,
		tokenUser.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}

	if _, err = profiles.SetProfile(context.Background(), tokenUser, json.RawMessage(
		`{"schema":"profile.v1","role_families":["engineering"],"target_titles":["Backend Engineer"],`+
			`"seniority":"senior","skills":[{"name":"Go"}],"languages":[{"code":"en","level":"B2"}],`+
			`"location":{"country":"CL"},"work_modes":["remote"]}`,
	)); err != nil {
		t.Fatal(err)
	}

	id := auth.Identity{UserID: tokenUser, Subject: "tok", Method: auth.MethodPersonalToken, Status: auth.StatusActive}

	return &kitFixture{
		apiFixture: f, tokenID: tokenUser, token: build(identityAuth(id)),
		adminTok: build(identityAuth(auth.Identity{UserID: tokenUser, Method: auth.MethodPersonalToken, Admin: true,
			Status: auth.StatusActive})),
	}
}

func (f *kitFixture) as(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()

	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+userToken)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func (f *kitFixture) asAdmin(method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()

	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+adminBearer)

	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)

	return rec
}

func (f *kitFixture) seedKitJob() uuid.UUID {
	f.t.Helper()

	id := f.seedFeatures("Senior Backend Engineer", "Go and Rust", nil, parse.Features{
		WorkMode: parse.Field{Value: "remote"}, Seniority: parse.Field{Value: "senior"},
		Skills: parse.Skills{Required: []parse.Field{{Value: "Go"}, {Value: "Rust"}}},
	})

	if _, err := f.pool.Exec(
		context.Background(),
		`UPDATE jobs SET application_questions_json = '[{"label":"Why us?","required":true}]' WHERE id = $1`,
		id,
	); err != nil {
		f.t.Fatal(err)
	}

	return id
}

func TestApplyKit_MeetsMissingQuestionsAndChecklistInTheRequestsLanguage(t *testing.T) {
	f := newKitFixture(t, 20, "")
	f.saveProfile()
	job := f.seedKitJob()

	rec := f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs/"+job.String()+"/apply-kit?locale=es", "")

	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}

	var kit ApplyKit
	if err := json.Unmarshal(rec.Body.Bytes(), &kit); err != nil {
		t.Fatal(err)
	}

	got := func(items []KitItem) []string {
		out := []string{}

		for _, it := range items {
			if it.Kind == KitItemKindSkill {
				out = append(out, it.Label)
			}
		}

		return out
	}

	if m, c := got(kit.Meets), got(kit.ToConfirm); strings.Join(m, ",") != "Go" || strings.Join(c, ",") != "Rust" {
		t.Errorf("meets %v, to_confirm %v", m, c)
	}

	if len(kit.Questions) != 1 || kit.Questions[0].Label != "Why us?" || !kit.Questions[0].Required {
		t.Errorf("questions = %+v", kit.Questions)
	}

	if len(kit.Checklist) != 1 || kit.Checklist[0] != "Lee la oferta" {
		t.Errorf("checklist = %v, want the Spanish step", kit.Checklist)
	}

	if kit.Job.Source.Name == "" || kit.OfficialUrl != kit.Job.Source.Url {
		t.Errorf("job source = %+v, official_url = %q", kit.Job.Source, kit.OfficialUrl)
	}

	f.mustSend(http.StatusNotFound, http.MethodGet, "/v1/jobs/"+uuid.NewString()+"/apply-kit", "")
}

func TestApplyKitAndReport_NoProfileIs409ProfileRequired(t *testing.T) {
	f := newKitFixture(t, 2, "")
	job := f.seedKitJob()

	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/jobs/" + job.String() + "/apply-kit", ""},
		{http.MethodPost, "/v1/jobs/" + job.String() + "/reports", `{"problem":"salary"}`},
	} {
		rec := f.as(f.h, c.method, c.path, c.body)
		if rec.Code != http.StatusConflict || errBody(t, rec).Error.Code != "profile_required" {
			t.Errorf("%s %s with no profile = %d %s, want 409 profile_required", c.method, c.path, rec.Code,
				rec.Body.String())
		}
	}
}

func TestReport_ClosedHidesTheJobAndRefusalsAreMapped(t *testing.T) {
	f := newKitFixture(t, 2, "")
	f.saveProfile()
	job := f.seedKitJob()
	path := "/v1/jobs/" + job.String() + "/reports"

	f.mustSend(http.StatusBadRequest, http.MethodPost, path, `{"problem":"spam"}`)
	f.mustSend(http.StatusBadRequest, http.MethodPost, path, `{"problem":"salary","extra":1}`)
	// The details note is gone from the contract: a body that still sends one is refused like any unknown field.
	f.mustSend(http.StatusBadRequest, http.MethodPost, path, `{"problem":"salary","note":"pay is off"}`)
	f.mustSend(http.StatusNotFound, http.MethodPost, "/v1/jobs/"+uuid.NewString()+"/reports", `{"problem":"salary"}`)

	rec := f.mustSend(http.StatusCreated, http.MethodPost, path, `{"problem":"closed"}`)

	var filed JobReportFiled
	if err := json.Unmarshal(rec.Body.Bytes(), &filed); err != nil || !filed.Hidden || filed.Id == uuid.Nil {
		t.Fatalf("filed = %+v, %v", filed, err)
	}

	for _, j := range decodeList(t, f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs", "").Body).Jobs {
		if j.Id == job {
			t.Error("the reported job is still in the reporter's list")
		}
	}

	// One report per user per job: the repeat is a 409 and does not use up the day's cap of 2.
	if got := f.mustSend(
		http.StatusConflict,
		http.MethodPost,
		path,
		`{"problem":"salary"}`,
	); errBody(
		t,
		got,
	).Error.Code !=
		"already_reported" {
		t.Errorf("409 body = %s", got.Body)
	}

	f.mustSend(
		http.StatusCreated,
		http.MethodPost,
		"/v1/jobs/"+f.seedKitJob().String()+"/reports",
		`{"problem":"salary"}`,
	)

	if got := f.mustSend(http.StatusTooManyRequests, http.MethodPost, "/v1/jobs/"+f.seedKitJob().String()+"/reports",
		`{"problem":"other"}`); errBody(t, got).Error.Code != "rate_limited" {
		t.Errorf("429 body = %s", got.Body)
	}
}

// The job answer carries the caller's own report date, so the page can say "You reported this job".
func TestReport_JobCarriesReportedAt(t *testing.T) {
	f := newKitFixture(t, 5, "")
	f.saveProfile()
	job := f.seedKitJob()
	get := func() map[string]any {
		var m map[string]any
		if err := json.Unmarshal(f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs/"+job.String(), "").Body.Bytes(),
			&m); err != nil {
			t.Fatal(err)
		}

		return m
	}

	if _, has := get()["reported_at"]; has {
		t.Fatal("reported_at before any report")
	}

	f.mustSend(http.StatusCreated, http.MethodPost, "/v1/jobs/"+job.String()+"/reports", `{"problem":"salary"}`)

	if at, _ := get()["reported_at"].(string); at == "" {
		t.Errorf("job after a report = %v, want reported_at", get())
	}
}

// Apply kit and reports are open to personal tokens (MCP and scripts).
func TestApplyKitAndReports_WorkWithAPersonalToken(t *testing.T) {
	f := newKitFixture(t, 20, "")
	job := f.seedKitJob()

	if rec := f.as(f.token, http.MethodGet, "/v1/jobs/"+job.String()+"/apply-kit", ""); rec.Code != http.StatusOK {
		t.Errorf("apply-kit with a personal token: %d %s", rec.Code, rec.Body)
	}

	if rec := f.as(f.token, http.MethodPost, "/v1/jobs/"+job.String()+"/reports", `{"problem":"role"}`); rec.Code !=
		http.StatusCreated {
		t.Errorf("report with a personal token: %d %s", rec.Code, rec.Body)
	}
}

// Admin tier (FULL, privacy/auth path): every report-review route refuses a user session, a personal token (even
// one claiming admin) and no credentials, and works for an admin session.
func TestAdminReports_OnlyAnAdminSessionGetsIn(t *testing.T) {
	f := newKitFixture(t, 20, reports.RulesURL(examplePlace, "main"))
	zero := uuid.Nil.String()

	for _, route := range [][3]string{
		{http.MethodGet, "/v1/admin/reports", ""},
		{http.MethodPost, "/v1/admin/reports/" + zero + "/resolve", `{"outcome":"resolved"}`},
	} {
		if rec := call(f.h, route[0], route[1], ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s with no credentials: %d, want 401", route[0], route[1], rec.Code)
		}

		if rec := f.as(f.h, route[0], route[1], route[2]); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s as a user session: %d, want 403", route[0], route[1], rec.Code)
		}

		tokens := map[string]http.Handler{"personal token": f.token, "personal token claiming admin": f.adminTok}
		for name, h := range tokens {
			if rec := f.as(h, route[0], route[1], route[2]); rec.Code != http.StatusForbidden {
				t.Errorf("%s %s with a %s: %d, want 403", route[0], route[1], name, rec.Code)
			}
		}
	}

	if rec := f.asAdmin(http.MethodGet, "/v1/admin/reports", ""); rec.Code != http.StatusOK {
		t.Errorf("admin list: %d %s", rec.Code, rec.Body)
	}
}

func TestAdminReports_ListGroupsResolveAndAudit(t *testing.T) {
	f := newKitFixture(t, 20, reports.RulesURL(examplePlace, "main"))
	f.saveProfile()
	job := f.seedKitJob()
	f.mustSend(http.StatusCreated, http.MethodPost, "/v1/jobs/"+job.String()+"/reports", `{"problem":"salary"}`)

	// a second reporter (one report per user per job): the personal token's user
	if rec := f.as(f.token, http.MethodPost, "/v1/jobs/"+job.String()+"/reports", `{"problem":"salary"}`); rec.Code !=
		http.StatusCreated {
		t.Fatalf("second user's report = %d %s", rec.Code, rec.Body)
	}

	rec := f.asAdmin(http.MethodGet, "/v1/admin/reports?status=open", "")

	var list AdminReportList
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Groups) != 1 {
		t.Fatalf("list = %s, %v", rec.Body, err)
	}

	g := list.Groups[0]
	if g.Reports != 2 || g.Problem != ReportProblem("salary") || g.Title != "Senior Backend Engineer" ||
		g.JobNow == nil ||
		g.Snapshot["title"] != "Senior Backend Engineer" {
		t.Errorf("group = %+v", g)
	}

	if list.RulesUrl == nil || *list.RulesUrl != "https://github.com/example-owner/example-data/tree/main/parsing" {
		t.Errorf("rules_url = %v", list.RulesUrl)
	}

	rec = f.asAdmin(http.MethodGet, "/v1/admin/reports?status=bogus", "")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad status: %d", rec.Code)
	}

	resolve := "/v1/admin/reports/" + job.String() + "/resolve"
	if rec = f.asAdmin(http.MethodPost, resolve, `{"outcome":"nope"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad outcome: %d", rec.Code)
	}

	if rec = f.asAdmin(http.MethodPost, resolve, `{"outcome":"resolved"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("resolve: %d %s", rec.Code, rec.Body)
	}

	if rec = f.asAdmin(http.MethodPost, resolve, `{"outcome":"resolved"}`); rec.Code != http.StatusNotFound {
		t.Errorf("resolve again: %d, want 404", rec.Code)
	}

	var audits int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM admin_audit WHERE action = 'report.resolve' AND target_id = $1`, job.String()).
		Scan(&audits); err != nil || audits != 1 {
		t.Errorf("audit rows = %d, %v; want exactly 1", audits, err)
	}
}

func TestAdminReports_NoRulesURLWhenNoRepositoryIsConfigured(t *testing.T) {
	f := newKitFixture(t, 20, "")

	var list AdminReportList
	if err := json.Unmarshal(f.asAdmin(http.MethodGet, "/v1/admin/reports", "").Body.Bytes(), &list); err != nil ||
		list.RulesUrl != nil {
		t.Errorf("rules_url = %v, %v; want it left out", list.RulesUrl, err)
	}
}

// v0-40 FR-004: the kit item carries its canonical value and level for the website; a skill line carries neither.
func TestKitItems_CarryTheCanonicalValueAndLevel(t *testing.T) {
	got := kitItems([]applykit.Item{
		{Kind: applykit.KindLanguage, Label: "English C1", Value: "en", Level: "C1"},
		{Kind: applykit.KindSkill, Label: "Go"},
	})

	if v := got[0].Value; v == nil || *v != "en" {
		t.Errorf("language value = %v, want en", v)
	}

	if l := got[0].Level; l == nil || *l != "C1" {
		t.Errorf("language level = %v, want C1", l)
	}

	if got[1].Value != nil || got[1].Level != nil {
		t.Errorf("skill line = %+v, want no value and no level", got[1])
	}

	raw, _ := json.Marshal(got[1])
	if strings.Contains(string(raw), "value") || strings.Contains(string(raw), "level") {
		t.Errorf("skill json = %s, want the optional fields left out", raw)
	}
}
