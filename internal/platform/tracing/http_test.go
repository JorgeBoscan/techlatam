package tracing_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
	"github.com/JorgeBoscan/techlatam/internal/platform/tracing/tracingtest"
)

func TestMiddleware_RecordsMethodRouteStatusOnly(t *testing.T) {
	var seenHeader string

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/things/{id}", func(w http.ResponseWriter, r *http.Request) {
		seenHeader = tracing.TraceHeader(r.Context())

		w.WriteHeader(http.StatusCreated)
	})

	rec := &tracingtest.Recorder{}
	req := httptest.NewRequestWithContext(
		context.Background(), http.MethodPost, "/v1/things/abc?q=QSMARK", strings.NewReader("BODYMARK"))
	req.Header.Set("Authorization", "Bearer HEADERMARK")
	req.Header.Set("X-Amzn-Trace-Id", "Root=1-5759e988-bd862e3fe1be46a994272793;Parent=53995c3f42cd8ad8;Sampled=1")

	res := httptest.NewRecorder()
	tracing.Middleware(rec, mux).ServeHTTP(res, req)

	spans := rec.Spans()
	if len(spans) != 1 || !spans[0].Ended {
		t.Fatalf("spans = %+v, want one ended span", spans)
	}

	s := spans[0]
	want := map[tracing.Key]string{
		tracing.KeyMethod: "POST", tracing.KeyRoute: "POST /v1/things/{id}", tracing.KeyStatus: "201",
	}

	if len(s.Attrs) != len(want) {
		t.Errorf("attrs = %v, want exactly %v", s.Attrs, want)
	}

	for k, v := range want {
		if s.Attrs[k] != v {
			t.Errorf("attr %s = %q, want %q", k, s.Attrs[k], v)
		}
	}

	for _, v := range append([]string{s.Name}, attrValues(s)...) {
		for _, secret := range []string{"QSMARK", "BODYMARK", "HEADERMARK", "abc"} {
			if strings.Contains(v, secret) {
				t.Errorf("span carries %q in %q", secret, v)
			}
		}
	}

	if !strings.Contains(seenHeader, "Parent=53995c3f42cd8ad8") {
		t.Errorf("the handler did not get the trace header in its context: %q", seenHeader)
	}
}

func attrValues(s *tracingtest.Span) []string {
	out := make([]string, 0, len(s.Attrs))
	for _, v := range s.Attrs {
		out = append(out, v)
	}

	return out
}

func TestMiddleware_DefaultStatusIs200(t *testing.T) {
	rec := &tracingtest.Recorder{}
	h := tracing.Middleware(rec, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	if got := rec.Spans()[0].Attrs[tracing.KeyStatus]; got != "200" {
		t.Errorf("status = %q, want 200", got)
	}
}
