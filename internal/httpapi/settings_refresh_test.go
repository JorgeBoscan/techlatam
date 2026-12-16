package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/settings/github"
)

const refreshPath = "/v1/admin/settings/refresh"

var adminSession = auth.Identity{
	UserID: uuid.MustParse("22222222-2222-4222-8222-222222222222"), Subject: "dev:admin",
	Method: auth.MethodSession, Admin: true, Status: auth.StatusActive,
}

type fakeRefresher struct {
	res   settings.Result
	err   error
	actor settings.Actor
	calls int
}

func (f *fakeRefresher) Run(_ context.Context, a settings.Actor) (settings.Result, error) {
	f.calls++
	f.actor = a
	return f.res, f.err
}

func refreshHandler(f SettingsRefresher) http.Handler {
	h, _ := NewHandler(
		NewServer(nil, WithSettingsRefresh(f)),
		MiddlewaresWithPause(identityAuth(adminSession), nil, verifiedStates{})...)
	return h
}

func post(h http.Handler) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost, refreshPath, nil))
	return rec
}

func TestRefreshSettings_ReportsCountsAndNamesTheAdmin(t *testing.T) {
	f := &fakeRefresher{res: settings.Result{
		Outcome: settings.OutcomeActivated, Origin: "github:abc", Files: 7, JobsSkipped: 3, JobsUnskipped: 1,
		UnusedJobIDs: []string{"greenhouse:42"},
	}}
	rec := post(refreshHandler(f))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := `{"files":7,"jobs_skipped":3,"jobs_unskipped":1,"origin":"github:abc",` +
		`"outcome":"activated","unused_job_ids":["greenhouse:42"]}`
	gotJSON, _ := json.Marshal(got)
	if string(gotJSON) != want {
		t.Errorf("body = %s, want %s", gotJSON, want)
	}
	if f.actor.UserID != adminSession.UserID.String() {
		t.Errorf("actor %+v, want the admin's user id", f.actor)
	}
}

func TestRefreshSettings_NoUnusedIDsIsAnEmptyList(t *testing.T) {
	rec := post(
		refreshHandler(&fakeRefresher{res: settings.Result{Outcome: settings.OutcomeUnchanged, Origin: "github:a"}}),
	)
	if !strings.Contains(rec.Body.String(), `"unused_job_ids":[]`) {
		t.Errorf("body = %s, want an empty list, not null", rec.Body)
	}
}

func TestRefreshSettings_FailuresMapToStatusAndCodeAndNeverEchoDetail(t *testing.T) {
	const secret = "tok_SECRET"
	tests := []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("%w: %w", settings.ErrFetch, github.ErrUnreachable), 502, "repo_unreachable"},
		{fmt.Errorf("%w: %w", settings.ErrFetch, github.ErrAuth), 502, "repo_refused"},
		{fmt.Errorf("%w: %w", settings.ErrFetch, github.ErrTooLarge), 502, "settings_too_large"},
		{fmt.Errorf("%w: %w", settings.ErrFetch, github.ErrUpstream), 502, "repo_bad_response"},
		{settings.ErrTokenMissing, 502, "settings_token_missing"},
		{settings.ErrFetch, 502, "repo_unreachable"},
		{fmt.Errorf("%w: %w", settings.ErrFetch, github.ErrTimeout), 504, "refresh_timeout"},
		{context.DeadlineExceeded, 504, "refresh_timeout"},
		{errors.New("database said " + secret), 500, "refresh_failed"},
	}
	for _, tc := range tests {
		rec := post(refreshHandler(&fakeRefresher{err: tc.err}))
		if rec.Code != tc.status {
			t.Errorf("%v: status %d, want %d", tc.err, rec.Code, tc.status)
		}
		if e := decodeError(t, rec.Body.Bytes()); e.Error.Code != tc.code {
			t.Errorf("%v: code %q, want %q", tc.err, e.Error.Code, tc.code)
		}
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("%v: the body shows the error text: %s", tc.err, rec.Body)
		}
	}
}

func TestRefreshSettings_ABadSetIs422WithAtMost50Details(t *testing.T) {
	probs := make([]settings.Problem, 0, 60)
	for i := range 60 {
		probs = append(
			probs,
			settings.Problem{File: "settings/global.yaml", Path: fmt.Sprintf("defaults.x%d", i), Rule: "unknown field"},
		)
	}
	rec := post(refreshHandler(&fakeRefresher{err: &settings.ValidationError{Problems: probs}}))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	e := decodeError(t, rec.Body.Bytes())
	if e.Error.Code != "settings_invalid" || e.Error.Details == nil || len(*e.Error.Details) != 50 {
		t.Fatalf("error = %+v, want settings_invalid with 50 details", e.Error)
	}
	if d := (*e.Error.Details)[0]; d.File != "settings/global.yaml" || d.Path != "defaults.x0" ||
		d.Rule != "unknown field" {
		t.Errorf("first detail = %+v", d)
	}
}

// One guard only: a user session and a personal token never reach the refresher.
func TestRefreshSettings_OnlyAnAdminSessionReachesTheRefresher(t *testing.T) {
	f := &fakeRefresher{}
	user := adminSession
	user.Admin = false
	token := adminSession
	token.Method = auth.MethodPersonalToken
	for name, id := range map[string]auth.Identity{"user": user, "token": token} {
		h, _ := NewHandler(
			NewServer(nil, WithSettingsRefresh(f)),
			MiddlewaresWithPause(identityAuth(id), nil, verifiedStates{})...)
		if rec := post(h); rec.Code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, rec.Code)
		}
	}
	if f.calls != 0 {
		t.Errorf("the refresher ran %d times for callers that are not admins", f.calls)
	}
}

func TestRefreshSettings_WithoutARefresherIsNotImplemented(t *testing.T) {
	h, _ := NewHandler(NewServer(nil), MiddlewaresWithPause(identityAuth(adminSession), nil, verifiedStates{})...)
	if rec := post(h); rec.Code != http.StatusNotImplemented {
		t.Errorf("status %d, want 501", rec.Code)
	}
}
