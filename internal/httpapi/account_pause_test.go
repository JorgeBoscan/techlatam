package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

const (
	pausePath  = "/v1/me/pause"
	resumePath = "/v1/me/resume"
)

// wantPausedAllowed is FR-010 written out again: exactly what a paused account may call. Adding a route to
// auth's pausedAllowed, or a new route to the API, fails the walk below until this list is told about it.
var wantPausedAllowed = map[string]bool{
	"GET /v1/me":                       true,
	"DELETE /v1/me":                    true,
	"GET /v1/me/settings":              true,
	"PATCH /v1/me/settings":            true,
	"GET /v1/me/export":                true,
	"GET /v1/me/consents":              true,
	"GET /v1/ai-run":                   true,
	"GET /v1/tailor":                   true,
	"POST /v1/ai-run/consent":          true,
	"DELETE /v1/ai-run/consent":        true,
	"POST /v1/tailor/consent":          true,
	"DELETE /v1/tailor/consent":        true,
	"GET /v1/cv-statistics/consent":    true,
	"POST /v1/cv-statistics/consent":   true,
	"DELETE /v1/cv-statistics/consent": true,
	"POST /v1/me/pause":                true,
	"POST /v1/me/resume":               true,
}

func statusOf(t *testing.T, a *usersAPI, id uuid.UUID) string {
	t.Helper()

	var s string
	if err := a.pool.QueryRow(context.Background(), "SELECT status FROM users WHERE id = $1", id).Scan(&s); err != nil {
		t.Fatal(err)
	}

	return s
}

func bodyStatus(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()

	var b struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}

	return b.Status
}

// F21: pause sets the account's status, resume clears it, and both are idempotent.
func TestPauseAndResumeMe(t *testing.T) {
	a := newUsersAPI(t, 30)
	id := a.signIn("dev-user", "dev-user@example.test")

	for _, step := range []struct {
		name, path, wantBody, wantDB string
	}{
		{"resume an active account", resumePath, "active", "active"},
		{"pause", pausePath, "paused", "paused"},
		{"pause again", pausePath, "paused", "paused"},
		{"resume", resumePath, "active", "active"},
		{"resume again", resumePath, "active", "active"},
	} {
		rec := a.send("dev-user", http.MethodPost, step.path, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", step.name, rec.Code, rec.Body)
		}

		if got := bodyStatus(t, rec); got != step.wantBody {
			t.Errorf("%s: body status %q, want %q", step.name, got, step.wantBody)
		}

		if got := statusOf(t, a, id); got != step.wantDB {
			t.Errorf("%s: users.status %q, want %q", step.name, got, step.wantDB)
		}
	}
}

// A paused person's GET /v1/me reports the paused status (FR-011), and signing in again does not resume.
func TestPausedMeReportsPausedAndASecondSessionDoesNotResume(t *testing.T) {
	a := newUsersAPI(t, 30)
	id := a.signIn("dev-user", "dev-user@example.test")

	if rec := a.send("dev-user", http.MethodPost, pausePath, ""); rec.Code != http.StatusOK {
		t.Fatalf("pause: %d", rec.Code)
	}

	for range 2 { // each call is a fresh sign-in as far as the account is concerned
		rec := a.send("dev-user", http.MethodGet, "/v1/me", "")
		if rec.Code != http.StatusOK || bodyStatus(t, rec) != "paused" {
			t.Fatalf("GET /v1/me = %d %s, want 200 paused", rec.Code, rec.Body)
		}
	}

	if got := statusOf(t, a, id); got != "paused" {
		t.Errorf("users.status %q after signing in, want paused", got)
	}
}

// Waitlisted and banned accounts never reach the handler: they are refused as on every other route, and their
// status does not change.
func TestPauseAndResumeMe_WaitlistedAndBannedAreRefusedUnchanged(t *testing.T) {
	a := newUsersAPI(t, 30)
	id := a.signIn("dev-user", "dev-user@example.test")

	for _, tc := range []struct {
		status, code string
	}{{"waitlist", "waitlisted"}, {"banned", "account_suspended"}} {
		a.exec("UPDATE users SET status = $1 WHERE id = $2", tc.status, id)

		for _, path := range []string{pausePath, resumePath} {
			rec := a.send("dev-user", http.MethodPost, path, "")
			if rec.Code != http.StatusForbidden || codeOf(t, rec) != tc.code {
				t.Errorf("%s %s: %d %s, want 403 %s", tc.status, path, rec.Code, rec.Body, tc.code)
			}
		}

		if got := statusOf(t, a, id); got != tc.status {
			t.Errorf("status %q after the refused calls, want %q", got, tc.status)
		}
	}
}

// Pause and resume are website-session only: a personal access token is refused 403 `forbidden` and nothing changes.
func TestPauseAndResumeMe_APersonalTokenIsRefused(t *testing.T) {
	a := newUsersAPI(t, 30)
	id := a.signIn("dev-user", "dev-user@example.test")

	tok := auth.Identity{UserID: id, Subject: "tok", Method: auth.MethodPersonalToken, Status: auth.StatusActive}
	h, _ := NewHandler(NewServer(queries(a.pool)), MiddlewaresWithPause(identityAuth(tok), nil, verifiedStates{})...)

	for _, path := range []string{pausePath, resumePath} {
		rec := call(h, http.MethodPost, path, "")
		if rec.Code != http.StatusForbidden || codeOf(t, rec) != "forbidden" {
			t.Errorf("%s with a token: %d %s, want 403 forbidden", path, rec.Code, rec.Body)
		}
	}

	if got := statusOf(t, a, id); got != "active" {
		t.Errorf("status %q after a token's pause, want active", got)
	}
}

// Paused-account tier (FULL): the route walk. The real router and the real sign-in, with a paused account: every
// route in wantPausedAllowed gets past the sign-in check, every other route (admin routes included, for a paused
// admin too) answers 403 account_inactive.
func TestPausedAccount_RouteWalk(t *testing.T) {
	a := newUsersAPI(t, 30)
	user := a.signIn("dev-user", "dev-user@example.test")
	admin := a.signIn("dev-admin", auth.DevAdminEmail)

	stub := func(http.Handler) http.Handler { // the services are not wired: what gets through answers `reached`
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(reached) })
	}

	h, routes := NewHandler(NewServer(nil), stub, AdminGuard(verifiedStates{}), realAuth(a.pool, auth.Uncapped{}))

	a.exec("UPDATE users SET status = 'paused' WHERE id = ANY($1)", []uuid.UUID{user, admin})

	public := PublicRoutes()
	registered := map[string]bool{}

	for _, who := range []string{"dev-user", "dev-admin"} {
		for _, r := range routes {
			key := r.Method + " " + r.Path
			registered[key] = true

			if public[key] {
				continue
			}

			rec := call(h, r.Method, dummyPathParams(r.Path), who)

			switch {
			case wantPausedAllowed[key] && rec.Code != reached:
				t.Errorf("%s as paused %s: %d %s, want it let through", key, who, rec.Code, rec.Body)
			case !wantPausedAllowed[key] && (rec.Code != http.StatusForbidden || codeOf(t, rec) != "account_inactive"):
				t.Errorf("%s as paused %s: %d %s, want 403 account_inactive", key, who, rec.Code, rec.Body)
			}
		}
	}

	for key := range wantPausedAllowed {
		if !registered[key] {
			t.Errorf("%s is in the expected allowlist but is not a registered route", key)
		}
	}
}

// Service pause (FULL): a paused account's own way back is served while the service is paused, so the person can
// resume at once; a route outside the allowlist is still 503.
func TestResumeMe_IsServedDuringAServicePause(t *testing.T) {
	a := newUsersAPI(t, 30)
	id := a.signIn("dev-user", "dev-user@example.test")

	if rec := a.send("dev-user", http.MethodPost, pausePath, ""); rec.Code != http.StatusOK {
		t.Fatalf("pause: %d", rec.Code)
	}

	h, _ := NewHandler(NewServer(queries(a.pool)),
		MiddlewaresWithPause(realAuth(a.pool, auth.Uncapped{}), func(context.Context) bool { return true },
			verifiedStates{})...)

	rec := call(h, http.MethodPost, resumePath, "dev-user")
	if rec.Code != http.StatusOK || bodyStatus(t, rec) != "active" {
		t.Fatalf("resume during a service pause = %d %s, want 200 active", rec.Code, rec.Body)
	}

	if got := statusOf(t, a, id); got != "active" {
		t.Errorf("users.status %q, want active", got)
	}

	if rec = call(h, http.MethodGet, "/v1/jobs", "dev-user"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET /v1/jobs during the pause = %d, want 503", rec.Code)
	}
}
