package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/cvstats"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	cvStatsPath  = "/v1/cv-statistics/consent"
	cvStatsAdmin = "/v1/admin/usage/cv-statistics?days=30"
	cvStatsText  = "2026-12-stats-1"
)

// cvStatsRig is the real handler chain over the lane database with the real CV statistics service. version is the
// consent text version in force ("" = unavailable); paused turns the service pause on.
type cvStatsRig struct {
	pool    *pgxpool.Pool
	rec     *auditFailingStore
	session http.Handler
	token   http.Handler
	version string
	paused  bool
}

// auditFailingStore fails the audit insert on demand and counts the figure reads.
type auditFailingStore struct {
	*store.Queries
	failAudit bool
	reads     int
}

func (a *auditFailingStore) CreateAdminAuditEntry(
	ctx context.Context, arg store.CreateAdminAuditEntryParams,
) (store.CreateAdminAuditEntryRow, error) {
	if a.failAudit {
		return store.CreateAdminAuditEntryRow{}, errors.New("audit refused")
	}

	return a.Queries.CreateAdminAuditEntry(ctx, arg)
}

func (a *auditFailingStore) CVStatisticsConsentingAt(
	ctx context.Context, arg store.CVStatisticsConsentingAtParams,
) (int64, error) {
	a.reads++

	return a.Queries.CVStatisticsConsentingAt(ctx, arg)
}

func (a *auditFailingStore) CVStatisticsApplications(
	ctx context.Context, arg store.CVStatisticsApplicationsParams,
) ([]store.CVStatisticsApplicationsRow, error) {
	a.reads++

	return a.Queries.CVStatisticsApplications(ctx, arg)
}

func newCVStatsRig(t *testing.T) *cvStatsRig {
	t.Helper()

	pool := testPool(t)
	if _, err := pool.Exec(context.Background(), "TRUNCATE admin_audit CASCADE"); err != nil {
		t.Fatal(err)
	}

	r := &cvStatsRig{pool: pool, rec: &auditFailingStore{Queries: queries(pool)}, version: cvStatsText}

	svc, err := cvstats.New(cvstats.Config{
		Store:          r.rec,
		Version:        func(context.Context) string { return r.version },
		Excluded:       func(context.Context) ([]string, error) { return []string{auth.DevAdminEmail}, nil },
		MinGroup:       func(context.Context) int { return 20 },
		MaxPersonShare: func(context.Context) int { return 50 },
		Vocabulary: func(context.Context) ([]string, []string, error) {
			return []string{"data", "design"}, []string{"junior", "senior"}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	paused := func(context.Context) bool { return r.paused }
	srv := func() *Server { return NewServer(queries(pool), WithCVStatistics(svc)) }
	r.session, _ = NewHandler(srv(), MiddlewaresWithPause(realAuth(pool, auth.Uncapped{}), paused, verifiedStates{})...)
	r.token, _ = NewHandler(srv(), MiddlewaresWithPause(identityAuth(tokenIdentity), paused, verifiedStates{})...)

	for _, bearer := range []string{"dev-user", "dev-admin"} {
		if rec := send(r.session, "GET", "/v1/me", bearer, ""); rec.Code != http.StatusOK {
			t.Fatalf("sign-in %s: %d", bearer, rec.Code)
		}
	}

	return r
}

func (r *cvStatsRig) rows(t *testing.T, sql string) int {
	t.Helper()

	var n int
	if err := r.pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func (r *cvStatsRig) consentRows(t *testing.T) int {
	return r.rows(t, "SELECT count(*) FROM consents WHERE purpose = 'cv_statistics'")
}

func (r *cvStatsRig) auditRows(t *testing.T) int {
	return r.rows(
		t,
		"SELECT count(*) FROM admin_audit WHERE action = 'usage.view' AND details_json->>'tab' = 'cv_statistics'",
	)
}

func decodeConsent(t *testing.T, body []byte) cvstats.ConsentState {
	t.Helper()

	var st cvstats.ConsentState
	if err := json.Unmarshal(body, &st); err != nil {
		t.Fatal(err)
	}

	return st
}

// Grant, read, repeat, withdraw: the state shows the version, a repeat grant adds no row, a withdrawal appends one, and
// GET /v1/me/consents lists the cv_statistics rows.
func TestCVStatisticsConsent_GrantReadRepeatWithdraw(t *testing.T) {
	r := newCVStatsRig(t)

	rec := send(r.session, "GET", cvStatsPath, "dev-user", "")
	if st := decodeConsent(t, rec.Body.Bytes()); rec.Code != 200 || st.Granted || st.CurrentTextVersion != cvStatsText {
		t.Fatalf("new account: %d %s", rec.Code, rec.Body)
	}

	for range 2 {
		if rec = send(r.session, "POST", cvStatsPath, "dev-user", ""); rec.Code != http.StatusNoContent {
			t.Fatalf("POST = %d %s", rec.Code, rec.Body)
		}
	}

	rec = send(r.session, "GET", cvStatsPath, "dev-user", "")
	if st := decodeConsent(
		t,
		rec.Body.Bytes(),
	); !st.Granted || st.TextVersion == nil ||
		*st.TextVersion != cvStatsText {
		t.Fatalf("after granting: %s", rec.Body)
	}

	if n := r.consentRows(t); n != 1 {
		t.Errorf("a repeat grant left %d rows, want 1", n)
	}

	if rec = send(r.session, "DELETE", cvStatsPath, "dev-user", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d %s", rec.Code, rec.Body)
	}

	if n := r.rows(t, "SELECT count(*) FROM consents WHERE purpose = 'cv_statistics' AND granted = false"); n != 1 {
		t.Errorf("%d withdrawal rows, want 1", n)
	}

	if st := decodeConsent(t, send(r.session, "GET", cvStatsPath, "dev-user", "").Body.Bytes()); st.Granted {
		t.Error("still granted after the withdrawal")
	}

	list := getConsents(t, r.session, "dev-user")
	if len(list.Consents) != 2 || list.Consents[0].Purpose != ConsentRecordPurposeCvStatistics {
		t.Errorf("GET /v1/me/consents = %+v, want the two cv_statistics rows", list.Consents)
	}
}

// Fail closed (consent, FULL): without a text version GET and POST are 503 `unavailable` and write nothing, and DELETE
// is still 204.
func TestCVStatisticsConsent_FailsClosedWithoutATextVersion(t *testing.T) {
	r := newCVStatsRig(t)
	r.version = ""

	for _, m := range []string{"GET", "POST"} {
		rec := send(r.session, m, cvStatsPath, "dev-user", "")
		if rec.Code != http.StatusServiceUnavailable || decodeError(t, rec.Body.Bytes()).Error.Code != "unavailable" {
			t.Errorf("%s = %d %s, want 503 unavailable", m, rec.Code, rec.Body)
		}
	}

	if n := r.consentRows(t); n != 0 {
		t.Errorf("an unavailable consent wrote %d rows", n)
	}

	if rec := send(r.session, "DELETE", cvStatsPath, "dev-user", ""); rec.Code != http.StatusNoContent {
		t.Errorf("DELETE = %d %s, want 204", rec.Code, rec.Body)
	}
}

// Auth (consent, FULL): a personal token gets 403 on all three routes and writes nothing; no sign-in is 401.
// Mutation: removing the session check in cvStatsSession fails here.
func TestCVStatisticsConsent_RefusesTokensAndAnonymous(t *testing.T) {
	r := newCVStatsRig(t)

	for _, m := range []string{"GET", "POST", "DELETE"} {
		rec := send(r.token, m, cvStatsPath, "", "")
		if rec.Code != http.StatusForbidden || decodeError(t, rec.Body.Bytes()).Error.Code != "forbidden" {
			t.Errorf("personal token %s = %d %s, want 403 forbidden", m, rec.Code, rec.Body)
		}

		if rec = send(r.session, m, cvStatsPath, "", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("anonymous %s = %d, want 401", m, rec.Code)
		}
	}

	if n := r.consentRows(t); n != 0 {
		t.Errorf("refused calls wrote %d rows", n)
	}

	// Positive control: the same routes answer a session.
	if rec := send(r.session, "POST", cvStatsPath, "dev-user", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("session POST = %d", rec.Code)
	}
}

// Privacy only while paused (maintainer, 2026-12-18): granting is closed (503 service_paused), the state read and the
// withdrawal are served. Mutation: removing the DELETE entry from pauseAllowlist fails here.
func TestCVStatisticsConsent_OnlyWithdrawalAndTheReadWorkWhilePaused(t *testing.T) {
	r := newCVStatsRig(t)

	if rec := send(r.session, "POST", cvStatsPath, "dev-user", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("grant before the pause = %d", rec.Code)
	}

	r.paused = true

	if rec := send(r.session, "POST", cvStatsPath, "dev-user", ""); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("paused POST = %d, want 503", rec.Code)
	}

	if rec := send(r.session, "GET", cvStatsPath, "dev-user", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"granted":true`) {
		t.Errorf("paused GET = %d %s, want 200 with the grant", rec.Code, rec.Body)
	}

	if rec := send(r.session, "DELETE", cvStatsPath, "dev-user", ""); rec.Code != http.StatusNoContent {
		t.Errorf("paused DELETE = %d %s, want 204", rec.Code, rec.Body)
	}

	if rec := send(
		r.session,
		"GET",
		cvStatsPath,
		"dev-user",
		"",
	); !strings.Contains(
		rec.Body.String(),
		`"granted":false`,
	) {
		t.Errorf("after the paused withdrawal GET = %s, want granted false", rec.Body)
	}

	if n := r.consentRows(t); n != 2 {
		t.Errorf("%d consent rows, want the grant and the withdrawal", n)
	}
}

// Admin tier (FULL): the figures are for an admin session only; every refused caller leaves no audit row and no figure
// read. Mutation: serving the route without AdminGuard (or to a personal token) fails here.
func TestAdminCVStatistics_RefusesEveryoneButAnAdminSession(t *testing.T) {
	r := newCVStatsRig(t)

	for _, tc := range []struct {
		name   string
		h      http.Handler
		bearer string
		want   int
	}{
		{"no header", r.session, "", http.StatusUnauthorized},
		{"invalid token", r.session, "nonsense", http.StatusUnauthorized},
		{"user session", r.session, "dev-user", http.StatusForbidden},
		{"personal token (admin claimed)", r.token, "", http.StatusForbidden},
	} {
		if rec := send(tc.h, "GET", cvStatsAdmin, tc.bearer, ""); rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", tc.name, rec.Code, rec.Body, tc.want)
		}
	}

	if n, reads := r.auditRows(t), r.rec.reads; n != 0 || reads != 0 {
		t.Errorf("refused calls wrote %d audit rows and read %d times, want 0 and 0", n, reads)
	}

	// Positive control: an admin session is answered, with one audit row.
	rec := send(r.session, "GET", cvStatsAdmin, "dev-admin", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("admin session = %d %s", rec.Code, rec.Body)
	}

	if n := r.auditRows(t); n != 1 {
		t.Errorf("%d audit rows after one admin view, want 1", n)
	}
}

// The admin body is the contract's: its keys are exactly the schema's, the cut cells are {lt: 20}, the lists are
// arrays, and the old applicants and role lists are gone.
func TestAdminCVStatistics_BodyMatchesTheContract(t *testing.T) {
	r := newCVStatsRig(t)

	rec := send(r.session, "GET", cvStatsAdmin, "dev-admin", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	var got map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}

	for _, k := range []string{
		"generated_at", "days", "min_group", "consenting_users", "previous_consenting_users", "users", "current",
		"previous", "tailored", "not_tailored", "by_skill", "by_role_seniority",
	} {
		if _, ok := got[k]; !ok {
			t.Errorf("the body lacks %q: %s", k, rec.Body)
		}
	}

	for _, k := range []string{"applicants", "by_role_family", "by_seniority"} {
		if _, ok := got[k]; ok {
			t.Errorf("the body still has %q: %s", k, rec.Body)
		}
	}

	if len(got) != 12 || string(got["consenting_users"]) != `{"lt":20}` || string(got["by_skill"]) != "[]" ||
		!strings.Contains(string(got["tailored"]), `"people":{"lt":20}`) || string(got["days"]) != "30" ||
		string(got["current"]) != `{"applied":{"lt":20},"interview":{"lt":20},"offer":{"lt":20}}` {
		t.Errorf("unexpected body: %s", rec.Body)
	}

	validateContract(t, "CVStatistics", rec.Body.Bytes())

	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type = %q", got)
	}
}

// days is the usage routes' range: 7, 30 or 90, and anything else (or nothing) is a 400 invalid_range that audits and
// reads nothing.
func TestAdminCVStatistics_RangeIsChecked(t *testing.T) {
	r := newCVStatsRig(t)

	for _, q := range []string{"", "?days=", "?days=0", "?days=14", "?days=91", "?days=abc"} {
		rec := send(r.session, "GET", "/v1/admin/usage/cv-statistics"+q, "dev-admin", "")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%q = %d %s, want 400", q, rec.Code, rec.Body)
		}
	}

	if n, reads := r.auditRows(t), r.rec.reads; n != 0 || reads != 0 {
		t.Errorf("refused ranges wrote %d audit rows and read %d times, want 0 and 0", n, reads)
	}

	for _, days := range []string{"7", "30", "90"} {
		rec := send(r.session, "GET", "/v1/admin/usage/cv-statistics?days="+days, "dev-admin", "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"days":`+days+",") {
			t.Errorf("days=%s = %d %s, want 200 for that range", days, rec.Code, rec.Body)
		}
	}
}

// validateContract checks a body against a component schema of api/openapi.yaml.
func validateContract(t *testing.T, component string, body []byte) {
	t.Helper()

	doc, err := json.Marshal(loadOpenAPIDoc(t))
	if err != nil {
		t.Fatal(err)
	}

	parsed, err := jsonschema.UnmarshalJSON(strings.NewReader(string(doc)))
	if err != nil {
		t.Fatal(err)
	}

	c := jsonschema.NewCompiler()
	if err = c.AddResource("openapi.json", parsed); err != nil {
		t.Fatal(err)
	}

	sch, err := c.Compile("openapi.json#/components/schemas/" + component)
	if err != nil {
		t.Fatal(err)
	}

	instance, err := jsonschema.UnmarshalJSON(strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}

	if err = sch.Validate(instance); err != nil {
		t.Errorf("the body does not match %s: %v\n%s", component, err, body)
	}
}

// addConsentingApplicants inserts n consenting people with a profile and one application each (the first tailored).
func (r *cvStatsRig) addConsentingApplicants(t *testing.T, n int, status string) {
	t.Helper()

	ctx := context.Background()
	job := uuid.New()

	if _, err := r.pool.Exec(
		ctx,
		"INSERT INTO jobs (id, source, url, status) VALUES ($1, 'getonbrd', $2, 'open')",
		job,
		"https://example.test/"+job.String(),
	); err != nil {
		t.Fatal(err)
	}

	for i := range n {
		id := uuid.New()
		steps := []string{
			"INSERT INTO users (id, email) VALUES ($1, $2)",
			`INSERT INTO consents (id, user_id, purpose, granted, text_version)
			 VALUES (gen_random_uuid(), $1, 'cv_statistics', true, 'v')`,
			`INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version)
			 VALUES ($1, '{"skills":[{"name":"Go"}],"role_families":["Data"],"seniority":"senior"}', '{}', 'x')`,
			"INSERT INTO user_jobs (user_id, job_id, status, applied_at) " +
				"VALUES ($1, '" + job.String() + "', '" + status + "', now() - interval '1 day')",
		}

		for j, q := range steps {
			args := []any{id}
			if j == 0 {
				args = append(args, fmt.Sprintf("applicant-%d-%s@example.test", i, id))
			}

			if _, err := r.pool.Exec(ctx, q, args...); err != nil {
				t.Fatalf("%v\n%s", err, q)
			}
		}
	}
}

// With groups at and above k, the body still matches the contract's schema (v1-45 follow-up).
func TestAdminCVStatistics_PopulatedBodyMatchesTheContract(t *testing.T) {
	r := newCVStatsRig(t)
	r.addConsentingApplicants(t, 20, "interview")

	rec := send(r.session, "GET", cvStatsAdmin, "dev-admin", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	var got struct {
		BySkill         []struct{ Key string } `json:"by_skill"`
		ByRoleSeniority []struct{ Key string } `json:"by_role_seniority"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}

	if len(got.BySkill) != 1 || len(got.ByRoleSeniority) != 1 || got.ByRoleSeniority[0].Key != "data|senior" {
		t.Errorf("the populated case has no groups at k: %s", rec.Body)
	}

	validateContract(t, "CVStatistics", rec.Body.Bytes())
}

// Audit before read (admin, FULL): a failed audit is a 500 with no figures and no figure read. Mutation: writing the
// audit after the read, or ignoring its error, fails here.
func TestAdminCVStatistics_AFailedAuditGivesNoFigures(t *testing.T) {
	r := newCVStatsRig(t)
	r.rec.failAudit = true

	rec := send(r.session, "GET", cvStatsAdmin, "dev-admin", "")
	if rec.Code != http.StatusInternalServerError || decodeError(t, rec.Body.Bytes()).Error.Code != "internal" {
		t.Errorf("failed audit = %d %s, want 500 internal", rec.Code, rec.Body)
	}

	if strings.Contains(rec.Body.String(), "consenting_users") {
		t.Errorf("figures in a refused view: %s", rec.Body)
	}

	if r.rec.reads != 0 {
		t.Errorf("%d figure reads after a failed audit, want 0", r.rec.reads)
	}
}

// Paused (admin, FULL): the figures stay open while the service is paused. Mutation: removing the allowlist entry
// fails here (and in the allowlist tests).
func TestAdminCVStatistics_OpenWhilePaused(t *testing.T) {
	r := newCVStatsRig(t)
	r.paused = true

	if rec := send(r.session, "GET", cvStatsAdmin, "dev-admin", ""); rec.Code != http.StatusOK {
		t.Fatalf("paused admin view = %d %s, want 200", rec.Code, rec.Body)
	}

	if n := r.auditRows(t); n != 1 {
		t.Errorf("%d audit rows, want 1", n)
	}
}

// A paused account (F21, POST /v1/me/pause) can still see, give and withdraw the consent: it is a data right the
// Privacy center shows. Mutation: removing a cv-statistics route from auth's pausedAllowed fails here and in the
// route walk.
func TestCVStatisticsConsent_ServedToAPausedAccount(t *testing.T) {
	r := newCVStatsRig(t)

	if rec := send(r.session, "POST", "/v1/me/pause", "dev-user", ""); rec.Code != http.StatusOK {
		t.Fatalf("pause = %d %s", rec.Code, rec.Body)
	}

	for _, tc := range []struct {
		method string
		want   int
	}{{"GET", http.StatusOK}, {"POST", http.StatusNoContent}, {"DELETE", http.StatusNoContent}} {
		if rec := send(r.session, tc.method, cvStatsPath, "dev-user", ""); rec.Code != tc.want {
			t.Errorf("paused account %s = %d %s, want %d", tc.method, rec.Code, rec.Body, tc.want)
		}
	}
}

// Without a service the routes answer 501 (the contract is served before the wiring is).
func TestCVStatistics_501WithoutAService(t *testing.T) {
	pool := testPool(t)
	h, _ := NewHandler(
		NewServer(queries(pool)),
		MiddlewaresWithPause(realAuth(pool, auth.Uncapped{}), nil, verifiedStates{})...)

	for _, tc := range []struct{ method, path, bearer string }{
		{"GET", cvStatsPath, "dev-user"}, {"POST", cvStatsPath, "dev-user"}, {"DELETE", cvStatsPath, "dev-user"},
		{"GET", cvStatsAdmin, "dev-admin"},
	} {
		if rec := send(h, tc.method, tc.path, tc.bearer, ""); rec.Code != http.StatusNotImplemented {
			t.Errorf("%s %s = %d, want 501", tc.method, tc.path, rec.Code)
		}
	}
}
