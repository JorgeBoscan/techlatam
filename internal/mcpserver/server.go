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
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/config"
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
// no authentication: the caller wraps it in Authenticate and, behind a
// public hostname, in AcceptHostname (cmd/mcp does both).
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
// size limit, idle session timeout) to server.
func wrap(server *mcp.Server) http.Handler {
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{
		MaxRequestBodyBytes: maxRequestBodyBytes,
		SessionTimeout:      sessionIdleTimeout,
	})

	return handler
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

// Authenticate is the sign-in gate. Personal-access-token sign-in is not
// built yet (docs/ARCHITECTURE.md §11), so only AUTH_MODE=dev (local runs)
// passes requests on; every other mode, including an empty or unknown one,
// answers 401 with `WWW-Authenticate: Bearer` to every path and method,
// whatever Authorization header the request carries. The MCP endpoint
// therefore stays closed on AWS until the sign-in work replaces this.
//
// Put it outermost, outside the router, so no path or method (including
// `OPTIONS *`) can reach a handler without it.
func Authenticate(authMode string, next http.Handler) http.Handler {
	if authMode == config.AuthModeDev {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		w.WriteHeader(http.StatusUnauthorized)
	})
}

// AcceptHostname lets requests addressed to hostname (MCP_URL's hostname)
// through the SDK's DNS-rebinding check. The SDK refuses any Host that is
// not localhost on a loopback listener, and the web adapter in front of
// this server is reached by a public name, so a request whose hostname
// equals hostname is passed on as "localhost", on a copy of the request.
// Names are compared whole, without case and without the port; an empty
// name, configured or in the request, never matches. Every other request
// is passed on unchanged, so the SDK still refuses it with 403.
func AcceptHostname(hostname string, next http.Handler) http.Handler {
	hostname = canonicalHost(hostname)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name := requestHostname(r.Host); name != "" && name == hostname {
			r = r.Clone(r.Context())
			r.Host = "localhost"
		}
		next.ServeHTTP(w, r)
	})
}

// requestHostname returns the canonical name in a Host header, or "" if the
// header is not a well-formed host and optional port. Square brackets are
// accepted only around an IPv6 address (required for one: a bare address
// with colons is refused), and a port only if it is empty (RFC 9110 allows
// it and it means the default port) or a number from 0 to 65535.
func requestHostname(hostPort string) string {
	host, rest := hostPort, ""
	if strings.HasPrefix(hostPort, "[") {
		end := strings.IndexByte(hostPort, ']')
		if end < 0 {
			return ""
		}
		host, rest = hostPort[1:end], hostPort[end+1:]
		if addr, err := netip.ParseAddr(host); err != nil || !addr.Is6() {
			return ""
		}
	} else if i := strings.IndexByte(hostPort, ':'); i >= 0 {
		host, rest = hostPort[:i], hostPort[i:]
	}
	if rest != "" && !validPort(rest) {
		return ""
	}
	return canonicalHost(host)
}

// validPort reports whether s is ":" followed by nothing or a number from 0
// to 65535 (ParseUint refuses signs and prefixes such as 0x).
func validPort(s string) bool {
	if s[0] != ':' {
		return false
	}
	_, err := strconv.ParseUint(s[1:], 10, 16)
	return s == ":" || err == nil
}

// canonicalHost lower-cases a name, and writes an IP address in its one
// canonical form, so equal addresses compare equal however they are written.
func canonicalHost(name string) string {
	if addr, err := netip.ParseAddr(name); err == nil {
		return addr.String()
	}
	return strings.ToLower(name)
}
