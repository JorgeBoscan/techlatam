package httpapi

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// The paths CountRequests never counts: the platform's liveness probe, and the public country figures, which the
// site's edge cache fetches on behalf of every visitor and so say nothing about use of the API. The coverage figures
// (v1-67) are the same.
const (
	healthPath    = "/healthz"
	countriesPath = "/v1/public/countries"
	coveragePath  = "/v1/public/coverage"
)

// RequestCounter adds to the daily counters, for a request or a screen view. *usage.Counter implements it.
type RequestCounter interface {
	Add(ctx context.Context, user uuid.UUID, metrics ...string)
}

// statusRecorder remembers the status the handler wrote; a handler that wrote nothing answered 200.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

// CountRequests counts each request on channel ("api" or "mcp") after the handler has answered: the channel total, its
// 4xx or 5xx error key and, for an MCP tool call, the tool's key and the call total, all in one write that carries
// no path, query or account (the account id only lets the write skip an excluded account). OPTIONS, /healthz and
// /v1/public/countries and /v1/public/coverage are not counted. It wraps the sign-in middleware, so a request sign-in
// refuses is counted too, with no account; the account comes from NoteIdentity, which sits just inside sign-in.
// Counting never changes the response.
func CountRequests(c RequestCounter, channel string) MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodOptions || r.URL.Path == healthPath ||
				r.URL.Path == countriesPath || r.URL.Path == coveragePath {
				next.ServeHTTP(w, r)

				return
			}

			ctx, note := usage.WithNote(r.Context())
			rec := &statusRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r.WithContext(ctx))

			// ponytail: one write per request, after the handler; batch in memory per Lambda instance if it shows
			// in latency (research R9).
			c.Add(ctx, note.User(), note.Keys(channel, rec.code())...)
		})
	}
}

// NoteIdentity tells the request counter wrapped around sign-in who signed in. It must sit just inside sign-in.
func NoteIdentity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, ok := auth.FromContext(r.Context()); ok {
			usage.NoteUser(r.Context(), id.UserID)
		}

		next.ServeHTTP(w, r)
	})
}

// WithRequestCounter turns on counting every API request (see Counted).
func WithRequestCounter(c RequestCounter) ServerOption { return func(s *Server) { s.requests = c } }

// Counted wraps the sign-in middleware, which MiddlewaresWithPause always puts last, in the request counter, with
// NoteIdentity just inside it: the pause, admin guard and sign-in refusals are counted, the account is known. Without a
// counter it returns mws unchanged.
func (s *Server) Counted(mws []MiddlewareFunc) []MiddlewareFunc {
	if s.requests == nil || len(mws) == 0 {
		return mws
	}

	n := len(mws) - 1
	out := make([]MiddlewareFunc, 0, len(mws)+2)

	return append(append(out, mws[:n]...), NoteIdentity, mws[n], CountRequests(s.requests, "api"))
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}

	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}

	return s.ResponseWriter.Write(b)
}

func (s *statusRecorder) code() int {
	if s.status == 0 {
		return http.StatusOK
	}

	return s.status
}

// Unwrap lets http.ResponseController reach the real writer (flushing, deadlines).
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// Flush passes a flush through, as the MCP transport's streaming does.
func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack passes a hijack through; a writer that cannot is an error, not a panic.
func (s *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := s.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}

	return nil, nil, errors.New("httpapi: the response writer cannot hijack")
}
