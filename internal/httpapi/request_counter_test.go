package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

type counted struct {
	user    uuid.UUID
	metrics []string
}

type fakeCounter struct{ calls []counted }

// failingCounter is a counter whose store is down: it logs and returns, like usage.Counter.
type failingCounter struct{}

func (f *fakeCounter) Add(_ context.Context, user uuid.UUID, metrics ...string) {
	f.calls = append(f.calls, counted{user, metrics})
}

func serveCounted(
	c RequestCounter, method, path string, h http.HandlerFunc, id *auth.Identity,
) *httptest.ResponseRecorder {
	inner := NoteIdentity(h)
	if id != nil {
		inner = identityAuth(*id)(inner)
	}

	rec := httptest.NewRecorder()
	CountRequests(
		c,
		"api",
	)(
		inner,
	).ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), method, path, nil))

	return rec
}

// A 200, a 404 and a 500 count under the keys of their class, in one write each; the key holds no path.
func TestCountRequests_KeysByStatusClass(t *testing.T) {
	for _, tc := range []struct {
		name string
		h    http.HandlerFunc
		want []string
	}{
		{"implicit 200", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) },
			[]string{"req:api"}},
		{"204", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) },
			[]string{"req:api"}},
		{"404", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
			[]string{"req:api", "req:api:4xx"}},
		{"500", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
			[]string{"req:api", "req:api:5xx"}},
		{"handler wrote nothing", func(http.ResponseWriter, *http.Request) {}, []string{"req:api"}},
	} {
		c := &fakeCounter{}
		serveCounted(c, http.MethodGet, "/v1/jobs/some-id?q=secret", tc.h, nil)

		if len(c.calls) != 1 || !slices.Equal(c.calls[0].metrics, tc.want) {
			t.Errorf("%s: counted %+v, want one write of %v", tc.name, c.calls, tc.want)
		}
	}
}

// OPTIONS and the liveness probe are not counted; a request with no identity is counted with no account, and one with
// an identity carries it only so the write can skip an excluded account.
func TestCountRequests_SkipsPreflightAndHealth(t *testing.T) {
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	c := &fakeCounter{}

	serveCounted(c, http.MethodOptions, "/v1/jobs", ok, nil)
	serveCounted(c, http.MethodGet, "/healthz", ok, nil)

	if len(c.calls) != 0 {
		t.Fatalf("counted %+v, want nothing", c.calls)
	}

	serveCounted(c, http.MethodGet, "/v1/jobs", ok, nil)

	id := auth.Identity{UserID: uuid.New(), Method: auth.MethodSession, Status: auth.StatusActive}
	serveCounted(c, http.MethodGet, "/v1/jobs", ok, &id)

	if len(c.calls) != 2 || c.calls[0].user != uuid.Nil || c.calls[1].user != id.UserID {
		t.Errorf("calls = %+v, want one with no account and one with the caller", c.calls)
	}
}

// NFR-002: a counter that fails leaves the response exactly as the handler wrote it.
func TestCountRequests_ACounterFailureNeverChangesTheResponse(t *testing.T) {
	h := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Test", "1")
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("short and stout"))
	}

	plain := httptest.NewRecorder()
	http.HandlerFunc(h).
		ServeHTTP(plain, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", nil))

	rec := serveCounted(failingCounter{}, http.MethodGet, "/x", h, nil)

	if rec.Code != plain.Code || rec.Body.String() != plain.Body.String() || rec.Header().Get("X-Test") != "1" {
		t.Errorf("response %d %q differs from the uncounted %d %q", rec.Code, rec.Body, plain.Code, plain.Body)
	}
}

func (failingCounter) Add(context.Context, uuid.UUID, ...string) {}

// Through the real server: the counter wraps the sign-in middleware, so a signed-in request is counted with its
// account, the 403 an admin guard answers is counted too, and a request sign-in refuses (an invalid bearer) is counted
// as a 4xx with no account.
func TestServerCounted_CountsInsideSignIn(t *testing.T) {
	s := newScreenRig(t)

	counter := &fakeCounter{}
	srv := NewServer(queries(s.pool), WithRequestCounter(counter))
	h, _ := NewHandler(
		srv,
		srv.Counted(MiddlewaresWithPause(realAuth(s.pool, auth.Uncapped{}), nil, verifiedStates{}))...)

	call(h, http.MethodGet, "/v1/me", "dev-user")
	call(h, http.MethodGet, "/v1/admin/metrics", "dev-user") // refused by the guard, still a request

	call(h, http.MethodGet, "/v1/me", "not-a-token") // refused by sign-in

	if len(counter.calls) != 3 {
		t.Fatalf("counted %d requests, want 3", len(counter.calls))
	}

	if last := counter.calls[2]; last.user != uuid.Nil ||
		!slices.Equal(last.metrics, []string{"req:api", "req:api:4xx"}) {
		t.Errorf("a refused sign-in was counted as %+v, want a 4xx with no account", last)
	}

	if counter.calls[0].user == uuid.Nil ||
		!slices.Equal(counter.calls[1].metrics, []string{"req:api", "req:api:4xx"}) {
		t.Errorf("calls = %+v, want the account and a 4xx for the refusal", counter.calls)
	}

	// Without a counter the chain is unchanged.
	plain := NewServer(queries(s.pool))
	if mws := MiddlewaresWithPause(
		realAuth(s.pool, auth.Uncapped{}),
		nil,
		verifiedStates{},
	); len(
		plain.Counted(mws),
	) != len(
		mws,
	) {
		t.Error("Counted changed the chain with no counter set")
	}
}

// An MCP tool noted inside the request is counted in the same write as the request, with the call total.
func TestCountRequests_ANotedToolRidesTheSameWrite(t *testing.T) {
	c := &fakeCounter{}
	h := func(w http.ResponseWriter, r *http.Request) {
		usage.NoteTool(r.Context(), "get_profile")
		w.WriteHeader(http.StatusOK)
	}

	serveCounted(c, http.MethodPost, "/mcp", h, nil)

	want := []string{"req:api", "tool:get_profile", "mcp_calls"}
	if len(c.calls) != 1 || !slices.Equal(c.calls[0].metrics, want) {
		t.Errorf("calls = %+v, want one write of %v", c.calls, want)
	}
}
