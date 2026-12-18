package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

type okRefresher struct{}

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
			httpapi.WithSettingsRefresh(okRefresher{}),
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
	cfg := &config.Config{SettingsRepo: "example-org/example-data", SettingsRef: "main", SettingsTokenParam: "/x"}
	if opts, err := settingsOptions(
		cfg,
		nil,
		func(context.Context, string) (string, error) { return "t", nil },
	); err != nil ||
		len(opts) != 1 {
		t.Errorf("with repo: %d options, %v; want one", len(opts), err)
	}
}
