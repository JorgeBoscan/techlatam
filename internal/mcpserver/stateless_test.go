package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const statelessToolName = "stateless_test_only_tool"

const (
	initializeBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18",` +
		`"capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
	initializedBody = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	listBody        = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
	callBody        = `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"` + statelessToolName +
		`","arguments":{}}}`
)

// statelessInstance builds one separately constructed MCP handler (no memory shared with any other) with one
// test-only tool, served over a real httptest server.
func statelessInstance(t *testing.T) *httptest.Server {
	t.Helper()

	server := NewServer(testConfig())

	type params struct{}

	mcp.AddTool(server, &mcp.Tool{Name: statelessToolName, Description: "test only"},
		func(_ context.Context, _ *mcp.CallToolRequest, _ *params) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "pong"}}}, nil, nil
		})

	httpServer := httptest.NewServer(wrap(server, nil, nil))
	t.Cleanup(httpServer.Close)

	return httpServer
}

// rpcPost sends one JSON-RPC message the way a real client does and returns the status, headers and body.
func rpcPost(t *testing.T, url, sessionID, protocolVersion, body string) (int, http.Header, string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}

	if protocolVersion != "" {
		req.Header.Set("MCP-Protocol-Version", protocolVersion)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", body, err)
	}

	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body of %s: %v", body, err)
	}

	return resp.StatusCode, resp.Header, string(raw)
}

// rpcResult posts body and requires a 200 whose JSON-RPC answer has a result and no error.
func rpcResult(t *testing.T, url, sessionID, protocolVersion, body string) (http.Header, string) {
	t.Helper()

	status, header, raw := rpcPost(t, url, sessionID, protocolVersion, body)
	if status != http.StatusOK {
		t.Fatalf("POST %s to %s: status %d, want 200 (body %q)", body, url, status, raw)
	}

	// Tolerate an SSE-framed body so a regression to streaming fails the content-type test, not every test.
	if _, data, ok := strings.Cut(raw, "data: "); ok && strings.HasPrefix(raw, "event:") {
		raw, _, _ = strings.Cut(data, "\n")
	}

	var msg struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		t.Fatalf("POST %s: body %q is not one JSON-RPC message: %v", body, raw, err)
	}

	if msg.Error != nil || msg.Result == nil {
		t.Fatalf("POST %s: want a result and no error, got %q", body, raw)
	}

	return header, raw
}

// FR-001, NFR-001: a session started on one instance is answered by another that shares no memory with it.
func TestStateless_AnyInstanceAnswersAfterInitializeOnAnother(t *testing.T) {
	a, b := statelessInstance(t), statelessInstance(t)

	header, raw := rpcResult(t, a.URL, "", "", initializeBody)
	sessionID := header.Get("Mcp-Session-Id") // empty when stateless; sent anyway, as a real client would

	var init struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(raw), &init); err != nil || init.Result.ProtocolVersion == "" {
		t.Fatalf("initialize answer %q has no protocolVersion: %v", raw, err)
	}

	version := init.Result.ProtocolVersion

	if status, _, body := rpcPost(t, b.URL, sessionID, version, initializedBody); status >= 400 {
		t.Fatalf("notifications/initialized on instance B: status %d (%q), want < 400", status, body)
	}

	if _, list := rpcResult(t, b.URL, sessionID, version, listBody); !strings.Contains(list, statelessToolName) {
		t.Errorf("tools/list on instance B = %q, want it to list %q", list, statelessToolName)
	}

	if _, call := rpcResult(t, b.URL, sessionID, version, callBody); !strings.Contains(call, "pong") {
		t.Errorf("tools/call on instance B = %q, want content %q", call, "pong")
	}
}

// FR-002: no Mcp-Session-Id is needed, a made-up one is ignored, and none is ever set.
func TestStateless_NoSessionIDNeeded(t *testing.T) {
	for _, sessionID := range []string{"", "made-up-session-id"} {
		instance := statelessInstance(t)

		for _, body := range []string{listBody, callBody} {
			header, _ := rpcResult(t, instance.URL, sessionID, "2025-06-18", body)
			if got := header.Get("Mcp-Session-Id"); got != "" {
				t.Errorf("session id %q: response set Mcp-Session-Id %q, want none", sessionID, got)
			}
		}
	}
}

// FR-003: every answer is one JSON body, and GET and DELETE are refused at once instead of opening a stream.
func TestStateless_AnswersAreJSONAndNoStreams(t *testing.T) {
	instance := statelessInstance(t)

	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)

		req, err := http.NewRequestWithContext(ctx, method, instance.URL, nil)
		if err != nil {
			cancel()
			t.Fatalf("NewRequest %s: %v", method, err)
		}

		req.Header.Set("Accept", "text/event-stream")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			t.Fatalf("%s: %v (a stream that never answers means the transport is not stateless)", method, err)
		}

		_ = resp.Body.Close()
		cancel()

		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s status = %d, want 405", method, resp.StatusCode)
		}
	}

	header, _ := rpcResult(t, instance.URL, "", "2025-06-18", listBody)
	if ct := header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("POST Content-Type = %q, want application/json", ct)
	}
}
