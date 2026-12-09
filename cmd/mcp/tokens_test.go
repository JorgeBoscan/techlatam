//go:build !stdio

package main

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/mcpserver"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// bearer adds a token to every request.
type bearer struct{ token string }

func (b bearer) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+b.token)

	return http.DefaultTransport.RoundTrip(req)
}

// migratedPool resets TEST_DATABASE_URL to the migrated schema. Skips when the variable is unset.
// ponytail: seventh copy of this helper; extract a testdb package when the next one is needed.
func migratedPool(t *testing.T) (string, *pgxpool.Pool) {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	for _, q := range []string{"DROP SCHEMA public CASCADE", "CREATE SCHEMA public"} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	// #nosec G204 G702 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
	if out, err := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "../../internal/store/migrations",
		"postgres", dsn, "up").CombinedOutput(); err != nil {
		t.Fatalf("apply migrations: %v\n%s", err, out)
	}

	return dsn, pool
}

// FR-026 through the real run: a token holder gets the tools, and only as themself; no token, a made-up one
// and a revoked one are refused.
func TestRun_ServesTheToolsToATokenHolder(t *testing.T) {
	dsn, pool := migratedPool(t)
	tokens := auth.NewTokens(store.New(pool))

	owner := uuid.New()
	if _, err := pool.Exec(
		context.Background(),
		"INSERT INTO users (id, email) VALUES ($1, $2)",
		owner,
		"o@example.test",
	); err != nil {
		t.Fatal(err)
	}

	created, err := tokens.Create(context.Background(), owner, "assistant")
	if err != nil {
		t.Fatal(err)
	}

	port, _ := startMCP(t, publicURL, "aws", map[string]string{"DATABASE_URL": dsn})
	endpoint := "http://" + localAddr(port) + "/mcp"

	connect := func(token string) (*mcp.ClientSession, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		t.Cleanup(cancel)

		client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil)

		return client.Connect(ctx, &mcp.StreamableClientTransport{
			Endpoint: endpoint, HTTPClient: &http.Client{Transport: bearer{token}},
		}, nil)
	}

	session, err := connect(created.Token)
	if err != nil {
		t.Fatalf("a valid token was refused: %v", err)
	}

	t.Cleanup(func() { _ = session.Close() })

	listed, err := session.ListTools(context.Background(), nil)
	if err != nil || len(listed.Tools) != len(mcpserver.ToolNames()) {
		t.Fatalf("ListTools = %v, %v; want the %d tools", listed, err, len(mcpserver.ToolNames()))
	}

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_profile"})
	first, _ := res.Content[0].(*mcp.TextContent)
	if err != nil || !res.IsError || first == nil || !strings.Contains(first.Text, "set_profile") {
		t.Fatalf("get_profile for a user with no profile = %+v, %v; want the 'call set_profile' tool error", res, err)
	}

	for _, token := range []string{"", "nonsense", auth.TokenPrefix + "unknown"} {
		if s, err := connect(token); err == nil {
			_ = s.Close()

			t.Errorf("token %q was accepted", token)
		}
	}

	if err := tokens.Revoke(context.Background(), owner, created.ID); err != nil {
		t.Fatal(err)
	}

	if s, err := connect(created.Token); err == nil {
		_ = s.Close()

		t.Error("a revoked token was accepted")
	}
}
