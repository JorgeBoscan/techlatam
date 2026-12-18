package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

// refuseAll stands in for auth.Middleware with no token: every request it sees gets 401.
func refuseAll(http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
}

func preflight(h http.Handler, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodOptions, path, nil)
	req.Header.Set("Origin", "https://site.example.test")
	req.Header.Set("Access-Control-Request-Method", http.MethodGet)
	req.Header.Set("Access-Control-Request-Headers", "authorization")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// The browser sends a CORS preflight with no token. API Gateway's ANY route forwards it here, and its
// cors_configuration adds the CORS headers to whatever we answer, so every /v1 path answers 204 with no body,
// before authentication and routing. Without this, GET /v1/me from the site fails (405 from the router).
func TestAPIHandler_AnswersPreflightBeforeAuth(t *testing.T) {
	h := apiHandler(nil, httpapi.MiddlewareFunc(refuseAll), nil, httpapi.NoLimits)
	for _, path := range []string{"/v1/me", adminPath, "/v1/no-such-route"} {
		rec := preflight(h, path)
		if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
			t.Errorf("OPTIONS %s = %d %q, want 204 with no body", path, rec.Code, rec.Body.String())
		}
	}
}

// Only preflight is short-circuited: a real request still goes through authentication.
func TestAPIHandler_NonPreflightStillAuthenticates(t *testing.T) {
	h := apiHandler(nil, httpapi.MiddlewareFunc(refuseAll), nil, httpapi.NoLimits)
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		if got := serveOnce(h, method, "/v1/me").Code; got != http.StatusUnauthorized {
			t.Errorf("%s /v1/me with no token = %d, want 401", method, got)
		}
	}
}
