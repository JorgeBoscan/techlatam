package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/rank"
	"github.com/JorgeBoscan/techlatam/internal/airun/tailor"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/profile"
)

var tailorRoutes = []struct{ method, path string }{
	{http.MethodGet, "/v1/tailor"},
	{http.MethodPost, "/v1/tailor/consent"}, {http.MethodDelete, "/v1/tailor/consent"},
	{http.MethodPost, "/v1/tailor/00000000-0000-0000-0000-000000000001"},
}

// The hook builds the tailoring service on the rank part's shared guards and ledger, with the tailoring allowance from
// the limits policy and the time budget of the api function.
func TestTailorPartHookIsSet(t *testing.T) {
	t.Parallel()

	if newTailorPart == nil {
		t.Fatal("tailor.go must set newTailorPart")
	}

	cfg := &config.Config{
		AIMonthlyBudgetUSD: 3, TailoringsPerMonth: 3, APITimeout: 29 * time.Second, AICallTimeout: 12 * time.Second,
	}
	base := Base{Config: cfg, Jobs: &jobs.Service{}, Profiles: &profile.Service{}}
	ranker := buildRank(base)

	part, err := newTailorPart(base, ranker.Shared(), ranker)
	if err != nil {
		t.Fatal(err)
	}

	svc, ok := part.(*tailor.Service)
	if !ok {
		t.Fatalf("got %T", part)
	}

	if got := svc.Policy.For(false).TailoringsPerMonth; got != 3 {
		t.Errorf("a user's tailoring allowance = %d, want the configured 3", got)
	}

	if got := svc.Policy.For(true).TailoringsPerMonth; got != 0 {
		t.Errorf("an admin's tailoring allowance = %d, want none", got)
	}

	if svc.Total != 25*time.Second || svc.Attempt != 12*time.Second || len(svc.AnswerSchema) == 0 {
		t.Errorf(
			"budget %v, attempt %v, schema %d bytes; want 25s, 12s and a schema",
			svc.Total,
			svc.Attempt,
			len(svc.AnswerSchema),
		)
	}

	if _, err = newTailorPart(base, airun.Shared{}, struct{ airun.RankPart }{}); err == nil {
		t.Error("a rank part that cannot count the allowance was accepted")
	}

	var _ tailor.Allowance = (*rank.Service)(nil)
}

// F22 is website only: through the real API with real sign-in, every /v1/tailor* route refuses a personal access token
// and an anonymous request, and a website session reaches the service (the positive control).
func TestTailorRoutes_RefuseTokensAndAnonymous(t *testing.T) {
	port, _, stop := startForAuth(t, map[string]string{"DATABASE_URL": migratedTestDB(t)})
	_ = waitForHealth(t, port).Body.Close()

	defer func() { _ = stop() }()

	status, body := send(t, port, http.MethodPost, "/v1/me/tokens", "dev-user", `{"name":"tailor test"}`)
	if status != http.StatusCreated {
		t.Fatalf("create token: %d %s", status, body)
	}

	var created struct{ Token string }
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.Token == "" {
		t.Fatalf("token response %s (%v)", body, err)
	}

	for _, r := range tailorRoutes {
		if got, _ := send(
			t,
			port,
			r.method,
			r.path,
			created.Token,
			"{}",
		); got != http.StatusForbidden &&
			got != http.StatusUnauthorized {
			t.Errorf("%s %s with a personal token = %d, want 403 or 401", r.method, r.path, got)
		}

		if got, _ := send(t, port, r.method, r.path, "", "{}"); got != http.StatusUnauthorized {
			t.Errorf("%s %s with no sign-in = %d, want 401", r.method, r.path, got)
		}

		got, _ := send(t, port, r.method, r.path, "dev-user", "")
		if got == http.StatusForbidden || got == http.StatusUnauthorized || got == http.StatusNotImplemented {
			t.Errorf("%s %s with a website session = %d: the session must reach the service", r.method, r.path, got)
		}
	}
}
