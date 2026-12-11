package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

var aiRunRoutes = []Route{
	{http.MethodGet, "/v1/ai-run"}, {http.MethodPost, "/v1/ai-run"},
	{http.MethodPost, "/v1/ai-run/consent"}, {http.MethodDelete, "/v1/ai-run/consent"},
	{http.MethodPost, "/v1/ai-run/cv"},
	{http.MethodGet, "/v1/ai-run/{id}"}, {http.MethodPut, "/v1/ai-run/{id}/vote"},
	{http.MethodGet, "/v1/ai-run/{id}/review"}, {http.MethodPut, "/v1/ai-run/{id}/review"},
	{http.MethodPost, "/v1/ai-run/{id}/review/dismiss"},
}

// stateOnlyAIRun answers GET /v1/ai-run and leaves every other operation to the embedded nil interface.
type stateOnlyAIRun struct{ AIRunService }

func (stateOnlyAIRun) GetAIRunState(context.Context, GetAIRunStateRequestObject) (GetAIRunStateResponseObject, error) {
	return GetAIRunState503JSONResponse{}, nil
}

func serveAIRun(t *testing.T, svc AIRunService, route Route, m auth.Method) int {
	t.Helper()

	var opts []ServerOption
	if svc != nil {
		opts = append(opts, WithAIRun(svc))
	}

	handler, _ := NewHandler(NewServer(nil, opts...), func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := auth.Identity{UserID: uuid.New(), Method: m}
			next.ServeHTTP(w, r.WithContext(auth.WithIdentity(r.Context(), id)))
		})
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, newTestRequest(route.Method, dummyPathParams(route.Path)))

	return rec.Code
}

func TestAIRun_NoServiceIs501(t *testing.T) {
	for _, route := range aiRunRoutes {
		if got := serveAIRun(t, nil, route, auth.MethodSession); got != http.StatusNotImplemented {
			t.Errorf("%s %s: got %d, want 501", route.Method, route.Path, got)
		}
	}
}

func TestAIRun_PersonalTokenIsRefusedWithAService(t *testing.T) {
	for _, route := range aiRunRoutes {
		if got := serveAIRun(t, stateOnlyAIRun{}, route, auth.MethodPersonalToken); got != http.StatusForbidden {
			t.Errorf("%s %s: got %d, want 403", route.Method, route.Path, got)
		}
	}
}

func TestAIRun_SessionReachesTheService(t *testing.T) {
	got := serveAIRun(t, stateOnlyAIRun{}, aiRunRoutes[0], auth.MethodSession)
	if got != http.StatusServiceUnavailable {
		t.Errorf("GET /v1/ai-run: got %d, want 503 from the service", got)
	}
}
