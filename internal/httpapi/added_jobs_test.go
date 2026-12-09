package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/addedjobs"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
)

const addJobBody = `{"url":"https://example.org/jobs/1","company":"Acme","title":"Backend Engineer"}`

var sessionUser = &auth.Identity{UserID: uuid.New(), Method: auth.MethodSession}

// fakeAddedJobs answers with a canned result and records who called.
type fakeAddedJobs struct {
	err     error
	usage   addedjobs.Usage
	gotIn   addedjobs.Input
	gotUser uuid.UUID
	// gotAdmin is the admin flag the last call saw.
	gotAdmin, called bool
}

func (f *fakeAddedJobs) Add(_ context.Context, u uuid.UUID, admin bool, in addedjobs.Input) (jobs.Item, error) {
	f.called, f.gotUser, f.gotIn, f.gotAdmin = true, u, in, admin
	if f.err != nil {
		return jobs.Item{}, f.err
	}

	return jobs.Item{
		ID: uuid.New(), Title: in.Title, Company: in.Company,
		Source: json.RawMessage(`{"name":"example.org","type":"user_added","url":"` + in.URL +
			`","attribution":"Added by you","retrieved_at":"2026-12-06T10:00:00Z"}`),
	}, nil
}

func (f *fakeAddedJobs) Usage(_ context.Context, u uuid.UUID, admin bool) (addedjobs.Usage, error) {
	f.called, f.gotUser, f.gotAdmin = true, u, admin

	return f.usage, f.err
}

// addedJobsHandler serves the real routes with a stand-in for the auth middleware that sets id (nil: signed out).
func addedJobsHandler(svc AddedJobsService, id *auth.Identity) http.Handler {
	opts := []ServerOption{}
	if svc != nil {
		opts = append(opts, WithAddedJobs(svc))
	}

	signIn := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if id != nil {
				r = r.WithContext(auth.WithIdentity(r.Context(), *id))
			}

			next.ServeHTTP(w, r)
		})
	}
	h, _ := NewHandler(NewServer(nil, opts...), signIn)

	return h
}

func postAddJob(h http.Handler, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(
		context.Background(), http.MethodPost, "/v1/me/added-jobs", bytes.NewBufferString(body)))

	return rec
}

func getUsage(h http.Handler) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(
		context.Background(), http.MethodGet, "/v1/me/added-jobs/usage", nil))

	return rec
}

func TestAddedJobsUnwiredAnswers501(t *testing.T) {
	h := addedJobsHandler(nil, sessionUser)

	recs := map[string]*httptest.ResponseRecorder{"post": postAddJob(h, addJobBody), "usage": getUsage(h)}
	for name, rec := range recs {
		if rec.Code != http.StatusNotImplemented {
			t.Errorf("%s: status %d, want 501", name, rec.Code)
		}
	}
}

func TestAddedJobsNeedAnIdentity(t *testing.T) {
	h := addedJobsHandler(&fakeAddedJobs{}, nil)

	if rec := postAddJob(h, addJobBody); rec.Code != http.StatusUnauthorized {
		t.Errorf("post: status %d, want 401", rec.Code)
	}

	if rec := getUsage(h); rec.Code != http.StatusUnauthorized {
		t.Errorf("usage: status %d, want 401", rec.Code)
	}
}

func TestAddJobCreatedHasACompleteSource(t *testing.T) {
	svc := &fakeAddedJobs{}
	rec := postAddJob(addedJobsHandler(svc, sessionUser), addJobBody)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d, want 201: %s", rec.Code, rec.Body)
	}

	var job Job
	if err := json.Unmarshal(rec.Body.Bytes(), &job); err != nil {
		t.Fatal(err)
	}

	src := job.Source
	if src.Name != "example.org" || src.Type != "user_added" || src.Url == "" || src.Attribution == "" ||
		src.RetrievedAt.IsZero() {
		t.Errorf("source is incomplete: %+v", src)
	}

	if svc.gotUser != sessionUser.UserID || svc.gotIn.Company != "Acme" || svc.gotIn.Title != "Backend Engineer" {
		t.Errorf("service saw user %v, input %+v", svc.gotUser, svc.gotIn)
	}
}

func TestAddJobFieldErrorsAre400WithTheFieldCode(t *testing.T) {
	for _, tc := range []struct{ field, code string }{
		{"url", addedjobs.CodeInvalidURL}, {"company", addedjobs.CodeRequired}, {"notes", addedjobs.CodeTooLong},
	} {
		svc := &fakeAddedJobs{err: &addedjobs.InvalidError{Field: tc.field, Code: tc.code}}
		rec := postAddJob(addedJobsHandler(svc, sessionUser), addJobBody)

		var body Error
		_ = json.Unmarshal(rec.Body.Bytes(), &body)

		if rec.Code != http.StatusBadRequest || body.Error.Code != tc.code ||
			body.Error.Fields == nil || (*body.Error.Fields)[0] != "/"+tc.field {
			t.Errorf("%s: status %d, body %s", tc.field, rec.Code, rec.Body)
		}
	}
}

func TestAddJobLimitIs429InTheErrorShape(t *testing.T) {
	reset := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		err  *addedjobs.LimitError
		code string
		next *time.Time
	}{
		{&addedjobs.LimitError{Limit: addedjobs.LimitDaily, ResetsAt: &reset}, "daily_limit_reached", &reset},
		{&addedjobs.LimitError{Limit: addedjobs.LimitTotal}, "total_limit_reached", nil},
	} {
		rec := postAddJob(addedJobsHandler(&fakeAddedJobs{err: tc.err}, sessionUser), addJobBody)

		var body Error
		_ = json.Unmarshal(rec.Body.Bytes(), &body)

		sameNext := (tc.next == nil && body.Error.NextAllowedAt == nil) ||
			(tc.next != nil && body.Error.NextAllowedAt != nil && body.Error.NextAllowedAt.Equal(*tc.next))
		if rec.Code != http.StatusTooManyRequests || body.Error.Code != tc.code || body.Error.Message == "" ||
			!sameNext {
			t.Errorf("%s: status %d, body %s", tc.code, rec.Code, rec.Body)
		}
	}
}

func TestAddJobRefusesABodyWithAnExtraField(t *testing.T) {
	svc := &fakeAddedJobs{}
	rec := postAddJob(
		addedJobsHandler(svc, sessionUser),
		`{"url":"https://example.org/1","company":"A","title":"B","description":"x"}`,
	)

	if rec.Code != http.StatusBadRequest || svc.called {
		t.Errorf("status %d, service called %v", rec.Code, svc.called)
	}
}

func TestAddedJobsAdminFlagComesOnlyFromASession(t *testing.T) {
	for _, tc := range []struct {
		name  string
		id    auth.Identity
		admin bool
	}{
		{"admin session", auth.Identity{UserID: uuid.New(), Method: auth.MethodSession, Admin: true}, true},
		{"user session", auth.Identity{UserID: uuid.New(), Method: auth.MethodSession}, false},
		{"a personal-token request reaches the service with admin=false",
			auth.Identity{UserID: uuid.New(), Method: auth.MethodPersonalToken, Admin: true}, false},
	} {
		svc := &fakeAddedJobs{}
		h := addedJobsHandler(svc, &tc.id)

		if rec := postAddJob(h, addJobBody); rec.Code != http.StatusCreated || svc.gotAdmin != tc.admin {
			t.Errorf("%s: add status %d, admin %v", tc.name, rec.Code, svc.gotAdmin)
		}

		svc.gotAdmin = !tc.admin
		if rec := getUsage(h); rec.Code != http.StatusOK || svc.gotAdmin != tc.admin {
			t.Errorf("%s: usage status %d, admin %v", tc.name, rec.Code, svc.gotAdmin)
		}
	}
}

func TestAddedJobsUsageNullLimitsForAnAdmin(t *testing.T) {
	svc := &fakeAddedJobs{usage: addedjobs.Usage{Today: 3, Total: 7}}
	rec := getUsage(addedJobsHandler(svc, sessionUser))

	var raw map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &raw)

	if v, ok := raw["daily_limit"]; !ok || v != nil || raw["total_limit"] != nil || raw["today"] != float64(3) {
		t.Errorf("body %s: daily_limit and total_limit must be present and null", rec.Body)
	}
}
