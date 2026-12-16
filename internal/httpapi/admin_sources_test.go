package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
}

func (f *fakeSources) List(_ context.Context, admin uuid.UUID) (sourcesadmin.Sources, error) {
	f.admin = admin

	return f.list, f.err
}

func (f *fakeSources) Rerun(_ context.Context, admin uuid.UUID, source string) (*time.Time, error) {
	f.admin, f.rerunKey = admin, source

	return f.next, f.err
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
				Name: "greenhouse", Status: "ok", Jobs: 12, LastRunAt: &at, FinishedAt: &at,
			}},
			{Source: "lever", Enabled: false},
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

	for _, want := range []string{"GET /v1/admin/sources", "POST /v1/admin/sources/{source}/rerun"} {
		if !routeExists(admin, want) {
			t.Errorf("%q is not an admin route of the table", want)
		}
	}
}
