package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const (
	jobsCV = `{"schema":"profile.v1","role_families":["engineering"],"target_titles":["Backend Engineer"],` +
		`"seniority":"senior","skills":[{"name":"Go"},{"name":"Postgres"},{"name":"Kubernetes"}]}`
	jobsPrefs = `{"country":"CL","work_modes":["remote"]}`
)

type listBody struct {
	Jobs       []Job   `json:"jobs"`
	NextCursor *string `json:"next_cursor"`
	Total      *int    `json:"total"`
	Counts     *struct {
		All   int `json:"all"`
		New   int `json:"new"`
		Saved int `json:"saved"`
	} `json:"counts"`
	Country *string `json:"country"`
}

// saveProfile saves the CV part and the preferences, the two requests of SC-005.
func (f *apiFixture) saveProfile() {
	f.t.Helper()
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", jobsCV)
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/preferences", jobsPrefs)
}

// seedJob stores one open, parsed job and returns its id.
func (f *apiFixture) seedJob(title, summary, workMode string) uuid.UUID {
	f.t.Helper()

	return f.seedFeatures(title, summary, nil, parse.Features{
		WorkMode: parse.Field{Value: workMode}, Seniority: parse.Field{Value: "senior"},
	})
}

// seedFeatures stores one open, parsed job with the given features and posting date (nil for none).
func (f *apiFixture) seedFeatures(title, summary string, posted *time.Time, features parse.Features) uuid.UUID {
	f.t.Helper()

	id := uuid.New()
	company := uuid.New()
	exec := func(sql string, args ...any) {
		f.t.Helper()

		if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
			f.t.Fatalf("%s: %v", sql, err)
		}
	}

	exec(
		"INSERT INTO companies (id, name, source, board) VALUES ($1, 'Acme', 'greenhouse', $2)",
		company,
		company.String(),
	)
	exec(`INSERT INTO jobs (id, company_id, source, external_id, url, title, summary, content_hash, status, posted_at)
		VALUES ($1, $2, 'greenhouse', $5, $6, $3, $4, 'h', 'open', $7)`,
		id, company, title, summary, id.String(), "https://example.test/"+id.String(), posted)

	featuresJSON, _ := json.Marshal(features)
	eligibility, _ := json.Marshal(geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CL"}})
	source := fmt.Sprintf(`{"name":"Greenhouse","type":"ats","url":"https://example.test/%s",`+
		`"attribution":"Posted on Acme's Greenhouse job board","retrieved_at":"2026-12-05T10:00:00Z"}`, id)

	exec(`INSERT INTO job_features (job_id, features_json, eligibility_json, sources_json, rules_version)
		VALUES ($1, $2, $3, $4, 'r1')`, id, featuresJSON, eligibility, source)

	return id
}

func decodeList(t *testing.T, rec interface{ Bytes() []byte }) listBody {
	t.Helper()

	var out listBody
	if err := json.Unmarshal(rec.Bytes(), &out); err != nil {
		t.Fatalf("list body: %v", err)
	}

	return out
}

func TestJobs_NoProfileIs409ProfileRequired(t *testing.T) {
	f := newAPI(t, 0)
	id := f.seedJob("Senior Backend Engineer", "Go", "remote")

	for _, path := range []string{"/v1/jobs", "/v1/jobs/" + id.String()} {
		rec := f.mustSend(http.StatusConflict, http.MethodGet, path, "")
		if got := errBody(t, rec).Error.Code; got != "profile_required" {
			t.Errorf("GET %s: code %q, want profile_required", path, got)
		}
	}
}

// Job.location is the stored place text, and absent when the job has none.
func TestJobs_LocationIsServedWhenStored(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	with := f.seedJob("Senior Backend Engineer", "Go", "remote")
	without := f.seedJob("Senior Frontend Engineer", "React", "remote")
	if _, err := f.pool.Exec(context.Background(),
		`UPDATE jobs SET location_text = 'Santiago, Chile' WHERE id = $1`, with); err != nil {
		t.Fatal(err)
	}

	f.saveProfile()

	for _, job := range decodeList(t, f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs", "").Body).Jobs {
		switch {
		case job.Id == with && (job.Location == nil || *job.Location != "Santiago, Chile"):
			t.Errorf("list location = %v, want Santiago, Chile", job.Location)
		case job.Id == without && job.Location != nil:
			t.Errorf("list location = %q, want absent", *job.Location)
		}
	}

	var one struct {
		Location *string `json:"location"`
	}
	rec := f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs/"+with.String(), "")
	if err := json.Unmarshal(
		rec.Body.Bytes(),
		&one,
	); err != nil || one.Location == nil ||
		*one.Location != "Santiago, Chile" {
		t.Errorf("get location = %v (%v), want Santiago, Chile", one.Location, err)
	}
}

// SC-005 and US2: two requests (save a profile, list jobs) give a ranked list with sources and reasons.
func TestJobs_ListIsRankedWithAnalysisAndSource(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	best := f.seedJob("Senior Backend Engineer", "Go and Postgres on AWS", "remote")
	other := f.seedJob("Senior Frontend Engineer", "React and Go", "remote")
	onsite := f.seedJob("Senior Backend Engineer", "Go", "onsite")

	f.saveProfile()

	rec := f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs", "")
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}

	list := decodeList(t, rec.Body)
	if len(list.Jobs) != 2 || list.Jobs[0].Id != best || list.Jobs[1].Id != other {
		t.Fatalf("list = %s, want [best other] and no on-site job %v", rec.Body, onsite)
	}

	for _, job := range list.Jobs {
		if job.Source.Name == "" || job.Source.Url == "" || job.Source.Attribution == "" ||
			job.Source.RetrievedAt.IsZero() {
			t.Errorf("job %v has an incomplete source: %+v", job.Id, job.Source)
		}

		a := job.Analysis
		if a == nil || len(a.Breakdown) != 6 || a.Why == "" || len(a.Why) > 300 ||
			!strings.Contains("high medium low", a.Confidence) {
			t.Fatalf("job %v analysis = %+v", job.Id, a)
		}

		sum := float32(0)
		for _, points := range a.Breakdown {
			sum += points
		}

		if int(sum) != a.Score {
			t.Errorf("breakdown %v adds up to %v, score is %d", a.Breakdown, sum, a.Score)
		}

		if job.Company != "Acme" || job.Title == "" {
			t.Errorf("job = %+v", job)
		}
	}

	// US3: the job opened by itself has the list's analysis.
	one := f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs/"+best.String(), "")

	var got Job
	if err := json.Unmarshal(one.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got.Analysis, list.Jobs[0].Analysis) || got.Source != list.Jobs[0].Source {
		t.Errorf("GET /v1/jobs/{id} = %s, differs from the list's %+v", one.Body, list.Jobs[0])
	}

	// A filtered job is still returned, with score 0 and a why naming the filter.
	filtered := f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs/"+onsite.String(), "")
	if !strings.Contains(filtered.Body.String(), `"score":0`) ||
		!strings.Contains(filtered.Body.String(), "Excluded:") ||
		!strings.Contains(filtered.Body.String(), `"source"`) {
		t.Errorf("filtered job = %s", filtered.Body)
	}
}

func TestJobs_UnknownJobIs404(t *testing.T) {
	f := newAPI(t, 0)
	f.saveProfile()

	rec := f.mustSend(http.StatusNotFound, http.MethodGet, "/v1/jobs/"+uuid.NewString(), "")
	if got := errBody(t, rec).Error.Code; got != "not_found" {
		t.Errorf("code = %q, want not_found", got)
	}
}

func TestJobs_PagesAndFilters(t *testing.T) {
	f := newAPI(t, 0)
	f.saveProfile()

	for i := range 5 {
		f.seedJob(fmt.Sprintf("Senior Backend Engineer %d", i), "Go", "remote")
	}

	seen := map[uuid.UUID]bool{}
	cursor := ""

	for range 10 {
		path := "/v1/jobs?limit=2&sort=match"
		if cursor != "" {
			path += "&cursor=" + url.QueryEscape(cursor)
		}

		list := decodeList(t, f.mustSend(http.StatusOK, http.MethodGet, path, "").Body)
		for _, j := range list.Jobs {
			if seen[j.Id] {
				t.Fatalf("job %v came on two pages", j.Id)
			}

			seen[j.Id] = true
		}

		if list.NextCursor == nil {
			break
		}

		cursor = *list.NextCursor
	}

	if len(seen) != 5 {
		t.Errorf("pages covered %d jobs, want 5", len(seen))
	}

	if got := decodeList(
		t,
		f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs?q=nomatchword", "").Body,
	); len(
		got.Jobs,
	) != 0 {
		t.Errorf("q filter returned %d jobs, want 0", len(got.Jobs))
	}

	if got := decodeList(
		t,
		f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs?role_family=x&language=en&status=new", "").Body,
	); len(
		got.Jobs,
	) != 5 {
		t.Errorf(
			"role_family keeps unknown, language is not applied, status=new keeps jobs with no row: got %d jobs",
			len(got.Jobs),
		)
	}

	rec := f.mustSend(http.StatusBadRequest, http.MethodGet, "/v1/jobs?cursor=garbage", "")
	if got := errBody(t, rec).Error.Code; got != "bad_request" {
		t.Errorf("bad cursor code = %q", got)
	}
}

// analysis.why is written in the language of the locale parameter; no parameter, or one the templates do not
// cover, gives English.
func TestJobs_WhyFollowsTheLocaleParameter(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	id := f.seedFeatures("Senior Backend Engineer", "Go and Postgres on AWS", nil, parse.Features{
		WorkMode: parse.Field{Value: "remote"}, Seniority: parse.Field{Value: "senior"},
		Skills: parse.Skills{Required: []parse.Field{{Value: "Go"}, {Value: "PostgreSQL"}}},
	})
	f.saveProfile()

	want := map[string]string{"es": "Cumple", "pt": "Atende", "fr": "Matches", "": "Matches"}

	for locale, want := range want {
		q := ""
		if locale != "" {
			q = "?locale=" + locale
		}

		list := decodeList(f.t, f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs"+q, "").Body)
		if why := list.Jobs[0].Analysis.Why; !strings.HasPrefix(why, want) {
			t.Errorf("list locale %q: why = %q, want prefix %q", locale, why, want)
		}

		var job Job

		body := f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs/"+id.String()+q, "").Body.Bytes()
		if err := json.Unmarshal(body, &job); err != nil {
			t.Fatal(err)
		}

		if why := job.Analysis.Why; !strings.HasPrefix(why, want) {
			t.Errorf("get locale %q: why = %q, want prefix %q", locale, why, want)
		}
	}
}

// With no usable scoring file in the active settings set (an older format, until valid settings are loaded) both job
// routes answer 503 scoring_unavailable: a clear refusal, never a crash and never an unranked list.
func TestJobs_UnusableScoringIs503ScoringUnavailable(t *testing.T) {
	f := newAPI(t, 0)
	f.saveProfile()
	id := f.seedJob("Senior Backend Engineer", "Go", "remote")

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	profiles := profile.NewService(f.pool, v, testCooldown, 0)
	broken := func(context.Context) (*match.Config, error) { return nil, errors.New("scoring data: old format") }
	jobsSvc := jobs.NewService(queries(f.pool), profiles, broken)
	srv := NewServer(queries(f.pool), WithProfiles(profiles), WithJobs(jobsSvc))
	f.h, _ = NewHandler(srv, MiddlewaresWithPause(realAuth(f.pool, auth.Uncapped{}), nil, verifiedStates{})...)

	for _, path := range []string{"/v1/jobs", "/v1/jobs/" + id.String()} {
		rec := f.mustSend(http.StatusServiceUnavailable, http.MethodGet, path, "")
		if got := errBody(t, rec).Error.Code; got != "scoring_unavailable" {
			t.Errorf("GET %s: code %q, want scoring_unavailable", path, got)
		}
	}
}

// sendAsAdmin serves one request as the "dev-admin" dev account, a second user separate from the fixture's.
func (f *apiFixture) sendAsAdmin(method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()

	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer dev-admin")

	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)

	return rec
}

func (f *apiFixture) userJobStatus(id uuid.UUID) (status string, rows int) {
	f.t.Helper()

	err := f.pool.QueryRow(context.Background(),
		"SELECT count(*), coalesce(max(status), '') FROM user_jobs WHERE job_id = $1", id).Scan(&rows, &status)
	if err != nil {
		f.t.Fatal(err)
	}

	return status, rows
}

func TestUpdateJobStatus_ValidatesAndAnswers(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	f.saveProfile()
	id := f.seedJob("Senior Backend Engineer", "Go", "remote")
	path := "/v1/jobs/" + id.String() + "/status"

	rec := f.mustSend(http.StatusOK, http.MethodPatch, path, `{"status":"discarded","reason":"role"}`)
	if !strings.Contains(rec.Body.String(), `"status":"discarded"`) ||
		!strings.Contains(rec.Body.String(), `"updated_at"`) {
		t.Fatalf("body = %s", rec.Body)
	}

	if got := f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs/"+id.String(), "").Body.String(); !strings.Contains(
		got, `"discard_reason":"role"`) {
		t.Fatalf("GET after discard = %s, want the stored discard_reason", got)
	}

	f.mustSend(http.StatusOK, http.MethodPatch, path, `{"status":"new"}`)

	if _, rows := f.userJobStatus(id); rows != 0 {
		t.Fatalf("status new left %d rows, want none", rows)
	}

	for _, body := range []string{`{"status":"closed"}`, `{"status":"saved","extra":1}`, `nope`, `{}`} {
		f.mustSend(http.StatusBadRequest, http.MethodPatch, path, body)
	}

	f.mustSend(http.StatusNotFound, http.MethodPatch, "/v1/jobs/"+uuid.NewString()+"/status", `{"status":"saved"}`)
}

// Auth path: the status is written to the caller's own row only. User B's PATCH never touches user A's.
func TestUpdateJobStatus_NeverChangesAnotherUsersRow(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	id := f.seedJob("Senior Backend Engineer", "Go", "remote")
	path := "/v1/jobs/" + id.String() + "/status"

	f.mustSend(http.StatusOK, http.MethodPatch, path, `{"status":"saved"}`) // user A (dev-user)

	if rec := f.sendAsAdmin(http.MethodPatch, path, `{"status":"offer"}`); rec.Code != http.StatusOK { // user B
		t.Fatalf("B's PATCH: %d %s", rec.Code, rec.Body)
	}

	var aStatus string

	err := f.pool.QueryRow(context.Background(), `SELECT uj.status FROM user_jobs uj JOIN users u ON u.id = uj.user_id
		WHERE uj.job_id = $1 AND u.email <> $2`, id, auth.DevAdminEmail).Scan(&aStatus)
	if err != nil || aStatus != "saved" {
		t.Fatalf("user A's status = %q, %v; want saved (B's PATCH must not change it)", aStatus, err)
	}

	if _, rows := f.userJobStatus(id); rows != 2 {
		t.Fatalf("rows = %d, want one per user", rows)
	}

	// B moving the job back to new deletes only B's row.
	f.sendAsAdmin(http.MethodPatch, path, `{"status":"new"}`)

	if status, rows := f.userJobStatus(id); rows != 1 || status != "saved" {
		t.Fatalf("after B's new: %d rows, status %q; want A's row alone, saved", rows, status)
	}
}

// v0-15: job facts, breakdown_max, list counts, and the no-salary preference.
func TestJobs_FactsCountsAndNoSalaryPreference(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	paid := f.seedJob("Senior Backend Engineer", "Go and Postgres on AWS", "remote")
	unpaid := f.seedJob("Senior Backend Engineer", "Go", "remote")
	f.saveProfile()

	const setSalary = `UPDATE job_features SET features_json = jsonb_set(features_json, '{salary}',
		'{"min":100,"max":null,"currency":"USD","period":"year","basis":"gross"}') WHERE job_id = $1`
	if _, err := f.pool.Exec(context.Background(), setSalary, paid); err != nil {
		t.Fatal(err)
	}

	f.mustSend(http.StatusOK, http.MethodPatch, "/v1/jobs/"+unpaid.String()+"/status", `{"status":"saved"}`)

	got := decodeList(t, f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs", "").Body)
	if got.Total == nil || *got.Total != 2 || got.Counts == nil || *got.Counts != (struct {
		All   int `json:"all"`
		New   int `json:"new"`
		Saved int `json:"saved"`
	}{All: 2, New: 1, Saved: 1}) || got.Country == nil || *got.Country != "CL" {
		t.Fatalf("total %v counts %+v country %v", got.Total, got.Counts, got.Country)
	}

	for _, j := range got.Jobs {
		if j.Seniority == nil || *j.Seniority != "senior" || j.WorkMode == nil || *j.WorkMode != "remote" ||
			j.Eligibility == nil || *j.Eligibility != "eligible" || j.Analysis.BreakdownMax == nil ||
			len(*j.Analysis.BreakdownMax) != len(j.Analysis.Breakdown) {
			t.Fatalf("facts missing on %+v", j)
		}

		if (j.Id == paid) != (j.Salary != nil) || (j.Salary != nil && (*j.Salary.Min != 100 || j.Salary.Max != nil)) {
			t.Fatalf("salary on %s = %+v", j.Id, j.Salary)
		}
	}

	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/preferences", `{"include_no_salary":false}`)

	if body := f.mustSend(
		http.StatusOK,
		http.MethodGet,
		"/v1/me/preferences",
		"",
	); !strings.Contains(
		body.Body.String(),
		`"include_no_salary":false`,
	) {
		t.Fatalf("preferences = %s", body.Body)
	}

	got = decodeList(t, f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs", "").Body)
	if len(got.Jobs) != 1 || got.Jobs[0].Id != paid || *got.Total != 1 || got.Counts.All != 1 || got.Counts.Saved != 0 {
		t.Fatalf("with include_no_salary off: %+v total %v counts %+v", got.Jobs, got.Total, got.Counts)
	}
}

func TestJobs_HasSalaryOnlyKeepsJobsThatPublishOne(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	paid := f.seedJob("Senior Backend Engineer", "Go and Postgres on AWS", "remote")
	unpaid := f.seedJob("Senior Backend Engineer", "Go", "remote")
	f.saveProfile()

	const setSalary = `UPDATE job_features SET features_json = jsonb_set(features_json, '{salary}',
		'{"min":100000,"max":null,"currency":"USD","period":"year","basis":"gross"}') WHERE job_id = $1`
	if _, err := f.pool.Exec(context.Background(), setSalary, paid); err != nil {
		t.Fatal(err)
	}

	list := func(query string) []string {
		jobs := decodeList(t, f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs"+query, "").Body).Jobs
		out := make([]string, 0, len(jobs))

		for _, j := range jobs {
			out = append(out, j.Id.String())
		}

		slices.Sort(out)

		return out
	}

	both := []string{paid.String(), unpaid.String()}
	slices.Sort(both)

	if got := list("?min_salary=50000"); !slices.Equal(got, both) {
		t.Errorf("min_salary alone = %v, want both (unknown pay is kept)", got)
	}

	for _, q := range []string{"?has_salary=true", "?has_salary=true&min_salary=50000"} {
		if got := list(q); !slices.Equal(got, []string{paid.String()}) {
			t.Errorf("%s = %v, want only the job that publishes a salary", q, got)
		}
	}

	if got := list("?has_salary=false"); !slices.Equal(got, both) {
		t.Errorf("has_salary=false = %v, want both", got)
	}
}

func TestJobs_ApplicationStatusFilter(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	saved := f.seedJob("Senior Backend Engineer", "Go and Postgres", "remote")
	gone := f.seedJob("Senior Backend Engineer", "Go", "remote")
	f.seedJob("Senior Backend Engineer", "Go on AWS", "remote") // no status
	f.saveProfile()
	f.mustSend(http.StatusOK, http.MethodPatch, "/v1/jobs/"+saved.String()+"/status", `{"status":"saved"}`)
	f.mustSend(
		http.StatusOK,
		http.MethodPatch,
		"/v1/jobs/"+gone.String()+"/status",
		`{"status":"discarded","reason":"other"}`,
	)

	ids := func(query string) []uuid.UUID {
		got := decodeList(t, f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs"+query, "").Body)
		out := make([]uuid.UUID, 0, len(got.Jobs))

		for _, j := range got.Jobs {
			out = append(out, j.Id)
		}

		return out
	}

	if got := ids(""); len(got) != 2 || slices.Contains(got, gone) {
		t.Errorf("feed = %v, want 2 jobs without the discarded one", got)
	}

	if got := ids("?application_status=saved"); len(got) != 1 || got[0] != saved {
		t.Errorf("saved = %v", got)
	}

	if got := ids("?application_status=saved,applied,discarded"); len(got) != 2 || !slices.Contains(got, gone) {
		t.Errorf("saved+discarded = %v, want both", got)
	}

	// My applications ignores the feed's no-salary preference: none of these jobs publishes a salary.
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/preferences", `{"include_no_salary":false}`)

	if got := ids(""); len(got) != 0 {
		t.Errorf("feed with include_no_salary off = %v, want none", got)
	}

	if got := ids("?application_status=saved,applied,discarded"); len(got) != 2 {
		t.Errorf("applications with include_no_salary off = %v, want both statused jobs", got)
	}
}

// The filter is one comma-separated value; a repeated parameter is refused (why the web client comma-joins).
func TestJobs_RepeatedApplicationStatusIs400(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	f.saveProfile()
	path := "/v1/jobs?application_status=saved&application_status=applied"
	f.mustSend(http.StatusBadRequest, http.MethodGet, path, "")
}

// Privacy path: a discard reason is returned only to the user who wrote it.
func TestJobs_DiscardReasonIsOwnerOnly(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	f.saveProfile()
	id := f.seedJob("Senior Backend Engineer", "Go", "remote")

	statusPath := "/v1/jobs/" + id.String() + "/status"
	f.mustSend(http.StatusOK, http.MethodPatch, statusPath, `{"status":"discarded","reason":"salary"}`)

	for _, req := range [][2]string{{http.MethodPut, "/v1/me/profile"}, {http.MethodPut, "/v1/me/preferences"}} {
		body := jobsCV
		if req[1] == "/v1/me/preferences" {
			body = jobsPrefs
		}

		if rec := f.sendAsAdmin(req[0], req[1], body); rec.Code != http.StatusOK {
			t.Fatalf("B's %s: %d %s", req[1], rec.Code, rec.Body)
		}
	}

	for _, path := range []string{"/v1/jobs/" + id.String(), "/v1/jobs?application_status=discarded", "/v1/jobs"} {
		rec := f.sendAsAdmin(http.MethodGet, path, "")
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "discard_reason") {
			t.Fatalf("B's GET %s = %d %s; want 200 without A's discard_reason", path, rec.Code, rec.Body)
		}
	}
}

// The v0-17 facts: a job with everything known round-trips through the list and the detail, and validates
// against the contract's field names; a job with nothing known gives unknowns and empty lists.
func TestJobs_FullParsingFacts(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	posted := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	full := f.seedFeatures("Senior Backend Engineer", "Go", &posted, parse.Features{
		WorkMode:  parse.Field{Value: "remote"},
		Seniority: parse.Field{Value: "senior", Origin: "rule:title-senior"},
		Salary: parse.Salary{
			Min: ptr(3000.0), Max: ptr(4000.0), Currency: "USD", Period: "month", Basis: "gross", Origin: "api",
		},
		Skills: parse.Skills{
			Required:   []parse.Field{{Value: "Go", Origin: "rule:s"}, {Value: "PostgreSQL", Origin: "rule:s"}},
			NiceToHave: []parse.Field{{Value: "Terraform", Origin: "rule:s"}},
		},
		Languages: []parse.Language{
			{
				Lang:     "en",
				Level:    "C1",
				Required: true,
				Origin:   "rule:l",
			},
			{Lang: "es", Required: false, Origin: "rule:l"},
		},
		HiringModel:    parse.HiringModel{Engagement: "contractor", EOR: true, PayCurrency: "USD", Origin: "rule:h"},
		EmploymentType: parse.Field{Value: "full_time", Origin: "api"},
		RoleFamily:     parse.Field{Value: "engineering", Origin: "api"},
	})
	empty := f.seedJob("Senior Frontend Engineer", "React", "remote") // no facts, no posting date

	f.saveProfile()

	byID := map[uuid.UUID]map[string]any{}
	for _, raw := range decodeRaw(t, f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs", "").Body.Bytes()) {
		byID[uuid.MustParse(fmt.Sprint(raw["id"]))] = raw
	}

	for _, id := range []uuid.UUID{full, empty} {
		var one map[string]any
		if err := json.Unmarshal(f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs/"+id.String(), "").Body.Bytes(),
			&one); err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(one["hiring_model"], byID[id]["hiring_model"]) ||
			!reflect.DeepEqual(one["languages"], byID[id]["languages"]) {
			t.Errorf("job %s: detail and list disagree: %v vs %v", id, one, byID[id])
		}

		if _, ok := asMap(one["source"])["attribution"]; !ok {
			t.Errorf("job %s has no complete source: %v", id, one["source"])
		}
	}

	wantFull := map[string]any{
		"posted_at":           "2026-12-01T09:00:00Z",
		"skills_required":     []any{"Go", "PostgreSQL"},
		"skills_nice_to_have": []any{"Terraform"},
		"languages": []any{
			map[string]any{"lang": "en", "level": "C1", "required": true},
			map[string]any{"lang": "es", "required": false},
		},
		"hiring_model":         map[string]any{"engagement": "contractor", "eor": true, "pay_currency": "USD"},
		"employment_type":      "full_time",
		"role_family":          "engineering",
		"seniority_from_title": true,
	}
	for k, want := range wantFull {
		if got := byID[full][k]; !reflect.DeepEqual(got, want) {
			t.Errorf("full job %s = %v, want %v", k, got, want)
		}
	}

	if got := asMap(byID[full]["salary"])["basis"]; got != "gross" {
		t.Errorf("salary.basis = %v, want gross", got)
	}

	wantEmpty := map[string]any{
		"skills_required": []any{}, "skills_nice_to_have": []any{}, "languages": []any{},
		"hiring_model":    map[string]any{"engagement": "unknown", "eor": false, "pay_currency": "unknown"},
		"employment_type": "unknown", "role_family": "unknown", "seniority_from_title": false,
	}
	for k, want := range wantEmpty {
		if got := byID[empty][k]; !reflect.DeepEqual(got, want) {
			t.Errorf("empty job %s = %v, want %v", k, got, want)
		}
	}

	if _, ok := byID[empty]["posted_at"]; ok {
		t.Errorf("a job with no posting date has posted_at %v", byID[empty]["posted_at"])
	}
}

func decodeRaw(t *testing.T, body []byte) []map[string]any {
	t.Helper()

	var out struct {
		Jobs []map[string]any `json:"jobs"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}

	return out.Jobs
}

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }

func ptr[T any](v T) *T { return &v }

// FR-008: the analysis carries the six components with their state, in the scorer's order, and the skills
// summary for a job that lists required skills; a job that lists none has no skills object and its skills row is
// unknown.
func TestJobs_AnalysisComponentsAndSkillsSummary(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	with := f.seedFeatures("Senior Backend Engineer", "Go", nil, parse.Features{
		WorkMode: parse.Field{Value: "remote"}, Seniority: parse.Field{Value: "senior"},
		Skills: parse.Skills{Required: []parse.Field{{Value: "Go"}, {Value: "PostgreSQL"}, {Value: "Terraform"}}},
	})
	without := f.seedJob("Senior Frontend Engineer", "React", "remote")

	f.saveProfile()

	analysis := func(id uuid.UUID) map[string]any {
		var one map[string]any
		if err := json.Unmarshal(f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs/"+id.String(), "").Body.Bytes(),
			&one); err != nil {
			t.Fatal(err)
		}

		return asMap(one["analysis"])
	}

	a := analysis(with)
	wantKeys := []string{"role_title", "skills", "seniority", "salary", "languages", "work_mode_type"}
	comps, _ := a["components"].([]any)

	if len(comps) != len(wantKeys) {
		t.Fatalf("components = %v, want the six", a["components"])
	}

	points, max := 0.0, 0.0

	for i, raw := range comps {
		c := asMap(raw)
		if c["key"] != wantKeys[i] {
			t.Errorf("component %d is %v, want %s", i, c["key"], wantKeys[i])
		}

		pts, _ := c["points"].(float64)
		top, _ := c["max"].(float64)
		points, max = points+pts, max+top
	}

	if score, _ := a["score"].(float64); points != score || max != 100 {
		t.Errorf("components add up to %v of %v, score %v", points, max, a["score"])
	}

	// The profile holds Go and Postgres (an alias of PostgreSQL), not Terraform.
	wantSkills := map[string]any{"matched": 2.0, "total": 3.0, "missing": []any{"Terraform"}}
	if !reflect.DeepEqual(a["skills"], wantSkills) {
		t.Errorf("skills = %v, want %v", a["skills"], wantSkills)
	}

	b := analysis(without)
	if _, ok := b["skills"]; ok {
		t.Errorf("a job with no required skills has skills %v", b["skills"])
	}

	bComps, _ := b["components"].([]any)
	if c := asMap(bComps[1]); c["key"] != "skills" || c["state"] != "unknown" {
		t.Errorf("skills component of a job listing none = %v, want unknown", c)
	}
}

// v0-33 FR-003: the exact query the website sends for My applications (one comma-joined value, never repeated
// keys) and a two-value Today facet both return 200 with the statused jobs.
func TestJobs_WebsiteQueriesAreAccepted(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	f.saveProfile()
	saved := f.seedJob("Senior Backend Engineer", "Go and Postgres", "remote")
	gone := f.seedJob("Senior Backend Engineer", "Go", "hybrid")
	f.mustSend(http.StatusOK, http.MethodPatch, "/v1/jobs/"+saved.String()+"/status", `{"status":"saved"}`)
	f.mustSend(http.StatusOK, http.MethodPatch, "/v1/jobs/"+gone.String()+"/status",
		`{"status":"discarded","reason":"other"}`)

	applications := "/v1/jobs?status=all&limit=100" +
		"&application_status=saved%2Capplied%2Cinterview%2Coffer%2Crejected%2Cdiscarded"
	got := decodeList(t, f.mustSend(http.StatusOK, http.MethodGet, applications, "").Body)

	statuses := map[uuid.UUID]ApplicationStatus{}
	for _, j := range got.Jobs {
		if j.Status != nil {
			statuses[j.Id] = *j.Status
		}
	}

	if len(statuses) != 2 || statuses[saved] != ApplicationStatusSaved || statuses[gone] != ApplicationStatusDiscarded {
		t.Errorf("My applications query returned %v, want saved and discarded with their statuses", statuses)
	}

	facet := decodeList(t, f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs?work_mode=remote%2Chybrid", "").Body)
	if len(facet.Jobs) == 0 {
		t.Error("a two-value work_mode facet returned no jobs")
	}
}

// v0-33 FR-005: a job the user added shows on My applications once it has a status, with its own source type.
func TestJobs_AddedJobWithStatusIsOnMyApplications(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	f.saveProfile()

	var user uuid.UUID
	if err := f.pool.QueryRow(context.Background(), "SELECT id FROM users WHERE email = $1", auth.DevUserEmail).
		Scan(&user); err != nil {
		t.Fatal(err)
	}

	added := uuid.New()
	features, _ := json.Marshal(
		parse.Features{WorkMode: parse.Field{Value: "remote"}, Seniority: parse.Field{Value: "senior"}},
	)
	eligibility, _ := json.Marshal(geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CL"}})

	if _, err := f.pool.Exec(context.Background(),
		`INSERT INTO added_jobs (id, user_id, url, site_domain, company, title, location_text, notes,
			features_json, eligibility_json) VALUES ($1, $2, $3, 'jobs.example.com', 'Elsewhere Inc',
			'Added Backend Role', 'Chile', '', $4, $5)`,
		added, user, "https://jobs.example.com/"+added.String(), features, eligibility); err != nil {
		t.Fatal(err)
	}

	f.mustSend(http.StatusOK, http.MethodPatch, "/v1/jobs/"+added.String()+"/status", `{"status":"saved"}`)

	got := decodeList(t, f.mustSend(http.StatusOK, http.MethodGet,
		"/v1/jobs?status=all&application_status=saved%2Capplied%2Cdiscarded&limit=100", "").Body)

	for _, j := range got.Jobs {
		if j.Id == added {
			if j.Source.Type != "user_added" || j.Status == nil || *j.Status != ApplicationStatusSaved {
				t.Errorf("added job = source %q status %v, want user_added and saved", j.Source.Type, j.Status)
			}

			return
		}
	}

	t.Fatalf("the added job with a status is missing from My applications: %+v", got.Jobs)
}

// v0-33 FR-006, data-integrity path: discarding needs one of the eight reasons.
func TestUpdateJobStatus_DiscardNeedsAReason(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	f.saveProfile()
	id := f.seedJob("Senior Backend Engineer", "Go", "remote")
	path := "/v1/jobs/" + id.String() + "/status"

	for _, body := range []string{
		`{"status":"discarded"}`,
		`{"status":"discarded","reason":""}`,
		`{"status":"discarded","reason":null}`,
		`{"status":"discarded","reason":"too far"}`,
		`{"status":"discarded","reason":"Salary"}`,
	} {
		rec := f.mustSend(http.StatusBadRequest, http.MethodPatch, path, body)
		if !strings.Contains(rec.Body.String(), `"bad_request"`) ||
			!strings.Contains(rec.Body.String(), "applied_elsewhere") {
			t.Errorf("%s: body = %s, want bad_request listing the allowed reasons", body, rec.Body)
		}
	}

	if status, rows := f.userJobStatus(id); rows != 0 {
		t.Fatalf("a refused discard left status %q (%d rows)", status, rows)
	}

	for _, reason := range jobs.DiscardReasons {
		f.mustSend(http.StatusOK, http.MethodPatch, path, `{"status":"discarded","reason":"`+reason+`"}`)
	}

	f.mustSend(http.StatusOK, http.MethodPatch, path, `{"status":"saved"}`)
}

// jobs.DiscardReasons (which cannot import this package) must be exactly the generated enum.
func TestDiscardReasons_MatchTheContractEnum(t *testing.T) {
	for _, r := range jobs.DiscardReasons {
		if !DiscardReason(r).Valid() {
			t.Errorf("jobs.DiscardReasons has %q, which the contract's DiscardReason does not", r)
		}
	}

	src, err := os.ReadFile("openapi.gen.go")
	if err != nil {
		t.Fatal(err)
	}

	declared := regexp.MustCompile(`(?m)^\s+DiscardReason\w+\s+DiscardReason = "`).FindAll(src, -1)
	if len(declared) != len(jobs.DiscardReasons) {
		t.Fatalf("the contract declares %d discard reasons, jobs.DiscardReasons has %d",
			len(declared), len(jobs.DiscardReasons))
	}
}

// The feed's role_family filter keeps the requested families and the jobs whose family is unknown; no filter lists all;
// each job reads its family, or unknown (FR-005, FR-007).
func TestJobs_RoleFamilyFilter(t *testing.T) {
	f := newAPI(t, 0)

	seed := func(title, family string) uuid.UUID {
		field := parse.Field{Value: family}
		if family != "unknown" {
			field.Origin = "api"
		}

		return f.seedFeatures(title, "Go", nil, parse.Features{
			WorkMode: parse.Field{Value: "remote"}, Seniority: parse.Field{Value: "senior"}, RoleFamily: field,
		})
	}
	design, eng, unknown := seed(
		"Product Designer",
		"design",
	), seed(
		"Backend Engineer",
		"engineering",
	), seed(
		"Wizard",
		"unknown",
	)

	f.saveProfile()

	listed := func(query string) map[uuid.UUID]string {
		out := map[uuid.UUID]string{}
		for _, raw := range decodeRaw(t, f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs"+query, "").Body.Bytes()) {
			out[uuid.MustParse(fmt.Sprint(raw["id"]))] = fmt.Sprint(raw["role_family"])
		}

		return out
	}

	tests := []struct {
		query string
		want  map[uuid.UUID]string
	}{
		{"", map[uuid.UUID]string{design: "design", eng: "engineering", unknown: "unknown"}},
		{"?role_family=design", map[uuid.UUID]string{design: "design", unknown: "unknown"}},
		{
			"?role_family=design%2Cengineering",
			map[uuid.UUID]string{design: "design", eng: "engineering", unknown: "unknown"},
		},
	}
	for _, tc := range tests {
		if got := listed(tc.query); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("GET /v1/jobs%s = %v, want %v", tc.query, got, tc.want)
		}
	}
}

// v1-59: getJob carries the converted salary (the minimum's currency, the ECB rate date); a list item never does.
func TestJobs_ConvertedSalaryIsOnGetJobOnly(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	low, high := 3000.0, 4000.0
	id := f.seedFeatures("Senior Backend Engineer", "Go", nil, parse.Features{
		WorkMode: parse.Field{Value: "remote"}, Seniority: parse.Field{Value: "senior"},
		Salary: parse.Salary{Min: &low, Max: &high, Currency: "USD", Period: "month", Basis: "gross"},
	})

	for code, rate := range map[string]float64{"USD": 1, "BRL": 5} {
		if _, err := f.pool.Exec(
			context.Background(),
			"INSERT INTO fx_rates (date, currency, usd_rate) VALUES ((now() at time zone 'utc')::date, $1, $2)",
			code,
			rate,
		); err != nil {
			t.Fatal(err)
		}
	}

	f.saveProfile()

	type salaryBody struct {
		Salary *struct {
			Converted *struct {
				Currency string   `json:"currency"`
				Min      *float64 `json:"min"`
				Max      *float64 `json:"max"`
				Period   string   `json:"period"`
				RateDate string   `json:"rate_date"`
			} `json:"converted"`
		} `json:"salary"`
	}

	get := func() salaryBody {
		var b salaryBody
		if err := json.Unmarshal(
			f.mustSend(http.StatusOK, http.MethodGet, "/v1/jobs/"+id.String(), "").Body.Bytes(),
			&b,
		); err != nil {
			t.Fatal(err)
		}

		return b
	}

	if b := get(); b.Salary == nil || b.Salary.Converted != nil {
		t.Errorf("converted without a minimum salary: %+v", b.Salary)
	}

	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/preferences", `{"min_salary":{"amount":15000,"currency":"BRL"}}`)

	c := get().Salary.Converted
	if c == nil || c.Currency != "BRL" || *c.Min != 15000 || *c.Max != 20000 || c.Period != "month" ||
		c.RateDate != time.Now().UTC().Format(time.DateOnly) {
		t.Fatalf("converted = %+v, want BRL 15000-20000 per month at today's rate date", c)
	}

	if body := f.mustSend(
		http.StatusOK,
		http.MethodGet,
		"/v1/jobs",
		"",
	).Body.String(); strings.Contains(
		body,
		"converted",
	) {
		t.Errorf("a list item carries a converted salary: %s", body)
	}
}
