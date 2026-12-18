package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/ratelimit"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const rateLimit = 3 // the API calls a minute the tests give an ordinary caller: small, so a test stays fast

var rateNow = time.Date(2026, time.June, 15, 10, 20, 30, 0, time.UTC)

type failingStore struct{}

// rateRig is the real router with the real AdminGuard, KillSwitch and Limits over a real Postgres counter, a clock the
// test moves, and a stand-in handler. who is the signed-in caller: a row of users, so the counters can reference it.
type rateRig struct {
	h   http.Handler
	now time.Time
}

func newRateRig(t *testing.T, id auth.Identity, paused func(context.Context) bool) *rateRig {
	t.Helper()

	pool := testPool(t)
	id.UserID = uuid.New()

	if _, err := pool.Exec(context.Background(), `INSERT INTO users (id, email) VALUES ($1, $2)`,
		id.UserID, id.UserID.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}

	r := &rateRig{now: rateNow}
	limiter := ratelimit.New(store.New(pool), func() time.Time { return r.now })
	r.h, _ = rateHandler(id, paused, limits.NewPolicy(10, 200).WithRateLimits(rateLimit, 60, 500), limiter)

	return r
}

func rateHandler(
	id auth.Identity, paused func(context.Context) bool, policy limits.Policy, limiter *ratelimit.Limiter,
) (http.Handler, []Route) {
	stub := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(reached) })
	}

	return NewHandler(
		NewServer(nil),
		stub,
		KillSwitch(paused),
		Limits(policy, limiter),
		AdminGuard(verifiedStates{}),
		identityAuth(id),
	)
}

func (r *rateRig) get(path string) *httptest.ResponseRecorder {
	return call(r.h, http.MethodGet, path, "")
}

func patIdentity(admin bool) auth.Identity {
	return auth.Identity{
		Subject: "dev:user",
		Method:  auth.MethodPersonalToken,
		TokenID: uuid.New(),
		Admin:   admin,
		Status:  auth.StatusActive,
	}
}

// Limit hit, then reset: calls 1..3 pass, call 4 is 429 with Retry-After and the standard error body, and the next
// minute passes again.
func TestLimits_AnOrdinaryUserIsRefusedPastTheLimitAndAllowedAgainNextMinute(t *testing.T) {
	r := newRateRig(t, userSession, never)

	for i := 1; i <= rateLimit; i++ {
		if rec := r.get("/v1/me"); rec.Code != reached {
			t.Fatalf("call %d: status %d, want it served (%d)", i, rec.Code, reached)
		}
	}

	rec := r.get("/v1/me")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("call %d: status %d, want 429", rateLimit+1, rec.Code)
	}

	if e := decodeError(t, rec.Body.Bytes()); e.Error.Code != "rate_limited" {
		t.Errorf("error code %q, want rate_limited", e.Error.Code)
	}

	if secs, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || secs != 30 {
		t.Errorf("Retry-After %q, want 30 (seconds to the end of the clock minute)", rec.Header().Get("Retry-After"))
	}

	r.now = r.now.Add(time.Minute)

	if rec = r.get("/v1/me"); rec.Code != reached {
		t.Errorf("next minute: status %d, want it served (%d)", rec.Code, reached)
	}
}

// Admin exempt: a website session admin is never counted, through limits.Policy.For alone.
func TestLimits_AnAdminSessionIsNotLimited(t *testing.T) {
	r := newRateRig(t, adminSession, never)

	for i := 1; i <= 5*rateLimit; i++ {
		if rec := r.get("/v1/me"); rec.Code != reached {
			t.Fatalf("admin call %d: status %d, want it served (%d)", i, rec.Code, reached)
		}
	}
}

// PAT limited: a personal token is never admin, even when its owner is one: it is limited like anyone else's.
func TestLimits_AnAdminsOwnPersonalTokenIsLimited(t *testing.T) {
	r := newRateRig(t, patIdentity(true), never)

	for i := 1; i <= rateLimit; i++ {
		if rec := r.get("/v1/me"); rec.Code != reached {
			t.Fatalf("call %d: status %d, want it served (%d)", i, rec.Code, reached)
		}
	}

	if rec := r.get("/v1/me"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("an admin's personal token, call %d: status %d, want 429", rateLimit+1, rec.Code)
	}
}

// FR-009: the kill switch still answers an admin 503 with the limits in the chain, and counts nothing for the admin.
func TestLimits_TheKillSwitchStillAnswersAnAdmin(t *testing.T) {
	r := newRateRig(t, adminSession, always)

	for range 2 * rateLimit {
		assertPaused(t, "GET /v1/jobs as an admin", r.get("/v1/jobs"))
	}
}

// A public route has no identity and is not counted: no row is written, however many calls.
func TestLimits_APublicRouteIsNotCounted(t *testing.T) {
	pool := testPool(t)
	limiter := ratelimit.New(store.New(pool), func() time.Time { return rateNow })
	h, _ := NewHandler(NewServer(nil), Limits(limits.NewPolicy(10, 200).WithRateLimits(1, 60, 500), limiter))

	for i := range 5 {
		if rec := call(h, http.MethodGet, "/healthz", ""); rec.Code != http.StatusOK {
			t.Fatalf("health call %d: status %d, want 200", i, rec.Code)
		}
	}

	var rows int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM rate_counters`).
		Scan(&rows); err != nil ||
		rows != 0 {
		t.Errorf("%d counter rows after public calls (err %v), want none", rows, err)
	}
}

// The DELETE /v1/me retry of an account that is already gone has no user to key on: it passes.
func TestLimits_ARetriedAccountDeletionPasses(t *testing.T) {
	pool := testPool(t)
	limiter := ratelimit.New(store.New(pool), func() time.Time { return rateNow })
	h, _ := rateHandler(auth.Identity{Subject: "dev:user", Method: auth.MethodSession, Deleted: true}, never,
		limits.NewPolicy(10, 200).WithRateLimits(1, 60, 500), limiter)

	for i := range 3 {
		if rec := call(h, http.MethodDelete, "/v1/me", ""); rec.Code != reached {
			t.Fatalf("deletion retry %d: status %d, want it served (%d)", i, rec.Code, reached)
		}
	}
}

func (failingStore) TakeRate(context.Context, store.TakeRateParams) (int32, error) {
	return 0, errors.New("the store is down")
}

func (failingStore) TakeRatePair(context.Context, store.TakeRatePairParams) (store.TakeRatePairRow, error) {
	return store.TakeRatePairRow{}, errors.New("the store is down")
}

// NFR-003: a counter store error answers 500 and the call does not reach the handler.
func TestLimits_AStoreErrorFailsClosed(t *testing.T) {
	signedIn := userSession
	signedIn.UserID = uuid.New()
	h, _ := rateHandler(signedIn, never, limits.NewPolicy(10, 200).WithRateLimits(rateLimit, 60, 500),
		ratelimit.New(failingStore{}, func() time.Time { return rateNow }))

	rec := call(h, http.MethodGet, "/v1/me", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d on a store error, want 500", rec.Code)
	}

	if e := decodeError(t, rec.Body.Bytes()); e.Error.Code != "internal" {
		t.Errorf("error code %q, want internal", e.Error.Code)
	}
}

// C-004: every operation that needs a sign-in documents the 429, so the contract says what the middleware does.
func TestContract_EverySecuredOperationDeclaresThe429(t *testing.T) {
	checked := 0

	for _, op := range contractOperations(t, loadOpenAPIDoc(t)) {
		if isEmptySecurityList(op.node) {
			continue
		}

		checked++

		responses, _ := op.node["responses"].(map[string]any)
		if _, ok := responses["429"]; !ok {
			t.Errorf("%s %s needs a sign-in but declares no 429 response", op.method, op.path)
		}
	}

	if checked == 0 {
		t.Fatal("no secured operation found")
	}
}
