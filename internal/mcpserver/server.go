// Package mcpserver builds TechLatam's MCP (Model Context Protocol) front
// door: the SDK's Streamable HTTP transport, exposed as a plain
// http.Handler (docs/ARCHITECTURE.md §11).
//
// This work package (WP06, mission v0-01-local-foundations) wires the
// transport only. It registers no tools, no prompts and no resources: a
// tool appearing here would be product behaviour leaking into a
// foundations mission (C-002). The server's capability advertisement
// honestly reports an empty tool list and an empty prompt list; see
// RegisterTools below for the seam a later mission fills.
//
// Returning an http.Handler, rather than owning a net/http.Server or a
// listener, keeps this package wrappable by a Lambda adapter later (the
// same shape WP03's internal/httpapi uses), and keeps request-timeout and
// listener concerns in the binary that owns them (cmd/mcp).
package mcpserver

import (
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// maxRequestBodyBytes bounds a single MCP request body. MCP messages are
// small JSON-RPC envelopes; 1 MiB is generous headroom while still making
// an unbounded body impossible (a gosec finding and a real DoS exposure
// otherwise). The SDK enforces this during the read itself (see
// [mcp.StreamableHTTPOptions.MaxRequestBodyBytes]), rejecting an oversized
// request with 413 before any handler code runs.
const maxRequestBodyBytes = 1 << 20 // 1 MiB

// sessionIdleTimeout closes a stateful session that has received no
// request for this long, so an abandoned client connection cannot hold
// server resources indefinitely. The listener-level read/write/idle/header
// timeouts belong to cmd/mcp, which owns the net/http.Server.
const sessionIdleTimeout = 10 * time.Minute

// Config declares the server identity reported to a connecting client
// during the MCP initialize handshake (docs/ARCHITECTURE.md §11).
type Config struct {
	// Name is the server name a client displays (e.g. "techlatam-mcp").
	Name string
	// Version is the server version a client displays.
	Version string
}

// New builds the MCP Streamable HTTP handler described by cfg.
//
// The returned handler registers nothing (see RegisterTools) and performs
// no authentication (see Authenticate): both are deliberate seams for
// later missions, not omissions.
func New(cfg Config) http.Handler {
	return wrap(NewServer(cfg))
}

// NewServer builds the *mcp.Server identity and runs the tool-registration
// seam, without attaching a transport. Exported so cmd/mcp's stdio build
// (ARCHITECTURE §4: "stdio build for development only") can drive the same
// server over [mcp.StdioTransport] via [mcp.Server.Run], and so tests can
// exercise the exact same construction (including RegisterTools) and then
// add a test-only tool before wrapping, per T034's same-fixture positive
// control: see server_test.go.
func NewServer(cfg Config) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    cfg.Name,
		Version: cfg.Version,
	}, nil)

	RegisterTools(server)

	return server
}

// wrap applies this package's Streamable HTTP transport settings (body
// size limit, idle session timeout) and the authentication seam to server.
func wrap(server *mcp.Server) http.Handler {
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{
		MaxRequestBodyBytes: maxRequestBodyBytes,
		SessionTimeout:      sessionIdleTimeout,
	})

	return Authenticate(handler)
}

// RegisterTools is the seam where TechLatam's v0 MCP tools will be
// registered, per kitty-specs/v0-01-local-foundations-01M8M2EM/contracts/
// mcp-tools.md: set_profile, get_profile, list_new_jobs, get_job and
// update_job_status. Every job object returned by any tool must carry a
// complete `source` object (FR-008; see that contract's five invariants)
// before a registration is added here.
//
// This work package registers nothing: C-002 forbids product behaviour in
// a foundations mission, and zero registered tools is this mission's
// correct, final state. A seam with no registrations — not a
// commented-out block — is what lets a later mission add registrations to
// an existing, tested server rather than building one.
func RegisterTools(_ *mcp.Server) {
	// Intentionally empty. See the doc comment above before adding a tool.
}

// Authenticate is the seam where personal-access-token authentication will
// be added (docs/ARCHITECTURE.md §11: "personal access tokens (bearer) for
// v0 and testing"). Dev auth and its seeding were explicitly deferred to
// the auth feature mission, so this work package implements no validation
// logic: every request currently passes through unauthenticated.
//
// This transport must never be exposed before the auth mission lands:
// C-001 means nothing in this mission deploys, but a later mission must
// not mistake this pass-through for a finished authentication layer.
func Authenticate(next http.Handler) http.Handler {
	return next
}
