package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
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
	jobsCV = `{"schema":"profile.v1","role_families":["software_engineering"],"target_titles":["Backend Engineer"],` +
		`"seniority":"senior","skills":[{"name":"Go"},{"name":"Postgres"},{"name":"Kubernetes"}]}`
	jobsPrefs = `{"country":"CL","work_modes":["remote"]}`
)

type listBody struct {
	Jobs       []Job   `json:"jobs"`
	NextCursor *string `json:"next_cursor"`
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
	exec(`INSERT INTO jobs (id, company_id, source, external_id, url, title, summary, content_hash, status)
		VALUES ($1, $2, 'greenhouse', $5, $6, $3, $4, 'h', 'open')`,
		id, company, title, summary, id.String(), "https://example.test/"+id.String())

	features, _ := json.Marshal(parse.Features{
		WorkMode: parse.Field{Value: workMode}, Seniority: parse.Field{Value: "senior"},
	})
	eligibility, _ := json.Marshal(geo.Eligibility{Status: geo.StatusEligible, Countries: []string{"CL"}})
	source := fmt.Sprintf(`{"name":"Greenhouse","type":"ats","url":"https://example.test/%s",`+
		`"attribution":"Posted on Acme's Greenhouse job board","retrieved_at":"2026-12-05T10:00:00Z"}`, id)

	exec(`INSERT INTO job_features (job_id, features_json, eligibility_json, sources_json, rules_version)
		VALUES ($1, $2, $3, $4, 'r1')`, id, features, eligibility, source)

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
			"role_family and language are not applied in v0, status=new keeps jobs with no row: got %d jobs",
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
	id := f.seedJob("Senior Backend Engineer", "Go and Postgres on AWS", "remote")
	f.saveProfile()

	want := map[string]string{"es": "Tienes", "pt": "Você tem", "fr": "Matches", "": "Matches"}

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
	f.h, _ = NewHandler(srv, Middlewares(realAuth(f.pool, auth.Uncapped{}))...)

	for _, path := range []string{"/v1/jobs", "/v1/jobs/" + id.String()} {
		rec := f.mustSend(http.StatusServiceUnavailable, http.MethodGet, path, "")
		if got := errBody(t, rec).Error.Code; got != "scoring_unavailable" {
			t.Errorf("GET %s: code %q, want scoring_unavailable", path, got)
		}
	}
}
