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

const coverageDoc = `{"generated":"2026-12-20"}`

// coverageChain is the real router and the real kill switch in front of a server whose coverage build is build.
func coverageChain(build CoverageBuild, cfg CoverageConfig, paused func(context.Context) bool) http.Handler {
	h, _ := NewHandler(NewServer(nil, WithCoverage(build, cfg)), KillSwitch(paused))

	return h
}

func coverageFixed(calls *atomic.Int32) CoverageBuild {
	return func(context.Context) ([]byte, error) {
		calls.Add(1)

		return []byte(coverageDoc), nil
	}
}

// A 200 carries the document, the JSON type and a max-age the edge keeps; it needs no sign-in.
func TestGetPublicCoverage_AnswersTheDocumentWithAMaxAge(t *testing.T) {
	var calls atomic.Int32
	h := coverageChain(coverageFixed(&calls), CoverageConfig{Memory: time.Minute, CacheSeconds: 21600}, never)

	rec := call(h, http.MethodGet, "/v1/public/coverage", "")
	if rec.Code != http.StatusOK || rec.Body.String() != coverageDoc {
		t.Fatalf("status %d body %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=21600" {
		t.Errorf("Cache-Control = %q, want public, max-age=21600", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}
}

// FULL: a failure is a plain 500: never cacheable (no-store, never a max-age), never kept in memory, and the cause
// stays out of the body.
func TestGetPublicCoverage_AFailureIsNoStoreAndNotKept(t *testing.T) {
	var calls atomic.Int32
	fail := true
	build := func(context.Context) ([]byte, error) {
		calls.Add(1)
		if fail {
			return nil, errors.New("pq: password for host db.internal.example failed")
		}

		return []byte(coverageDoc), nil
	}
	h := coverageChain(build, CoverageConfig{Memory: time.Hour, CacheSeconds: 60}, never)

	rec := call(h, http.MethodGet, "/v1/public/coverage", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" || strings.Contains(got, "max-age") {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if strings.Contains(rec.Body.String(), "password") || strings.Contains(rec.Body.String(), "internal.example") {
		t.Errorf("the body says why: %q", rec.Body.String())
	}

	fail = false
	if rec = call(h, http.MethodGet, "/v1/public/coverage", ""); rec.Code != http.StatusOK || calls.Load() != 2 {
		t.Errorf("after a failure: status %d after %d builds, want 200 after 2: an error is not kept",
			rec.Code, calls.Load())
	}
}

// Callers that arrive while a build runs wait for it and share its result.
func TestGetPublicCoverage_ConcurrentCallsShareOneBuild(t *testing.T) {
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	build := func(context.Context) ([]byte, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release

		return []byte(coverageDoc), nil
	}
	h := coverageChain(build, CoverageConfig{Memory: time.Minute, CacheSeconds: 60}, never)

	const callers = 8
	var wg sync.WaitGroup
	codes := make([]int, callers)
	for i := range callers {
		wg.Go(func() { codes[i] = call(h, http.MethodGet, "/v1/public/coverage", "").Code })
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

// Pause tier (FULL): the figures still come while the service is paused, and a route outside the allowlist does not.
func TestGetPublicCoverage_StillAnswersWhilePaused(t *testing.T) {
	var calls atomic.Int32
	h := coverageChain(coverageFixed(&calls), CoverageConfig{Memory: time.Minute, CacheSeconds: 60}, always)

	if rec := call(h, http.MethodGet, "/v1/public/coverage", ""); rec.Code != http.StatusOK {
		t.Errorf("paused: status %d, want 200", rec.Code)
	}
	assertPaused(t, "GET /v1/me/profile (the control)", call(h, http.MethodGet, "/v1/me/profile", ""))
}

// Without a build the route says it is not built, and the edge must never keep that.
func TestGetPublicCoverage_WithoutABuildIs501(t *testing.T) {
	h, _ := NewHandler(NewServer(nil))
	if rec := call(h, http.MethodGet, "/v1/public/coverage", ""); rec.Code != http.StatusNotImplemented {
		t.Errorf("status %d, want 501", rec.Code)
	} else if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control %q, want no-store", got)
	}
}

// The edge fetches this for every visitor: it is no use of the API and is not counted.
func TestCountRequests_LeavesOutThePublicCoverage(t *testing.T) {
	c := &fakeCounter{}
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	rec := httptest.NewRecorder()
	CountRequests(c, "api")(http.HandlerFunc(ok)).ServeHTTP(rec, newTestRequest(http.MethodGet, "/v1/public/coverage"))
	if len(c.calls) != 0 {
		t.Errorf("counted %+v, want nothing", c.calls)
	}
	serveCounted(c, http.MethodGet, "/v1/public/coverage-other", ok, nil)
	if len(c.calls) != 1 {
		t.Errorf("a neighbouring path was not counted: %+v", c.calls)
	}
}
