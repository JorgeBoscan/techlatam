package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/profile"
)

var aiRunRoutes = []struct{ method, path string }{
	{http.MethodGet, "/v1/ai-run"},
	{http.MethodPost, "/v1/ai-run"},
	{
		http.MethodPost,
		"/v1/ai-run/consent",
	},
	{http.MethodDelete, "/v1/ai-run/consent"},
	{http.MethodPost, "/v1/ai-run/cv"},
	{http.MethodGet, "/v1/ai-run/00000000-0000-0000-0000-000000000001"},
	{http.MethodPut, "/v1/ai-run/00000000-0000-0000-0000-000000000001/vote"},
	{http.MethodGet, "/v1/ai-run/00000000-0000-0000-0000-000000000001/review"},
	{http.MethodPut, "/v1/ai-run/00000000-0000-0000-0000-000000000001/review"},
	{http.MethodPost, "/v1/ai-run/00000000-0000-0000-0000-000000000001/review/dismiss"},
}

// In AWS the two AI secrets are SSM parameter names (ARNs), read by the ranking part itself; this is also the only way
// the airank Lambda gets them, because main hands it no reader.
func TestBuildRank_ReadsTheAISecretsFromTheirParameters(t *testing.T) {
	var asked []string

	old := readAIParameter
	readAIParameter = func(_ context.Context, name string) (string, error) {
		asked = append(asked, name)

		return "value-of-" + name, nil
	}

	t.Cleanup(func() { readAIParameter = old })

	cfg := &config.Config{ //nolint:gosec // fake parameter names, not credentials
		AIMonthlyBudgetUSD: 3, AIRunsPerMonth: 1,
		AIProviderAPIKeyParameter:   "arn:aws:ssm:us-east-2:000000000000:parameter/t/key",
		AISubjectKeySecretParameter: "arn:aws:ssm:us-east-2:000000000000:parameter/t/subject",
	}

	svc := buildRank(Base{Config: cfg, Jobs: &jobs.Service{}, Profiles: &profile.Service{}})

	if len(asked) != 0 {
		t.Fatalf("parameters read at build time: %v; they are read when first needed", asked)
	}

	key, err := svc.Secrets.AIProviderAPIKey(context.Background())
	if err != nil || key != "value-of-"+cfg.AIProviderAPIKeyParameter {
		t.Errorf("provider key = %q, %v", key, err)
	}

	secret, err := svc.Secrets.AISubjectKeySecret(context.Background())
	if err != nil || secret != "value-of-"+cfg.AISubjectKeySecretParameter {
		t.Errorf("subject secret = %q, %v", secret, err)
	}
}

// An empty provider key parameter (prod before v1-01) is "no AI key", not an error: nothing is read, nothing fails.
func TestBuildRank_NoKeyParameterMeansNoKey(t *testing.T) {
	old := readAIParameter
	readAIParameter = func(context.Context, string) (string, error) { t.Error("a parameter was read"); return "", nil }

	t.Cleanup(func() { readAIParameter = old })

	svc := buildRank(
		Base{Config: &config.Config{AIMonthlyBudgetUSD: 3}, Jobs: &jobs.Service{}, Profiles: &profile.Service{}},
	)

	if key, err := svc.Secrets.AIProviderAPIKey(context.Background()); key != "" || err != nil {
		t.Errorf("key = %q, %v; want none and no error", key, err)
	}
}

// F12 is website only: the MCP server's code never reaches the AI run, the model client or the Lambda invoke.
func TestMCPBinaryNeverReachesTheAIRun(t *testing.T) {
	deps := goListDeps(t, "github.com/JorgeBoscan/techlatam/cmd/mcp")

	for _, banned := range []string{"/internal/airun", "/internal/platform/openrouter", "/internal/platform/invoke"} {
		for _, d := range deps {
			if strings.HasSuffix(d, banned) || strings.Contains(d, banned+"/") {
				t.Errorf("cmd/mcp depends on %s", d)
			}
		}
	}

	if api := goListDeps(
		t,
		"github.com/JorgeBoscan/techlatam/cmd/api",
	); !containsSuffix(
		api,
		"/internal/platform/openrouter",
	) {
		t.Error("control failed: cmd/api does depend on the model client, but the listing did not show it")
	}
}

func containsSuffix(list []string, suffix string) bool {
	for _, s := range list {
		if strings.HasSuffix(s, suffix) {
			return true
		}
	}

	return false
}

func goListDeps(t *testing.T, pkg string) []string {
	t.Helper()

	out, err := exec.CommandContext(context.Background(), "go", "list", "-deps", pkg).Output()
	if err != nil {
		t.Fatalf("go list -deps %s: %v", pkg, err)
	}

	return strings.Fields(string(out))
}

func send(t *testing.T, port int, method, path, bearer, body string) (int, string) {
	t.Helper()

	req, err := http.NewRequestWithContext(context.Background(), method,
		fmt.Sprintf("http://127.0.0.1:%d%s", port, path), strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = resp.Body.Close() }()

	raw, _ := io.ReadAll(resp.Body)

	return resp.StatusCode, string(raw)
}

// NFR-006, FR-018: every /v1/ai-run* route refuses a personal access token (403) and a request with no sign-in (401),
// and the same call with a website session reaches the service (the positive control). The API runs for real, with
// real sign-in and a real token.
func TestAIRunRoutes_RefuseTokensAndAnonymous(t *testing.T) {
	port, _, stop := startForAuth(t, map[string]string{"DATABASE_URL": migratedTestDB(t)})
	_ = waitForHealth(t, port).Body.Close()

	defer func() { _ = stop() }()

	status, body := send(t, port, http.MethodPost, "/v1/me/tokens", "dev-user", `{"name":"ai run test"}`)
	if status != http.StatusCreated {
		t.Fatalf("create token: %d %s", status, body)
	}

	var created struct{ Token string }
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.Token == "" {
		t.Fatalf("token response %s (%v)", body, err)
	}

	for _, r := range aiRunRoutes {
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

		got, _ := send(t, port, r.method, r.path, "dev-user", `{"vote":"ai"}`)
		if got == http.StatusForbidden || got == http.StatusUnauthorized || got == http.StatusNotImplemented {
			t.Errorf("%s %s with a website session = %d: the session must reach the service", r.method, r.path, got)
		}
	}
}

// F12: the service reviews are the admins'. Through the real API with real sign-in: an admin session is refused when
// it sends a review (403), a user session reaches the service (404 for a ranking it does not have), and the admin
// reviews route answers an admin only, never a user session or a personal token.
func TestReviewRoutes_AdminOnlyReadsAndAdminsDoNotReview(t *testing.T) {
	port, _, stop := startForAuth(t, map[string]string{"DATABASE_URL": migratedTestDB(t)})
	_ = waitForHealth(t, port).Body.Close()

	defer func() { _ = stop() }()

	verifyDevAdmin(t, port)

	const review = "/v1/ai-run/00000000-0000-0000-0000-000000000001/review"

	if got, _ := send(t, port, http.MethodPut, review, "dev-admin", `{"stars":5}`); got != http.StatusForbidden {
		t.Errorf("an admin sending a review = %d, want 403", got)
	}

	if got, _ := send(t, port, http.MethodPut, review, "dev-user", `{"stars":5}`); got != http.StatusNotFound {
		t.Errorf("a user sending a review for a ranking it does not have = %d, want 404", got)
	}

	status, body := send(t, port, http.MethodPost, "/v1/me/tokens", "dev-user", `{"name":"reviews test"}`)
	if status != http.StatusCreated {
		t.Fatalf("create token: %d %s", status, body)
	}

	var created struct{ Token string }
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.Token == "" {
		t.Fatalf("token response %s (%v)", body, err)
	}

	if got, _ := send(t, port, http.MethodGet, "/v1/admin/reviews", "dev-user", ""); got != http.StatusForbidden {
		t.Errorf("GET /v1/admin/reviews with a user session = %d, want 403", got)
	}

	// The real API turns a personal token away from the website routes before the admin guard (401), so either refusal.
	if got, _ := send(t, port, http.MethodGet, "/v1/admin/reviews", created.Token, ""); got != http.StatusForbidden &&
		got != http.StatusUnauthorized {
		t.Errorf("GET /v1/admin/reviews with a personal token = %d, want 403 or 401", got)
	}

	if got, _ := send(t, port, http.MethodGet, "/v1/admin/reviews", "dev-admin", ""); got != http.StatusOK {
		t.Errorf("GET /v1/admin/reviews with an admin session = %d, want 200", got)
	}
}
