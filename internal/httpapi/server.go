package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/JorgeBoscan/techlatam"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/oauth"
)

// adminPrefix is the path every admin route lives under (ARCHITECTURE §16).
const adminPrefix = "/v1/admin/"

// Server implements ServerInterface. Every operation that is not built
// delegates to the single notImplemented helper (research.md R10): the
// mission that builds a route deletes its one-line call here rather than
// editing a response body.
type Server struct {
	me        MeStore
	refresh   SettingsRefresher
	rgate     refreshGate // the refresh route's cooldown lookup, clock and write deadline (WithSettingsRefresh)
	profiles  ProfileService
	jobs      JobsService
	tokens    TokenService
	account   AccountService
	addedJobs AddedJobsService
	kit       KitService
	reports   ReportsService
	aiRun     ServerInterface // the /v1/ai-run* routes behind WithAIRun; nil answers 501
	tailor    ServerInterface // the /v1/tailor* routes behind WithTailor; nil answers 501
	cvWrite   time.Duration   // the CV and tailoring routes' write deadline (WithAPITimeout); zero keeps the server's
	rulesURL  string
	metrics   AdminMetricsService
	usage     AdminUsageService
	cvstats   CVStatisticsService
	screens   RequestCounter
	requests  RequestCounter
	sources   AdminSourcesService
	companies AdminCompaniesService
	oauth     *oauth.Service
	users     *adminUsers
	reviews   AdminReviewsService
	grants    AIGrantService
	factor    SecondFactorService
	resumer   ServiceResumer
	countries *publicDocument // GET /v1/public/countries behind WithCountries; nil answers 501
	coverage  *publicDocument // GET /v1/public/coverage behind WithCoverage; nil answers 501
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

// WithProfiles sets the service behind the profile and preferences routes (*profile.Service).
func WithProfiles(p ProfileService) ServerOption { return func(s *Server) { s.profiles = p } }

// WithJobs sets the service behind the job routes (*jobs.Service).
func WithJobs(j JobsService) ServerOption { return func(s *Server) { s.jobs = j } }

// WithTokens sets the service behind the personal access token routes (*auth.Tokens).
func WithTokens(t TokenService) ServerOption { return func(s *Server) { s.tokens = t } }

// WithAccount sets the service behind DELETE /v1/me and GET /v1/me/export (*account.Service).
func WithAccount(a AccountService) ServerOption { return func(s *Server) { s.account = a } }

// NewServer builds a Server. me answers GET /v1/me; *store.Queries fits.
// Options add what the other routes need (WithProfiles, WithJobs, WithTokens, WithAccount, WithSettingsRefresh).
func NewServer(me MeStore, opts ...ServerOption) *Server {
	s := &Server{me: me}
	for _, o := range opts {
		o(s)
	}

	// An admin's OAuth approval records whether their website session passed the second factor; the two options may
	// come in either order, so they meet here.
	if s.oauth != nil && s.factor != nil {
		s.oauth.WithSecondFactor(s.factor)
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
	_ = json.NewEncoder(w).
		Encode(GetHealth200JSONResponse{Status: Ok, Version: techlatam.Version, Commit: techlatam.Commit})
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
	return rejectInvalidUTF8Query(handler), mux.routes
}

// rejectInvalidUTF8Query answers 400 before any route runs when a query key or value is not valid UTF-8: Postgres
// refuses such text, so it would otherwise surface as a 500. It sits where parameter binding does, before
// authentication, and answers like a binding failure.
func rejectInvalidUTF8Query(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !validUTF8(r.URL.Query()) {
			writeError(w, http.StatusBadRequest, "bad_request", "A request parameter is not valid.")

			return
		}

		next.ServeHTTP(w, r)
	})
}

// validUTF8 reports whether every key and value is valid UTF-8.
func validUTF8(values url.Values) bool {
	for k, vs := range values {
		if !utf8.ValidString(k) {
			return false
		}

		for _, v := range vs {
			if !utf8.ValidString(v) {
				return false
			}
		}
	}

	return true
}

// MiddlewaresWithPause is MiddlewaresWithLimits with no rate limit (NoLimits): for the tests that are not about the
// limit. Production wires Limits through MiddlewaresWithLimits.
func MiddlewaresWithPause(
	authn MiddlewareFunc, paused func(context.Context) bool, states auth.FactorStates,
) []MiddlewareFunc {
	return MiddlewaresWithLimits(authn, paused, states, NoLimits)
}

// MiddlewaresWithLimits lists the middlewares in NewHandler's order, so the request runs
// authn -> AdminGuard -> limits -> kill switch -> handler. authn is auth.Middleware(...) in production, limit is
// Limits(...) there (a nil limit fails when the handler is built, never lets requests through unlimited). While paused
// reports true, every route outside the allowlist answers 503 (KillSwitch). A nil paused is never paused: only tests
// pass nil, production always wires the pause. states is the admin second factor the guard asks (AdminGuard).
func MiddlewaresWithLimits(
	authn MiddlewareFunc, paused func(context.Context) bool, states auth.FactorStates, limit MiddlewareFunc,
) []MiddlewareFunc {
	return []MiddlewareFunc{KillSwitch(paused), limit, AdminGuard(states), authn}
}

// AdminGuard puts auth.NewAdminGuard in front of every /v1/admin/* route and nothing else. It is the only place the
// guard is mounted, and it must run after authentication: it reads the Identity the auth middleware set.
func AdminGuard(states auth.FactorStates) MiddlewareFunc {
	guard := auth.NewAdminGuard(states)

	return func(next http.Handler) http.Handler {
		guarded := guard(next)

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(parseMuxPattern(r.Pattern).Path, adminPrefix) {
				guarded.ServeHTTP(w, r)

				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// PublicRoutes lists the patterns that need no sign-in: the operations whose
// contract security is []. A test keeps it equal to api/openapi.yaml.
func PublicRoutes() map[string]bool {
	return map[string]bool{
		"GET /healthz": true,
		// The country page figures (F19): aggregates only, the same for everyone.
		"GET /v1/public/countries": true,
		// The coverage page figures (F9, v1-67): the same kind of answer.
		"GET /v1/public/coverage": true,
		// OAuth for MCP clients: the client has no website session, so these carry their own checks.
		"GET /.well-known/oauth-authorization-server": true,
		"POST /v1/oauth/register":                     true,
		"GET /v1/oauth/authorize":                     true,
		"POST /v1/oauth/token":                        true,
		"POST /v1/oauth/revoke":                       true,
	}
}

// NoLimits is the middleware that limits nothing, for tests that are not about the rate limit. Production never uses
// it: cmd/api passes Limits.
func NoLimits(next http.Handler) http.Handler { return next }

// FactorStates is the second factor the guard asks, or nil when none is configured (the guard then refuses every
// admin route: a server without a second factor serves no admin feature).
func (s *Server) FactorStates() auth.FactorStates {
	if s.factor == nil {
		return nil
	}

	return s.factor
}
