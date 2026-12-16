package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// verified is the state of a guard test that is not about the factor.
var verified = stateStub{st: FactorVerified}

// stateStub is a FactorStates that answers one fixed state, or an error.
type stateStub struct {
	st    FactorState
	until time.Time
	err   error
	calls *int
	got   *Identity
}

func (s stateStub) State(_ context.Context, userID uuid.UUID, sessionID string) (FactorStatus, error) {
	if s.calls != nil {
		*s.calls++
	}

	if s.got != nil {
		*s.got = Identity{UserID: userID, SessionID: sessionID}
	}

	return FactorStatus{State: s.st, LockedUntil: s.until}, s.err
}

func serveAt(
	t *testing.T,
	ctx context.Context,
	states FactorStates,
	pattern string,
) (*httptest.ResponseRecorder, bool) {
	t.Helper()

	reached := false
	h := NewAdminGuard(states)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true

		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/admin/x", nil)
	req.Pattern = pattern

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec, reached
}

func serve(t *testing.T, ctx context.Context) (*httptest.ResponseRecorder, bool) {
	t.Helper()

	return serveAt(t, ctx, verified, "GET /v1/admin/x")
}

func TestAdminGuard_Roles(t *testing.T) {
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

// Admin tier (FULL): FR-001, FR-002. The guard asks the second factor for every admin route but three, and a request
// passes only in the verified state.
func TestAdminGuard_SecondFactor(t *testing.T) {
	admin := WithIdentity(context.Background(), Identity{
		UserID: uuid.New(), SessionID: "s-1", Method: MethodSession, Admin: true, Status: StatusActive,
	})
	boom := errors.New("database unreachable")

	tests := []struct {
		name   string
		states stateStub
		status int
		code   string
	}{
		{"no factor", stateStub{st: FactorNone}, 403, "second_factor_enrolment_required"},
		{"pending enrolment", stateStub{st: FactorPending}, 403, "second_factor_enrolment_required"},
		{"enrolled, session not verified", stateStub{st: FactorRequired}, 403, "second_factor_required"},
		{"locked", stateStub{st: FactorLocked, until: time.Now().Add(time.Minute)}, 403, "second_factor_required"},
		{"an unknown state is closed", stateStub{st: "surprise"}, 403, "second_factor_required"},
		{"state unreadable", stateStub{err: boom}, 503, "auth_unavailable"},
		{
			"an error beside a verified answer is still a refusal",
			stateStub{st: FactorVerified, err: boom},
			503,
			"auth_unavailable",
		},
		{"verified", stateStub{st: FactorVerified}, 204, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec, reached := serveAt(t, admin, tc.states, "GET /v1/admin/metrics")
			if rec.Code != tc.status || reached != (tc.status == 204) {
				t.Fatalf("status %d reached %v; want %d", rec.Code, reached, tc.status)
			}

			if tc.status == 204 {
				return
			}

			var body struct{ Error struct{ Code string } }
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Code != tc.code {
				t.Fatalf("body %q, want code %s", rec.Body.String(), tc.code)
			}

			if tc.status == 503 && rec.Header().Get("Retry-After") == "" {
				t.Fatal("503 without Retry-After")
			}
		})
	}
}

// Admin tier (FULL): no state reader at all is a refusal, not a pass.
func TestAdminGuard_NoStateReaderRefuses(t *testing.T) {
	admin := WithIdentity(context.Background(), Identity{Method: MethodSession, Admin: true, Status: StatusActive})

	rec, reached := serveAt(t, admin, nil, "GET /v1/admin/metrics")
	if reached || rec.Code != 503 {
		t.Fatalf("status %d reached %v; want a 503 and no handler", rec.Code, reached)
	}
}

// Admin tier (FULL): the guard asks once per request and passes the caller's own user and session id.
func TestAdminGuard_AsksOnceWithTheCallersSession(t *testing.T) {
	uid := uuid.New()
	admin := WithIdentity(context.Background(), Identity{
		UserID: uid, SessionID: "s-42", Method: MethodSession, Admin: true, Status: StatusActive,
	})

	var calls int

	var got Identity

	if _, reached := serveAt(
		t,
		admin,
		stateStub{st: FactorVerified, calls: &calls, got: &got},
		"GET /v1/admin/x",
	); !reached {
		t.Fatal("not reached")
	}

	if calls != 1 || got.UserID != uid || got.SessionID != "s-42" {
		t.Fatalf("state read %d times for %v/%q, want once for %v/s-42", calls, got.UserID, got.SessionID, uid)
	}
}

// Admin tier (FULL): exactly three routes skip the factor check, and each still needs an admin session.
func TestAdminGuard_ThreeRoutesSkipTheFactorButNotTheSession(t *testing.T) {
	bg := context.Background()
	admin := WithIdentity(bg, Identity{Method: MethodSession, Admin: true, Status: StatusActive})
	user := WithIdentity(bg, Identity{Method: MethodSession, Status: StatusActive})
	token := WithIdentity(bg, Identity{Method: MethodPersonalToken, Admin: true, Status: StatusActive})
	none := stateStub{st: FactorNone}

	for _, route := range []string{
		"POST /v1/admin/second-factor/enrol", "POST /v1/admin/second-factor/confirm",
		"POST /v1/admin/second-factor/verify",
	} {
		if rec, reached := serveAt(t, admin, none, route); !reached || rec.Code != 204 {
			t.Errorf("%s as an unenrolled admin: %d reached %v, want it served", route, rec.Code, reached)
		}

		// An identity built by hand, past WithIdentity's clearing, is still refused for what its method is.
		forced := context.WithValue(
			bg,
			ctxKey{},
			Identity{Method: MethodPersonalToken, Admin: true, Status: StatusActive},
		)
		oauthForced := context.WithValue(bg, ctxKey{}, Identity{Admin: true, OAuth: true, Status: StatusActive})

		for name, ctx := range map[string]context.Context{
			"user": user, "personal token": token, "no identity": bg,
			"personal token forced by struct literal": forced, "OAuth connection forced by struct literal": oauthForced,
		} {
			if rec, reached := serveAt(t, ctx, none, route); reached || rec.Code < 400 {
				t.Errorf("%s as %s: %d reached %v, want a refusal", route, name, rec.Code, reached)
			}
		}
	}

	// Look-alikes are guarded like any other admin route.
	for _, route := range []string{
		"GET /v1/admin/second-factor/verify", "POST /v1/admin/second-factor/other", "POST /v1/admin/second-factor/",
		"POST /v1/admin/second-factor/enrol/x", "POST /v1/admin/metrics",
	} {
		if rec, reached := serveAt(t, admin, none, route); reached || rec.Code != 403 {
			t.Errorf("%s: %d reached %v, want 403 before the handler", route, rec.Code, reached)
		}
	}
}
