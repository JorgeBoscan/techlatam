package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

var (
	// An admin must get past both guards: any status except 401 and 403.
	adminPasses = func(c int) bool { return c != http.StatusUnauthorized && c != http.StatusForbidden }
	is401       = func(c int) bool { return c == http.StatusUnauthorized }
	is403       = func(c int) bool { return c == http.StatusForbidden }
)

var tokenIdentity = auth.Identity{
	Subject: "token-owner", Method: auth.MethodPersonalToken, Admin: true, Status: auth.StatusActive,
}

// sweepCase is one caller and what an /v1/admin/* route must answer it.
type sweepCase struct {
	name   string
	bearer string
	ok     func(code int) bool
}

// adminRoutes keeps the routes under /v1/admin/, from the table the generated
// code registered. Zero routes would make every sweep pass for nothing.
func adminRoutes(t *testing.T, routes []Route) []Route {
	t.Helper()

	var out []Route

	for _, r := range routes {
		if strings.HasPrefix(r.Path, adminPrefix) {
			out = append(out, r)
		}
	}

	if len(out) == 0 {
		t.Fatal("no /v1/admin/ route in the route table; the sweep would pass on nothing")
	}

	return out
}

// sweepAdmin calls every admin route as each case and returns what went wrong.
func sweepAdmin(h http.Handler, routes []Route, cases []sweepCase) []string {
	var failures []string

	for _, r := range routes {
		for _, c := range cases {
			rec := call(h, r.Method, dummyPathParams(r.Path), c.bearer)
			if !c.ok(rec.Code) {
				failures = append(failures, fmt.Sprintf("%s %s as %s: status %d", r.Method, r.Path, c.name, rec.Code))
			}
		}
	}

	return failures
}

// handlers builds the real handler over the real auth middleware, and a twin
// where a personal-token identity (claiming Admin) stands in for authentication.
// withGuard false leaves AdminGuard out of both, for the positive control.
func sweepHandlers(pool *pgxpool.Pool, withGuard bool) (session, token http.Handler, routes []Route) {
	chain := func(authn MiddlewareFunc) []MiddlewareFunc {
		if withGuard {
			return MiddlewaresWithPause(authn, nil, verifiedStates{})
		}

		return []MiddlewareFunc{KillSwitch(nil), LimitsMiddleware, authn}
	}

	session, routes = NewHandler(NewServer(queries(pool)), chain(realAuth(pool, auth.Uncapped{}))...)
	token, _ = NewHandler(NewServer(queries(pool)), chain(identityAuth(tokenIdentity))...)

	return session, token, routes
}

// Admin tier (FULL): the sweep.
func TestAdminRoutes_RejectEveryoneButAnAdminSession(t *testing.T) {
	pool := testPool(t)
	session, token, routes := sweepHandlers(pool, true)
	admin := adminRoutes(t, routes)

	failures := sweepAdmin(session, admin, []sweepCase{
		{"no header", "", is401},
		{"invalid token", "nonsense", is401},
		{"user session", "dev-user", is403},
		{"admin session", "dev-admin", adminPasses},
	})
	failures = append(failures, sweepAdmin(token, admin, []sweepCase{{"personal token", "", is403}})...)

	for _, f := range failures {
		t.Error(f)
	}
}

// Positive control: without AdminGuard the same sweep must report failures,
// or it proves nothing. Reported, not run as a sub-test, so it cannot fail the suite.
func TestAdminSweep_ReportsFailuresWhenTheGuardIsMissing(t *testing.T) {
	pool := testPool(t)
	session, token, routes := sweepHandlers(pool, false)
	admin := adminRoutes(t, routes)

	userFails := sweepAdmin(session, admin, []sweepCase{{"user session", "dev-user", is403}})
	tokenFails := sweepAdmin(token, admin, []sweepCase{{"personal token", "", is403}})

	if len(userFails) != len(admin) || len(tokenFails) != len(admin) {
		t.Fatalf("unguarded sweep reported %d user and %d token failures, want %d each",
			len(userFails), len(tokenFails), len(admin))
	}
}

// contractPublic is the set of "METHOD /path" operations the contract declares
// with empty security. The sweeps read it from api/openapi.yaml, not from
// PublicRoutes, so a route wrongly added there cannot hide itself.
func contractPublic(t *testing.T) map[string]bool {
	t.Helper()

	out := map[string]bool{}

	for _, op := range contractOperations(t, loadOpenAPIDoc(t)) {
		if isEmptySecurityList(op.node) {
			out[strings.ToUpper(op.method)+" "+op.path] = true
		}
	}

	return out
}

// Admin tier (FULL): every route the contract does not mark public needs a
// sign-in, so a route left outside the middleware fails here. The routes come
// from the real table.
func TestEveryV1RouteIsBehindAuth(t *testing.T) {
	pool := testPool(t)
	session, _, routes := sweepHandlers(pool, true)
	public := contractPublic(t)

	checked := 0

	for _, r := range routes {
		pattern := r.Method + " " + r.Path
		if public[pattern] {
			continue
		}

		checked++

		rec := call(session, r.Method, dummyPathParams(r.Path), "")
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s with no credentials: status %d, want 401", pattern, rec.Code)
		}
	}

	if checked == 0 {
		t.Fatal("no protected route found")
	}

	for p := range public {
		if !routeExists(routes, p) {
			t.Errorf("contract marks %q public, but it is not a registered route", p)
		}
	}
}

func routeExists(routes []Route, pattern string) bool {
	for _, r := range routes {
		if r.Method+" "+r.Path == pattern {
			return true
		}
	}

	return false
}

// Admin tier (FULL): PublicRoutes is the contract's empty-security set, no more, no less.
func TestPublicRoutes_EqualTheContractsEmptySecurityOperations(t *testing.T) {
	want := contractPublic(t)

	got := PublicRoutes()
	if len(got) != len(want) {
		t.Fatalf("PublicRoutes = %v, contract says %v", got, want)
	}

	for p := range want {
		if !got[p] {
			t.Fatalf("PublicRoutes = %v, contract says %v", got, want)
		}
	}
}

// Admin tier (FULL): the guard covers /v1/admin/ exactly: a look-alike path is
// not admin, and an admin path is.
func TestAdminGuard_CoversTheAdminPrefixOnly(t *testing.T) {
	user := auth.Identity{Subject: "u", Method: auth.MethodSession, Status: auth.StatusActive}
	reached := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	mux := http.NewServeMux()
	mux.Handle("GET /v1/adminx", AdminGuard(verifiedStates{})(reached))
	mux.Handle("GET /v1/admin/x", AdminGuard(verifiedStates{})(reached))

	serve := func(path string) int {
		req := newTestRequest(http.MethodGet, path)
		req = req.WithContext(auth.WithIdentity(req.Context(), user))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		return rec.Code
	}

	if c := serve("/v1/adminx"); c != http.StatusNoContent {
		t.Errorf("GET /v1/adminx = %d, want 204 (not an admin route)", c)
	}

	if c := serve("/v1/admin/x"); c != http.StatusForbidden {
		t.Errorf("GET /v1/admin/x = %d, want 403", c)
	}
}

// Admin tier (FULL): AdminGuard runs after authentication and so sees its
// Identity. If the order flipped, even an admin would get 401.
func TestMiddlewares_AuthenticationRunsBeforeAdminGuard(t *testing.T) {
	admin := auth.Identity{Subject: "a", Method: auth.MethodSession, Admin: true, Status: auth.StatusActive}
	h, _ := NewHandler(NewServer(nil), MiddlewaresWithPause(identityAuth(admin), nil, verifiedStates{})...)

	if rec := call(h, http.MethodGet, "/v1/admin/users", ""); rec.Code != http.StatusNotImplemented {
		t.Fatalf("admin on an admin route = %d, want 501 (handler reached): %s", rec.Code, rec.Body)
	}
}
