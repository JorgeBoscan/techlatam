package main

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

func TestUsageOptions_BuildsAndRefusesAZeroAIBudget(t *testing.T) {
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

	if opts, err := usageOptions(good, pool, src, pause, logger); err != nil || len(opts) != 4 {
		t.Errorf(
			"usageOptions = %d options, %v; want the three tabs, the beacon, the counter and CV statistics",
			len(opts),
			err,
		)
	}

	if _, err := usageOptions(&config.Config{}, pool, src, pause, logger); err == nil {
		t.Error("a zero AI budget must stop the start-up")
	}
}

// End to end on the real test database and the running API: the active settings list a test account, the screen
// beacon counts a normal account and not the admin, the admin reads the three tabs (audited), and every request is
// counted without its account.
func TestRun_UsageCountsAndServesTheTabs(t *testing.T) {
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
	verifyDevAdmin(t, port)

	for _, tc := range []struct {
		path, bearer, body string
		want               int
	}{
		{"/v1/usage/screen", "dev-user", `{"screen":"jobs"}`, http.StatusNoContent},
		{"/v1/usage/screen", "dev-admin", `{"screen":"today"}`, http.StatusNoContent},
		{"/v1/usage/screen", "dev-user", `{"screen":"nope"}`, http.StatusBadRequest},
	} {
		if got, body := send(t, port, http.MethodPost, tc.path, tc.bearer, tc.body); got != tc.want {
			t.Errorf("POST %s %s as %q = %d %s, want %d", tc.path, tc.body, tc.bearer, got, body, tc.want)
		}
	}

	for _, tab := range []string{"operations", "traffic", "product"} {
		if got := get(t, port, "/v1/admin/usage/"+tab+"?days=7", "dev-admin"); got != http.StatusOK {
			t.Errorf("GET %s tab = %d, want 200", tab, got)
		}

		if got := get(t, port, "/v1/admin/usage/"+tab+"?days=7", "dev-user"); got != http.StatusForbidden {
			t.Errorf("GET %s tab as a user = %d, want 403", tab, got)
		}
	}

	// CV statistics (F15) is wired from the active settings: the sample sets a consent text version.
	if got := get(t, port, "/v1/admin/usage/cv-statistics?days=30", "dev-admin"); got != http.StatusOK {
		t.Errorf("GET cv-statistics as an admin = %d, want 200", got)
	}

	if got := get(t, port, "/v1/admin/usage/cv-statistics?days=30", "dev-user"); got != http.StatusForbidden {
		t.Errorf("GET cv-statistics as a user = %d, want 403", got)
	}

	if got, body := send(
		t,
		port,
		http.MethodPost,
		"/v1/cv-statistics/consent",
		"dev-user",
		"",
	); got != http.StatusNoContent {
		t.Errorf("POST the consent = %d %s, want 204", got, body)
	}

	if got := get(t, port, "/v1/cv-statistics/consent", "dev-user"); got != http.StatusOK {
		t.Errorf("GET the consent = %d, want 200", got)
	}

	usage.Shutdown(ctx) // the counts are buffered (v1-76); the stop path writes them

	var jobs, today, requests float64
	if err = pool.QueryRow(ctx, `SELECT
		COALESCE(sum(value) FILTER (WHERE metric = 'screen:jobs'), 0)::float8,
		COALESCE(sum(value) FILTER (WHERE metric = 'screen:today'), 0)::float8,
		COALESCE(sum(value) FILTER (WHERE metric = 'req:api'), 0)::float8 FROM metrics_daily`).
		Scan(&jobs, &today, &requests); err != nil {
		t.Fatal(err)
	}

	if jobs != 1 || today != 0 || requests == 0 {
		t.Errorf(
			"counted screen:jobs %v, screen:today %v, req:api %v; want 1, 0 (the admin) and some requests",
			jobs,
			today,
			requests,
		)
	}

	var audits int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM admin_audit WHERE action = 'usage.view'`).
		Scan(&audits); err != nil ||
		audits != 4 {
		t.Errorf("usage.view audit rows = %d (%v), want 4 (the user's refused calls write none)", audits, err)
	}

	if err = stop(); err != nil {
		t.Fatalf("run() = %v after a clean stop", err)
	}
}
