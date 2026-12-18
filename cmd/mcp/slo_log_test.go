//go:build !stdio

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The SLO's CloudWatch metric filter reads {$.msg = "mcp tool call"} from the log group, so the line must be JSON
// in the real run: the deployed server writes it through the package-level slog, which run must point at its own
// JSON logger.
func TestRun_ToolCallLineIsJSONInTheRunsLog(t *testing.T) {
	old := slog.Default() // registered first, so it runs after startMCP's own cleanup has stopped run
	t.Cleanup(func() { slog.SetDefault(old) })

	dsn, pool := migratedPool(t)
	owner := uuid.New()

	if _, err := pool.Exec(context.Background(),
		"INSERT INTO users (id, email) VALUES ($1, $2)", owner, "o@example.test"); err != nil {
		t.Fatal(err)
	}

	created, err := auth.NewTokens(store.New(pool)).Create(context.Background(), owner, "assistant")
	if err != nil {
		t.Fatal(err)
	}

	port, logs := startMCP(t, publicURL, "aws", map[string]string{"DATABASE_URL": dsn})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)

	session, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil).Connect(ctx,
		&mcp.StreamableClientTransport{
			Endpoint: "http://" + localAddr(port) + "/mcp", HTTPClient: &http.Client{Transport: bearer{created.Token}},
		}, nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = session.Close() })

	if _, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "get_profile"}); err != nil {
		t.Fatal(err)
	}

	for _, line := range bytes.Split([]byte(logs.String()), []byte("\n")) {
		var m map[string]any
		if json.Unmarshal(line, &m) != nil || m["msg"] != "mcp tool call" {
			continue
		}

		if _, isNumber := m["duration_ms"].(float64); m["tool"] != "get_profile" || !isNumber {
			t.Errorf("tool call line = %v, want tool get_profile and a numeric duration_ms", m)
		}

		return
	}

	t.Fatalf(`no JSON "mcp tool call" line in the run's log: %s`, logs.String())
}
