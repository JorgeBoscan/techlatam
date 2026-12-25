package main

import (
	"context"
	"net/http"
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

func never(context.Context) (time.Time, bool, error) { return time.Time{}, false, nil }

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

// The cooldown reads the newest settings.refresh row, whoever wrote it, and ignores every other action.
func TestLastRefreshAt_IsTheNewestSettingsRefreshRowOfAnyActor(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, testdb.Fresh(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	last := lastRefreshAt(pool)
	if _, found, lerr := last(ctx); lerr != nil || found {
		t.Fatalf("empty audit: found %v, err %v; want none", found, lerr)
	}
	for _, row := range []struct{ actor, action, at string }{
		{"cli:ops", "settings.refresh", "2026-12-25 10:00:00+00"},
		{"user:abc", "settings.refresh", "2026-12-25 11:00:00+00"},
		{"user:abc", "source.rerun", "2026-12-25 12:00:00+00"},
	} {
		_, err = pool.Exec(
			ctx,
			`INSERT INTO admin_audit (id, actor, action, target_type, reason, details_json, created_at)
			VALUES (gen_random_uuid(), $1, $2, 'settings_set', 'x', '{}', $3::timestamptz)`,
			row.actor,
			row.action,
			row.at,
		)
		if err != nil {
			t.Fatal(err)
		}
	}
	at, found, err := last(ctx)
	if err != nil || !found || !at.Equal(time.Date(2026, 12, 25, 11, 0, 0, 0, time.UTC)) {
		t.Errorf("last = %v, %v, %v; want 11:00 UTC", at, found, err)
	}
}
