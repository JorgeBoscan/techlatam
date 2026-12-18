//go:build !stdio

package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The production wiring (newServices, newHTTPServer, a real personal token) counts the tool calls of a token against
// MCP_CALLS_PER_HOUR: the third call of a token limited to two is the rate_limited tool error.
func TestMCPWiring_LimitsAPersonalTokenByTheConfiguredCallsPerHour(t *testing.T) {
	_, pool := migratedPool(t)
	cfg := &config.Config{
		AuthMode: config.AuthModeAWS, MCPURL: publicURL, APICallsPerMinute: 120, MCPCallsPerHour: 2, MCPJobsPerDay: 500,
	}
	mcpURL, _ := url.Parse(publicURL)

	owner := uuid.New()
	if _, err := pool.Exec(context.Background(), "INSERT INTO users (id, email) VALUES ($1, $2)", owner,
		"o@example.test"); err != nil {
		t.Fatal(err)
	}

	created, err := auth.NewTokens(store.New(pool)).Create(context.Background(), owner, "assistant")
	if err != nil {
		t.Fatal(err)
	}

	services, err := newServices(cfg, pool)
	if err != nil {
		t.Fatal(err)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := httpServerCounting(
		cfg,
		mcpURL,
		services,
		pool,
		func(context.Context) bool { return false },
		log,
		nil,
	).Handler

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = publicHost
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	session, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil).Connect(ctx,
		&mcp.StreamableClientTransport{
			Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{created.Token}},
		}, nil)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = session.Close() }()

	for i := 1; i <= 3; i++ {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_profile"})
		if err != nil {
			t.Fatal(err)
		}

		text := ""
		if tc, ok := res.Content[0].(*mcp.TextContent); ok {
			text = tc.Text
		}

		limited := res.IsError && strings.HasPrefix(text, "rate_limited: ")
		if limited != (i == 3) {
			t.Errorf("call %d: rate limited = %v (IsError %v), want it only on the third", i, limited, res.IsError)
		}
	}
}
