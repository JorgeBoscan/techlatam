//go:build !stdio

package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// metricRows connects over MCP as an account with the given stored email, whose personal token is real, does the
// handshake and one tool call, and returns every metrics_daily metric the flow wrote (metric -> value). The counter's
// excluded list is the lower-case form only, as the settings give it.
func metricRows(t *testing.T, storedEmail string, excluded []string) map[string]float64 {
	t.Helper()

	_, pool := migratedPool(t)
	cfg := &config.Config{AuthMode: config.AuthModeAWS, MCPURL: publicURL}
	mcpURL, _ := url.Parse(publicURL)

	owner := uuid.New()
	if _, err := pool.Exec(context.Background(), "INSERT INTO users (id, email) VALUES ($1, $2)", owner,
		storedEmail); err != nil {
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
	counter := usage.NewCounter(
		store.New(pool), func(context.Context) ([]string, error) { return excluded, nil }, log,
	)
	handler := httpServerCounting(
		cfg, mcpURL, services, pool, func(context.Context) bool { return false }, log, counter,
	).Handler

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = publicHost
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil)

	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{created.Token}},
	}, nil) // Connect is the initialize handshake
	if err != nil {
		t.Fatal(err)
	}

	if _, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "get_profile"}); err != nil {
		t.Fatal(err)
	}

	_ = session.Close()

	rows, err := pool.Query(ctx, "SELECT metric, value::float8 FROM metrics_daily")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	got := map[string]float64{}

	for rows.Next() {
		var (
			metric string
			value  float64
		)
		if err = rows.Scan(&metric, &value); err != nil {
			t.Fatal(err)
		}

		got[metric] = value
	}

	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}

	return got
}

// NFR-005 (privacy): an account on the excluded list is counted nowhere, whatever the case of its stored email. Not
// the handshake, not the tool call: no request counter, no tool key, no mcp_calls.
func TestMCPExcludedAccount_WritesNoCounterRows(t *testing.T) {
	got := metricRows(t, "Excl@Example.test", []string{"excl@example.test"})

	if len(got) != 0 {
		t.Errorf("an excluded account left metrics_daily rows: %v", got)
	}
}

// The control: the same flow by an account that is not on the list does write them, so the test above cannot pass by
// the flow never counting at all.
func TestMCPNormalAccount_WritesTheCounterRows(t *testing.T) {
	got := metricRows(t, "Normal@Example.test", []string{"excl@example.test"})

	for _, m := range []string{"req:mcp", "tool:get_profile", "mcp_calls"} {
		if got[m] < 1 {
			t.Errorf("%s = %v for a normal account's flow, want at least 1 (rows: %v)", m, got[m], got)
		}
	}
}
