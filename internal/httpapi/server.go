package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"
)

// HealthChecker reports whether the service's dependencies (today: the
// database connection) are reachable. cmd/api supplies the real one, built
// from internal/platform/db's connection-level Ping — never a query against
// a table, so this package never becomes falsely order-dependent on a
// migration lane (ARCHITECTURE §3, §20.6). A nil HealthChecker is treated as
// always healthy, which keeps this package testable without a database.
type HealthChecker func(ctx context.Context) error

// Server implements ServerInterface. Every operation except GetHealth
// delegates to the single notImplemented helper (research.md R10): the
// mission that builds a route deletes its one-line call here rather than
// editing a response body.
type Server struct {
	health HealthChecker
}

// Route is one declared (method, path) pair, as registered by the
// generated code — the source T018's route-table test iterates, so it
// cannot drift from api/openapi.yaml the way a hand-maintained list could.
type Route struct {
	Method string
	Path   string
}

// routeRecordingMux wraps http.ServeMux and records every pattern the
// generated HandlerWithOptions registers, in Go 1.22+ "METHOD /path" form.
type routeRecordingMux struct {
	*http.ServeMux
	routes []Route
}

// NewServer builds a Server. Passing a nil HealthChecker is valid and makes
// GetHealth a pure liveness check.
func NewServer(health HealthChecker) *Server {
	return &Server{health: health}
}

// GetHealth is the one operation this mission actually implements
// (FR-015). /healthz is also the only route with empty security
// (ARCHITECTURE §16).
func (s *Server) GetHealth(w http.ResponseWriter, r *http.Request) {
	if s.health != nil {
		if err := s.health(r.Context()); err != nil {
			// /healthz declares only 200 and 503 (ServicePaused) — this is
			// not the §16 kill switch, but 503 is the contract's only
			// non-200 slot for "the service cannot serve traffic right now".
			writeError(w, http.StatusServiceUnavailable, "service_unavailable",
				"A required dependency is unreachable.")
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(GetHealth200JSONResponse{Status: Ok})
}

func (s *Server) AdminListUsers(w http.ResponseWriter, _ *http.Request) { notImplemented(w) }
func (s *Server) ListJobs(w http.ResponseWriter, _ *http.Request, _ ListJobsParams) {
	notImplemented(w)
}
func (s *Server) GetJob(w http.ResponseWriter, _ *http.Request, _ openapi_types.UUID) {
	notImplemented(w)
}
func (s *Server) UpdateJobStatus(w http.ResponseWriter, _ *http.Request, _ openapi_types.UUID) {
	notImplemented(w)
}
func (s *Server) DeleteMe(w http.ResponseWriter, _ *http.Request)         { notImplemented(w) }
func (s *Server) GetMe(w http.ResponseWriter, _ *http.Request)            { notImplemented(w) }
func (s *Server) GetMyExport(w http.ResponseWriter, _ *http.Request)      { notImplemented(w) }
func (s *Server) PauseMe(w http.ResponseWriter, _ *http.Request)          { notImplemented(w) }
func (s *Server) GetMyPreferences(w http.ResponseWriter, _ *http.Request) { notImplemented(w) }
func (s *Server) PutMyPreferences(w http.ResponseWriter, _ *http.Request) { notImplemented(w) }
func (s *Server) GetMyProfile(w http.ResponseWriter, _ *http.Request)     { notImplemented(w) }
func (s *Server) PutMyProfile(w http.ResponseWriter, _ *http.Request)     { notImplemented(w) }
func (s *Server) GetMySettings(w http.ResponseWriter, _ *http.Request)    { notImplemented(w) }
func (s *Server) PatchMySettings(w http.ResponseWriter, _ *http.Request)  { notImplemented(w) }
func (s *Server) ListMyTokens(w http.ResponseWriter, _ *http.Request)     { notImplemented(w) }
func (s *Server) CreateMyToken(w http.ResponseWriter, _ *http.Request)    { notImplemented(w) }
func (s *Server) RevokeMyToken(w http.ResponseWriter, _ *http.Request, _ openapi_types.UUID) {
	notImplemented(w)
}

func (m *routeRecordingMux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.routes = append(m.routes, parseMuxPattern(pattern))
	m.ServeMux.HandleFunc(pattern, handler)
}

func parseMuxPattern(pattern string) Route {
	method, path, found := strings.Cut(pattern, " ")
	if !found {
		return Route{Path: pattern}
	}
	return Route{Method: method, Path: path}
}

// NewHandler builds the http.Handler the generated code serves (an
// http.Handler, not a framework type, is what lets a Lambda adapter wrap it
// later with no translation layer — ARCHITECTURE §3) and returns the exact
// route table it registered, for T018's SC-007 sweep.
//
// middlewares are seams only (C-002): every entry, including
// AuthMiddleware, LimitsMiddleware and KillSwitchMiddleware below, is a
// documented pass-through carrying no behaviour. Runtime authentication and
// admin authorisation are the owning auth mission's job, not this WP's
// (C-002 forbids building authentication here). FR-021 — that the contract
// declares privilege separation before any handler exists — is enforced at
// the contract level, by TestContract_NoAdminOperationListsPersonalToken in
// server_test.go.
//
// ErrorHandlerFunc replaces oapi-codegen's default, which echoes the
// rejected request value into a text/plain body (openapi.gen.go's
// generated default). schemas/error.v1.json requires every non-2xx
// response to use the standard error shape and forbids a request value in
// the message, so a parameter-binding failure goes through writeError
// instead, and the underlying error is dropped rather than formatted in.
func NewHandler(impl ServerInterface, middlewares ...MiddlewareFunc) (http.Handler, []Route) {
	mux := &routeRecordingMux{ServeMux: http.NewServeMux()}
	handler := HandlerWithOptions(impl, StdHTTPServerOptions{
		BaseRouter:  mux,
		Middlewares: middlewares,
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			writeError(w, http.StatusBadRequest, "bad_request", "A request parameter is not valid.")
		},
	})
	return handler, mux.routes
}

// AuthMiddleware is a seam: the Cognito session / personal token
// authentication mission wires real behaviour here (ARCHITECTURE §16).
// Pass-through only — no auth logic (C-002).
func AuthMiddleware(next http.Handler) http.Handler { return next }

// LimitsMiddleware is a seam: the per-user and per-token rate-limit mission
// wires real behaviour here (ARCHITECTURE §16 "Admin exemptions" / limits
// policy). Pass-through only — no rate limiting (C-002).
func LimitsMiddleware(next http.Handler) http.Handler { return next }

// KillSwitchMiddleware is a seam: the kill-switch mission wires the 503
// allowlist behaviour here (ARCHITECTURE §16 "Kill switch"). Pass-through
// only — no 503 switch (C-002).
func KillSwitchMiddleware(next http.Handler) http.Handler { return next }
