package tracing

import (
	"net/http"
	"strconv"
)

// traceHeaderName is the one request header the middleware reads: the Lambda Web Adapter forwards it.
const traceHeaderName = "X-Amzn-Trace-Id"

// statusWriter remembers the status code. Flush and Unwrap keep streaming and http.ResponseController working.
type statusWriter struct {
	http.ResponseWriter
	status int
}

// Middleware traces each request as one span. It records the method, the matched route pattern (r.Pattern, known
// once the mux has routed) and the status, and nothing else: never the URL, its query string, the path, a body or
// any header other than the trace header. The span is named "http" for the same reason (X-Ray's name rules also
// refuse a pattern's braces).
func Middleware(t Tracer, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := WithTraceHeader(r.Context(), r.Header.Get(traceHeaderName))
		ctx, span := t.Start(ctx, "http", Attr{Key: KeyMethod, Value: r.Method})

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
