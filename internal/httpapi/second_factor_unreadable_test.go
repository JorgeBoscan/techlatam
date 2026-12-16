package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

// brokenFactor is the real service whose state read fails, as when the database drops mid-request.
type brokenFactor struct{ *auth.SecondFactor }

func (brokenFactor) State(context.Context, uuid.UUID, string) (auth.FactorStatus, error) {
	return auth.FactorStatus{}, context.DeadlineExceeded
}

func brokenFactorAPI(t *testing.T) (http.Handler, []Route) {
	t.Helper()

	f := newFactorAPI(t)
	svc := brokenFactor{f.svc}

	return NewHandler(NewServer(queries(f.pool), WithSecondFactor(svc)),
		MiddlewaresWithPause(realAuth(f.pool, auth.Uncapped{}), nil, svc)...)
}

// An unreadable factor state closes the whole admin area (503, fail closed).
func TestAdminRoutes_AnUnreadableFactorStateAnswers503(t *testing.T) {
	h, routes := brokenFactorAPI(t)

	var gated int

	for _, r := range adminRoutes(t, routes) {
		if strings.HasPrefix(r.Path, "/v1/admin/second-factor/") {
			continue
		}

		gated++

		if rec := call(h, r.Method, dummyPathParams(r.Path), "dev-admin"); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s = %d, want 503", r.Method, r.Path, rec.Code)
		}
	}

	if gated == 0 {
		t.Fatal("no gated admin routes found")
	}
}

// ... but it does not take GET /v1/me down: the session is returned without admin_second_factor.
func TestGetMe_AnUnreadableFactorStateLeavesTheFieldOut(t *testing.T) {
	h, _ := brokenFactorAPI(t)

	rec := call(h, http.MethodGet, "/v1/me", "dev-admin")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/me = %d %s, want 200", rec.Code, rec.Body)
	}

	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}

	if _, has := raw["admin_second_factor"]; has || raw["role"] != "admin" {
		t.Fatalf("body %s: want role admin and no admin_second_factor", rec.Body)
	}
}
