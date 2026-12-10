package mcpserver

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

// identityVerifier signs every token in as one fixed identity.
type identityVerifier struct{ id auth.Identity }

func (v identityVerifier) Verify(context.Context, string) (auth.Identity, error) { return v.id, nil }

// localeServer serves the MCP server behind Authenticate for an account in the given status; lookups counts the
// account-language reads.
func localeServer(t *testing.T, status auth.Status) (url string, lookups *atomic.Int32) {
	t.Helper()

	lookups = new(atomic.Int32)
	svc := &Services{UserLocale: func(context.Context, uuid.UUID) (string, error) {
		lookups.Add(1)

		return "es", nil
	}}
	verifier := identityVerifier{auth.Identity{UserID: uuid.New(), Status: status}}
	srv := httptest.NewServer(Authenticate("aws", verifier, New(Config{Name: "t", Version: "0", Services: svc})))
	t.Cleanup(srv.Close)

	return srv.URL, lookups
}

// F11 and the v0-25 ban: a banned or inactive account is refused on the assistant too (test case 6.6), prompts/get
// included, and before the locale lookup runs. The refusal is the Authenticate middleware's (admit); the active
// account is the positive control, so the counter shows the lookup is reachable.
func TestProfileFromCVPromptRefusesNonActiveAccounts(t *testing.T) {
	const call = `{"jsonrpc":"2.0","id":1,"method":"prompts/get","params":{"name":"profile_from_cv"}}`

	cases := []struct {
		status   auth.Status
		wantCode string
	}{
		{auth.StatusBanned, "account_suspended"},
		{auth.StatusWaitlist, "account_not_active"},
		{auth.Status("paused"), "account_not_active"},
	}

	for _, c := range cases {
		t.Run(string(c.status), func(t *testing.T) {
			url, lookups := localeServer(t, c.status)

			req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader(call))
			if err != nil {
				t.Fatal(err)
			}

			req.Header.Set("Authorization", "Bearer any")
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}

			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()

			if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(body), c.wantCode) {
				t.Errorf("status %d body %q, want 403 %s", resp.StatusCode, body, c.wantCode)
			}

			if strings.Contains(string(body), profilePromptFor("es")[:40]) {
				t.Errorf("the refusal carries prompt text: %q", body)
			}

			if n := lookups.Load(); n != 0 {
				t.Errorf("the locale lookup ran %d times for a refused account", n)
			}
		})
	}

	t.Run("active control", func(t *testing.T) {
		url, lookups := localeServer(t, auth.StatusActive)

		res, err := connectAs(
			t,
			url,
			"any",
		).GetPrompt(context.Background(), &mcp.GetPromptParams{Name: PromptProfileFromCV})
		if err != nil || promptText(t, res)[0] != profilePromptFor("es") || lookups.Load() != 1 {
			t.Errorf("active account: err %v, lookups %d", err, lookups.Load())
		}
	})
}
