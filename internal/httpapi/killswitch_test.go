package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

var (
	userSession = auth.Identity{Subject: "dev:user", Method: auth.MethodSession, Status: auth.StatusActive}
	reached     = http.StatusNoContent // what the stand-in handler answers: the request got past the kill switch
)

// consentRoutes are the three consents' routes: withdraw and read stay open in a pause, grant stays closed.
var consentRoutes = []struct{ purpose, base, state string }{
	{"AI run", "/v1/ai-run/consent", "/v1/ai-run"},
	{"tailoring", "/v1/tailor/consent", "/v1/tailor"},
	{"CV statistics", "/v1/cv-statistics/consent", "/v1/cv-statistics/consent"},
}

// wantAllowed is the allowlist written out again, from ARCHITECTURE §16 and the maintainer's 2026-12-05 decision
// (Q1 a) plus the way back, so that adding a route to pauseAllowlist is a change this test must also be told about.
var wantAllowed = map[string]bool{
	"GET /healthz":             true,
	"GET /v1/public/countries": true, // v1-64: public aggregates, a cached read
	"GET /v1/public/coverage":  true, // v1-67: the same
	"GET /v1/me":               true,
	"DELETE /v1/me":            true,
	"GET /v1/me/settings":      true,
	"PATCH /v1/me/settings":    true,
	"GET /v1/me/export":        true,
	"GET /v1/me/consents":      true,
	"POST /v1/me/pause":        true,
	// v1-46: privacy only while paused (maintainer, 2026-12-18): withdraw a consent, read where each stands.
	"DELETE /v1/ai-run/consent":               true,
	"DELETE /v1/tailor/consent":               true,
	"DELETE /v1/cv-statistics/consent":        true,
	"GET /v1/ai-run":                          true,
	"GET /v1/tailor":                          true,
	"GET /v1/cv-statistics/consent":           true,
	"POST /v1/me/resume":                      true,
	"POST /v1/admin/settings/refresh":         true,
	"POST /v1/admin/service/resume":           true,
	"GET /v1/admin/metrics":                   true,
	"GET /v1/admin/sources":                   true,
	"GET /v1/admin/sources/{source}/failures": true,
	"GET /v1/admin/companies":                 true,
	"GET /v1/admin/companies/export":          true,
	"GET /v1/admin/users":                     true,
	"GET /v1/admin/users/suggest":             true,
	"POST /v1/admin/users/{id}/ban":           true,
	"POST /v1/admin/users/{id}/unban":         true,
	"POST /v1/admin/users/{id}/reset":         true,
	"POST /v1/admin/users/{id}/let-in":        true,
	"POST /v1/admin/users/{id}/profile":       true,
	"POST /v1/admin/second-factor/enrol":      true,
	"POST /v1/admin/second-factor/confirm":    true,
	"POST /v1/admin/second-factor/verify":     true,
	// v1-24: the usage dashboard's three tabs, the read-only twins of the metrics view.
	"GET /v1/admin/usage/operations":    true,
	"GET /v1/admin/usage/traffic":       true,
	"GET /v1/admin/usage/product":       true,
	"GET /v1/admin/usage/cv-statistics": true,
}

// pauseChain is the real router, the real AdminGuard and the real KillSwitch, with a handler that only answers
// `reached` in place of the services (they need a database). The order is Middlewares': authn, guard, kill switch.
func pauseChain(id auth.Identity, paused func(context.Context) bool) (http.Handler, []Route) {
	stub := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(reached) })
	}

	return NewHandler(NewServer(nil), stub, KillSwitch(paused), AdminGuard(verifiedStates{}), identityAuth(id))
}

func always(context.Context) bool { return true }
func never(context.Context) bool  { return false }

// Pause tier (FULL): while paused every route outside the allowlist answers 503 service_paused, for a user and for
// an admin alike (the kill switch reads no role); every allowlisted route is still served.
func TestKillSwitch_PausedAnswers503OutsideTheAllowlist(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   auth.Identity
	}{{"user session", userSession}, {"admin session", adminSession}} {
		h, routes := pauseChain(tc.id, always)
		for _, r := range routes {
			rec := call(h, r.Method, dummyPathParams(r.Path), "")
			key := r.Method + " " + r.Path

			switch {
			case strings.HasPrefix(r.Path, adminPrefix) && !tc.id.Admin:
				// the admin guard answers a user first; the pause is never what lets a user in
				if rec.Code != http.StatusForbidden {
					t.Errorf("%s as %s: status %d, want 403", key, tc.name, rec.Code)
				}
			case wantAllowed[key]:
				if rec.Code != reached {
					t.Errorf("%s as %s: status %d while paused, want it served (%d)", key, tc.name, rec.Code, reached)
				}
			default:
				assertPaused(t, key+" as "+tc.name, rec)
			}
		}
	}
}

func assertPaused(t *testing.T, what string, rec *httptest.ResponseRecorder) {
	t.Helper()

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("%s: status %d while paused, want 503", what, rec.Code)

		return
	}
	if e := decodeError(t, rec.Body.Bytes()); e.Error.Code != "service_paused" {
		t.Errorf("%s: error code %q, want service_paused", what, e.Error.Code)
	}
	if rec.Header().Get("Retry-After") != "3600" {
		t.Errorf("%s: Retry-After %q, want 3600", what, rec.Header().Get("Retry-After"))
	}
}

// The way back: while paused an admin can still see the overview and refresh the settings (which clears the flag).
func TestKillSwitch_TheAdminCanStillRefreshAndSeeTheOverview(t *testing.T) {
	h, _ := pauseChain(adminSession, always)
	for _, route := range []string{
		"POST /v1/admin/settings/refresh", "GET /v1/admin/metrics", "GET /v1/admin/sources",
		"GET /v1/admin/sources/lever/failures",
	} {
		method, path, _ := strings.Cut(route, " ")
		if rec := call(h, method, path, ""); rec.Code != reached {
			t.Errorf("%s while paused: status %d, want it served (%d)", route, rec.Code, reached)
		}
	}
}

func TestKillSwitch_NotPausedLetsEverythingThrough(t *testing.T) {
	h, routes := pauseChain(adminSession, never)
	for _, r := range routes {
		if rec := call(h, r.Method, dummyPathParams(r.Path), ""); rec.Code != reached {
			t.Errorf("%s %s unpaused: status %d, want it served (%d)", r.Method, r.Path, rec.Code, reached)
		}
	}
}

// A renamed or removed route must not leave a dead allowlist entry that quietly stops protecting anything.
func TestKillSwitch_EveryAllowlistEntryIsARoute(t *testing.T) {
	_, routes := pauseChain(adminSession, never)
	have := map[string]bool{}
	for _, r := range routes {
		have[r.Method+" "+r.Path] = true
	}
	for entry := range wantAllowed {
		if !have[entry] {
			t.Errorf("allowlist entry %q is not a route in the router", entry)
		}
	}
	if len(pauseAllowlist) != len(wantAllowed) {
		t.Errorf("pauseAllowlist has %d entries, want %d", len(pauseAllowlist), len(wantAllowed))
	}
	for entry := range pauseAllowlist {
		if !wantAllowed[entry] {
			t.Errorf("pauseAllowlist has an unexpected entry %q", entry)
		}
	}
}

func TestPauseAll_HasNoAllowlist(t *testing.T) {
	h := PauseAll(always)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(reached) }))
	assertPaused(t, "GET /mcp", serve(h, "GET", "/mcp"))
	h = PauseAll(never)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(reached) }))
	if rec := serve(h, "GET", "/mcp"); rec.Code != reached {
		t.Errorf("unpaused PauseAll: status %d, want %d", rec.Code, reached)
	}
}

func serve(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, newTestRequest(method, path))

	return rec
}

// The contract tells clients which operations can answer 503 service_paused: every operation outside pauseAllowlist
// must declare a 503 that is AuthUnavailableOrPaused or RankingUnavailableOrPaused, and an allowlisted one must not.
func TestKillSwitch_ContractDeclaresThePauseOnExactlyTheOperationsItCovers(t *testing.T) {
	pausable := map[string]bool{
		"#/components/responses/AuthUnavailableOrPaused":    true,
		"#/components/responses/RankingUnavailableOrPaused": true,
	}
	ops := contractOperations(t, loadOpenAPIDoc(t))
	if len(ops) == 0 {
		t.Fatal("no operations in the contract")
	}
	for _, op := range ops {
		pattern := strings.ToUpper(op.method) + " " + op.path
		responses, _ := op.node["responses"].(map[string]any)
		declared := ""
		if r, ok := responses["503"].(map[string]any); ok {
			declared, _ = r["$ref"].(string)
		}
		switch {
		case pauseAllowlist[pattern] && pausable[declared]:
			t.Errorf("%s is allowlisted but declares the pause 503 (%s)", pattern, declared)
		case !pauseAllowlist[pattern] && !pausable[declared]:
			t.Errorf("%s can be paused but its 503 is %q, want AuthUnavailableOrPaused or RankingUnavailableOrPaused",
				pattern, declared)
		}
	}
}

// A pause stops collection, so the re-run stays closed while the read-only list stays open (v1-21).
func TestKillSwitch_ASourceRerunIsRefusedWhilePaused(t *testing.T) {
	h, _ := pauseChain(adminSession, always)

	rec := call(h, http.MethodPost, "/v1/admin/sources/lever/rerun", "")

	if rec.Code != http.StatusServiceUnavailable || decodeError(t, rec.Body.Bytes()).Error.Code != "service_paused" {
		t.Errorf("POST rerun while paused: %d %s, want 503 service_paused", rec.Code, rec.Body)
	}

	if pauseAllowlist["POST /v1/admin/sources/{source}/rerun"] {
		t.Error("the re-run is on the pause allowlist")
	}
}

// Pause tier (FULL): privacy only while paused (maintainer, 2026-12-18). Each of the three consents can be withdrawn
// and read while paused, and none can be granted. Mutation: removing any one withdraw route from pauseAllowlist makes
// its DELETE answer 503 here (and fails TestKillSwitch_PausedAnswers503OutsideTheAllowlist and
// TestKillSwitch_EveryAllowlistEntryIsARoute).
func TestKillSwitch_ConsentsCanBeWithdrawnAndReadButNotGrantedWhilePaused(t *testing.T) {
	h, _ := pauseChain(userSession, always)

	for _, c := range consentRoutes {
		if rec := call(h, http.MethodDelete, c.base, ""); rec.Code != reached {
			t.Errorf("withdraw %s while paused: %d, want it served (%d)", c.purpose, rec.Code, reached)
		}

		if rec := call(h, http.MethodGet, c.state, ""); rec.Code != reached {
			t.Errorf("read %s while paused: %d, want it served (%d)", c.purpose, rec.Code, reached)
		}

		assertPaused(t, "grant "+c.purpose, call(h, http.MethodPost, c.base, ""))
	}
}
