package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

type okRefresher struct{}

func never(context.Context) (time.Duration, bool, error) { return 0, false, nil }

func (okRefresher) Run(context.Context, settings.Actor) (settings.Result, error) {
	return settings.Result{Outcome: settings.OutcomeUnchanged, Origin: "github:a"}, nil
}

// The refresh route is mounted by the same chain as every admin route: an admin
// session reaches the refresher, a plain user does not.
func TestAPIHandler_ServesTheSettingsRefreshToAdminsOnly(t *testing.T) {
	session := func(admin bool) *auth.Identity {
		return &auth.Identity{Method: auth.MethodSession, Admin: admin, Status: auth.StatusActive}
	}
	for _, tc := range []struct {
		name string
		id   *auth.Identity
		want int
	}{
		{"admin", session(true), http.StatusOK},
		{"user", session(false), http.StatusForbidden},
		{"nobody", nil, http.StatusUnauthorized},
	} {
		h := apiHandler(
			nil,
			identityMiddleware(tc.id),
			nil,
			httpapi.NoLimits,
			httpapi.WithSettingsRefresh(okRefresher{}, never, 0),
			httpapi.WithSecondFactor(verifiedFactor{}),
		)
		if got := serveOnce(h, http.MethodPost, "/v1/admin/settings/refresh").Code; got != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, got, tc.want)
		}
	}
}

// Without SETTINGS_REPO there is nothing to refresh from, so the route is left unbuilt (501)
// rather than failing every request; with it, the refresher reads the token on each run.
func TestSettingsOptions_NeedARepo(t *testing.T) {
	if opts, err := settingsOptions(&config.Config{}, nil, nil); err != nil || len(opts) != 0 {
		t.Errorf("no repo: %d options, %v; want none", len(opts), err)
	}
	cfg := &config.Config{SettingsRepo: "example-org/example-data", SettingsRef: "main", SettingsTokenParam: "/x",
		APITimeout: 29 * time.Second}
	if opts, err := settingsOptions(
		cfg,
		nil,
		func(context.Context, string) (string, error) { return "t", nil },
	); err != nil ||
		len(opts) != 1 {
		t.Errorf("with repo: %d options, %v; want one", len(opts), err)
	}
}

// The refresh must end, and its failure row and answer be written, inside the route's write deadline, which is itself
// inside the api function's timeout (29 s default, 10 s the least the config allows).
func TestRefreshTimeouts_FitInsideTheAPITimeout(t *testing.T) {
	for _, api := range []time.Duration{29 * time.Second, 10 * time.Second} {
		write, run, err := refreshTimeouts(api)
		if err != nil {
			t.Fatalf("%v: %v", api, err)
		}
		if run <= 0 || run+settings.FailureAuditTimeout >= write || write >= api {
			t.Errorf("api %v: run %v + audit %v, write %v; want 0 < run+audit < write < api",
				api, run, settings.FailureAuditTimeout, write)
		}
	}
}

func TestRefreshTimeouts_ATimeoutWithNoRoomFailsAtStartup(t *testing.T) {
	if _, _, err := refreshTimeouts(9 * time.Second); err == nil {
		t.Error("9 s: want an error")
	}
	cfg := &config.Config{SettingsRepo: "example-org/example-data", APITimeout: 8 * time.Second}
	if _, err := settingsOptions(cfg, nil, nil); err == nil {
		t.Error("settingsOptions with an 8 s API timeout: want an error, never a route that loses its answer")
	}
}

func insertRefreshRow(t *testing.T, pool *pgxpool.Pool, actor, action, ago string) {
	t.Helper()
	_, err := pool.Exec(
		context.Background(),
		`INSERT INTO admin_audit (id, actor, action, target_type, reason, details_json, created_at)
		VALUES (gen_random_uuid(), $1, $2, 'settings_set', 'x', '{}', now() - $3::interval)`,
		actor, action, ago,
	)
	if err != nil {
		t.Fatal(err)
	}
}

func refreshOnce(pool *pgxpool.Pool) *httptest.ResponseRecorder {
	admin := &auth.Identity{Method: auth.MethodSession, Admin: true, Status: auth.StatusActive}
	h := apiHandler(nil, identityMiddleware(admin), nil, httpapi.NoLimits,
		httpapi.WithSettingsRefresh(okRefresher{}, refreshAge(pool), 0), httpapi.WithSecondFactor(verifiedFactor{}))
	return serveOnce(h, http.MethodPost, "/v1/admin/settings/refresh")
}

func freshPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testdb.Fresh(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// The cooldown reads the age of the newest settings.refresh row, whoever wrote it, ignoring every other action, and
// measures it on the database clock: the Lambda clock never feeds it (FR-003).
func TestRefreshAge_IsTheAgeOfTheNewestSettingsRefreshRowOnTheDatabaseClock(t *testing.T) {
	ctx := context.Background()
	pool := freshPool(t)
	age := refreshAge(pool)
	if _, found, err := age(ctx); err != nil || found {
		t.Fatalf("empty audit: found %v, err %v; want none", found, err)
	}
	insertRefreshRow(t, pool, "cli:ops", "settings.refresh", "2 hours")
	insertRefreshRow(t, pool, "user:abc", "settings.refresh", "20 seconds")
	insertRefreshRow(t, pool, "user:abc", "source.rerun", "1 second")
	got, found, err := age(ctx)
	if err != nil || !found || got < 20*time.Second || got > 25*time.Second {
		t.Fatalf("age = %v, %v, %v; want 20 to 25 s", got, found, err)
	}
	// The route, driven by that age, refuses and says to wait the rest of the minute (the row ages while this runs).
	rec := refreshOnce(pool)
	if ra := rec.Header().Get("Retry-After"); rec.Code != http.StatusTooManyRequests || (ra != "40" && ra != "39") {
		t.Errorf("status %d Retry-After %q, want 429 and 40 (or 39 as the row ages)", rec.Code, ra)
	}
}

func TestRefreshAge_TheCooldownEdgeIsSixtySeconds(t *testing.T) {
	for _, tc := range []struct {
		ago  string
		want int
	}{{"50 seconds", http.StatusTooManyRequests}, {"61 seconds", http.StatusOK}} {
		pool := freshPool(t)
		insertRefreshRow(t, pool, "user:abc", "settings.refresh", tc.ago)
		if rec := refreshOnce(pool); rec.Code != tc.want {
			t.Errorf("a row %s old: status %d, want %d", tc.ago, rec.Code, tc.want)
		}
	}
}

// A failed lookup is an error, never "no refresh yet": the route must fail closed, not run with no cooldown.
func TestRefreshAge_ALookupFailureIsAnErrorNotNoRefresh(t *testing.T) {
	pool := freshPool(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, found, err := refreshAge(pool)(ctx); err == nil || found {
		t.Errorf("cancelled context: found %v, err %v; want an error and not found", found, err)
	}
}
