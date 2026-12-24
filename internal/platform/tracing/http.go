package tracing

import (
	"net/http"
	"strconv"
)

// healthPath is the platform's liveness probe, never traced (as in the request counter).
const healthPath = "/healthz"

// statusWriter remembers the status code. Flush and Unwrap keep streaming and http.ResponseController working.
type statusWriter struct {
	http.ResponseWriter
	status int
}

// Middleware traces each request as one root span, if the budget grants a trace (the one place a request opens a
// root: every other span is its child). It records the method, the matched route pattern (r.Pattern, known once the
// mux has routed) and the status, and nothing else: never the URL, its query string, the path, a body or any header,
// the trace header included (it is ignored). The span is named "http" for the same reason (X-Ray's name rules also
// refuse a pattern's braces). OPTIONS requests and /healthz open no root and never ask the budget.
func Middleware(t Tracer, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The platform's liveness probe and a preflight are never traced, so they never ask the budget.
		if r.Method == http.MethodOptions || r.URL.Path == healthPath {
			next.ServeHTTP(w, r)

			return
		}

		ctx, span := t.StartRoot(r.Context(), "http", Attr{Key: KeyMethod, Value: r.Method})

		// The mux sets Pattern on the request it is given, so keep that very request.
		routed := r.WithContext(ctx)
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(sw, routed)

		span.SetAttr(Attr{Key: KeyRoute, Value: routed.Pattern}, Attr{Key: KeyStatus, Value: strconv.Itoa(sw.status)})
		span.End(nil)
	})
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
