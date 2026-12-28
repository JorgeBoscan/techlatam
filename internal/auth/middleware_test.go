package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const markerEmail = "marker-7f3a@example.test"

type verifierFunc func(context.Context, string) (Claims, error)

type adminFunc func(context.Context, Claims) (bool, error)

type resolverFunc func(context.Context, Claims) (store.User, error)

// touchRecorder is a WebActivity that records the ids it was asked to stamp.
type touchRecorder struct {
	ids []pgtype.UUID
	err error
}

// rig is a middleware mounted on a ServeMux so r.Pattern is set as in production.
type rig struct {
	a       *authenticator
	logs    *bytes.Buffer
	reached bool
	got     Identity
}

func (f verifierFunc) Verify(ctx context.Context, b string) (Claims, error) { return f(ctx, b) }

func (f adminFunc) IsAdmin(ctx context.Context, c Claims) (bool, error) { return f(ctx, c) }

func (f resolverFunc) Resolve(ctx context.Context, c Claims) (store.User, error) { return f(ctx, c) }

func okClaims(string) (Claims, error) {
	return Claims{Subject: "sub-1", Email: markerEmail, EmailVerified: true}, nil
}

func fixedUser(id uuid.UUID, status Status) resolverFunc {
	return func(context.Context, Claims) (store.User, error) {
		return store.User{ID: toPG(id), Status: string(status)}, nil
	}
}

func newRig(v Verifier, ad AdminSource, ac accountResolver) *rig {
	g := &rig{logs: &bytes.Buffer{}}
	log := slog.New(slog.NewJSONHandler(g.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	g.a = newAuthenticator(v, ad, ac, map[string]bool{"GET /healthz": true}, log)

	return g
}

func (g *rig) do(method, path, authz string) *httptest.ResponseRecorder {
	g.reached, g.got = false, Identity{}

	mux := http.NewServeMux()
	h := g.a.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.reached = true
		g.got, _ = FromContext(r.Context())

		w.WriteHeader(http.StatusNoContent)
	}))

	patterns := []string{
		"GET /healthz", "GET /v1/me", "POST /v1/me", "DELETE /v1/me", "GET /v1/me/profile", "GET /v1/admin/x",
	}

	for _, p := range patterns {
		mux.Handle(p, h)
	}

	req := httptest.NewRequestWithContext(context.Background(), method, path, nil)
	if authz != "" {
		req.Header.Set("Authorization", authz)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	return rec
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()

	var body struct{ Error struct{ Code string } }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}

	return body.Error.Code
}

func okRig() *rig {
	return newRig(verifierFunc(func(_ context.Context, b string) (Claims, error) { return okClaims(b) }),
		DenyAll{}, fixedUser(uuid.New(), StatusActive))
}

func TestHeaderRefusals(t *testing.T) {
	g := okRig()

	bad := []string{"", "Basic xyz", "dev-admin", "Bearer", "Bearer ", "Bearer    ", "Token abc", "Bearerabc"}
	for _, authz := range bad {
		rec := g.do("GET", "/v1/me", authz)
		if rec.Code != 401 || g.reached || errCode(t, rec) != "unauthorized" {
			t.Errorf("header %q: status %d reached %v", authz, rec.Code, g.reached)
		}

		if rec.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Errorf("header %q: no WWW-Authenticate", authz)
		}
	}

	// Positive control: the same flow with a proper header gets through, any scheme case.
	for _, authz := range []string{"Bearer abc", "bearer abc", "BEARER abc"} {
		if rec := g.do("GET", "/v1/me", authz); rec.Code != 204 || !g.reached {
			t.Errorf("header %q: status %d reached %v", authz, rec.Code, g.reached)
		}
	}
}

func TestPublicRoutes(t *testing.T) {
	g := okRig()

	if rec := g.do("GET", "/healthz", ""); rec.Code != 204 || !g.reached {
		t.Fatalf("public route: status %d reached %v", rec.Code, g.reached)
	}

	// Outside a mux r.Pattern is empty: that must not count as public.
	rec := httptest.NewRecorder()
	g.a.middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { g.reached = true })).
		ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), "GET", "/healthz", nil))

	if rec.Code != 401 {
		t.Fatalf("empty pattern: status %d", rec.Code)
	}
}

func TestVerifierErrors(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"unavailable", ErrUnavailable, 503, "auth_unavailable"},
		{"wrapped unavailable", fmt.Errorf("keys: %w", ErrUnavailable), 503, "auth_unavailable"},
		{"unauthenticated", ErrUnauthenticated, 401, "unauthorized"},
		{"unknown error", errors.New("boom"), 401, "unauthorized"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := newRig(verifierFunc(func(context.Context, string) (Claims, error) { return Claims{}, tc.err }),
				DenyAll{}, fixedUser(uuid.New(), StatusActive))

			rec := g.do("GET", "/v1/me", "Bearer abc")
			if rec.Code != tc.status || g.reached || errCode(t, rec) != tc.code {
				t.Fatalf("status %d reached %v code %q", rec.Code, g.reached, errCode(t, rec))
			}

			if (rec.Header().Get("Retry-After") == "30") != (tc.status == 503) {
				t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
			}
		})
	}
}

// A bearer that is not a JWT (a personal token, say) is 401 on the real
// verifier path: DevVerifier knows two fixed values and nothing else.
func TestNonJWTBearerIs401(t *testing.T) {
	g := newRig(DevVerifier{}, DenyAll{}, fixedUser(uuid.New(), StatusActive))

	for _, tok := range []string{"tl_pat_abc", "a.b", "x.y.z"} {
		rec := g.do("GET", "/v1/me", "Bearer "+tok)
		if rec.Code != 401 || g.reached {
			t.Errorf("token %q: status %d reached %v", tok, rec.Code, g.reached)
		}
	}

	if rec := g.do("GET", "/v1/me", "Bearer dev-user"); rec.Code != 204 {
		t.Fatalf("control: dev-user status %d", rec.Code)
	}
}

func TestAdminDecision(t *testing.T) {
	yes := adminFunc(func(context.Context, Claims) (bool, error) { return true, nil })
	fail := adminFunc(func(context.Context, Claims) (bool, error) { return true, errors.New("source down") })
	id := uuid.New()

	tests := []struct {
		name     string
		verified bool
		src      AdminSource
		want     bool
	}{
		{"verified and listed", true, yes, true},
		{"unverified but listed", false, yes, false},
		{"verified, not listed", true, DenyAll{}, false},
		{"source error", true, fail, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := verifierFunc(func(context.Context, string) (Claims, error) {
				return Claims{Subject: "s", Email: markerEmail, EmailVerified: tc.verified}, nil
			})
			g := newRig(v, tc.src, fixedUser(id, StatusActive))

			if rec := g.do("GET", "/v1/me", "Bearer t"); rec.Code != 204 {
				t.Fatalf("status %d", rec.Code)
			}

			if g.got.Admin != tc.want {
				t.Fatalf("Admin = %v, want %v", g.got.Admin, tc.want)
			}

			if g.got.UserID != id || g.got.Subject != "s" || g.got.Method != MethodSession ||
				g.got.Status != StatusActive {
				t.Fatalf("identity = %+v", g.got)
			}
		})
	}
}

func TestResolveFailures(t *testing.T) {
	dbText := "pq: marker-7f3a@example.test leaked"
	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"conflict", ErrAccountConflict, 409, "account_conflict"},
		{"wrapped conflict", fmt.Errorf("x: %w", ErrAccountConflict), 409, "account_conflict"},
		{"suspended email", ErrAccountSuspended, 403, "account_suspended"},
		{"wrapped suspended email", fmt.Errorf("x: %w", ErrAccountSuspended), 403, "account_suspended"},
		{"no email claim", ErrNoEmail, 401, "unauthorized"},
		{"database error", errors.New(dbText), 500, "internal"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := newRig(
				verifierFunc(func(_ context.Context, b string) (Claims, error) { return okClaims(b) }),
				DenyAll{},
				resolverFunc(func(context.Context, Claims) (store.User, error) { return store.User{}, tc.err }),
			)

			rec := g.do("GET", "/v1/me", "Bearer t")
			if rec.Code != tc.status || g.reached || errCode(t, rec) != tc.code {
				t.Fatalf("status %d reached %v code %q", rec.Code, g.reached, errCode(t, rec))
			}

			if (rec.Header().Get("WWW-Authenticate") == "Bearer") != (tc.status == 401) {
				t.Fatalf("WWW-Authenticate = %q on %d", rec.Header().Get("WWW-Authenticate"), tc.status)
			}

			if strings.Contains(rec.Body.String(), "marker") {
				t.Fatalf("body leaks error text: %s", rec.Body.String())
			}
		})
	}
}

func TestStatusRules(t *testing.T) {
	tests := []struct {
		status Status
		method string
		path   string
		want   int
		code   string
	}{
		{StatusActive, "GET", "/v1/me/profile", 204, ""},
		{StatusWaitlist, "GET", "/v1/me", 204, ""},
		{StatusWaitlist, "GET", "/v1/me/profile", 403, "waitlisted"},
		{StatusWaitlist, "POST", "/v1/me", 403, "waitlisted"},
		{StatusWaitlist, "GET", "/v1/admin/x", 403, "waitlisted"},
		{StatusActive, "GET", "/v1/me", 204, ""},
		{StatusActive, "DELETE", "/v1/me", 204, ""},
		{StatusBanned, "GET", "/v1/me", 403, "account_suspended"},
		{StatusBanned, "DELETE", "/v1/me", 403, "account_suspended"},
		{StatusBanned, "GET", "/v1/me/profile", 403, "account_suspended"},
		{StatusBanned, "POST", "/v1/me", 403, "account_suspended"},
		{StatusBanned, "GET", "/v1/admin/x", 403, "account_suspended"},
		{StatusPaused, "GET", "/v1/me", 204, ""},
		{StatusPaused, "GET", "/v1/me/profile", 403, "account_inactive"},
		{StatusPaused, "GET", "/v1/admin/x", 403, "account_inactive"},
		{"deleted", "GET", "/v1/me", 403, "account_inactive"},
		{"something-new", "GET", "/v1/me", 403, "account_inactive"},
		{"", "GET", "/v1/me", 403, "account_inactive"},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s %s %s", tc.status, tc.method, tc.path), func(t *testing.T) {
			g := newRig(verifierFunc(func(_ context.Context, b string) (Claims, error) { return okClaims(b) }),
				DenyAll{}, fixedUser(uuid.New(), tc.status))

			rec := g.do(tc.method, tc.path, "Bearer t")
			if rec.Code != tc.want || g.reached != (tc.want == 204) {
				t.Fatalf("status %d reached %v", rec.Code, g.reached)
			}

			if tc.code != "" && errCode(t, rec) != tc.code {
				t.Fatalf("code %q", errCode(t, rec))
			}
		})
	}
}

func TestMiddlewareErrorBodiesMatchSchema(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	conflict := resolverFunc(
		func(context.Context, Claims) (store.User, error) { return store.User{}, ErrAccountConflict },
	)
	g := newRig(
		verifierFunc(func(_ context.Context, b string) (Claims, error) { return okClaims(b) }),
		DenyAll{},
		conflict,
	)

	unavailable := newRig(
		verifierFunc(func(context.Context, string) (Claims, error) { return Claims{}, ErrUnavailable }),
		DenyAll{},
		conflict,
	)

	for _, rec := range []*httptest.ResponseRecorder{
		g.do("GET", "/v1/me", ""), g.do("GET", "/v1/me", "Bearer t"), unavailable.do("GET", "/v1/me", "Bearer t"),
	} {
		var payload any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}

		if err := v.Validate("error.v1", payload); err != nil {
			t.Fatalf("status %d: %v", rec.Code, err)
		}
	}
}

// NFR-002: the marker email is in the claims on every path below, and must
// appear in neither the logs nor any response body.
func TestMarkerEmailNeverLeaks(t *testing.T) {
	good := func(_ context.Context, b string) (Claims, error) { return okClaims(b) }
	down := adminFunc(func(context.Context, Claims) (bool, error) { return false, errors.New("down") })
	rigs := map[string]*rig{
		"success":     newRig(verifierFunc(good), DenyAll{}, fixedUser(uuid.New(), StatusActive)),
		"waitlisted":  newRig(verifierFunc(good), DenyAll{}, fixedUser(uuid.New(), StatusWaitlist)),
		"paused":      newRig(verifierFunc(good), DenyAll{}, fixedUser(uuid.New(), "paused")),
		"admin error": newRig(verifierFunc(good), down, fixedUser(uuid.New(), StatusActive)),
		"conflict": newRig(
			verifierFunc(good),
			DenyAll{},
			resolverFunc(func(context.Context, Claims) (store.User, error) { return store.User{}, ErrAccountConflict }),
		),
		"db error": newRig(
			verifierFunc(good),
			DenyAll{},
			resolverFunc(
				func(context.Context, Claims) (store.User, error) { return store.User{}, errors.New("db down") },
			),
		),
		"bad verifier": newRig(
			verifierFunc(
				func(context.Context, string) (Claims, error) { return Claims{Email: markerEmail}, ErrUnauthenticated },
			),
			DenyAll{},
			nil,
		),
	}

	for name, g := range rigs {
		for _, path := range []string{"/v1/me", "/v1/me/profile"} {
			rec := g.do("GET", path, "Bearer t")
			if strings.Contains(rec.Body.String(), markerEmail) {
				t.Errorf("%s %s: body leaks the email", name, path)
			}
		}

		if g.logs.Len() == 0 && (name == "admin error" || name == "db error" || name == "bad verifier") {
			t.Errorf("%s: expected some log output to scan", name)
		}

		if strings.Contains(g.logs.String(), "marker-7f3a") {
			t.Errorf("%s: logs leak the email: %s", name, g.logs.String())
		}
	}
}

func TestMiddleware_RefusesAnIncompleteConfigAtConstruction(t *testing.T) {
	complete := func() Config {
		return Config{
			Verifier: DevVerifier{}, Admins: DenyAll{}, Accounts: &Accounts{}, Log: slog.New(slog.DiscardHandler),
		}
	}

	if mw, err := Middleware(complete()); err != nil || mw == nil {
		t.Fatalf("Middleware(complete) = %v, %v; want a middleware and no error", mw != nil, err)
	}

	for name, mutate := range map[string]func(*Config){
		"nil verifier": func(c *Config) { c.Verifier = nil },
		"nil admins":   func(c *Config) { c.Admins = nil },
		"nil accounts": func(c *Config) { c.Accounts = nil },
		"nil log":      func(c *Config) { c.Log = nil },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := complete()
			mutate(&cfg)

			mw, err := Middleware(cfg)
			if !errors.Is(err, ErrIncompleteConfig) || mw != nil {
				t.Errorf("Middleware(%s) = %v, %v; want ErrIncompleteConfig and no middleware", name, mw != nil, err)
			}
		})
	}
}

func deletedRig() *rig {
	return newRig(
		verifierFunc(func(context.Context, string) (Claims, error) {
			return Claims{Subject: "sub-1", Username: "name-1", Email: markerEmail, EmailVerified: true}, nil
		}),
		adminFunc(func(context.Context, Claims) (bool, error) { return true, nil }),
		resolverFunc(func(context.Context, Claims) (store.User, error) { return store.User{}, ErrAccountDeleted }),
	)
}

// A token for a deleted account is refused 401 account_deleted everywhere except DELETE /v1/me.
func TestDeletedAccountIsRefusedExceptOnDeleteMe(t *testing.T) {
	g := deletedRig()

	for _, route := range [][2]string{{"GET", "/v1/me"}, {"GET", "/v1/me/profile"}, {"POST", "/v1/me"}} {
		rec := g.do(route[0], route[1], "Bearer t")
		if rec.Code != 401 || g.reached || errCode(t, rec) != "account_deleted" {
			t.Errorf("%v: status %d reached %v code %q", route, rec.Code, g.reached, errCode(t, rec))
		}
	}

	if strings.Contains(g.logs.String(), markerEmail) {
		t.Error("the email reached the logs")
	}
}

// The retry after an identity-provider failure reaches the handler with a Deleted identity (no UserID, not admin).
func TestDeletedAccountPassesThroughOnDeleteMe(t *testing.T) {
	g := deletedRig()

	rec := g.do("DELETE", "/v1/me", "Bearer t")
	if rec.Code != 204 || !g.reached {
		t.Fatalf("status %d reached %v, want 204 and reached", rec.Code, g.reached)
	}

	want := Identity{Subject: "sub-1", Username: "name-1", Method: MethodSession, Deleted: true}
	if g.got != want {
		t.Fatalf("identity = %+v, want %+v", g.got, want)
	}
}

// A waitlisted account may delete itself (an account right) and still nothing else but reading its own session.
func TestWaitlistedAccountMayOnlyReadItselfOrDelete(t *testing.T) {
	g := newRig(verifierFunc(func(_ context.Context, b string) (Claims, error) { return okClaims(b) }),
		DenyAll{}, fixedUser(uuid.New(), StatusWaitlist))

	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/v1/me", 204}, {"DELETE", "/v1/me", 204}, {"POST", "/v1/me", 403}, {"GET", "/v1/me/profile", 403},
	} {
		if rec := g.do(tc.method, tc.path, "Bearer t"); rec.Code != tc.want {
			t.Errorf("%s %s = %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}

func (r *touchRecorder) TouchWebActivity(_ context.Context, id pgtype.UUID) error {
	r.ids = append(r.ids, id)

	return r.err
}

func activityRig(t *testing.T, status Status, rec *touchRecorder) (*rig, uuid.UUID) {
	t.Helper()

	id := uuid.New()
	g := newRig(verifierFunc(func(context.Context, string) (Claims, error) { return okClaims("") }), DenyAll{},
		fixedUser(id, status))
	g.a.activity = rec

	return g, id
}

// A website session stamps its account once per request.
func TestWebActivity_ASessionIsStamped(t *testing.T) {
	rec := &touchRecorder{}
	g, id := activityRig(t, StatusActive, rec)

	if r := g.do("GET", "/healthz", ""); r.Code != 204 || len(rec.ids) != 0 {
		t.Fatalf("a public route stamped: status %d, stamps %d", r.Code, len(rec.ids))
	}

	if r := g.do("GET", "/v1/me", "Bearer tok"); r.Code != 204 {
		t.Fatalf("status %d", r.Code)
	}

	if len(rec.ids) != 1 || rec.ids[0] != toPG(id) {
		t.Fatalf("stamps = %v, want one for the signed-in user", rec.ids)
	}
}

// A refused request, or a failed sign-in, stamps nothing.
func TestWebActivity_RefusedRequestsAreNotStamped(t *testing.T) {
	rec := &touchRecorder{}
	g, _ := activityRig(t, StatusActive, rec)
	g.do("GET", "/v1/me", "")

	wl, _ := activityRig(t, StatusWaitlist, rec)
	if r := wl.do("GET", "/v1/me/profile", "Bearer tok"); r.Code != 403 {
		t.Fatalf("waitlist on /v1/me/profile: %d", r.Code)
	}

	if len(rec.ids) != 0 {
		t.Fatalf("stamps = %v, want none", rec.ids)
	}
}

// Only a website session is web activity: a personal access token, or an account that is gone, never is.
func TestWebActivity_OnlyASessionCounts(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   Identity
		want int
	}{
		{"session", Identity{UserID: uuid.New(), Method: MethodSession}, 1},
		{"personal access token", Identity{UserID: uuid.New(), Method: MethodPersonalToken}, 0},
		{"deleted account", Identity{Method: MethodSession, Deleted: true}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &touchRecorder{}
			a := &authenticator{activity: rec, log: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))}
			a.touchWebActivity(context.Background(), tc.id)

			if len(rec.ids) != tc.want {
				t.Fatalf("stamps = %d, want %d", len(rec.ids), tc.want)
			}
		})
	}
}

// A store error is logged without the user or any claim, and never fails the request.
func TestWebActivity_AStoreErrorNeverFailsTheRequest(t *testing.T) {
	rec := &touchRecorder{err: errors.New("db down")}
	g, id := activityRig(t, StatusActive, rec)

	if r := g.do("GET", "/v1/me", "Bearer tok"); r.Code != 204 || !g.reached {
		t.Fatalf("status %d reached %v, want the request to go on", r.Code, g.reached)
	}

	logs := g.logs.String()
	if !strings.Contains(logs, "web activity") || !strings.Contains(logs, `"level":"WARN"`) {
		t.Fatalf("no warning logged: %s", logs)
	}

	if strings.Contains(logs, id.String()) || strings.Contains(logs, markerEmail) {
		t.Fatalf("the warning names the user or a claim: %s", logs)
	}
}

// Over the real database: a session stamps users.last_web_active_at (and only once an hour); a personal
// access token verified by Tokens.Verify leaves it empty.
func TestWebActivity_OverTheDatabase(t *testing.T) {
	pool := accountsPool(t)
	log := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	v := verifierFunc(func(_ context.Context, b string) (Claims, error) {
		return Claims{Subject: "sub-" + b, Email: "a@example.test", EmailVerified: true}, nil
	})

	// serve builds the middleware again: a new instance has an empty gate, as a process that starts later has.
	serve := func() func() {
		mw, err := Middleware(Config{
			Verifier: v, Admins: DenyAll{}, Accounts: NewAccounts(pool, Uncapped{}, log), Log: log,
			Activity: store.New(pool),
		})
		if err != nil {
			t.Fatal(err)
		}

		mux := http.NewServeMux()
		mux.Handle(
			"GET /v1/me",
			mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })),
		)

		return func() {
			req := httptest.NewRequestWithContext(context.Background(), "GET", "/v1/me", nil)
			req.Header.Set("Authorization", "Bearer one")
			mux.ServeHTTP(httptest.NewRecorder(), req)
		}
	}
	do := serve()

	stamp := func() (t0 pgtype.Timestamptz) {
		if qerr := pool.QueryRow(context.Background(), "SELECT last_web_active_at FROM users").Scan(&t0); qerr != nil {
			t.Fatal(qerr)
		}

		return t0
	}

	do()

	first := stamp()
	if !first.Valid {
		t.Fatal("a website session did not stamp last_web_active_at")
	}

	do() // inside the hour: the stamp stays

	if again := stamp(); !again.Time.Equal(first.Time) {
		t.Fatalf("a second request inside the hour moved the stamp: %v -> %v", first.Time, again.Time)
	}

	if _, xerr := pool.Exec(context.Background(),
		"UPDATE users SET last_web_active_at = now() - interval '2 hours'"); xerr != nil {
		t.Fatal(xerr)
	}

	serve()() // a request after the hour, to an instance whose own gate is open

	if later := stamp(); !later.Time.After(time.Now().Add(-time.Minute)) {
		t.Fatalf("a request after the hour did not refresh the stamp: %v", later.Time)
	}

	// A personal access token: Tokens.Verify is the whole MCP sign-in, and it must not touch the web stamp.
	if _, xerr := pool.Exec(context.Background(), "UPDATE users SET last_web_active_at = NULL"); xerr != nil {
		t.Fatal(xerr)
	}

	var uid uuid.UUID
	if qerr := pool.QueryRow(context.Background(), "SELECT id FROM users").Scan(&uid); qerr != nil {
		t.Fatal(qerr)
	}

	tokens := NewTokens(store.New(pool))

	created, err := tokens.Create(context.Background(), uid, "t")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := tokens.Verify(context.Background(), created.Token); err != nil {
		t.Fatal(err)
	}

	if stamp().Valid {
		t.Fatal("a personal access token set last_web_active_at")
	}
}
