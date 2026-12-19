package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/companiesadmin"
)

// companyRoutes is every route of the Companies page, with a body where it takes one.
var companyRoutes = []struct{ method, path, body string }{
	{http.MethodGet, "/v1/admin/companies", ""},
	{http.MethodPost, "/v1/admin/companies", `{"name":"Acme","source":"lever","board":"acme"}`},
	{http.MethodGet, "/v1/admin/companies/export", ""},
	{http.MethodPost, "/v1/admin/companies/lever/acme/activate", ""},
	{http.MethodPost, "/v1/admin/companies/lever/acme/disable", ""},
	{http.MethodPost, "/v1/admin/companies/lever/acme/check", ""},
	{http.MethodPut, "/v1/admin/sources/lever/enabled", `{"enabled":false}`},
}

// fakeCompanies answers what a test sets and counts every call that reached it.
type fakeCompanies struct {
	page   companiesadmin.Companies
	row    companiesadmin.Company
	state  companiesadmin.SourceState
	next   *time.Time
	raw    []byte
	err    error
	admin  uuid.UUID
	calls  int
	called []string
}

type requiredStates struct{}

func (f *fakeCompanies) record(admin uuid.UUID, what string) {
	f.calls++
	f.admin = admin
	f.called = append(f.called, what)
}

func (f *fakeCompanies) List(_ context.Context, admin uuid.UUID) (companiesadmin.Companies, error) {
	f.record(admin, "list")

	return f.page, f.err
}

func (f *fakeCompanies) Add(
	_ context.Context,
	admin uuid.UUID,
	name, site, board string,
) (companiesadmin.Company, error) {
	f.record(admin, "add "+name+" "+site+" "+board)

	return f.row, f.err
}

func (f *fakeCompanies) Activate(
	_ context.Context,
	admin uuid.UUID,
	site, board string,
) (companiesadmin.Company, error) {
	f.record(admin, "activate "+site+" "+board)

	return f.row, f.err
}

func (f *fakeCompanies) Disable(
	_ context.Context,
	admin uuid.UUID,
	site, board string,
) (companiesadmin.Company, error) {
	f.record(admin, "disable "+site+" "+board)

	return f.row, f.err
}

func (f *fakeCompanies) Check(_ context.Context, admin uuid.UUID, site, board string) (*time.Time, error) {
	f.record(admin, "check "+site+" "+board)

	return f.next, f.err
}

func (f *fakeCompanies) SetSourceEnabled(
	_ context.Context, admin uuid.UUID, site string, enabled bool,
) (companiesadmin.SourceState, error) {
	f.record(admin, "source "+site)

	return f.state, f.err
}

func (f *fakeCompanies) Export(_ context.Context, admin uuid.UUID) ([]byte, error) {
	f.record(admin, "export")

	return f.raw, f.err
}

func companiesHandler(svc AdminCompaniesService, paused func(context.Context) bool) http.Handler {
	h, _ := NewHandler(NewServer(nil, WithAdminCompanies(svc)),
		MiddlewaresWithPause(identityAuth(sourcesAdmin), paused, verifiedStates{})...)

	return h
}

// send is a request with a JSON body.
func sendJSON(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func TestAdminCompanies_ListHasTheContractsShape(t *testing.T) {
	at := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	total, latam := 12, 5
	next := at.Add(6 * time.Hour)
	svc := &fakeCompanies{page: companiesadmin.Companies{
		GeneratedAt: at, CooldownHours: 6, PendingCount: 2,
		Tiles: companiesadmin.Tiles{Active: 1, ATSCount: 1, Discovered: 1},
		Companies: []companiesadmin.Company{
			{
				Name: "Acme", Source: "lever", Board: "acme", Origin: "curated", Status: "active", LastOKAt: &at,
				JobsTotal: &total, JobsLatam: &latam, Pending: true,
				Check: &companiesadmin.Check{RequestedAt: at, State: "starting"}, NextCheckAt: &next,
			},
			{Name: "Found", Source: "greenhouse", Board: "found", Origin: "discovered", Status: "discovered"},
		},
	}}

	rec := sendJSON(companiesHandler(svc, nil), http.MethodGet, "/v1/admin/companies", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d: %s", rec.Code, rec.Body)
	}

	var got struct {
		Tiles        map[string]int   `json:"tiles"`
		PendingCount int              `json:"pending_count"`
		Companies    []map[string]any `json:"companies"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}

	if got.Tiles["ats_count"] != 1 || got.PendingCount != 2 || len(got.Companies) != 2 {
		t.Fatalf("body = %s", rec.Body)
	}

	acme := got.Companies[0]
	check, _ := acme["check"].(map[string]any)

	if acme["status"] != "active" || acme["jobs_latam"] != float64(5) || acme["pending"] != true ||
		check["state"] != "starting" || acme["next_check_at"] == nil {
		t.Errorf("acme = %v", acme)
	}

	// A company that never answered carries its counts and dates as explicit nulls, and no check.
	for _, k := range []string{"last_ok_at", "jobs_total", "jobs_latam", "next_check_at"} {
		if v, ok := got.Companies[1][k]; !ok || v != nil {
			t.Errorf("found.%s = %v (present %v), want an explicit null", k, v, ok)
		}
	}

	if _, ok := got.Companies[1]["check"]; ok {
		t.Error("found has a check key")
	}

	if svc.admin != sourcesAdmin.UserID {
		t.Errorf("the service was asked for admin %v, want the caller %v", svc.admin, sourcesAdmin.UserID)
	}
}

func TestAdminCompanies_AddAnswersCreatedWithTheRow(t *testing.T) {
	svc := &fakeCompanies{
		row: companiesadmin.Company{
			Name:    "Acme",
			Source:  "lever",
			Board:   "acme",
			Origin:  "added",
			Status:  "active",
			Pending: true,
		},
	}

	rec := sendJSON(
		companiesHandler(svc, nil),
		http.MethodPost,
		"/v1/admin/companies",
		`{"name":"Acme","source":"lever","board":"acme"}`,
	)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"origin":"added"`) {
		t.Fatalf("POST = %d: %s", rec.Code, rec.Body)
	}

	if len(svc.called) != 1 || svc.called[0] != "add Acme lever acme" {
		t.Errorf("service calls = %v", svc.called)
	}
}

func TestAdminCompanies_ErrorsMapToTheContractsStatuses(t *testing.T) {
	next := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantField  string
		wantReason string
	}{
		{"invalid field", &companiesadmin.InvalidError{Field: "board"}, 400, "invalid", "/board", ""},
		{"exists", companiesadmin.ErrExists, 409, "exists", "", ""},
		{"host site", companiesadmin.ErrHostSite, 422, "host_site", "", ""},
		{"not found", companiesadmin.ErrNotFound, 404, "not_found", "", ""},
		{"unavailable", companiesadmin.ErrUnavailable, 503, "unavailable", "", ""},
		{"a failure", errors.New("boom"), 500, "internal", "", ""},
		{"cooldown", &companiesadmin.ConflictError{Reason: "cooldown", NextAt: &next}, 409, "", "", "cooldown"},
		{"running", &companiesadmin.ConflictError{Reason: "running"}, 409, "", "", "running"},
		{"disabled", &companiesadmin.ConflictError{Reason: "disabled"}, 409, "", "", "disabled"},
	} {
		add := companyRoutes[1]
		rec := sendJSON(companiesHandler(&fakeCompanies{err: tc.err}, nil), add.method, add.path, add.body)
		checkStatus(t, tc.name, rec, tc.wantStatus, tc.wantCode, tc.wantField, tc.wantReason)

		rec = sendJSON(
			companiesHandler(&fakeCompanies{err: tc.err}, nil),
			http.MethodPost,
			"/v1/admin/companies/lever/acme/check",
			"",
		)
		checkStatus(t, tc.name+" (check)", rec, tc.wantStatus, tc.wantCode, tc.wantField, tc.wantReason)
	}
}

func checkStatus(t *testing.T, name string, rec *httptest.ResponseRecorder, status int, code, field, reason string) {
	t.Helper()

	if rec.Code != status {
		t.Fatalf("%s: status %d, want %d: %s", name, rec.Code, status, rec.Body)
	}

	if code != "" {
		e := decodeError(t, rec.Body.Bytes())
		if e.Error.Code != code {
			t.Errorf("%s: error code %s, want %s", name, rec.Body, code)
		}

		if field != "" && (e.Error.Fields == nil || (*e.Error.Fields)[0] != field) {
			t.Errorf("%s: fields %s, want %s", name, rec.Body, field)
		}
	}

	if reason != "" && !strings.Contains(rec.Body.String(), `"reason":"`+reason+`"`) {
		t.Errorf("%s: body %s, want reason %s", name, rec.Body, reason)
	}

	if reason == "cooldown" && !strings.Contains(rec.Body.String(), "next_check_at") {
		t.Errorf("%s: a cooldown without its end: %s", name, rec.Body)
	}
}

func TestAdminCompanies_ActivateDisableCheckAndSourceSwitch(t *testing.T) {
	next := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	svc := &fakeCompanies{
		row: companiesadmin.Company{Name: "Acme", Source: "lever", Board: "acme", Status: "active"}, next: &next,
		state: companiesadmin.SourceState{Source: "lever", Enabled: false, Note: "paused"},
	}
	h := companiesHandler(svc, nil)

	for _, tc := range []struct {
		method, path, body string
		status             int
		contains           string
	}{
		{http.MethodPost, "/v1/admin/companies/lever/acme/activate", "", 200, `"board":"acme"`},
		{http.MethodPost, "/v1/admin/companies/lever/acme/disable", "", 200, `"board":"acme"`},
		{http.MethodPost, "/v1/admin/companies/lever/acme/check", "", 202, `"next_check_at":"2026-12-18T15:00:00Z"`},
		{http.MethodPut, "/v1/admin/sources/lever/enabled", `{"enabled":false}`, 200, `"note":"paused"`},
		{http.MethodPost, "/v1/admin/companies/workday/acme.wd5.myworkdayjobs.com%2FCareers/disable", "", 200, ""},
	} {
		rec := sendJSON(h, tc.method, tc.path, tc.body)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.contains) {
			t.Errorf("%s %s = %d: %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}

	want := "disable workday acme.wd5.myworkdayjobs.com/Careers"
	if svc.called[len(svc.called)-1] != want {
		t.Errorf("the escaped slash of a Workday id was lost: called %q, want %q", svc.called[len(svc.called)-1], want)
	}
}

func TestAdminCompanies_BadBodiesAre400(t *testing.T) {
	h := companiesHandler(&fakeCompanies{}, nil)

	for _, tc := range []struct{ path, method, body string }{
		{"/v1/admin/companies", http.MethodPost, `{"name":"x"`},
		{"/v1/admin/companies", http.MethodPost, `{"name":"x","source":"lever","board":"b","extra":1}`},
		{"/v1/admin/sources/lever/enabled", http.MethodPut, `{"enabled":"yes"}`},
		{"/v1/admin/sources/lever/enabled", http.MethodPut, ``},
	} {
		if rec := sendJSON(h, tc.method, tc.path, tc.body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s %q = %d, want 400", tc.path, tc.body, rec.Code)
		}
	}
}

func TestAdminCompanies_ExportIsAYAMLDownload(t *testing.T) {
	svc := &fakeCompanies{raw: []byte("version: 1\n")}

	rec := sendJSON(companiesHandler(svc, nil), http.MethodGet, "/v1/admin/companies/export", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "version: 1\n" {
		t.Fatalf("GET = %d: %s", rec.Code, rec.Body)
	}

	if ct := rec.Header().Get("Content-Type"); ct != "application/yaml" {
		t.Errorf("Content-Type = %q", ct)
	}

	if cd := rec.Header().Get("Content-Disposition"); !regexp.MustCompile(
		`^attachment; filename="techlatam-pending-\d{4}-\d{2}-\d{2}\.yaml"$`,
	).MatchString(cd) {
		t.Errorf("Content-Disposition = %q", cd)
	}
}

// NFR-002: every new route is refused to a user session, a personal token and an admin session that has not passed its
// second factor, before the service runs.
func TestAdminCompanies_RoutesRefuseUserSessionsTokensAndUnverifiedAdmins(t *testing.T) {
	user := auth.Identity{
		Subject: "user", Method: auth.MethodSession, Status: auth.StatusActive,
		UserID: uuid.MustParse("22222222-2222-2222-2222-222222222222"),
	}
	token := sourcesAdmin
	token.Method = auth.MethodPersonalToken

	for name, tc := range map[string]struct {
		id     auth.Identity
		states auth.FactorStates
		code   string
	}{
		"user session":    {user, verifiedStates{}, "forbidden"},
		"personal token":  {token, verifiedStates{}, "forbidden"},
		"unverified (2F)": {sourcesAdmin, requiredStates{}, "second_factor_required"},
	} {
		for _, rt := range companyRoutes {
			svc := &fakeCompanies{}
			h, _ := NewHandler(
				NewServer(nil, WithAdminCompanies(svc)),
				MiddlewaresWithPause(identityAuth(tc.id), nil, tc.states)...)

			rec := sendJSON(h, rt.method, rt.path, rt.body)
			if rec.Code != http.StatusForbidden || svc.calls != 0 ||
				decodeError(t, rec.Body.Bytes()).Error.Code != tc.code {
				t.Errorf("%s: %s %s = %d (service calls %d), want 403 %s and none: %s",
					name, rt.method, rt.path, rec.Code, svc.calls, tc.code, rec.Body)
			}
		}
	}
}

func (requiredStates) State(context.Context, uuid.UUID, string) (auth.FactorStatus, error) {
	return auth.FactorStatus{State: auth.FactorRequired}, nil
}

// The two reads stay open while the service is paused; every change and the Check do not (a pause stops collection).
func TestAdminCompanies_PauseKeepsTheReadsOpenAndStopsTheChanges(t *testing.T) {
	paused := func(context.Context) bool { return true }

	for _, rt := range companyRoutes {
		svc := &fakeCompanies{}
		rec := sendJSON(companiesHandler(svc, paused), rt.method, rt.path, rt.body)
		read := rt.method == http.MethodGet

		if read && (rec.Code != http.StatusOK || svc.calls != 1) {
			t.Errorf("%s %s while paused = %d (calls %d), want it served", rt.method, rt.path, rec.Code, svc.calls)
		}

		if !read && (rec.Code != http.StatusServiceUnavailable || svc.calls != 0) {
			t.Errorf("%s %s while paused = %d (calls %d), want 503 and none", rt.method, rt.path, rec.Code, svc.calls)
		}
	}
}

func TestAdminCompanies_NotWiredIs501(t *testing.T) {
	h, _ := NewHandler(NewServer(nil), MiddlewaresWithPause(identityAuth(sourcesAdmin), nil, verifiedStates{})...)

	for _, rt := range companyRoutes {
		if rec := sendJSON(h, rt.method, rt.path, rt.body); rec.Code != http.StatusNotImplemented {
			t.Errorf("%s %s = %d, want 501", rt.method, rt.path, rec.Code)
		}
	}
}
