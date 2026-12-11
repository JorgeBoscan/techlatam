package mcpserver

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	testServerName    = "techlatam-mcp-test"
	testServerVersion = "0.0.0-test"
)

func testConfig() Config {
	return Config{Name: testServerName, Version: testServerVersion}
}

// connect completes an MCP initialize handshake against handler over a real
// httptest HTTP server (T034 step 1), returning the session for the caller
// to assert against and a cleanup func.
func connect(t *testing.T, handler http.Handler) (*mcp.ClientSession, func()) {
	t.Helper()

	httpServer := httptest.NewServer(handler)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		cancel()
		httpServer.Close()
		t.Fatalf("Connect: %v", err)
	}

	return session, func() {
		_ = session.Close() // best-effort cleanup; the test already has its result.
		cancel()
		httpServer.Close()
	}
}

// TestNew_HandshakeAndCapabilities covers T034 steps 1-4: the handshake
// completes, the server reports the declared name and version, and the
// tool and prompt lists are explicitly empty (an empty slice, not an
// absent field and not an error). This is the absence assertion; see
// TestNew_PositiveControl_OneRegisteredToolIsListed for its required
// same-fixture positive control (acceptance-criteria-non-vacuity): without
// it, a handler that always returns an empty list for any reason — a
// broken listing method, say — would pass this test too.
func TestNew_HandshakeAndCapabilities(t *testing.T) {
	session, cleanup := connect(t, New(testConfig()))
	defer cleanup()
	ctx := context.Background()

	info := session.InitializeResult()
	if info == nil || info.ServerInfo == nil {
		t.Fatal("InitializeResult().ServerInfo is nil, want the declared server identity")
	}
	if info.ServerInfo.Name != testServerName {
		t.Errorf("ServerInfo.Name = %q, want %q", info.ServerInfo.Name, testServerName)
	}
	if info.ServerInfo.Version != testServerVersion {
		t.Errorf("ServerInfo.Version = %q, want %q", info.ServerInfo.Version, testServerVersion)
	}

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v (an error here is a broken server, not an empty one)", err)
	}
	if tools.Tools == nil {
		t.Error("ListTools().Tools is nil, want an explicitly empty slice")
	}
	if len(tools.Tools) != 0 {
		t.Errorf("ListTools().Tools = %v, want zero tools registered (C-002)", tools.Tools)
	}

	prompts, err := session.ListPrompts(ctx, nil)
	if err != nil {
		t.Fatalf("ListPrompts: %v (an error here is a broken server, not an empty one)", err)
	}
	if prompts.Prompts == nil {
		t.Error("ListPrompts().Prompts is nil, want an explicitly empty slice")
	}
	if len(prompts.Prompts) != 0 {
		t.Errorf("ListPrompts().Prompts = %v, want zero prompts registered", prompts.Prompts)
	}
}

// TestNew_PositiveControl_OneRegisteredToolIsListed is T034 step 5: the
// same-fixture positive control required by the acceptance-criteria-
// non-vacuity tactic. It reuses this package's exact construction —
// NewServer (which runs the real RegisterTools seam, still registering
// nothing) and wrap (the real transport wiring) — and adds exactly one
// throwaway tool and one throwaway prompt that exist only in this test.
// If either assertion ever failed, the corresponding zero-tools/zero-
// prompts assertion above would be meaningless: it would not be able to
// tell "nothing registered" from "listing is broken".
//
// Nothing in internal/mcpserver or cmd/mcp registers either; they go out
// of scope when this test function returns.
func TestNew_PositiveControl_OneRegisteredToolIsListed(t *testing.T) {
	server := NewServer(testConfig())

	type throwawayParams struct{}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "throwaway_test_only_tool",
		Description: "exists only inside this test, to prove ListTools can see a registration",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ *throwawayParams) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{}, nil, nil
	})
	server.AddPrompt(&mcp.Prompt{
		Name:        "throwaway_test_only_prompt",
		Description: "exists only inside this test, to prove ListPrompts can see a registration",
	}, func(_ context.Context, _ *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{}, nil
	})

	session, cleanup := connect(t, wrap(server, nil, nil))
	defer cleanup()

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools.Tools) != 1 {
		t.Fatalf("ListTools().Tools has %d tools, want exactly 1 (the throwaway positive control)", len(tools.Tools))
	}
	if tools.Tools[0].Name != "throwaway_test_only_tool" {
		t.Errorf("ListTools().Tools[0].Name = %q, want %q", tools.Tools[0].Name, "throwaway_test_only_tool")
	}

	prompts, err := session.ListPrompts(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListPrompts: %v", err)
	}
	if len(prompts.Prompts) != 1 {
		t.Fatalf(
			"ListPrompts().Prompts has %d prompts, want exactly 1 (the throwaway positive control)",
			len(prompts.Prompts),
		)
	}
	if prompts.Prompts[0].Name != "throwaway_test_only_prompt" {
		t.Errorf("ListPrompts().Prompts[0].Name = %q, want %q", prompts.Prompts[0].Name, "throwaway_test_only_prompt")
	}
}

// TestNew_RejectsOversizedRequestBody is T034 step 6: an unbounded request
// body is both a gosec finding and a real exposure, so the transport must
// reject one over maxRequestBodyBytes with 413, before any MCP handling
// runs.
func TestNew_RejectsOversizedRequestBody(t *testing.T) {
	httpServer := httptest.NewServer(New(testConfig()))
	defer httpServer.Close()

	oversized := bytes.Repeat([]byte("x"), maxRequestBodyBytes+1)
	req, err := http.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		httpServer.URL,
		bytes.NewReader(oversized),
	)
	if err != nil {
		t.Fatalf("NewRequestWithContext: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d (Request Entity Too Large)", resp.StatusCode, http.StatusRequestEntityTooLarge)
	}
}

// countingServer is a server with one throwaway tool and a CountCall hook that counts.
func countingServer(t *testing.T) (http.Handler, *atomic.Int32) {
	t.Helper()

	var calls atomic.Int32

	cfg := testConfig()
	cfg.CountCall = func(context.Context) { calls.Add(1) }
	server := NewServer(cfg)

	type none struct{}
	mcp.AddTool(server, &mcp.Tool{Name: "throwaway_test_only_tool", Description: "counts calls in this test"},
		func(_ context.Context, _ *mcp.CallToolRequest, _ *none) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{}, nil, nil
		})

	return wrap(server, nil, nil), &calls
}

// Each tool call is counted once; listing tools, and the handshake, are not calls.
func TestCountCall_CountsToolCallsOnly(t *testing.T) {
	handler, calls := countingServer(t)

	session, cleanup := connect(t, handler)
	defer cleanup()

	ctx := context.Background()

	if _, err := session.ListTools(ctx, nil); err != nil {
		t.Fatalf("ListTools: %v", err)
	}

	if got := calls.Load(); got != 0 {
		t.Fatalf("after the handshake and tools/list the hook ran %d times, want 0", got)
	}

	for range 2 {
		if _, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "throwaway_test_only_tool"}); err != nil {
			t.Fatalf("CallTool: %v", err)
		}
	}

	if got := calls.Load(); got != 2 {
		t.Fatalf("after two tool calls the hook ran %d times, want 2", got)
	}
}

// Without a hook nothing is counted and nothing breaks.
func TestCountCall_NilHookIsFine(t *testing.T) {
	server := NewServer(testConfig())

	type none struct{}
	mcp.AddTool(server, &mcp.Tool{Name: "throwaway_test_only_tool", Description: "x"},
		func(_ context.Context, _ *mcp.CallToolRequest, _ *none) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{}, nil, nil
		})

	session, cleanup := connect(t, wrap(server, nil, nil))
	defer cleanup()

	if _, err := session.CallTool(
		context.Background(),
		&mcp.CallToolParams{Name: "throwaway_test_only_tool"},
	); err != nil {
		t.Fatalf("CallTool: %v", err)
	}
}
