package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/ceiling"
	"github.com/JorgeBoscan/techlatam/internal/metrics"
)

const resumeServicePath = "/v1/admin/service/resume"

// pauseRig is the real handlers over the real database with the real ceiling service in its read-only form (no spend
// source: the test writes the trip row itself), so the pause is exactly what an open row makes it.
type pauseRig struct {
	pool    *pgxpool.Pool
	ceiling *ceiling.Service
	session http.Handler // dev sign-in
	token   http.Handler // a personal-token identity claiming admin
}

func newPauseRig(t *testing.T) pauseRig {
	t.Helper()

	pool := testPool(t)

	if _, err := pool.Exec(context.Background(), "TRUNCATE cost_ceiling_trips, admin_audit"); err != nil {
		t.Fatal(err)
	}

	svc, err := ceiling.New(ceiling.Config{Pool: pool}) // StateTTL zero: every call reads the database
	if err != nil {
		t.Fatal(err)
	}

	srv := func() *Server { return NewServer(queries(pool), WithServiceResume(svc)) }
	session, _ := NewHandler(
		srv(),
		MiddlewaresWithPause(realAuth(pool, auth.Uncapped{}), svc.Paused, verifiedStates{})...)
	token, _ := NewHandler(srv(), MiddlewaresWithPause(identityAuth(tokenIdentity), svc.Paused, verifiedStates{})...)

	return pauseRig{pool: pool, ceiling: svc, session: session, token: token}
}

func (p pauseRig) trip(t *testing.T) {
	t.Helper()

	if _, err := p.pool.Exec(
		context.Background(),
		`INSERT INTO cost_ceiling_trips (month, spend_usd, ceiling_usd) VALUES (date_trunc('month', now()), 10.5, 10)`,
	); err != nil {
		t.Fatal(err)
	}
}

func (p pauseRig) count(t *testing.T, sql string) int {
	t.Helper()

	var n int
	if err := p.pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func (p pauseRig) openTrips(t *testing.T) int {
	return p.count(t, "SELECT count(*) FROM cost_ceiling_trips WHERE resumed_at IS NULL")
}

func (p pauseRig) audits(t *testing.T) int {
	return p.count(t, "SELECT count(*) FROM admin_audit WHERE action = 'service.resume'")
}

// Admin tier (FULL): an admin session resumes; a user session and a personal token are refused and nothing changes.
func TestResumeService_AdminOnly(t *testing.T) {
	p := newPauseRig(t)
	p.trip(t)

	for _, tc := range []struct {
		name   string
		h      http.Handler
		bearer string
		want   int
	}{
		{"no header", p.session, "", http.StatusUnauthorized},
		{"user session", p.session, "dev-user", http.StatusForbidden},
		{"personal token", p.token, "", http.StatusForbidden},
	} {
		if rec := call(tc.h, http.MethodPost, resumeServicePath, tc.bearer); rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.want)
		}
	}

	if p.openTrips(t) != 1 || p.audits(t) != 0 {
		t.Fatalf("a refused caller changed something: open trips %d, audits %d", p.openTrips(t), p.audits(t))
	}

	rec := call(p.session, http.MethodPost, resumeServicePath, "dev-admin")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"resumed":true`) {
		t.Fatalf("admin session = %d %s, want 200 resumed true", rec.Code, rec.Body)
	}
}

// The resume writes exactly one audit row (service.resume, with the trip's month, spend and ceiling), in the same
// transaction as the resume; a second resume has nothing to end and writes nothing.
func TestResumeService_WritesOneAuditRowAndASecondResumeNothing(t *testing.T) {
	p := newPauseRig(t)
	p.trip(t)

	for i, want := range []string{`"resumed":true`, `"resumed":false`} {
		rec := call(p.session, http.MethodPost, resumeServicePath, "dev-admin")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("resume %d = %d %s, want %s", i+1, rec.Code, rec.Body, want)
		}
	}

	if p.openTrips(t) != 0 || p.audits(t) != 1 {
		t.Fatalf("open trips %d, audit rows %d; want 0 and 1", p.openTrips(t), p.audits(t))
	}

	var details []byte

	var admin, resumedBy string

	if err := p.pool.QueryRow(context.Background(),
		`SELECT details_json, admin_user_id::text, (SELECT resumed_by::text FROM cost_ceiling_trips)
		 FROM admin_audit WHERE action = 'service.resume'`).Scan(&details, &admin, &resumedBy); err != nil {
		t.Fatal(err)
	}

	var d struct {
		Month      string  `json:"month"`
		SpendUSD   float64 `json:"spend_usd"`
		CeilingUSD float64 `json:"ceiling_usd"`
	}
	if err := json.Unmarshal(details, &d); err != nil || d.SpendUSD != 10.5 || d.CeilingUSD != 10 || len(d.Month) != 7 {
		t.Errorf("audit details %s (%v), want month, spend_usd 10.5 and ceiling_usd 10", details, err)
	}

	if admin != resumedBy {
		t.Errorf("audit admin %s, resumed_by %s: want the same admin", admin, resumedBy)
	}
}

// The handler checks the identity itself: with no admin guard in front, a user session and a personal token are still
// refused 403, and the trip stays open.
func TestResumeService_TheHandlerRefusesANonAdminWithoutTheGuard(t *testing.T) {
	p := newPauseRig(t)
	p.trip(t)

	for name, id := range map[string]auth.Identity{
		"user session": userSession, "personal token": tokenIdentity,
		"admin on a token": {UserID: adminSession.UserID, Method: auth.MethodPersonalToken, Admin: true},
	} {
		h, _ := NewHandler(NewServer(queries(p.pool), WithServiceResume(p.ceiling)), identityAuth(id))

		if rec := call(h, http.MethodPost, resumeServicePath, ""); rec.Code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, rec.Code)
		}
	}

	if p.openTrips(t) != 1 || p.audits(t) != 0 {
		t.Fatalf("a refused caller changed something: open trips %d, audits %d", p.openTrips(t), p.audits(t))
	}
}

// Kill switch (FULL): an open trip pauses the API for a user AND an admin outside the allowlist, while an allowlisted
// route is still served, and the admin's resume route is the way back.
func TestOpenTrip_PausesEveryoneOutsideTheAllowlist(t *testing.T) {
	p := newPauseRig(t)

	for _, who := range []string{"dev-user", "dev-admin"} {
		if rec := call(p.session, http.MethodGet, "/v1/me", who); rec.Code != http.StatusOK {
			t.Fatalf("%s before the trip: GET /v1/me = %d", who, rec.Code)
		}
	}

	p.trip(t)

	for _, who := range []string{"dev-user", "dev-admin"} {
		rec := call(p.session, http.MethodGet, "/v1/jobs", who)
		if rec.Code != http.StatusServiceUnavailable || codeOf(t, rec) != "service_paused" {
			t.Errorf("%s: GET /v1/jobs = %d %s, want 503 service_paused", who, rec.Code, rec.Body)
		}

		if rec = call(p.session, http.MethodGet, "/v1/me", who); rec.Code != http.StatusOK {
			t.Errorf("%s: allowlisted GET /v1/me = %d, want 200", who, rec.Code)
		}
	}

	if rec := call(p.session, http.MethodPost, resumeServicePath, "dev-admin"); rec.Code != http.StatusOK {
		t.Fatalf("resume while paused = %d %s", rec.Code, rec.Body)
	}

	if p.ceiling.Paused(context.Background()) {
		t.Errorf("still paused after the resume")
	}
}

// MCP (FULL): with an open trip PauseAll answers 503 to every request; it passes them when there is no trip.
func TestOpenTrip_PauseAllRefusesEveryMCPRequest(t *testing.T) {
	p := newPauseRig(t)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := PauseAll(p.ceiling.Paused)(next)
	serve := func() int { return call(h, http.MethodPost, "/mcp", "x").Code }

	if got := serve(); got != http.StatusNoContent {
		t.Fatalf("no trip: %d, want 204", got)
	}

	p.trip(t)

	if got := serve(); got != http.StatusServiceUnavailable {
		t.Fatalf("open trip: %d, want 503", got)
	}
}

// The overview reports the open trip beside the manual flag.
func TestAdminMetrics_ReportsThePauseCauses(t *testing.T) {
	trippedAt := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	body := adminMetricsBody(metrics.Overview{
		Paused: true,
		Pause: metrics.Pause{
			Manual:  true,
			Ceiling: &ceiling.Trip{TrippedAt: trippedAt, SpendUSD: 10.5, CeilingUSD: 10},
		},
	})

	if body.Status != AdminMetricsStatusPaused || !body.Pause.Manual || body.Pause.Ceiling == nil ||
		!body.Pause.Ceiling.TrippedAt.Equal(trippedAt) || body.Pause.Ceiling.SpendUsd != 10.5 ||
		body.Pause.Ceiling.CeilingUsd != 10 {
		t.Fatalf("body = %+v", body.Pause)
	}

	if open := adminMetricsBody(
		metrics.Overview{},
	); open.Status != AdminMetricsStatusRunning ||
		open.Pause.Ceiling != nil {
		t.Fatalf("an unpaused overview = %+v", open.Pause)
	}

	raw, _ := json.Marshal(adminMetricsBody(metrics.Overview{}))
	if !strings.Contains(string(raw), `"pause":{"ceiling":null,"manual":false}`) &&
		!strings.Contains(string(raw), `"ceiling":null`) {
		t.Errorf("no trip must be null, got %s", raw)
	}
}
