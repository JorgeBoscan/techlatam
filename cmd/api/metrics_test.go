package main

import (
	"context"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The AWS month total is read only when a budget is configured: otherwise the source is absent (the overview shows
// the total as unavailable), never a half-built one.
func TestSpendSource_OnlyWhenABudgetIsConfigured(t *testing.T) {
	ctx := context.Background()
	if s, err := spendSource(ctx, &config.Config{}); err != nil || s != nil {
		t.Errorf("no budget: spendSource = %v, %v; want nil, nil", s, err)
	}
	cfg := &config.Config{AWSBudgetName: "tl-dev-budget-10-abc", AWSAccountID: "123456789012"}
	if s, err := spendSource(ctx, cfg); err != nil || s == nil {
		t.Errorf("with a budget: spendSource = %v, %v; want a source", s, err)
	}
}

func lazyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://u:p@127.0.0.1:1/db") // opens no connection yet
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	return pool
}

func TestMetricsOptions_BuildsAndRefusesAZeroAIBudget(t *testing.T) {
	pool := lazyPool(t)
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	src := settings.NewAuthSource(settings.NewStore(pool, v))
	logger := newLogger(&syncBuffer{}, "info")
	good := &config.Config{AIMonthlyBudgetUSD: 3, CostCeilingUSD: 10, CostAlertUSD: 5}
	pause, err := newPauseWiring(context.Background(), good, pool, src, logger)
	if err != nil {
		t.Fatal(err)
	}
	if opt, err := metricsOptions(good, pool, src, pause, logger); err != nil || opt == nil {
		t.Errorf("metricsOptions = %v, %v; want an option", opt, err)
	}
	if _, err := metricsOptions(&config.Config{}, pool, src, pause, logger); err == nil {
		t.Error("a zero AI budget must stop the start-up, not run with no guard")
	}
}

func TestApiHandler_PauseAnswers503ExceptHealthAndTheWayBack(t *testing.T) {
	admin := auth.Identity{Subject: "a", Method: auth.MethodSession, Admin: true, Status: auth.StatusActive}
	paused := func(context.Context) bool { return true }
	h := apiHandler(
		nil,
		identityMiddleware(&admin),
		paused,
		httpapi.NoLimits,
		httpapi.WithSecondFactor(verifiedFactor{}),
	)
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/v1/jobs", http.StatusServiceUnavailable},
		{http.MethodGet, "/v1/me/tokens", http.StatusServiceUnavailable},
		{http.MethodGet, adminPath, http.StatusNotImplemented}, // reached (the Users routes stay open): no service here
		{http.MethodGet, "/healthz", http.StatusOK},
		{http.MethodPost, "/v1/admin/settings/refresh", http.StatusNotImplemented}, // reached: no refresher here
	} {
		if got := serveOnce(h, tc.method, tc.path).Code; got != tc.want {
			t.Errorf("%s %s while paused = %d, want %d", tc.method, tc.path, got, tc.want)
		}
	}
}

func sampleWith(t *testing.T, from, to string) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	sample := os.DirFS("../../data-sample")
	err := fs.WalkDir(sample, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, readErr := fs.ReadFile(sample, p)
		if p == "settings/global.yaml" {
			if !strings.Contains(string(raw), from) {
				t.Fatalf("the sample's global settings have no %q", from)
			}
			raw = []byte(strings.Replace(string(raw), from, to, 1))
		}
		m[p] = &fstest.MapFile{Data: raw}

		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}

	return m
}

// End to end on the real test database: the active settings say `paused: true`, so the running API (real sign-in,
// real settings source) answers 503 to a user and an admin alike, while health, the user's own account and the
// admin's way back stay up. Signing in also stamps the user's web activity, and the overview is served.
func TestRun_PausedByTheActiveSettings(t *testing.T) {
	testDB := migratedTestDB(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, testDB)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	files := sampleWith(t, "paused: false", "paused: true")
	if _, err = settings.NewStore(pool, v).Activate(ctx, files, "local:test", "cli:test", "settings.load"); err != nil {
		t.Fatalf("activate: %v", err)
	}

	port, _, stop := startForAuth(t, map[string]string{"DATABASE_URL": testDB})
	_ = waitForHealth(t, port).Body.Close()
	// The way to present the code stays open while paused: an unverified admin could not reach the overview otherwise.
	verifyDevAdmin(t, port)
	for _, tc := range []struct {
		path, bearer string
		want         int
	}{
		{"/v1/jobs", "dev-user", http.StatusServiceUnavailable},
		{"/v1/jobs", "dev-admin", http.StatusServiceUnavailable},
		{"/v1/me", "dev-user", http.StatusOK},
		{"/v1/admin/metrics", "dev-admin", http.StatusOK},
		{"/v1/admin/metrics", "dev-user", http.StatusForbidden},
		{"/healthz", "", http.StatusOK},
	} {
		if got := get(t, port, tc.path, tc.bearer); got != tc.want {
			t.Errorf("GET %s as %q while paused = %d, want %d", tc.path, tc.bearer, got, tc.want)
		}
	}

	var stamped bool
	err = pool.QueryRow(ctx, `SELECT bool_or(last_web_active_at IS NOT NULL) FROM users`).Scan(&stamped)
	if err != nil || !stamped {
		t.Errorf("signing in must stamp users.last_web_active_at: %v, %v", stamped, err)
	}
	if err = stop(); err != nil {
		t.Fatalf("run() = %v after a clean stop", err)
	}
}

// Without `paused` in the settings nothing is paused.
func TestRun_NotPausedByTheSampleSettings(t *testing.T) {
	testDB := migratedTestDB(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, testDB)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = settings.NewStore(pool, v).Activate(ctx, os.DirFS("../../data-sample"), "local:test", "cli:test",
		"settings.load"); err != nil {
		t.Fatalf("activate: %v", err)
	}
	port, _, stop := startForAuth(t, map[string]string{"DATABASE_URL": testDB})
	_ = waitForHealth(t, port).Body.Close()
	if got := get(t, port, "/v1/me/tokens", "dev-user"); got != http.StatusOK {
		t.Errorf("GET /v1/me/tokens unpaused = %d, want 200", got)
	}
	if err = stop(); err != nil {
		t.Fatalf("run() = %v after a clean stop", err)
	}
}

// The overview's burst threshold is the active settings' `admin.signup_burst_per_day`, and 0 (no warning) when there is
// no active set or it cannot be read.
func TestSignupBurstFrom_ReadsTheActiveSettings(t *testing.T) {
	testDB := migratedTestDB(t)
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, testDB)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	store := settings.NewStore(pool, v)

	if got := signupBurstFrom(settings.NewAuthSource(store))(ctx); got != 0 {
		t.Errorf("no active set: threshold %d, want 0", got)
	}

	if _, err = store.Activate(
		ctx,
		os.DirFS("../../data-sample"),
		"local:test",
		"cli:test",
		"settings.load",
	); err != nil {
		t.Fatalf("activate: %v", err)
	}

	if got := signupBurstFrom(settings.NewAuthSource(store))(ctx); got != 25 {
		t.Errorf("sample settings: threshold %d, want the sample's 25", got)
	}

	if got := signupBurstFrom(settings.NewAuthSource(settings.NewStore(lazyPool(t), v)))(ctx); got != 0 {
		t.Errorf("unreadable settings: threshold %d, want 0", got)
	}
}

// The Usage page's error-rate threshold is the active settings' `admin.server_error_rate_percent`, and 0 (no warning)
// when there is no active set or it cannot be read.
func TestServerErrorRateFrom_ReadsTheActiveSettings(t *testing.T) {
	testDB := migratedTestDB(t)
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, testDB)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	store := settings.NewStore(pool, v)

	if got := serverErrorRateFrom(settings.NewAuthSource(store))(ctx); got != 0 {
		t.Errorf("no active set: threshold %v, want 0", got)
	}

	if _, err = store.Activate(
		ctx,
		os.DirFS("../../data-sample"),
		"local:test",
		"cli:test",
		"settings.load",
	); err != nil {
		t.Fatalf("activate: %v", err)
	}

	if got := serverErrorRateFrom(settings.NewAuthSource(store))(ctx); got != 2 {
		t.Errorf("sample settings: threshold %v, want the sample's 2", got)
	}

	if got := serverErrorRateFrom(settings.NewAuthSource(settings.NewStore(lazyPool(t), v)))(ctx); got != 0 {
		t.Errorf("unreadable settings: threshold %v, want 0", got)
	}
}

// A source an admin switched off (a pending change) shows Disabled on the Overview card, with the data repo's note
// kept for a source the data itself disables: the card reads the settings with the overlay on (v1-41).
func TestSitesFrom_ASwitchedOffSourceShowsDisabled(t *testing.T) {
	testDB := migratedTestDB(t)
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, testDB)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	setStore := settings.NewStore(pool, v)
	if _, err = setStore.Activate(
		ctx, os.DirFS("../../data-sample"), "local:test", "cli:test", "settings.load",
	); err != nil {
		t.Fatalf("activate: %v", err)
	}

	sites := sitesFrom(settings.NewAuthSource(setStore), store.New(pool))

	if got := sites(ctx); !got["lever"].Enabled {
		t.Fatalf("before the switch: lever = %+v, want enabled", got["lever"])
	}

	if _, err = pool.Exec(ctx, `DELETE FROM source_overrides`); err != nil {
		t.Fatal(err)
	}

	if _, err = pool.Exec(ctx,
		`INSERT INTO source_overrides (source, enabled, updated_by) VALUES ('lever', false, gen_random_uuid())`,
	); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM source_overrides`) })

	if got := sites(ctx); got["lever"].Enabled || !got["greenhouse"].Enabled {
		t.Errorf(
			"after the switch: lever = %+v, greenhouse = %+v, want lever off and greenhouse on",
			got["lever"],
			got["greenhouse"],
		)
	}
}
