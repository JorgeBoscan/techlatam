package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

var tailorRoutes = []Route{
	{http.MethodGet, "/v1/tailor"},
	{http.MethodPost, "/v1/tailor/consent"}, {http.MethodDelete, "/v1/tailor/consent"},
	{http.MethodPost, "/v1/tailor/{job_id}"},
}

// stateOnlyTailor answers GET /v1/tailor and leaves every other operation to the embedded nil interface.
type stateOnlyTailor struct{ TailorService }

func (stateOnlyTailor) GetTailoringState(
	context.Context, GetTailoringStateRequestObject,
) (GetTailoringStateResponseObject, error) {
	return GetTailoringState503JSONResponse{}, nil
}

func serveTailor(t *testing.T, svc TailorService, route Route, m auth.Method) int {
	t.Helper()

	var opts []ServerOption
	if svc != nil {
		opts = append(opts, WithTailor(svc))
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

func TestTailor_NoServiceIs501(t *testing.T) {
	for _, route := range tailorRoutes {
		if got := serveTailor(t, nil, route, auth.MethodSession); got != http.StatusNotImplemented {
			t.Errorf("%s %s: got %d, want 501", route.Method, route.Path, got)
		}
	}
}

// Website session only: a personal token never reaches the service, whatever the route.
func TestTailor_PersonalTokenIsRefusedWithAService(t *testing.T) {
	for _, route := range tailorRoutes {
		if got := serveTailor(t, stateOnlyTailor{}, route, auth.MethodPersonalToken); got != http.StatusForbidden {
			t.Errorf("%s %s: got %d, want 403", route.Method, route.Path, got)
		}
	}
}

func TestTailor_SessionReachesTheService(t *testing.T) {
	if got := serveTailor(
		t,
		stateOnlyTailor{},
		tailorRoutes[0],
		auth.MethodSession,
	); got != http.StatusServiceUnavailable {
		t.Errorf("GET /v1/tailor: got %d, want 503 from the service", got)
	}
}

func TestTailor_RoutesAreInTheContract(t *testing.T) {
	_, routes := NewHandler(NewServer(nil))

	for _, want := range tailorRoutes {
		found := false

		for _, r := range routes {
			found = found || r == want
		}

		if !found {
			t.Errorf("%s %s is not a registered route", want.Method, want.Path)
		}
	}
}
