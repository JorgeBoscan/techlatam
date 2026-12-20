package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

const (
	testCooldown = 30 * 24 * time.Hour
	userToken    = "dev-user" // the dev verifier's bearer for an ordinary user
)

const cvPut = `{"schema":"profile.v1","role_families":["engineering"],"target_titles":["Backend Engineer"],` +
	`"seniority":"senior","skills":[{"name":"Go"},{"name":"Postgres"}]}`

const fullPut = `{"schema":"profile.v1","seniority":"senior","skills":[{"name":"Go"}],"location":{"country":"CL"},` +
	`"target_titles":["Engineer"],"languages":[{"code":"en","level":"B2"}],"work_modes":["remote"]`

// completeCVPut holds the whole required set, so the 30-day rule applies to it.
const completeCVPut = `{"schema":"profile.v1","role_families":["engineering"],"target_titles":["Backend Engineer"],` +
	`"seniority":"senior","skills":[{"name":"Go"},{"name":"Postgres"}],"languages":[{"code":"en","level":"B2"}],` +
	`"location":{"country":"CL"},"work_modes":["remote"]}`

const completePut = `{"schema":"profile.v1","target_titles":["Backend Engineer"],"skills":[{"name":"Go"}],` +
	`"languages":[{"code":"en","level":"B2"}],"location":{"country":"CL"},"work_modes":["remote"]}`

// syncLog collects log output, safe for the handlers' goroutines.
type syncLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// apiFixture is the real handler chain (dev auth, real services) over the test database.
type apiFixture struct {
	t    *testing.T
	pool *pgxpool.Pool
	h    http.Handler
}

// failingProfiles answers every call with an error that carries database-looking detail.
type failingProfiles struct{}

func (l *syncLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.buf.Write(p)
}

func (l *syncLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.buf.String()
}

// captureLogs sends the default logger to a buffer for the test, at debug level so nothing is hidden.
func captureLogs(t *testing.T) *syncLog {
	t.Helper()

	sink := &syncLog{}
	previous := slog.Default()

	slog.SetDefault(slog.New(slog.NewJSONHandler(sink, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return sink
}

// newAPI builds the handlers over real profile and job services. window is the correction window: 0 makes a
// CV change blocked as soon as it is saved, which the 30-day tests need without moving a clock.
func newAPI(t *testing.T, window time.Duration) *apiFixture {
	t.Helper()

	pool := testPool(t)

	for _, q := range []string{"TRUNCATE jobs CASCADE", "TRUNCATE companies CASCADE"} {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	ranker, err := match.Load(os.DirFS("../../data-sample"), v)
	if err != nil {
		t.Fatal(err)
	}

	profiles := profile.NewService(pool, v, testCooldown, window).WithVocabulary(
		func(context.Context) ([]string, []string, error) {
			families, levels := settings.VocabularyOf(ranker)

			return families, levels, nil
		})
	jobsSvc := jobs.NewService(queries(pool), profiles, jobs.FixedScoring(ranker))
	srv := NewServer(queries(pool), WithProfiles(profiles), WithJobs(jobsSvc))
	h, _ := NewHandler(srv, MiddlewaresWithPause(realAuth(pool, auth.Uncapped{}), nil, verifiedStates{})...)

	return &apiFixture{t: t, pool: pool, h: h}
}

// send serves one request as the dev user.
func (f *apiFixture) send(method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}

	req := httptest.NewRequestWithContext(context.Background(), method, path, reader)
	req.Header.Set("Authorization", "Bearer "+userToken)

	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)

	return rec
}

func (f *apiFixture) mustSend(want int, method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()

	rec := f.send(method, path, body)
	if rec.Code != want {
		f.t.Fatalf("%s %s: status %d, want %d (body %s)", method, path, rec.Code, want, rec.Body)
	}

	return rec
}

func errBody(t *testing.T, rec *httptest.ResponseRecorder) Error {
	t.Helper()

	return decodeError(t, rec.Body.Bytes())
}

func TestProfileRoutes_NoProfileIs404(t *testing.T) {
	f := newAPI(t, 24*time.Hour)

	for _, path := range []string{"/v1/me/profile", "/v1/me/preferences"} {
		rec := f.mustSend(http.StatusNotFound, http.MethodGet, path, "")
		if got := errBody(t, rec).Error.Code; got != "not_found" {
			t.Errorf("GET %s: code %q, want not_found", path, got)
		}
	}
}

func TestPutProfile_RoundTripsAndNeverCaches(t *testing.T) {
	f := newAPI(t, 24*time.Hour)

	put := f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", cvPut)
	get := f.mustSend(http.StatusOK, http.MethodGet, "/v1/me/profile", "")

	for name, rec := range map[string]*httptest.ResponseRecorder{"PUT": put, "GET": get} {
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("%s Cache-Control = %q, want no-store", name, cc)
		}

		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("%s Content-Type = %q", name, ct)
		}
	}

	var stored profile.Document
	if err := json.Unmarshal(get.Body.Bytes(), &stored); err != nil {
		t.Fatal(err)
	}

	if stored.Schema != "profile.v1" || stored.Seniority != "senior" || len(stored.Skills) != 2 ||
		stored.TargetTitles[0] != "Backend Engineer" {
		t.Errorf("GET after PUT = %s", get.Body)
	}

	if put.Body.String() != get.Body.String() {
		t.Errorf("PUT answered %s but GET answers %s", put.Body, get.Body)
	}
}

// The body onboarding step 1 sent on dev 0.6.3 (website builds up to then add the schema's "$defs" block):
// saved through the real profile.v1 validator, not refused with 422 "/".
func TestPutProfile_AFormBuiltBodyWithDefsSaves(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", `{"schema":"profile.v1","$defs":{"skill":{},`+
		`"language":{"code":"en","level":"A1"},"leadership":{}},"target_titles":["Engineer"],"seniority":"senior",`+
		`"years_experience":12,"skills":[{"name":"Java"}],"languages":[{"code":"en","level":"C1"}]}`)
}

func TestPutProfile_InvalidIs422WithFieldPointers(t *testing.T) {
	f := newAPI(t, 24*time.Hour)

	tests := []struct {
		name, body string
		want       []string
	}{
		{"bad preference value", `{"schema":"profile.v1","min_salary":{"amount":-1}}`, []string{"/min_salary/amount"}},
		{"wrong schema", `{"schema":"profile.v2"}`, []string{"/schema"}},
		{"not json", `not json`, []string{""}},
		{
			"skill too long",
			`{"schema":"profile.v1","skills":[{"name":"` + strings.Repeat("x", 101) + `"}]}`,
			[]string{"/skills/0/name"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := f.mustSend(http.StatusUnprocessableEntity, http.MethodPut, "/v1/me/profile", tc.body)

			e := errBody(t, rec).Error
			if e.Code != "invalid_profile" || e.Fields == nil {
				t.Fatalf("error = %+v, want invalid_profile with fields", e)
			}

			for _, w := range tc.want {
				if !strings.Contains(strings.Join(*e.Fields, "|"), w) {
					t.Errorf("fields %v do not include %q", *e.Fields, w)
				}
			}
		})
	}

	if rec := f.send(http.MethodGet, "/v1/me/profile", ""); rec.Code != http.StatusNotFound {
		t.Errorf("invalid requests stored a profile: GET = %d", rec.Code)
	}
}

func TestPutProfile_OversizedBodyIs422(t *testing.T) {
	f := newAPI(t, 24*time.Hour)

	body := `{"schema":"profile.v1","domains":["` + strings.Repeat("x", maxProfileBody) + `"]}`
	rec := f.mustSend(http.StatusUnprocessableEntity, http.MethodPut, "/v1/me/profile", body)

	if e := errBody(t, rec).Error; e.Code != "invalid_profile" || e.Fields == nil || (*e.Fields)[0] != "" {
		t.Errorf("error = %+v, want invalid_profile with the whole body as the field", e)
	}
}

// US1 scenario 2: a different CV part inside the block is refused with the date, nothing changes.
func TestPutProfile_BlockedIs409WithTheNextAllowedDate(t *testing.T) {
	f := newAPI(t, 0) // no correction window: the second change is blocked at once

	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", completeCVPut)

	before := time.Now()
	rec := f.mustSend(http.StatusConflict, http.MethodPut, "/v1/me/profile",
		strings.Replace(completeCVPut, `"seniority":"senior"`, `"seniority":"staff"`, 1))

	e := errBody(t, rec).Error
	if e.Code != "cv_change_blocked" || e.NextAllowedAt == nil {
		t.Fatalf("error = %+v, want cv_change_blocked with next_allowed_at", e)
	}

	if d := e.NextAllowedAt.Sub(before); d < testCooldown-time.Minute || d > testCooldown+time.Minute {
		t.Errorf("next_allowed_at is %v from now, want about 30 days", d)
	}

	if e.NextAllowedAt.Location() != time.UTC {
		t.Errorf("next_allowed_at is not UTC: %v", e.NextAllowedAt)
	}

	got := f.mustSend(http.StatusOK, http.MethodGet, "/v1/me/profile", "")
	if !strings.Contains(got.Body.String(), `"senior"`) {
		t.Errorf("a blocked change altered the profile: %s", got.Body)
	}
}

// US1 scenarios 4-6 through the preferences route.
func TestPutPreferences_RoutesCVFieldsThroughTheRule(t *testing.T) {
	f := newAPI(t, 0)
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", completeCVPut)

	same := `{"target_titles":["Backend Engineer"],"target_role_families":["engineering"],` +
		`"seniority":"senior","skills":["Go","Postgres"],"country":"CL","work_modes":["remote"],` +
		`"min_salary":{"amount":5000,"currency":"USD"},"excluded_keywords":["crypto"]}`
	rec := f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/preferences", same)

	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}

	wantKeys := []string{"target_titles", "skills", "country", "work_modes", "min_salary", "excluded_keywords"}
	for _, key := range wantKeys {
		if _, ok := out[key]; !ok {
			t.Errorf("PUT answer has no %q: %s", key, rec.Body)
		}
	}

	got := f.mustSend(http.StatusOK, http.MethodGet, "/v1/me/preferences", "")
	if got.Body.String() != rec.Body.String() {
		t.Errorf("GET %s differs from PUT answer %s", got.Body, rec.Body)
	}

	// A preference-only change.
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/preferences", `{"work_modes":["hybrid"]}`)

	// Different skills inside the block refuse the whole request.
	rec = f.mustSend(
		http.StatusConflict,
		http.MethodPut,
		"/v1/me/preferences",
		`{"skills":["Go","Rust"],"work_modes":["onsite"]}`,
	)
	if e := errBody(t, rec).Error; e.Code != "cv_change_blocked" || e.NextAllowedAt == nil {
		t.Errorf("error = %+v, want cv_change_blocked with a date", e)
	}

	after := f.mustSend(http.StatusOK, http.MethodGet, "/v1/me/preferences", "")
	if !strings.Contains(after.Body.String(), `"hybrid"`) || strings.Contains(after.Body.String(), "Rust") {
		t.Errorf("a refused request changed the profile: %s", after.Body)
	}
}

func TestPutProfile_CountryOutsideTheServedListIs422(t *testing.T) {
	f := newAPI(t, 24*time.Hour)

	rec := f.mustSend(http.StatusUnprocessableEntity, http.MethodPut, "/v1/me/profile",
		`{"schema":"profile.v1","location":{"country":"US"}}`)

	e := errBody(t, rec).Error
	if e.Code != "invalid_profile" || e.Fields == nil || strings.Join(*e.Fields, "|") != "/location/country" {
		t.Fatalf("error = %+v, want invalid_profile naming /location/country", e)
	}
}

func TestPutPreferences_InvalidIs422WithWireFieldNames(t *testing.T) {
	f := newAPI(t, 24*time.Hour)

	rec := f.mustSend(
		http.StatusUnprocessableEntity,
		http.MethodPut,
		"/v1/me/preferences",
		`{"country":"chile","min_salary":{"amount":-1,"currency":"USD"},"excluded_keywords":["`+strings.Repeat(
			"k",
			101,
		)+`"]}`,
	)

	e := errBody(t, rec).Error
	if e.Code != "invalid_profile" || e.Fields == nil {
		t.Fatalf("error = %+v", e)
	}

	joined := strings.Join(*e.Fields, "|")
	for _, want := range []string{"/country", "/min_salary/amount", "/excluded_keywords/0"} {
		if !strings.Contains(joined, want) {
			t.Errorf("fields %v do not include %q", *e.Fields, want)
		}
	}
}

func (failingProfiles) Get(context.Context, uuid.UUID) (profile.Result, error) {
	return profile.Result{}, errors.New("connection reset by peer")
}

func (failingProfiles) PutCV(context.Context, uuid.UUID, json.RawMessage, profile.Source) (profile.Result, error) {
	return profile.Result{}, errors.New("connection reset by peer")
}

func (failingProfiles) PutPreferences(context.Context, uuid.UUID, json.RawMessage) (profile.Result, error) {
	return profile.Result{}, errors.New("connection reset by peer")
}

func TestProfileRoutes_UnexpectedErrorIs500WithoutDetail(t *testing.T) {
	pool := testPool(t)
	logs := captureLogs(t)
	h, _ := NewHandler(NewServer(queries(pool), WithProfiles(failingProfiles{})),
		MiddlewaresWithPause(realAuth(pool, auth.Uncapped{}), nil, verifiedStates{})...)

	for _, rt := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/me/profile", ""}, {http.MethodPut, "/v1/me/profile", cvPut},
		{http.MethodGet, "/v1/me/preferences", ""}, {http.MethodPut, "/v1/me/preferences", `{}`},
	} {
		req := httptest.NewRequestWithContext(context.Background(), rt.method, rt.path, strings.NewReader(rt.body))
		req.Header.Set("Authorization", "Bearer "+userToken)

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "reset") {
			t.Errorf("%s %s: %d %s, want 500 with no detail", rt.method, rt.path, rec.Code, rec.Body)
		}
	}

	if !strings.Contains(logs.String(), "profile request failed") {
		t.Errorf("an unexpected error was not logged: %q", logs.String())
	}
}

// NFR-002: no profile value reaches the logs, whatever the outcome of the request.
func TestProfileRoutes_NoProfileValueReachesTheLogs(t *testing.T) {
	logs := captureLogs(t)
	f := newAPI(t, 0)

	const (
		skill   = "SENTINELSKILLQX"
		title   = "SENTINELTITLEQX"
		keyword = "SENTINELKEYWORDQX"
	)

	put := `{"schema":"profile.v1","target_titles":["` + title + `"],"skills":[{"name":"` + skill + `"}]}`

	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", put) // accepted
	f.send(http.MethodPut, "/v1/me/profile", strings.Replace(put, skill, skill+"2", 1))
	f.send(http.MethodPut, "/v1/me/profile", `{"schema":"profile.v1","seniority":"`+strings.Repeat(keyword, 10)+`"}`)
	f.send(http.MethodPut, "/v1/me/preferences", `{"excluded_keywords":["`+keyword+`"],"country":"`+keyword+`"}`)
	f.send(http.MethodPut, "/v1/me/preferences", `{"skills":["`+skill+`","other"],"excluded_keywords":["`+keyword+`"]}`)
	f.send(http.MethodGet, "/v1/me/profile", "")
	f.send(http.MethodGet, "/v1/me/preferences", "")

	if strings.Contains(logs.String(), "SENTINEL") {
		t.Fatalf("a profile value reached the logs: %s", logs.String())
	}
}

// v0-11's website sends the whole profile.v1 (what GET returned, edited) to PUT /v1/me/profile.
func TestPutProfile_FullDocumentWithPreferencesIs200(t *testing.T) {
	f := newAPI(t, 0) // no window: any CV change after the first is blocked

	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", fullPut+`}`)

	// Echoing GET back with changed preferences and the same CV part: accepted inside the block.
	rec := f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile",
		`{"schema":"profile.v1","seniority":"senior","skills":[{"name":"Go"}],"target_titles":["Engineer"],`+
			`"languages":[{"code":"en","level":"B2"}],"work_modes":["hybrid"]}`)
	if !strings.Contains(rec.Body.String(), `"hybrid"`) || !strings.Contains(rec.Body.String(), `"CL"`) {
		t.Errorf("PUT answer = %s, want the new work mode and the kept country", rec.Body)
	}

	// A changed CV part inside the block: 409, and the preferences it carried are not stored.
	rec = f.mustSend(http.StatusConflict, http.MethodPut, "/v1/me/profile",
		`{"schema":"profile.v1","seniority":"senior","skills":[{"name":"Rust"}],"work_modes":["onsite"]}`)
	if e := errBody(t, rec).Error; e.Code != "cv_change_blocked" || e.NextAllowedAt == nil {
		t.Errorf("error = %+v, want cv_change_blocked with a date", e)
	}

	got := f.mustSend(http.StatusOK, http.MethodGet, "/v1/me/profile", "").Body.String()
	if strings.Contains(got, "onsite") || strings.Contains(got, "Rust") || !strings.Contains(got, "hybrid") {
		t.Errorf("a refused request changed the profile: %s", got)
	}
}

// v0-36: source=paste checks the overlaid result, naming every missing pointer and no value; the form save is not
// checked, because short-form step 1 saves its half alone.
func TestPutProfile_PasteIncompleteIs422NamingTheFieldsAndStoresNothing(t *testing.T) {
	f := newAPI(t, 24*time.Hour)

	rec := f.mustSend(http.StatusUnprocessableEntity, http.MethodPut, "/v1/me/profile?source=paste", cvPut)

	e := errBody(t, rec).Error
	if e.Code != "invalid_profile" || e.Fields == nil {
		t.Fatalf("error = %+v, want invalid_profile with fields", e)
	}

	want := []string{"/location/country", "/work_modes", "/languages"}
	if strings.Join(*e.Fields, ",") != strings.Join(want, ",") {
		t.Errorf("fields = %v, want %v", *e.Fields, want)
	}

	if strings.Contains(rec.Body.String(), "Backend") || strings.Contains(rec.Body.String(), "Go") {
		t.Errorf("the error carries a profile value: %s", rec.Body)
	}

	f.mustSend(http.StatusNotFound, http.MethodGet, "/v1/me/profile", "")
}

func TestPutProfile_FormStepOneWithoutACountryIs200AndPasteCompleteIs200(t *testing.T) {
	f := newAPI(t, 24*time.Hour)

	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", cvPut)
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile?source=form", cvPut)
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile?source=paste", completePut)
}

func TestPutProfile_UnknownSourceIs400(t *testing.T) {
	f := newAPI(t, 24*time.Hour)

	f.mustSend(http.StatusBadRequest, http.MethodPut, "/v1/me/profile?source=mcp", completePut)
	f.mustSend(http.StatusBadRequest, http.MethodPut, "/v1/me/profile?source=other", completePut)
}

// The Profile page's own save sends no source: it must not change how the profile arrived.
func TestPutProfile_WithoutSourceKeepsTheStoredSource(t *testing.T) {
	f := newAPI(t, 24*time.Hour)

	read := func() (src *string) {
		if err := f.pool.QueryRow(context.Background(), "SELECT source FROM profiles").Scan(&src); err != nil {
			t.Fatal(err)
		}

		return src
	}

	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", cvPut)

	if read() != nil {
		t.Errorf("a first save without source stored %q, want NULL", *read())
	}

	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile?source=paste", completePut)
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", completePut)

	if got := read(); got == nil || *got != "paste" {
		t.Errorf("source after a save without the parameter = %v, want paste", got)
	}
}

// v0-36 (maintainer): a stored profile missing a required field counts as no CV yet, so a CV change is not blocked
// (the complete case is TestPutProfile_BlockedIs409WithTheNextAllowedDate).
func TestPutProfile_IncompleteStoredProfileIsNotBlockedByTheCooldown(t *testing.T) {
	f := newAPI(t, 0) // no correction window

	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", cvPut) // no country, work modes or languages
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile",
		strings.Replace(cvPut, `"seniority":"senior"`, `"seniority":"staff"`, 1))
}

// A complete stored profile never becomes incomplete: the form save and the preferences route are refused with 422
// naming the field, and the stored profile stays.
func TestPut_CompleteStoredProfileCannotBecomeIncomplete(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", completeCVPut)

	emptySkills := strings.Replace(completeCVPut, `"skills":[{"name":"Go"},{"name":"Postgres"}]`, `"skills":[]`, 1)
	rec := f.mustSend(http.StatusUnprocessableEntity, http.MethodPut, "/v1/me/profile?source=form", emptySkills)

	if e := errBody(
		t,
		rec,
	).Error; e.Code != "invalid_profile" || e.Fields == nil ||
		strings.Join(*e.Fields, ",") != "/skills" {
		t.Errorf("form save emptying skills: error = %+v, want invalid_profile naming /skills", e)
	}

	rec = f.mustSend(http.StatusUnprocessableEntity, http.MethodPut, "/v1/me/preferences", `{"work_modes":[]}`)
	if e := errBody(
		t,
		rec,
	).Error; e.Code != "invalid_profile" || e.Fields == nil ||
		strings.Join(*e.Fields, ",") != "/work_modes" {
		t.Errorf("preferences emptying work modes: error = %+v, want invalid_profile naming /work_modes", e)
	}

	got := f.mustSend(http.StatusOK, http.MethodGet, "/v1/me/profile", "").Body.String()
	if !strings.Contains(got, `"Postgres"`) || !strings.Contains(got, `"remote"`) {
		t.Errorf("a refused write changed the profile: %s", got)
	}
}

// The website saves work_modes through PUT /v1/me/preferences, spelled as the person picked it; jobs carry "onsite".
func TestPutPreferences_WorkModeVariantsAreStoredCanonical(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", completeCVPut)

	for _, in := range []string{"on_site", "on-site", "On Site", "ONSITE"} {
		rec := f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/preferences", `{"work_modes":["`+in+`"]}`)
		if !strings.Contains(rec.Body.String(), `"work_modes":["onsite"]`) {
			t.Errorf("work mode %q answered %s, want [onsite]", in, rec.Body)
		}

		got := f.mustSend(http.StatusOK, http.MethodGet, "/v1/me/profile", "").Body.String()
		if !strings.Contains(got, `"work_modes":["onsite"]`) {
			t.Errorf("work mode %q stored as %s, want [onsite]", in, got)
		}
	}
}
