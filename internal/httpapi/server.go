package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

// adminPrefix is the path every admin route lives under (ARCHITECTURE §16).
const adminPrefix = "/v1/admin/"

// Server implements ServerInterface. Every operation except GetHealth and
// GetMe delegates to the single notImplemented helper (research.md R10): the
// mission that builds a route deletes its one-line call here rather than
// editing a response body.
type Server struct {
	me      MeStore
	refresh SettingsRefresher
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

// NewServer builds a Server. me answers GET /v1/me; *store.Queries fits.
// Options add what the other routes need (WithSettingsRefresh).
func NewServer(me MeStore, opts ...ServerOption) *Server {
	s := &Server{me: me}
	for _, o := range opts {
		o(s)
	}

	return s
}

// GetHealth is the one operation this mission actually implements
// (FR-015). /healthz is also the only route with empty security
// (ARCHITECTURE §16). It says only that the app is running and takes no
// dependency: it never calls the database, so a database outage cannot make
// the platform restart a healthy API.
func (s *Server) GetHealth(w http.ResponseWriter, _ *http.Request) {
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
// route table it registered, for the route sweeps.
//
// middlewares run last-to-first: the last in the list is outermost and sees
// the request first. Middlewares gives the required order.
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

// Middlewares lists the middlewares in NewHandler's order, so the request
// runs authn -> AdminGuard -> limits -> kill switch -> handler. authn is
// auth.Middleware(...) in production.
func Middlewares(authn MiddlewareFunc) []MiddlewareFunc {
	return []MiddlewareFunc{KillSwitchMiddleware, LimitsMiddleware, AdminGuard, authn}
}

// AdminGuard puts auth.RequireAdmin in front of every /v1/admin/* route and
// nothing else. It is the only place the guard is mounted, and it must run
// after authentication: it reads the Identity the auth middleware set.
func AdminGuard(next http.Handler) http.Handler {
	guarded := auth.RequireAdmin(next)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(parseMuxPattern(r.Pattern).Path, adminPrefix) {
			guarded.ServeHTTP(w, r)

			return
		}

		next.ServeHTTP(w, r)
	})
}

// PublicRoutes lists the patterns that need no sign-in: the operations whose
// contract security is []. A test keeps it equal to api/openapi.yaml.
func PublicRoutes() map[string]bool {
	return map[string]bool{"GET /healthz": true}
}

// LimitsMiddleware is a seam: the per-user and per-token rate-limit mission
// wires real behaviour here (ARCHITECTURE §16 "Admin exemptions" / limits
// policy). Pass-through only — no rate limiting (C-002).
func LimitsMiddleware(next http.Handler) http.Handler { return next }

// KillSwitchMiddleware is a seam: the kill-switch mission wires the 503
// allowlist behaviour here (ARCHITECTURE §16 "Kill switch"). Pass-through
// only — no 503 switch (C-002).
func KillSwitchMiddleware(next http.Handler) http.Handler { return next }
