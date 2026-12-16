//go:build !stdio

package main

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/mcpserver"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The MCP server has no allowlist: while paused every request gets 503, before sign-in is even asked (no database is
// read), and unpaused the same request reaches the sign-in gate (401 under aws).
func TestNewHTTPServer_PausedAnswers503ToEveryRequest(t *testing.T) {
	cfg := &config.Config{AuthMode: config.AuthModeAWS}
	mcpURL, _ := url.Parse(publicURL)
	for _, tc := range []struct {
		paused bool
		want   int
	}{{true, http.StatusServiceUnavailable}, {false, http.StatusUnauthorized}} {
		paused := func(context.Context) bool { return tc.paused }
		// No database here, so no usage counter: a refused sign-in would be counted into it.
		srv := httpServerCounting(cfg, mcpURL, &mcpserver.Services{}, nil, paused, newLogger(&syncBuffer{}), nil)
		for _, method := range []string{http.MethodPost, http.MethodGet} {
			req := httptest.NewRequestWithContext(context.Background(), method, "/mcp", strings.NewReader(initBody))
			req.Host = publicHost
			rec := httptest.NewRecorder()
			srv.Handler.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Errorf("%s /mcp, paused=%v: status %d, want %d", method, tc.paused, rec.Code, tc.want)
			}
		}
	}
}

func activateSample(t *testing.T, dsn, from, to string) {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	m := fstest.MapFS{}
	sample := os.DirFS("../../data-sample")
	err = fs.WalkDir(sample, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, readErr := fs.ReadFile(sample, p)
		if p == "settings/global.yaml" {
			raw = []byte(strings.Replace(string(raw), from, to, 1))
		}
		m[p] = &fstest.MapFile{Data: raw}

		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = settings.NewStore(pool, v).Activate(ctx, m, "local:test", "cli:test", "settings.load"); err != nil {
		t.Fatalf("activate: %v", err)
	}
}

// Through the real run: the active settings say `paused: true`, so a valid token holder still gets 503 on /mcp.
func TestRun_PausedByTheActiveSettings(t *testing.T) {
	dsn, _ := migratedPool(t)
	activateSample(t, dsn, "paused: false", "paused: true")
	port, _ := startMCP(t, publicURL, "aws", map[string]string{"DATABASE_URL": dsn})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"http://"+localAddr(port)+"/mcp", strings.NewReader(initBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("POST /mcp while paused = %d, want 503", resp.StatusCode)
	}
}

// Through the real run: a tool call is counted in metrics_daily (the MCP side of the overview).
func TestRun_CountsToolCalls(t *testing.T) {
	dsn, pool := migratedPool(t)
	owner := uuid.New()
	if _, err := pool.Exec(context.Background(), "INSERT INTO users (id, email) VALUES ($1, $2)", owner,
		"o@example.test"); err != nil {
		t.Fatal(err)
	}
	created, err := auth.NewTokens(store.New(pool)).Create(context.Background(), owner, "assistant")
	if err != nil {
		t.Fatal(err)
	}
	port, _ := startMCP(t, publicURL, "aws", map[string]string{"DATABASE_URL": dsn})
	endpoint := "http://" + localAddr(port) + "/mcp"

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: endpoint, HTTPClient: &http.Client{Transport: bearer{created.Token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	if _, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "get_profile"}); err != nil {
		t.Fatal(err)
	}
	var calls float64
	err = pool.QueryRow(ctx, `SELECT COALESCE(sum(value), 0) FROM metrics_daily WHERE metric = 'mcp_calls'`).
		Scan(&calls)
	if err != nil || calls != 1 {
		t.Errorf("mcp_calls after one tool call = %v, %v; want 1", calls, err)
	}
}
