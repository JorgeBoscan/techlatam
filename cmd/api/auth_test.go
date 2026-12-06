package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/auth/cognito"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

const (
	testPoolID   = "us-east-2_AbC123"
	testClientID = "exampleclientid"
	adminPath    = "/v1/admin/users"
)

// authFor, tier FULL: the aws branch must never build the dev verifier.
func TestAuthFor_BuildsTheRightPartsForEachMode(t *testing.T) {
	v, admins, userCap, err := authFor(&config.Config{AuthMode: config.AuthModeDev}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := v.(auth.DevVerifier); !ok {
		t.Errorf("dev verifier = %T, want auth.DevVerifier", v)
	}
	if _, ok := admins.(auth.EmailAdmins); !ok {
		t.Errorf("dev admins = %T, want auth.EmailAdmins", admins)
	}
	if _, ok := userCap.(auth.Uncapped); !ok {
		t.Errorf("dev cap = %T, want auth.Uncapped", userCap)
	}

	src := settings.NewAuthSource(nil) // never called here
	v, admins, userCap, err = authFor(&config.Config{
		AuthMode: config.AuthModeAWS, CognitoUserPoolID: testPoolID, CognitoAppClientID: testClientID,
	}, src)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := v.(*cognito.Verifier); !ok {
		t.Errorf("aws verifier = %T, want *cognito.Verifier", v)
	}
	if _, ok := v.(auth.DevVerifier); ok {
		t.Error("the aws branch built the dev verifier")
	}
	if admins != auth.AdminSource(src) {
		t.Errorf("aws admins = %T, want the settings source (admin_emails of the active set)", admins)
	}
	if userCap != auth.UserCap(src) {
		t.Errorf("aws cap = %T, want the settings source (max_active_users of the active set)", userCap)
	}
}

func TestAuthFor_RefusesAnUnknownMode(t *testing.T) {
	for _, mode := range []string{"", "prod", "DEV"} {
		if v, _, _, err := authFor(&config.Config{AuthMode: mode}, nil); err == nil || v != nil {
			t.Errorf("authFor(%q) = %v, %v; want an error and no verifier", mode, v, err)
		}
	}
}

// identityMiddleware stands in for authentication: it sets id on every request, or nothing when id is nil.
func identityMiddleware(id *auth.Identity) httpapi.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if id != nil {
				r = r.WithContext(auth.WithIdentity(r.Context(), *id))
			}
			next.ServeHTTP(w, r)
		})
	}
}

func serveOnce(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), method, path, nil))
	return rec
}

// Admin tier (FULL): authentication must be in the chain and outside AdminGuard. With it missing, or inside the
// guard, an admin session is refused (401); the guard still refuses a plain user (403).
func TestAPIHandler_AuthenticationRunsBeforeTheAdminGuard(t *testing.T) {
	session := func(admin bool) *auth.Identity {
		return &auth.Identity{Method: auth.MethodSession, Admin: admin, Status: auth.StatusActive}
	}
	cases := []struct {
		name string
		id   *auth.Identity
		want int
	}{
		{"admin session reaches the handler", session(true), http.StatusNotImplemented},
		{"user session is forbidden", session(false), http.StatusForbidden},
		{"no identity is unauthorized", nil, http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := serveOnce(
				apiHandler(nil, identityMiddleware(tc.id), nil),
				http.MethodGet,
				adminPath,
			).Code; got != tc.want {
				t.Errorf("GET %s = %d, want %d", adminPath, got, tc.want)
			}
		})
	}
}

// startForAuth runs the API at a closed database address with extra settings.
func startForAuth(t *testing.T, vars map[string]string) (port int, logs *syncBuffer, stop func() error) {
	t.Helper()
	port, logs, _, stop = startAPIWith(t, vars, nil)
	return port, logs, stop
}

func get(t *testing.T, port int, path, bearer string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		fmt.Sprintf("http://127.0.0.1:%d%s", port, path), nil)
	if err != nil {
		t.Fatal(err)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// migratedTestDB resets TEST_DATABASE_URL to the migrated schema and returns it; it skips when the variable is
// unset. Read before setEnv, which blanks it.
// ponytail: fourth copy of this helper (auth, store, httpapi, here); extract a testdb package, out of this WP's files.
func migratedTestDB(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()
	for _, q := range []string{"DROP SCHEMA public CASCADE", "CREATE SCHEMA public"} {
		if _, err = pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	// #nosec G204 G702 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
	cmd := exec.CommandContext(
		ctx,
		"go",
		"tool",
		"goose",
		"-dir",
		"../../internal/store/migrations",
		"postgres",
		dsn,
		"up",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("apply migrations: %v\n%s", err, out)
	}
	return dsn
}

// Dev mode against the real test database: the dev bearers sign in, anything else is refused.
func TestRun_DevModeSignsInTheDevBearers(t *testing.T) {
	testDB := migratedTestDB(t)
	port, _, stop := startForAuth(t, map[string]string{"DATABASE_URL": testDB})
	_ = waitForHealth(t, port).Body.Close()

	for _, tc := range []struct {
		path, bearer string
		want         int
	}{
		{"/v1/me", "dev-user", http.StatusOK},
		{"/v1/me", "dev-admin", http.StatusOK},
		{"/v1/me", "", http.StatusUnauthorized},
		{"/v1/me", "dev-nobody", http.StatusUnauthorized},
		{adminPath, "dev-user", http.StatusForbidden},
		{adminPath, "dev-admin", http.StatusNotImplemented},
		{adminPath, "", http.StatusUnauthorized},
		{"/healthz", "", http.StatusOK},
	} {
		if got := get(t, port, tc.path, tc.bearer); got != tc.want {
			t.Errorf("GET %s as %q = %d, want %d", tc.path, tc.bearer, got, tc.want)
		}
	}
	if err := stop(); err != nil {
		t.Fatalf("run() = %v after a clean stop", err)
	}
}

// Under aws the dev bearers are plain garbage: no sign-in, no admin. The admins come from the active settings, so
// there is no placeholder to warn about any more.
func TestRun_AWSModeRefusesTheDevBearers(t *testing.T) {
	port, logs, stop := startForAuth(t, map[string]string{
		"AUTH_MODE": "aws", "COGNITO_USER_POOL_ID": testPoolID, "COGNITO_APP_CLIENT_ID": testClientID,
		"DATABASE_URL": closedAddress(t, ""),
	})
	_ = waitForHealth(t, port).Body.Close()

	for _, bearer := range []string{"dev-user", "dev-admin"} {
		for _, path := range []string{"/v1/me", adminPath} {
			if got := get(t, port, path, bearer); got != http.StatusUnauthorized {
				t.Errorf("GET %s as %q under aws = %d, want 401", path, bearer, got)
			}
		}
	}
	if strings.Contains(logs.String(), "nobody is an admin") {
		t.Errorf("a startup warning about a placeholder admin source that is gone: %s", logs.String())
	}
	if err := stop(); err != nil {
		t.Fatalf("run() = %v after a clean stop", err)
	}
}

// Startup refusals, tier FULL: nothing serves, and no error repeats a setting's value.
func TestRun_RefusesUnsafeAuthSettings(t *testing.T) {
	good := map[string]string{
		"AUTH_MODE": "aws", "COGNITO_USER_POOL_ID": testPoolID, "COGNITO_APP_CLIENT_ID": testClientID,
	}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for gk, gv := range good {
			m[gk] = gv
		}
		if v == "" {
			delete(m, k)
		} else {
			m[k] = v
		}
		return m
	}
	cases := map[string]struct {
		vars   map[string]string
		lambda string
	}{
		"dev login in a production config": {map[string]string{"AUTH_MODE": "dev"}, "techlatam-api"},
		"pool id without a region":         {with("COGNITO_USER_POOL_ID", "AbC123"), ""},
		"bad region":                       {with("COGNITO_USER_POOL_ID", "us_AbC123"), ""},
		"host in the pool id":              {with("COGNITO_USER_POOL_ID", "us-east-2_x.evil.test/y"), ""},
		"missing pool id":                  {with("COGNITO_USER_POOL_ID", ""), ""},
		"missing client id":                {with("COGNITO_APP_CLIENT_ID", ""), ""},
		"bad client id":                    {with("COGNITO_APP_CLIENT_ID", "Not Valid"), ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			vars := map[string]string{
				"LOG_LEVEL": "debug", "API_PORT": fmt.Sprint(freePort(t)), "DATABASE_URL_PARAMETER": paramName,
			}
			for k, v := range tc.vars {
				vars[k] = v
			}
			setEnv(t, vars)
			t.Setenv("AWS_LAMBDA_FUNCTION_NAME", tc.lambda)

			err := runBounded(t, &syncBuffer{}, fakeParameter(paramName, closedAddress(t, ""), nil))
			if err == nil {
				t.Fatal("run() = nil, want a startup refusal")
			}
			for _, v := range tc.vars {
				if v != "" && v != "aws" && v != "dev" && v != testPoolID && v != testClientID &&
					strings.Contains(err.Error(), v) {
					t.Errorf("the error repeats the value %q: %v", v, err)
				}
			}
		})
	}
}
