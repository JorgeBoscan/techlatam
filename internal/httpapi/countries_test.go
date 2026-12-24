package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const countriesDoc = `{"generated":"2026-12-20"}`

// countriesChain is the real router and the real kill switch in front of a server whose countries build is build.
func countriesChain(build CountriesBuild, cfg CountriesConfig, paused func(context.Context) bool) http.Handler {
	h, _ := NewHandler(NewServer(nil, WithCountries(build, cfg)), KillSwitch(paused))

	return h
}

func fixed(body string, calls *atomic.Int32) CountriesBuild {
	return func(context.Context) ([]byte, error) {
		calls.Add(1)

		return []byte(body), nil
	}
}

// A 200 carries the document, the JSON type and a max-age the edge keeps; it needs no sign-in.
func TestGetPublicCountries_AnswersTheDocumentWithAMaxAge(t *testing.T) {
	var calls atomic.Int32
	h := countriesChain(fixed(countriesDoc, &calls), CountriesConfig{Memory: time.Minute, CacheSeconds: 21600}, never)

	rec := call(h, http.MethodGet, "/v1/public/countries", "")
	if rec.Code != http.StatusOK || rec.Body.String() != countriesDoc {
		t.Fatalf("status %d body %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=21600" {
		t.Errorf("Cache-Control = %q, want public, max-age=21600", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}
}

// A failure is a plain 500: never cacheable, never kept in memory, and the cause stays out of the body.
func TestGetPublicCountries_AFailureIsNoStoreAndNotKept(t *testing.T) {
	var calls atomic.Int32
	fail := true
	build := func(context.Context) ([]byte, error) {
		calls.Add(1)
		if fail {
			return nil, errors.New("pq: password for host db.internal.example failed")
		}

		return []byte(countriesDoc), nil
	}
	h := countriesChain(build, CountriesConfig{Memory: time.Hour, CacheSeconds: 60}, never)

	rec := call(h, http.MethodGet, "/v1/public/countries", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if strings.Contains(rec.Body.String(), "password") || strings.Contains(rec.Body.String(), "internal.example") {
		t.Errorf("the body says why: %q", rec.Body.String())
	}

	fail = false
	if rec = call(h, http.MethodGet, "/v1/public/countries", ""); rec.Code != http.StatusOK || calls.Load() != 2 {
		t.Errorf(
			"after a failure: status %d after %d builds, want 200 after 2: an error is not kept",
			rec.Code,
			calls.Load(),
		)
	}
}

// Two calls inside the memory time build once; one after it builds again.
func TestGetPublicCountries_TheMemoryCopyServesInsideItsTime(t *testing.T) {
	var calls atomic.Int32
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	cfg := CountriesConfig{Memory: 5 * time.Minute, CacheSeconds: 60, Now: func() time.Time { return now }}
	h := countriesChain(fixed(countriesDoc, &calls), cfg, never)

	call(h, http.MethodGet, "/v1/public/countries", "")
	now = now.Add(4 * time.Minute)
	call(h, http.MethodGet, "/v1/public/countries", "")
	if calls.Load() != 1 {
		t.Fatalf("%d builds inside the memory time, want 1", calls.Load())
	}

	now = now.Add(2 * time.Minute)
	call(h, http.MethodGet, "/v1/public/countries", "")
	if calls.Load() != 2 {
		t.Fatalf("%d builds after the memory time, want 2", calls.Load())
	}
}

// Callers that arrive while a build runs wait for it and share its result.
func TestGetPublicCountries_ConcurrentCallsShareOneBuild(t *testing.T) {
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	build := func(context.Context) ([]byte, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release

		return []byte(countriesDoc), nil
	}
	h := countriesChain(build, CountriesConfig{Memory: time.Minute, CacheSeconds: 60}, never)

	const callers = 8
	var wg sync.WaitGroup
	codes := make([]int, callers)
	for i := range callers {
		wg.Go(func() { codes[i] = call(h, http.MethodGet, "/v1/public/countries", "").Code })
		if i == 0 {
			<-started // the others arrive while the first one builds
		}
	}
	time.Sleep(50 * time.Millisecond) // let the others reach the wait
	close(release)
	wg.Wait()

	if calls.Load() != 1 {
		t.Errorf("%d builds for %d concurrent calls, want 1", calls.Load(), callers)
	}
	for i, c := range codes {
		if c != http.StatusOK {
			t.Errorf("call %d: status %d", i, c)
		}
	}
}

// The first caller builds for everyone: when it disconnects mid-build, the waiters still get that one build.
func TestGetPublicCountries_AFirstCallerThatLeavesDoesNotFailTheWaiters(t *testing.T) {
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	build := func(ctx context.Context) ([]byte, error) {
		if calls.Add(1) == 1 {
			close(started)
		}

		<-release

		if err := ctx.Err(); err != nil {
			return nil, err // a build that honors its caller's cancellation
		}

		return []byte(countriesDoc), nil
	}
	h := countriesChain(build, CountriesConfig{Memory: time.Minute, CacheSeconds: 60}, never)

	firstCtx, leave := context.WithCancel(context.Background())
	first := httptest.NewRequestWithContext(firstCtx, http.MethodGet, "/v1/public/countries", nil)

	var wg sync.WaitGroup

	wg.Go(func() { h.ServeHTTP(httptest.NewRecorder(), first) })

	<-started

	var waiter *httptest.ResponseRecorder

	wg.Go(func() { waiter = call(h, http.MethodGet, "/v1/public/countries", "") })
	time.Sleep(50 * time.Millisecond) // let the waiter reach the wait
	leave()
	close(release)
	wg.Wait()

	if waiter.Code != http.StatusOK {
		t.Errorf("waiter status %d, want 200", waiter.Code)
	}

	if calls.Load() != 1 {
		t.Errorf("%d builds, want 1", calls.Load())
	}
}

// Pause tier (FULL): the figures still come while the service is paused, and a route outside the allowlist does not.
func TestGetPublicCountries_StillAnswersWhilePaused(t *testing.T) {
	var calls atomic.Int32
	h := countriesChain(fixed(countriesDoc, &calls), CountriesConfig{Memory: time.Minute, CacheSeconds: 60}, always)

	if rec := call(h, http.MethodGet, "/v1/public/countries", ""); rec.Code != http.StatusOK {
		t.Errorf("paused: status %d, want 200", rec.Code)
	}
	assertPaused(t, "GET /v1/me/profile (the control)", call(h, http.MethodGet, "/v1/me/profile", ""))
}

// Without a build the route says it is not built, like every declared-but-unbuilt route.
func TestGetPublicCountries_WithoutABuildIs501(t *testing.T) {
	h, _ := NewHandler(NewServer(nil))
	if rec := call(h, http.MethodGet, "/v1/public/countries", ""); rec.Code != http.StatusNotImplemented {
		t.Errorf("status %d, want 501", rec.Code)
	} else if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control %q, want no-store (the edge must never keep the 501)", got)
	}
}

// The edge fetches this for every visitor: it is no use of the API and is not counted.
func TestCountRequests_LeavesOutThePublicCountries(t *testing.T) {
	c := &fakeCounter{}
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	rec := httptest.NewRecorder()
	CountRequests(c, "api")(http.HandlerFunc(ok)).ServeHTTP(rec, newTestRequest(http.MethodGet, "/v1/public/countries"))
	if len(c.calls) != 0 {
		t.Errorf("counted %+v, want nothing", c.calls)
	}
	serveCounted(c, http.MethodGet, "/v1/public/countries-other", ok, nil)
	if len(c.calls) != 1 {
		t.Errorf("a neighbouring path was not counted: %+v", c.calls)
	}
}
