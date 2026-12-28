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
	"github.com/JorgeBoscan/techlatam/internal/usage"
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
	usage.Shutdown(ctx) // the counts are buffered (v1-76); the stop path writes them
	var calls float64
	err = pool.QueryRow(ctx, `SELECT COALESCE(sum(value), 0) FROM metrics_daily WHERE metric = 'mcp_calls'`).
		Scan(&calls)
	if err != nil || calls != 1 {
		t.Errorf("mcp_calls after one tool call = %v, %v; want 1", calls, err)
	}
}

// F21 (FULL, auth): through the real sign-in gate, a paused account's personal access token and its OAuth access
// token are refused 403 (the account is not active), never 401; an active account's tokens in the same fixture still
// get through, so the refusal is the status and not a broken token.
func TestNewHTTPServer_APausedAccountsTokensAreRefused403(t *testing.T) {
	_, pool := migratedPool(t)
	cfg := &config.Config{AuthMode: config.AuthModeAWS, MCPURL: publicURL, APICallsPerMinute: 120, MCPCallsPerHour: 60,
		MCPJobsPerDay: 500}
	mcpURL, _ := url.Parse(publicURL)
	ctx := context.Background()
	tokens := auth.NewTokens(store.New(pool))

	mint := func(email, status string) (pat, oauthTok string) {
		owner := uuid.New()
		if _, err := pool.Exec(ctx, "INSERT INTO users (id, email, status) VALUES ($1, $2, $3)", owner, email,
			status); err != nil {
			t.Fatal(err)
		}
		created, err := tokens.Create(ctx, owner, "assistant")
		if err != nil {
			t.Fatal(err)
		}
		clientID := "tlc_" + uuid.NewString()
		if _, err = pool.Exec(ctx, `INSERT INTO oauth_clients (id, name, redirect_uris)
			VALUES ($1, 'c', ARRAY['https://c.test/cb'])`, clientID); err != nil {
			t.Fatal(err)
		}
		plain, hash, err := auth.NewToken()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, `INSERT INTO api_tokens (id, user_id, name, hash, client_id, scope, expires_at)
			VALUES ($1, $2, 'c', $3, $4, $5, now() + interval '1 hour')`,
			uuid.New(), owner, hash, clientID, auth.OAuthScope); err != nil {
			t.Fatal(err)
		}

		return created.Token, plain
	}

	services, err := newServices(cfg, pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httpServerCounting(cfg, mcpURL, services, pool, func(context.Context) bool { return false },
		newLogger(&syncBuffer{}), nil)

	post := func(token string) int {
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/mcp", strings.NewReader(initBody))
		req.Host = publicHost
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, req)

		return rec.Code
	}

	pausedPAT, pausedOAuth := mint("paused@example.test", "paused")
	activePAT, activeOAuth := mint("active@example.test", "active")

	for name, tok := range map[string]string{"paused personal token": pausedPAT, "paused OAuth token": pausedOAuth} {
		if got := post(tok); got != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, got)
		}
	}
	for name, tok := range map[string]string{"active personal token": activePAT, "active OAuth token": activeOAuth} {
		if got := post(tok); got != http.StatusOK {
			t.Errorf("%s: status %d, want 200 (the control)", name, got)
		}
	}
}

// v1-39 (FULL, cost): the MCP server pauses on an open cost-ceiling trip another instance wrote, with the settings
// flag off, through its own pause source. It reads the trip state only: a server that cannot read spend never writes a
// trip itself (the API decides), so with no row it is not paused however high the spend.
func TestNewPauseSource_AnOpenTripPausesTheMCPServer(t *testing.T) {
	_, pool := migratedPool(t)
	ctx := context.Background()

	paused, err := newPauseSource(pool, newLogger(&syncBuffer{}))
	if err != nil {
		t.Fatal(err)
	}

	if paused(ctx) {
		t.Fatal("paused with no trip")
	}

	if _, err = pool.Exec(ctx, `INSERT INTO cost_ceiling_trips (month, spend_usd, ceiling_usd)
		VALUES (date_trunc('month', now()), 11, 10)`); err != nil {
		t.Fatal(err)
	}

	// A new source (another instance, no cache yet) sees the row.
	fresh, err := newPauseSource(pool, newLogger(&syncBuffer{}))
	if err != nil {
		t.Fatal(err)
	}

	if !fresh(ctx) {
		t.Fatal("not paused with an open trip")
	}

	// And through the real handler: every request is a 503, before sign-in.
	cfg := &config.Config{AuthMode: config.AuthModeAWS}
	mcpURL, _ := url.Parse(publicURL)
	srv := httpServerCounting(cfg, mcpURL, &mcpserver.Services{}, pool, fresh, newLogger(&syncBuffer{}), nil)
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/mcp", strings.NewReader(initBody))
	req.Host = publicHost
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("POST /mcp with an open trip = %d, want 503", rec.Code)
	}
}
