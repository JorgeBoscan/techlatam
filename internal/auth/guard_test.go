package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

func serve(t *testing.T, ctx context.Context) (*httptest.ResponseRecorder, bool) {
	t.Helper()

	reached := false
	h := RequireAdmin(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true

		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/admin/x", nil))

	return rec, reached
}

func TestRequireAdmin(t *testing.T) {
	bg := context.Background()
	tests := []struct {
		name     string
		ctx      context.Context
		status   int
		code     string
		wantNext bool
	}{
		{"no identity", bg, 401, "unauthorized", false},
		{
			"user session",
			WithIdentity(bg, Identity{Method: MethodSession, Status: StatusActive}),
			403,
			"forbidden",
			false,
		},
		{
			"personal token via WithIdentity",
			WithIdentity(bg, Identity{Method: MethodPersonalToken, Admin: true, Status: StatusActive}),
			403, "forbidden", false,
		},
		{
			"personal token admin forced by struct literal",
			context.WithValue(bg, ctxKey{}, Identity{Method: MethodPersonalToken, Admin: true, Status: StatusActive}),
			403, "forbidden", false,
		},
		{
			"zero method admin forced by struct literal",
			context.WithValue(bg, ctxKey{}, Identity{Admin: true, Status: StatusActive}),
			403, "forbidden", false,
		},
		{
			"waitlisted admin",
			WithIdentity(bg, Identity{Method: MethodSession, Admin: true, Status: StatusWaitlist}),
			403, "waitlisted", false,
		},
		{
			"admin session",
			WithIdentity(bg, Identity{Method: MethodSession, Admin: true, Status: StatusActive}),
			204, "", true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec, reached := serve(t, tc.ctx)
			if rec.Code != tc.status || reached != tc.wantNext {
				t.Fatalf("status %d reached %v; want %d %v", rec.Code, reached, tc.status, tc.wantNext)
			}

			if tc.status == 204 {
				return
			}

			var body struct{ Error struct{ Code string } }
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Code != tc.code {
				t.Fatalf("body %q, code want %q", rec.Body.String(), tc.code)
			}

			if got := rec.Header().Get("WWW-Authenticate"); (got == "Bearer") != (tc.status == 401) {
				t.Fatalf("WWW-Authenticate = %q on %d", got, tc.status)
			}
		})
	}
}

func TestErrorBodiesMatchSchema(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	bg := context.Background()
	for _, ctx := range []context.Context{
		bg,
		WithIdentity(bg, Identity{Method: MethodSession, Status: StatusActive}),
		WithIdentity(bg, Identity{Method: MethodSession, Admin: true, Status: StatusWaitlist}),
	} {
		rec, _ := serve(t, ctx)

		var payload any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}

		if err := v.Validate("error.v1", payload); err != nil {
			t.Fatalf("status %d: %v", rec.Code, err)
		}

		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Fatalf("Content-Type = %q", ct)
		}
	}
}
