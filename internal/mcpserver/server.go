// Package mcpserver builds techlatam's MCP (Model Context Protocol) front
// door: the SDK's Streamable HTTP transport, exposed as a plain
// http.Handler (docs/ARCHITECTURE.md §11).
//
// The ten tools (set_profile, set_preferences, get_profile, list_new_jobs,
// search_jobs, get_job, update_job_status, get_apply_kit, report_job and
// add_job, see tools.go) and the two prompts (profile_from_cv and
// draft_application, see prompts.go) are registered only when the caller gives
// Config.Services; without it the server honestly advertises empty lists,
// which is what the transport tests rely on. Sign-in is Authenticate:
// a personal access token, verified by hash.
//
// Returning an http.Handler, rather than owning a net/http.Server or a
// listener, keeps this package wrappable by a Lambda adapter later (the
// same shape WP03's internal/httpapi uses), and keeps request-timeout and
// listener concerns in the binary that owns them (cmd/mcp).
package mcpserver

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
)

// maxRequestBodyBytes bounds a single MCP request body. MCP messages are
// small JSON-RPC envelopes; 1 MiB is generous headroom while still making
// an unbounded body impossible (a gosec finding and a real DoS exposure
// otherwise). The SDK enforces this during the read itself (see
// [mcp.StreamableHTTPOptions.MaxRequestBodyBytes]), rejecting an oversized
// request with 413 before any handler code runs.
const maxRequestBodyBytes = 1 << 20 // 1 MiB

// methodCallTool is the JSON-RPC method of a tool call.
const methodCallTool = "tools/call"

// inactiveBody is the error.v1 body of the 403 for an account that is not active. It holds no user value.
const inactiveBody = `{"error":{"code":"account_not_active","message":"This account is not active."}}` + "\n"

// suspendedBody is the same for a banned account.
const suspendedBody = `{"error":{"code":"account_suspended","message":"This account is suspended."}}` + "\n"

// Config declares the server identity reported to a connecting client
// during the MCP initialize handshake (docs/ARCHITECTURE.md §11).
type Config struct {
	// Name is the server name a client displays (e.g. "techlatam-mcp").
	Name string
	// Version is the server version a client displays.
	Version string
	// Services are what the tools call. Nil registers no tools.
	Services *Services
	// CountCall runs once for every tool call (not for the handshake, tools/list or prompts), before the tool. It
	// returns nothing so a failure to count cannot fail the call; it logs its own errors. Nil: no counting. The
	// admin overview's "MCP calls per day" comes from here.
	CountCall func(ctx context.Context)
	// CountTool runs once for every call of a registered tool, with the tool's name (never a name the server does not
	// register), before the tool; the per-tool usage counter. It returns nothing so a failure to count cannot fail the
	// call. Nil: no counting.
	CountTool func(ctx context.Context, tool string)
	// IsAdmin decides, for every request and every tool call, whether the caller is an admin (see AdminOnOAuth). An
	// admin gets the admin server, which lists the admin tools too. Nil: nobody is.
	IsAdmin func(ctx context.Context, id auth.Identity) bool
}

type authOptions struct{ metadataURL string }

// AuthOption configures Authenticate.
type AuthOption func(*authOptions)

// Verifier turns a presented personal access token into its owner's identity, or an error wrapping
// auth.ErrUnauthenticated. *auth.Tokens implements it.
type Verifier interface {
	Verify(ctx context.Context, bearer string) (auth.Identity, error)
}

// New builds the MCP Streamable HTTP handler described by cfg.
//
// The returned handler registers the tools only when cfg.Services is set, and performs
// no authentication: the caller wraps it in Authenticate and, behind a
// public hostname, in AcceptHostname (cmd/mcp does both).
func New(cfg Config) http.Handler {
	return wrap(NewServer(cfg), newServer(cfg, true), cfg.IsAdmin)
}

// NewServer builds the *mcp.Server identity and registers the tools, without
// attaching a transport. Exported so cmd/mcp's stdio build
// (ARCHITECTURE §4: "stdio build for development only") can drive the same
// server over [mcp.StdioTransport] via [mcp.Server.Run], and so tests can
// exercise the exact same construction (including RegisterTools) and then
// add a test-only tool before wrapping, per T034's same-fixture positive
// control: see server_test.go.
func NewServer(cfg Config) *mcp.Server { return newServer(cfg, false) }

// newServer builds the user server, or with admin the admin one: the same tools plus the admin tools.
func newServer(cfg Config, admin bool) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    cfg.Name,
		Version: cfg.Version,
	}, nil)

	registerTools(server, cfg.Services, cfg.IsAdmin)
	RegisterPrompts(server, cfg.Services, cfg.IsAdmin)

	if admin {
		registerAdminTools(server, cfg.Services, cfg.IsAdmin)
	}

	if cfg.CountCall != nil {
		server.AddReceivingMiddleware(countToolCalls(cfg.CountCall))
	}

	if cfg.CountTool != nil {
		server.AddReceivingMiddleware(countToolNames(cfg.CountTool))
	}

	return server
}

// countToolNames runs count with the tool's name at each tools/call of a tool this server registers. A name that
// is not registered is never counted: it comes from the client, so it must not become a counter key.
func countToolNames(count func(context.Context, string)) mcp.Middleware {
	known := slices.Concat(ToolNames(), []string{ToolListUnknownTerms})

	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method == methodCallTool {
				if p, ok := req.GetParams().(*mcp.CallToolParamsRaw); ok && slices.Contains(known, p.Name) {
					count(ctx, p.Name)
				}
			}

			return next(ctx, method, req)
		}
	}
}

// countToolCalls runs count before each tools/call and leaves every other request alone.
func countToolCalls(count func(context.Context)) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method == methodCallTool {
				count(ctx)
			}

			return next(ctx, method, req)
		}
	}
}

// wrap applies this package's Streamable HTTP transport settings to server: a body size limit, stateless
// (no Mcp-Session-Id, each request is answered on its own by whichever instance receives it, GET and DELETE
// answer 405, the server cannot send requests to the client) and JSON responses (one application/json answer,
// never an event stream). The listener-level read/write/idle/header timeouts belong to cmd/mcp.
//
// Both servers are built once. Each request is answered by the admin server only when its signed-in identity passes
// isAdmin right now (tools/list included, so a user who is not an admin never sees the admin tools); every other
// request, with or without an identity, gets the user server.
func wrap(user, admin *mcp.Server, isAdmin AdminCheck) http.Handler {
	handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		if adminOnRequest(r.Context()) {
			return admin
		}

		return user
	}, &mcp.StreamableHTTPOptions{
		MaxRequestBodyBytes: maxRequestBodyBytes,
		Stateless:           true,
		JSONResponse:        true,
	})

	// The one admin read of a request: its answer picks the server and is what the rate limits read (isAdminNow).
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := auth.FromContext(r.Context())
		isAdminNow := ok && isAdmin != nil && isAdmin(r.Context(), id)

		handler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), adminKey{}, isAdminNow)))
	})
}

// Authenticate is the sign-in gate. Every request must carry `Authorization: Bearer <token>` with a
// personal access token the verifier accepts; the owner's identity (never an admin) goes into the request
// context for the tools. A missing, malformed, unknown or revoked token answers 401 with
// `WWW-Authenticate: Bearer resource_metadata="<WithMetadataURL>", scope="mcp"` (plus `error="invalid_token"` when a
// token was presented and refused), which is how an OAuth client finds the authorization server; an owner who is
// not active answers 403. AUTH_MODE=dev (local runs) also
// passes requests that carry no valid token, with no identity, so the transport can be explored; the tools
// then refuse them. Any other mode than dev and aws, including an empty one, answers 401 to everything.
//
// Put it outermost, outside the router, so no path or method (including
// `OPTIONS *`) can reach a handler without it.
func Authenticate(authMode string, verifier Verifier, next http.Handler, opts ...AuthOption) http.Handler {
	var o authOptions
	for _, opt := range opts {
		opt(&o)
	}

	dev := authMode == config.AuthModeDev
	if (!dev && authMode != config.AuthModeAWS) || (!dev && verifier == nil) {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { refuse(w, r, o.metadataURL) })
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := identify(r, verifier)

		switch {
		case err == nil:
			admit(w, r, id, next)
		case dev:
			next.ServeHTTP(w, r)
		case errors.Is(err, auth.ErrUnauthenticated):
			refuse(w, r, o.metadataURL)
		default:
			// The database could not be asked: say so, and do not let the request through.
			slog.ErrorContext(r.Context(), "mcp sign-in failed", "err", err)
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})
}

// admit passes an active owner's request on with their identity, and refuses any other account: a banned one as
// suspended, the rest as not active.
func admit(w http.ResponseWriter, r *http.Request, id auth.Identity, next http.Handler) {
	if id.Status != auth.StatusActive {
		body := inactiveBody
		if id.Status == auth.StatusBanned {
			body = suspendedBody
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, body) // headers are sent; nothing safe left on failure

		return
	}

	next.ServeHTTP(w, r.WithContext(auth.WithIdentity(r.Context(), id)))
}

// identify verifies the request's bearer token.
func identify(r *http.Request, verifier Verifier) (auth.Identity, error) {
	token, ok := auth.BearerFromHeader(r.Header.Get("Authorization"))
	if !ok || verifier == nil {
		return auth.Identity{}, auth.ErrUnauthenticated
	}

	return verifier.Verify(r.Context(), token)
}

// WithMetadataURL sets the protected-resource metadata address the 401 challenge names. cmd/mcp always sets it;
// without it the challenge is the bare `Bearer`.
func WithMetadataURL(u string) AuthOption { return func(o *authOptions) { o.metadataURL = u } }

// refuse answers 401 with the challenge that points an OAuth client at the protected-resource metadata. A request
// that carried a token (so it was refused, not missing) also gets error="invalid_token".
func refuse(w http.ResponseWriter, r *http.Request, metadataURL string) {
	if metadataURL == "" {
		w.Header().Set("WWW-Authenticate", "Bearer")
		w.WriteHeader(http.StatusUnauthorized)

		return
	}

	challenge := `Bearer resource_metadata="` + metadataURL + `", scope="` + auth.OAuthScope + `"`
	if _, presented := auth.BearerFromHeader(r.Header.Get("Authorization")); presented {
		challenge += `, error="invalid_token"`
	}

	w.Header().Set("WWW-Authenticate", challenge)
	w.WriteHeader(http.StatusUnauthorized)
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
