package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/sourcesadmin"
)

var sourcesAdmin = auth.Identity{
	Subject: "sources-admin", Method: auth.MethodSession, Admin: true, Status: auth.StatusActive,
	UserID: uuid.MustParse("11111111-1111-1111-1111-111111111111"),
}

// fakeSources answers what a test sets and records who asked for what.
type fakeSources struct {
	list     sourcesadmin.Sources
	next     *time.Time
	err      error
	admin    uuid.UUID
	rerunKey string
	failures sourcesadmin.Failures
	calls    int // Failures calls
}

func (f *fakeSources) List(_ context.Context, admin uuid.UUID) (sourcesadmin.Sources, error) {
	f.admin = admin

	return f.list, f.err
}

func (f *fakeSources) Rerun(_ context.Context, admin uuid.UUID, source string) (*time.Time, error) {
	f.admin, f.rerunKey = admin, source

	return f.next, f.err
}

func (f *fakeSources) Failures(_ context.Context, admin uuid.UUID, source string) (sourcesadmin.Failures, error) {
	f.admin, f.rerunKey = admin, source
	f.calls++

	return f.failures, f.err
}

func sourcesHandler(svc AdminSourcesService) http.Handler {
	h, _ := NewHandler(NewServer(nil, WithAdminSources(svc)),
		MiddlewaresWithPause(identityAuth(sourcesAdmin), nil, verifiedStates{})...)

	return h
}

func TestAdminSources_ListIsTheTabsShape(t *testing.T) {
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	next := at.Add(6 * time.Hour)
	svc := &fakeSources{list: sourcesadmin.Sources{
		GeneratedAt: at, CooldownHours: 6,
		Sources: []sourcesadmin.Status{
			{Source: "greenhouse", Enabled: true, NextRerunAt: &next, Run: &metrics.Source{
				Name: "greenhouse", Enabled: true, Status: "ok", Jobs: 12, LastRunAt: &at, FinishedAt: &at,
			}, Rerun: &sourcesadmin.Rerun{RequestedAt: at, State: sourcesadmin.RerunStarting}},
			{Source: "lever", Enabled: false, Note: "Paused: terms review"},
		},
	}}

	rec := call(sourcesHandler(svc), http.MethodGet, "/v1/admin/sources", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("GET = %d: %s", rec.Code, rec.Body)
	}

	var got struct {
		CooldownHours int              `json:"cooldown_hours"`
		Sources       []map[string]any `json:"sources"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}

	if got.CooldownHours != 6 || len(got.Sources) != 2 {
		t.Fatalf("body = %s", rec.Body)
	}

	// A source that never ran carries run and next_rerun_at as null, not as missing keys.
	lever := got.Sources[1]
	if v, ok := lever["run"]; !ok || v != nil {
		t.Errorf("lever.run = %v (present %v), want an explicit null", v, ok)
	}

	if v, ok := lever["next_rerun_at"]; !ok || v != nil {
		t.Errorf("lever.next_rerun_at = %v (present %v), want an explicit null", v, ok)
	}

	if svc.admin != sourcesAdmin.UserID {
		t.Errorf("the service was asked for admin %v, want the caller %v", svc.admin, sourcesAdmin.UserID)
	}

	// The re-run state and the note (FR-001, FR-007): present when the service gave them, absent otherwise.
	rerun, _ := got.Sources[0]["rerun"].(map[string]any)
	if rerun["state"] != "starting" || rerun["requested_at"] != "2026-12-16T09:00:00Z" {
		t.Errorf("greenhouse.rerun = %v, want starting at 2026-12-16T09:00:00Z", got.Sources[0]["rerun"])
	}

	if _, ok := got.Sources[0]["note"]; ok {
		t.Errorf("greenhouse has a note %v, want the key absent", got.Sources[0]["note"])
	}

	if _, ok := lever["rerun"]; ok || lever["note"] != "Paused: terms review" {
		t.Errorf("lever = %v, want no rerun and its note", lever)
	}
}

func TestAdminSources_RerunStatuses(t *testing.T) {
	next := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		name       string
		svc        fakeSources
		wantStatus int
		wantCode   string
		wantReason string
	}{
		{"started", fakeSources{next: &next}, http.StatusAccepted, "", ""},
		{"unknown", fakeSources{err: sourcesadmin.ErrUnknownSource}, http.StatusNotFound, "not_found", ""},
		{"unavailable", fakeSources{err: sourcesadmin.ErrUnavailable},
			http.StatusServiceUnavailable, "unavailable", ""},
		{"a failure", fakeSources{err: errors.New("boom")}, http.StatusInternalServerError, "internal", ""},
		{"cooldown", fakeSources{err: &sourcesadmin.ConflictError{Reason: "cooldown", NextAt: &next}},
			http.StatusConflict, "", "cooldown"},
		{"running", fakeSources{err: &sourcesadmin.ConflictError{Reason: "running"}},
			http.StatusConflict, "", "running"},
		{"disabled", fakeSources{err: &sourcesadmin.ConflictError{Reason: "disabled"}},
			http.StatusConflict, "", "disabled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := call(sourcesHandler(&tc.svc), http.MethodPost, "/v1/admin/sources/lever/rerun", "")

			if rec.Code != tc.wantStatus {
				t.Fatalf("status %d, want %d: %s", rec.Code, tc.wantStatus, rec.Body)
			}

			if tc.svc.rerunKey != "lever" {
				t.Errorf("the service got key %q, want lever", tc.svc.rerunKey)
			}

			if tc.wantCode != "" && decodeError(t, rec.Body.Bytes()).Error.Code != tc.wantCode {
				t.Errorf("error code %s, want %s", rec.Body, tc.wantCode)
			}

			if tc.wantReason != "" {
				var c AdminSourceRerunConflict
				if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || string(c.Reason) != tc.wantReason ||
					c.Error != AdminSourceRerunConflictErrorConflict {
					t.Errorf("conflict body %s (%v), want reason %s", rec.Body, err, tc.wantReason)
				}

				if tc.wantReason == "cooldown" && (c.NextRerunAt == nil || !c.NextRerunAt.Equal(next)) {
					t.Errorf("cooldown without its end: %s", rec.Body)
				}
			}
		})
	}
}

func TestAdminSources_RerunAcceptedBodyCarriesTheNextTime(t *testing.T) {
	next := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)

	rec := call(sourcesHandler(&fakeSources{next: &next}), http.MethodPost, "/v1/admin/sources/greenhouse/rerun", "")

	var got AdminSourceRerun
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Source != "greenhouse" ||
		got.NextRerunAt == nil || !got.NextRerunAt.Equal(next) {
		t.Errorf("body %s (%v), want greenhouse and %v", rec.Body, err, next)
	}

	// No cooldown: the time is an explicit null.
	rec = call(sourcesHandler(&fakeSources{}), http.MethodPost, "/v1/admin/sources/greenhouse/rerun", "")

	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}

	if v, ok := raw["next_rerun_at"]; !ok || v != nil {
		t.Errorf("next_rerun_at = %v (present %v), want an explicit null", v, ok)
	}
}

// Without the service both routes answer like the other optional admin services: not implemented.
func TestAdminSources_WithoutTheServiceTheRoutesAreNotImplemented(t *testing.T) {
	h, _ := NewHandler(NewServer(nil), MiddlewaresWithPause(identityAuth(sourcesAdmin), nil, verifiedStates{})...)

	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/v1/admin/sources"}, {http.MethodPost, "/v1/admin/sources/lever/rerun"},
		{http.MethodGet, "/v1/admin/sources/lever/failures"},
	} {
		req := httptest.NewRequestWithContext(context.Background(), r.method, r.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotImplemented {
			t.Errorf("%s %s = %d, want 501", r.method, r.path, rec.Code)
		}
	}
}

// Both routes are in the contract's route table under the admin prefix, so the sweeps (user session, personal token,
// second factor) cover them; this fails if one is renamed out of the table.
func TestAdminSources_BothRoutesAreInTheAdminSweep(t *testing.T) {
	_, routes := NewHandler(NewServer(nil))
	admin := adminRoutes(t, routes)

	for _, want := range []string{
		"GET /v1/admin/sources", "POST /v1/admin/sources/{source}/rerun", "GET /v1/admin/sources/{source}/failures",
	} {
		if !routeExists(admin, want) {
			t.Errorf("%q is not an admin route of the table", want)
		}
	}
}

func TestAdminSources_FailuresIsTheDialogsShape(t *testing.T) {
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	svc := &fakeSources{failures: sourcesadmin.Failures{
		Source: "lever", RunStartedAt: &at, Recorded: true, More: 3,
		Failures: []sourcesadmin.Failure{
			{Target: "acme-gone", Kind: "http_status", Status: 404, At: at},
			{Target: "acme-slow", Kind: "timeout", At: at},
		},
	}}

	rec := call(sourcesHandler(svc), http.MethodGet, "/v1/admin/sources/lever/failures", "")

	if rec.Code != http.StatusOK || svc.rerunKey != "lever" || svc.admin != sourcesAdmin.UserID {
		t.Fatalf("GET = %d (key %q, admin %v): %s", rec.Code, svc.rerunKey, svc.admin, rec.Body)
	}

	var got struct {
		Recorded bool             `json:"recorded"`
		More     int              `json:"more"`
		Failures []map[string]any `json:"failures"`
	}
	if err := json.Unmarshal(
		rec.Body.Bytes(),
		&got,
	); err != nil || !got.Recorded || got.More != 3 ||
		len(got.Failures) != 2 {
		t.Fatalf("body %s (%v), want recorded, 3 more and 2 failures", rec.Body, err)
	}

	if got.Failures[0]["status"] != float64(404) || got.Failures[0]["kind"] != "http_status" {
		t.Errorf("first failure = %v, want http_status 404", got.Failures[0])
	}

	if _, ok := got.Failures[1]["status"]; ok {
		t.Errorf("a timeout carries status %v, want the key absent", got.Failures[1]["status"])
	}

	// A run with no list is an empty array, never null.
	rec = call(sourcesHandler(&fakeSources{failures: sourcesadmin.Failures{Source: "lever"}}),
		http.MethodGet, "/v1/admin/sources/lever/failures", "")
	if !strings.Contains(rec.Body.String(), `"failures":[]`) ||
		!strings.Contains(rec.Body.String(), `"recorded":false`) {
		t.Errorf("body %s, want recorded false and failures []", rec.Body)
	}
}

// A Partial run with no failed target says why: the three counts are in the body, as numbers, even when they are 0.
func TestAdminSources_FailuresCarryTheCountsThatExplainAnEmptyList(t *testing.T) {
	svc := &fakeSources{failures: sourcesadmin.Failures{
		Source: "lever", Recorded: true, NotStarted: 3, Unsaved: 4, Crashed: 2,
	}}

	rec := call(sourcesHandler(svc), http.MethodGet, "/v1/admin/sources/lever/failures", "")

	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body %s: %v", rec.Body, err)
	}

	for key, want := range map[string]float64{"not_started": 3, "unsaved": 4, "crashed": 2} {
		if got[key] != want {
			t.Errorf("%s = %v in %s, want %v", key, got[key], rec.Body, want)
		}
	}
}

func TestAdminSources_FailuresStatuses(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"unknown", sourcesadmin.ErrUnknownSource, http.StatusNotFound},
		{"an audit or read failure", errors.New("boom"), http.StatusInternalServerError},
	} {
		rec := call(sourcesHandler(&fakeSources{err: tc.err}), http.MethodGet, "/v1/admin/sources/lever/failures", "")
		if rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d: %s", tc.name, rec.Code, tc.want, rec.Body)
		}
	}
}

// FR-005: a user session and a personal token are refused before the service runs; only an admin session reaches it.
func TestAdminSources_FailuresRefusesUserSessionsAndPersonalTokens(t *testing.T) {
	user := auth.Identity{
		Subject: "user", Method: auth.MethodSession, Status: auth.StatusActive,
		UserID: uuid.MustParse("22222222-2222-2222-2222-222222222222"),
	}
	token := sourcesAdmin
	token.Method = auth.MethodPersonalToken

	for name, id := range map[string]auth.Identity{"user session": user, "personal token": token} {
		svc := &fakeSources{}
		h, _ := NewHandler(NewServer(nil, WithAdminSources(svc)),
			MiddlewaresWithPause(identityAuth(id), nil, verifiedStates{})...)

		rec := call(h, http.MethodGet, "/v1/admin/sources/lever/failures", "")
		if rec.Code != http.StatusForbidden || svc.calls != 0 {
			t.Errorf("%s: status %d, service calls %d, want 403 and none: %s", name, rec.Code, svc.calls, rec.Body)
		}
	}
}
