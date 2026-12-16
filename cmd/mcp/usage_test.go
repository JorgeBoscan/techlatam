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
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// spyStore counts the counter statements that reach the database and passes them on.
type spyStore struct {
	inner *store.Queries
	calls atomic.Int64
}

func (s *spyStore) IncrementCounters(ctx context.Context, arg store.IncrementCountersParams) error {
	s.calls.Add(1)

	return s.inner.IncrementCounters(ctx, arg)
}

func countingServer(t *testing.T) (*httptest.Server, *spyStore, string, func(metric string) float64) {
	t.Helper()

	_, pool := migratedPool(t)
	cfg := &config.Config{AuthMode: config.AuthModeAWS, MCPURL: publicURL}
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

	spy := &spyStore{inner: store.New(pool)}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	counter := usage.NewCounter(spy, func(context.Context) ([]string, error) { return nil, nil }, log)
	handler := httpServerCounting(
		cfg,
		mcpURL,
		services,
		pool,
		func(context.Context) bool { return false },
		log,
		counter,
	).Handler

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = publicHost
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	value := func(metric string) float64 {
		var v float64
		if err := pool.QueryRow(
			context.Background(),
			"SELECT COALESCE(sum(value), 0)::float8 FROM metrics_daily WHERE metric = $1",
			metric,
		).Scan(&v); err != nil {
			t.Fatal(err)
		}

		return v
	}

	return srv, spy, created.Token, value
}

// NFR-002: a tool call adds one counter statement (the request's, carrying the tool and the call total), not one for
// the tool and another for the request; the handshake costs one per request too.
func TestMCPToolCall_MakesOneCounterStatement(t *testing.T) {
	srv, spy, token, value := countingServer(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil)

	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()

	before := spy.calls.Load()

	if _, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "get_profile"}); err != nil {
		t.Fatal(err)
	}

	if got := spy.calls.Load() - before; got != 1 {
		t.Errorf("one tool call made %d counter statements, want 1", got)
	}

	for _, m := range []string{"tool:get_profile", "mcp_calls"} {
		if v := value(m); v != 1 {
			t.Errorf("%s = %v after one tool call, want 1", m, v)
		}
	}

	// A name the server does not register is not counted under any tool key.
	_, _ = session.CallTool(ctx, &mcp.CallToolParams{Name: "no_such_tool"})

	if v := value("tool:no_such_tool"); v != 0 {
		t.Errorf("an unregistered tool name was counted: %v", v)
	}
}

// A request refused at sign-in is counted as an error with no account, on the MCP side too.
func TestMCPRefusedSignIn_CountsAs4xx(t *testing.T) {
	srv, _, _, value := countingServer(t)

	req, _ := http.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		srv.URL+"/mcp",
		strings.NewReader(initBody),
	)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer not-a-token")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", resp.StatusCode)
	}

	if value("req:mcp") != 1 || value("req:mcp:4xx") != 1 {
		t.Errorf("req:mcp %v, req:mcp:4xx %v; want 1 and 1", value("req:mcp"), value("req:mcp:4xx"))
	}
}
