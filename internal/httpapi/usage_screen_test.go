package httpapi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

const screenPath = "/v1/usage/screen"

type screenRig struct {
	pool    *pgxpool.Pool
	session http.Handler
	token   http.Handler
}

// writeSpy counts the counter statements that reach the database.
type writeSpy struct {
	*store.Queries
	n atomic.Int32
}

func newScreenRig(t *testing.T) screenRig {
	t.Helper()

	pool := testPool(t)
	if _, err := pool.Exec(context.Background(), "TRUNCATE metrics_daily"); err != nil {
		t.Fatal(err)
	}

	counter := usage.NewCounter(queries(pool),
		func(context.Context) ([]string, error) { return []string{auth.DevAdminEmail}, nil },
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv := func() *Server { return NewServer(queries(pool), WithScreenCounter(counter)) }
	session, _ := NewHandler(srv(), MiddlewaresWithPause(realAuth(pool, auth.Uncapped{}), nil, verifiedStates{})...)
	token, _ := NewHandler(srv(), MiddlewaresWithPause(identityAuth(tokenIdentity), nil, verifiedStates{})...)

	return screenRig{pool: pool, session: session, token: token}
}

func (s screenRig) total(t *testing.T, like string) float64 {
	t.Helper()

	var v float64
	if err := s.pool.QueryRow(context.Background(),
		"SELECT COALESCE(sum(value), 0)::float8 FROM metrics_daily WHERE metric LIKE $1", like).Scan(&v); err != nil {
		t.Fatal(err)
	}

	return v
}

func postScreen(h http.Handler, bearer, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		screenPath,
		bytes.NewBufferString(body),
	)
	req.Header.Set("Content-Type", "application/json")

	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

// A signed-in session counts one view, answers 204 and sets no cookie; the count holds no account.
func TestUsageScreen_CountsASessionView(t *testing.T) {
	s := newScreenRig(t)

	rec := postScreen(s.session, "dev-user", `{"screen":"jobs"}`)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("status %d body %q, want 204 and none", rec.Code, rec.Body)
	}

	if rec.Header().Get("Set-Cookie") != "" {
		t.Errorf("the beacon set a cookie: %q", rec.Header().Get("Set-Cookie"))
	}

	if got := s.total(t, "screen:jobs"); got != 1 {
		t.Errorf("screen:jobs = %v, want 1", got)
	}
}

// v1-40 FR-007: the Privacy center is a counted screen, "privacy".
func TestUsageScreen_CountsThePrivacyCenter(t *testing.T) {
	s := newScreenRig(t)

	rec := postScreen(s.session, "dev-user", `{"screen":"privacy"}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", rec.Code)
	}

	if got := s.total(t, "screen:privacy"); got != 1 {
		t.Errorf("screen:privacy = %v, want 1", got)
	}
}

// Each failure is its own status, and none counts anything.
func TestUsageScreen_RefusalsCountNothing(t *testing.T) {
	s := newScreenRig(t)

	for _, tc := range []struct {
		name, bearer, body string
		h                  http.Handler
		want               int
	}{
		{"no sign-in", "", `{"screen":"jobs"}`, s.session, http.StatusUnauthorized},
		{"personal token", "", `{"screen":"jobs"}`, s.token, http.StatusForbidden},
		{"screen outside the list", "dev-user", `{"screen":"admin"}`, s.session, http.StatusBadRequest},
		{"a metric key as screen", "dev-user", `{"screen":"jobs:evil"}`, s.session, http.StatusBadRequest},
		{"upper case", "dev-user", `{"screen":"JOBS"}`, s.session, http.StatusBadRequest},
		{"empty screen", "dev-user", `{"screen":""}`, s.session, http.StatusBadRequest},
		{"missing screen", "dev-user", `{}`, s.session, http.StatusBadRequest},
		{"extra field", "dev-user", `{"screen":"jobs","user":"x"}`, s.session, http.StatusBadRequest},
		{"not json", "dev-user", `screen=jobs`, s.session, http.StatusBadRequest},
	} {
		if rec := postScreen(tc.h, tc.bearer, tc.body); rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, rec.Code, tc.want)
		}
	}

	if got := s.total(t, "screen:%"); got != 0 {
		t.Errorf("refused requests counted %v views, want 0", got)
	}

	rec := postScreen(s.session, "dev-user", `{"screen":"admin"}`)
	if e := decodeError(t, rec.Body.Bytes()); e.Error.Code != "invalid_screen" {
		t.Errorf("error code %q, want invalid_screen", e.Error.Code)
	}
}

// FULL tier: the dev admin is on the excluded list, answered 204 like anyone and not counted; a normal account in
// the same run is (positive control).
func TestUsageScreen_ExcludedAccountIsNotCounted(t *testing.T) {
	s := newScreenRig(t)

	if rec := postScreen(s.session, "dev-admin", `{"screen":"today"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("excluded account: status %d, want 204", rec.Code)
	}

	if got := s.total(t, "screen:today"); got != 0 {
		t.Errorf("an excluded account's view was counted %v times, want 0", got)
	}

	if rec := postScreen(s.session, "dev-user", `{"screen":"today"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("normal account: status %d", rec.Code)
	}

	if got := s.total(t, "screen:today"); got != 1 {
		t.Errorf("a normal account's view counted %v times, want 1", got)
	}
}

// usage.Screens is the contract's UsageScreen enum, no more and no less.
func TestUsageScreens_MatchTheContract(t *testing.T) {
	generated := []UsageScreen{
		UsageScreenToday, UsageScreenJobs, UsageScreenJob, UsageScreenApplications, UsageScreenAddJob,
		UsageScreenAiRun, UsageScreenConnect, UsageScreenProfile, UsageScreenSettings, UsageScreenOnboarding,
		UsageScreenOauthConsent, UsageScreenPrivacy,
	}

	if len(generated) != len(usage.Screens) {
		t.Fatalf("contract has %d screens, usage.Screens %d", len(generated), len(usage.Screens))
	}

	for _, g := range generated {
		if !g.Valid() || !usage.ValidScreen(string(g)) {
			t.Errorf("contract screen %q is not in usage.Screens", g)
		}
	}
}

func (w *writeSpy) IncrementCounters(ctx context.Context, arg store.IncrementCountersParams) error {
	w.n.Add(1)

	return w.Queries.IncrementCounters(ctx, arg)
}

// v1-76: with the request counter around it, a screen view is one counter statement, not two, and the day's totals
// are the same as before: the screen's count, the API request count, and nothing for an excluded account.
func TestUsageScreen_OneStatementAndTheSameTotals(t *testing.T) {
	s := newScreenRig(t)
	spy := &writeSpy{Queries: queries(s.pool)}
	counter := usage.NewCounter(spy,
		func(context.Context) ([]string, error) { return []string{auth.DevAdminEmail}, nil },
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv := NewServer(queries(s.pool), WithScreenCounter(counter), WithRequestCounter(counter))
	h, _ := NewHandler(
		srv,
		srv.Counted(MiddlewaresWithPause(realAuth(s.pool, auth.Uncapped{}), nil, verifiedStates{}))...)

	if rec := postScreen(h, "dev-user", `{"screen":"jobs"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", rec.Code)
	}

	if got := spy.n.Load(); got != 1 {
		t.Errorf("one screen view made %d counter statements, want 1", got)
	}

	for metric, want := range map[string]float64{"screen:jobs": 1, "req:api": 1} {
		if got := s.total(t, metric); got != want {
			t.Errorf("%s = %v, want %v", metric, got, want)
		}
	}

	if rec := postScreen(h, "dev-admin", `{"screen":"today"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("admin status %d, want 204", rec.Code)
	}

	if got := s.total(t, "screen:today"); got != 0 {
		t.Errorf("an excluded account's view was counted: screen:today = %v", got)
	}
}
