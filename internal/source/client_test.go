package source

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// recorder counts and times requests a test's httptest handler receives,
// and tracks the peak number simultaneously in flight -- the observed
// facts T019 requires tests to assert, never a limiter's mere existence.
type recorder struct {
	mu       sync.Mutex
	times    []time.Time
	inFlight int32
	peak     int32
	hits     int32
}

// --- test fixtures and harness -------------------------------------------
//
// Every test below drives the client through a fakeTransport: a dialer
// that maps a handful of made-up, human-readable hostnames (chosen per
// test, e.g. "greenhouse.example.test") onto real local httptest servers,
// and refuses -- without ever touching the network -- to dial anything
// else. That refusal is what makes "never dialed" provable: an unmapped
// host errors inside the fake dialer itself, before any socket is ever
// opened, so the assertion holds even with outbound network blocked
// (NFR-010) and even if the client under test were buggy enough to try.

// fakeTransport is an http.RoundTripper that counts every dial attempt
// and redirects a dial for a mapped host to the real local address a
// test's httptest server is actually listening on. An unmapped host is
// refused immediately by the fake dialer -- never handed to a real
// net.Dialer -- so a test can assert "no dial happened" for an
// off-allowlist target without depending on network availability.
type fakeTransport struct {
	mu     sync.Mutex
	dials  int
	routes map[string]string // configured hostname -> "127.0.0.1:port"
	inner  *http.Transport
	// robots answers each host's /robots.txt here, never dialing: a host
	// missing from it gets a 404 (no rules), so a test that is not about
	// robots.txt sees only its own requests.
	robots     map[string]fakeReply
	robotsHits int
	// sent is when each non-robots request left the client, in the goroutine the rate limiter just released: a
	// rate test reads the limiter's spacing here, before the TLS handshake, the server's goroutines and the handler
	// add scheduling jitter that has nothing to do with the limiter (the v0-32 flake).
	sent []time.Time
}

// fakeReply is a canned reply to a /robots.txt request; status 0 is a
// network error.
type fakeReply struct {
	status int
	body   string
}

func newFakeTransport(routes map[string]string) *fakeTransport {
	ft := &fakeTransport{routes: routes}
	ft.inner = &http.Transport{
		//nolint:gosec // test-only dialer against local loopback servers
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		DialContext:     ft.dial,
		// Generous idle-connection pooling so a concurrency or rate test's
		// timed batch reuses already-established connections from its own
		// warm-up phase, rather than mixing TLS handshake jitter into the
		// arrival timestamps a test asserts on.
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 100,
	}
	return ft
}

func (ft *fakeTransport) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	ft.mu.Lock()
	ft.dials++
	ft.mu.Unlock()

	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	real, ok := ft.routes[host]
	if !ok {
		return nil, fmt.Errorf("fakeTransport: no route for %q; refusing rather than dialing for real", host)
	}
	return (&net.Dialer{}).DialContext(ctx, network, real)
}

func (ft *fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Path == "/robots.txt" {
		ft.mu.Lock()
		r, ok := ft.robots[req.URL.Hostname()]
		ft.robotsHits++
		ft.mu.Unlock()
		if !ok {
			r = fakeReply{status: http.StatusNotFound}
		}
		if r.status == 0 {
			return nil, errors.New("fakeTransport: connection refused")
		}
		return &http.Response{
			StatusCode: r.status, Header: http.Header{}, Request: req,
			Body: io.NopCloser(strings.NewReader(r.body)),
		}, nil
	}
	ft.mu.Lock()
	ft.sent = append(ft.sent, time.Now())
	ft.mu.Unlock()
	return ft.inner.RoundTrip(req)
}

// sentTimes returns when every request since the last resetSent left the client.
func (ft *fakeTransport) sentTimes() []time.Time {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	return slices.Clone(ft.sent)
}

func (ft *fakeTransport) resetSent() {
	ft.mu.Lock()
	ft.sent = nil
	ft.mu.Unlock()
}

func (ft *fakeTransport) dialCount() int {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	return ft.dials
}

// newFixtureLimits builds a Limits value directly (this file is package
// source, so the unexported sources/index fields are reachable) without
// going through LimitsFrom or any settings file: these tests never read
// data-sample, they drive limits from a small fixture value.
func newFixtureLimits(run RunLimits, sources ...SourceLimit) Limits {
	index := make(map[string]int, len(sources))
	for i, s := range sources {
		index[s.Key] = i
	}
	return Limits{Run: run, sources: sources, index: index}
}

// fastRun is a small, fast-test RunLimits; individual tests override the
// fields their case is about.
func fastRun() RunLimits {
	return RunLimits{
		GlobalConcurrency:  10,
		PerHostConcurrency: 10,
		RequestTimeout:     2 * time.Second,
		TaskTimeout:        5 * time.Second,
		MaxAttempts:        3,
		ExcerptMaxChars:    1200,
		UserAgentContact:   "hola@techlatam.dev",
	}
}

// realAddrOf returns srv's actual listen address ("127.0.0.1:port"), the
// value a fakeTransport route must point a made-up hostname at.
func realAddrOf(srv *httptest.Server) string {
	return srv.Listener.Addr().String()
}

func (r *recorder) record() (done func()) {
	atomic.AddInt32(&r.hits, 1)
	cur := atomic.AddInt32(&r.inFlight, 1)
	for {
		peak := atomic.LoadInt32(&r.peak)
		if cur <= peak || atomic.CompareAndSwapInt32(&r.peak, peak, cur) {
			break
		}
	}
	r.mu.Lock()
	r.times = append(r.times, time.Now())
	r.mu.Unlock()
	return func() { atomic.AddInt32(&r.inFlight, -1) }
}

func (r *recorder) hitCount() int     { return int(atomic.LoadInt32(&r.hits)) }
func (r *recorder) peakInFlight() int { return int(atomic.LoadInt32(&r.peak)) }

// reset clears every observation, keeping the recorder usable across a
// warm-up phase (opening connections, letting any startup jitter settle)
// and a timed phase whose measurements a test actually asserts on.
func (r *recorder) reset() {
	atomic.StoreInt32(&r.hits, 0)
	atomic.StoreInt32(&r.peak, atomic.LoadInt32(&r.inFlight))
	r.mu.Lock()
	r.times = nil
	r.mu.Unlock()
}

func (r *recorder) snapshotTimes() []time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]time.Time, len(r.times))
	copy(out, r.times)
	return out
}

// assertNeverGrantedEarly checks the rate limiter never let a request leave before its turn. With a bucket of one
// token, the k-th request (0-based, in the order they left the client) cannot leave before first + k*interval, where
// first is the earliest the limiter could release a request. A request can leave later than its turn (scheduler, GC,
// a loaded machine) but never earlier, so this check needs no jitter tolerance and cannot flake; a bucket that
// bursts or refills too fast breaks it. It does not assert the spacing between the observed times: one request waking
// late makes the gap to the next look short without the limiter having done anything (the v0-32 flake).
func assertNeverGrantedEarly(t *testing.T, sent []time.Time, first time.Time, interval time.Duration) {
	t.Helper()
	sorted := slices.SortedFunc(slices.Values(sent), time.Time.Compare)
	for k, at := range sorted {
		if earliest := first.Add(time.Duration(k) * interval); at.Before(earliest) {
			t.Fatalf("request %d left %s before its turn (one every %s): the limiter let it out early",
				k, earliest.Sub(at), interval)
		}
	}
}

// okHandler replies 200 "ok" after recording the request.
func okHandler(rec *recorder) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		defer rec.record()()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}
}

// slowHandler replies 200 "ok" after waiting delay (or the request being
// cancelled, whichever first), recording itself for the whole wait so
// concurrency tests observe realistic overlap.
func slowHandler(rec *recorder, delay time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer rec.record()()
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}
}

// statusHandler always replies with status, recording every hit -- used
// for the retry-exhaustion and "4xx is not retried" cases.
func statusHandler(rec *recorder, status int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		defer rec.record()()
		w.WriteHeader(status)
	}
}

// --- T016: the host allowlist ---------------------------------------------

func TestGet_AllowlistHostMatchSucceedsMismatchFails(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewTLSServer(okHandler(rec))
	defer srv.Close()

	forbidden := &recorder{}
	forbiddenSrv := httptest.NewTLSServer(okHandler(forbidden))
	defer forbiddenSrv.Close()

	ft := newFakeTransport(map[string]string{
		"greenhouse.example.test": realAddrOf(srv),
		// "other.example.test" is deliberately NOT routed to forbiddenSrv:
		// checkAllowed must reject it from the URL's text alone, before
		// the client ever asks the transport to dial anything.
	})

	limits := newFixtureLimits(fastRun(), SourceLimit{
		Key: "greenhouse", Kind: "ats", Host: "greenhouse.example.test",
		Rate: Rate{Requests: 100, Per: time.Second}, Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	// Positive control: the configured host succeeds.
	body, err := c.Get(context.Background(), "greenhouse", "https://greenhouse.example.test/jobs")
	if err != nil {
		t.Fatalf("Get(configured host) = %v, want nil", err)
	}
	if string(body) != "ok" {
		t.Errorf("Get(configured host) body = %q, want %q", body, "ok")
	}

	// Same request, a different host: must fail before any dial.
	_, err = c.Get(context.Background(), "greenhouse", "https://other.example.test/jobs")
	if err == nil {
		t.Fatal("Get(off-list host) = nil error, want a rejection")
	}
	if ft.dialCount() != 1 {
		t.Errorf("dialCount = %d after one allowed and one off-list request, want 1 (off-list never dialed)",
			ft.dialCount())
	}
	if forbidden.hitCount() != 0 {
		t.Errorf("forbidden server hitCount = %d, want 0", forbidden.hitCount())
	}
}

func TestGet_RequiresHTTPS(t *testing.T) {
	tlsRec := &recorder{}
	tlsSrv := httptest.NewTLSServer(okHandler(tlsRec))
	defer tlsSrv.Close()

	plainRec := &recorder{}
	plainSrv := httptest.NewServer(okHandler(plainRec))
	defer plainSrv.Close()

	ft := newFakeTransport(map[string]string{
		"ats.example.test": realAddrOf(tlsSrv),
	})
	limits := newFixtureLimits(fastRun(), SourceLimit{
		Key: "greenhouse", Kind: "ats", Host: "ats.example.test",
		Rate: Rate{Requests: 100, Per: time.Second}, Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	// Positive control: https to the configured host succeeds.
	if _, err := c.Get(context.Background(), "greenhouse", "https://ats.example.test/jobs"); err != nil {
		t.Fatalf("Get(https) = %v, want nil", err)
	}

	// Same host, plain http: must fail before any dial.
	_, err := c.Get(context.Background(), "greenhouse", "http://ats.example.test/jobs")
	if err == nil {
		t.Fatal("Get(http) = nil error, want a rejection")
	}
	if ft.dialCount() != 1 {
		t.Errorf("dialCount = %d, want 1 (the http attempt must never dial)", ft.dialCount())
	}
}

func TestGet_CrossSourceHostMismatchFails(t *testing.T) {
	ghRec, leverRec := &recorder{}, &recorder{}
	ghSrv := httptest.NewTLSServer(okHandler(ghRec))
	defer ghSrv.Close()
	leverSrv := httptest.NewTLSServer(okHandler(leverRec))
	defer leverSrv.Close()

	ft := newFakeTransport(map[string]string{
		"greenhouse.example.test": realAddrOf(ghSrv),
		"lever.example.test":      realAddrOf(leverSrv),
	})
	limits := newFixtureLimits(fastRun(),
		SourceLimit{Key: "greenhouse", Kind: "ats", Host: "greenhouse.example.test",
			Rate: Rate{Requests: 100, Per: time.Second}, Enabled: true},
		SourceLimit{Key: "lever", Kind: "ats", Host: "lever.example.test",
			Rate: Rate{Requests: 100, Per: time.Second}, Enabled: true},
	)
	c := NewClient(limits)
	c.httpClient.Transport = ft

	// Positive control: each source reaches its own, correctly-keyed host.
	if _, err := c.Get(context.Background(), "greenhouse", "https://greenhouse.example.test/jobs"); err != nil {
		t.Fatalf("Get(greenhouse, its own host) = %v, want nil", err)
	}
	if _, err := c.Get(context.Background(), "lever", "https://lever.example.test/jobs"); err != nil {
		t.Fatalf("Get(lever, its own host) = %v, want nil", err)
	}

	// Lever's host IS configured overall, just not for greenhouse's key.
	before := ft.dialCount()
	_, err := c.Get(context.Background(), "greenhouse", "https://lever.example.test/jobs")
	if err == nil {
		t.Fatal("Get(greenhouse, lever's host) = nil error, want a rejection")
	}
	if ft.dialCount() != before {
		t.Errorf("dialCount changed from %d to %d; a cross-source host must never be dialed", before, ft.dialCount())
	}
}

func TestGet_RedirectWithinAllowlistSucceedsOffAllowlistFails(t *testing.T) {
	var mu sync.Mutex
	elsewhereHit := false
	final := &recorder{}

	mux := http.NewServeMux()
	mux.HandleFunc("/redirect-ok", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://origin.example.test/final", http.StatusFound)
	})
	mux.HandleFunc("/final", okHandler(final))
	mux.HandleFunc("/redirect-off", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://off-list.example.test/elsewhere", http.StatusFound)
	})
	mux.HandleFunc("/elsewhere", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		elsewhereHit = true
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()

	// "off-list.example.test" resolves to the very same backing listener
	// as "origin.example.test" here, so a client that incorrectly follows
	// it would still succeed at the transport layer -- proving the
	// rejection comes from the allowlist check, not from the target being
	// unreachable.
	ft := newFakeTransport(map[string]string{
		"origin.example.test":   realAddrOf(srv),
		"off-list.example.test": realAddrOf(srv),
	})
	limits := newFixtureLimits(fastRun(), SourceLimit{
		Key: "getonbrd", Kind: "board", Host: "origin.example.test",
		Rate: Rate{Requests: 100, Per: time.Second}, Attribution: "Get on Board", Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	// Positive control: a redirect that stays within the allowed host is followed.
	body, err := c.Get(context.Background(), "getonbrd", "https://origin.example.test/redirect-ok")
	if err != nil {
		t.Fatalf("Get(same-host redirect) = %v, want nil", err)
	}
	if string(body) != "ok" {
		t.Errorf("Get(same-host redirect) body = %q, want %q", body, "ok")
	}
	if final.hitCount() != 1 {
		t.Errorf("final hitCount = %d, want 1", final.hitCount())
	}

	// A redirect leaving the allowed host must not be followed.
	_, err = c.Get(context.Background(), "getonbrd", "https://origin.example.test/redirect-off")
	if err == nil {
		t.Fatal("Get(off-list redirect) = nil error, want a rejection")
	}
	mu.Lock()
	hit := elsewhereHit
	mu.Unlock()
	if hit {
		t.Error("the off-list redirect target was hit; CheckRedirect must refuse it before it is followed")
	}
}

func TestGet_UnknownOrDisabledSourceKeyRejected(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewTLSServer(okHandler(rec))
	defer srv.Close()

	ft := newFakeTransport(map[string]string{"ashby.example.test": realAddrOf(srv)})
	limits := newFixtureLimits(fastRun(),
		SourceLimit{Key: "ashby", Kind: "ats", Host: "ashby.example.test",
			Rate: Rate{Requests: 100, Per: time.Second}, Enabled: true},
		SourceLimit{Key: "lever", Kind: "ats", Host: "lever.example.test",
			Rate: Rate{Requests: 100, Per: time.Second}, Enabled: false},
	)
	c := NewClient(limits)
	c.httpClient.Transport = ft

	// Positive control: the enabled source succeeds.
	if _, err := c.Get(context.Background(), "ashby", "https://ashby.example.test/jobs"); err != nil {
		t.Fatalf("Get(enabled source) = %v, want nil", err)
	}

	if _, err := c.Get(context.Background(), "lever", "https://lever.example.test/jobs"); err == nil {
		t.Fatal(`Get("lever") = nil error, want a rejection for a disabled source`)
	}
	if _, err := c.Get(context.Background(), "indeed", "https://indeed.example.test/jobs"); err == nil {
		t.Fatal(`Get("indeed") = nil error, want a rejection for an unconfigured source`)
	}
}

// --- T017: rate and concurrency --------------------------------------------

// warmConnections issues n plain requests directly through ft, bypassing
// Client and its rate limiter entirely, so a timed test's connections are
// already established: a fresh TLS handshake can itself take longer than
// this package's deliberately tiny test intervals, which would otherwise
// mask the very burst this helper exists to let tests isolate.
func warmConnections(t *testing.T, ft *fakeTransport, url string, n int) {
	t.Helper()
	for range n {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
		if err != nil {
			t.Fatalf("warmConnections: build request: %v", err)
		}
		resp, err := ft.RoundTrip(req)
		if err != nil {
			t.Fatalf("warmConnections: %v", err)
		}
		_ = resp.Body.Close()
	}
}

// TestNewClient_RateLimiterDrainsInitialBurst is this work package's
// mutation-sensitive proof for buildLimiters' drain step (see its doc
// comment): a rate.Limiter starts with a full bucket, so firing
// Requests-many Gets immediately after NewClient would -- without the
// drain -- let all of them through near-instantly, admitting roughly
// double the published rate in the very first window. Warming
// connections outside the limiter's gate first means the only thing that
// can explain an early arrival here is the limiter itself.
func TestNewClient_RateLimiterDrainsInitialBurst(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewTLSServer(okHandler(rec))
	defer srv.Close()

	ft := newFakeTransport(map[string]string{"getonbrd.example.test": realAddrOf(srv)})
	warmConnections(t, ft, "https://getonbrd.example.test/warm", 4)
	rec.reset()

	run := fastRun()
	run.GlobalConcurrency, run.PerHostConcurrency = 50, 50
	const requests = 4
	const per = 300 * time.Millisecond
	limits := newFixtureLimits(run, SourceLimit{
		Key: "getonbrd", Kind: "board", Host: "getonbrd.example.test",
		Rate: Rate{Requests: requests, Per: per}, Attribution: "Get on Board", Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	start := time.Now()
	var wg sync.WaitGroup
	for range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.Get(context.Background(), "getonbrd", "https://getonbrd.example.test/jobs")
		}()
	}
	wg.Wait()

	// requests/per's interval is 75ms; a correctly-drained limiter admits
	// its first request only once that interval elapses. 30ms leaves
	// ample room below that for scheduling jitter while staying far
	// above what an undrained burst would show (all four within a
	// handful of milliseconds of start).
	const earlyThreshold = 30 * time.Millisecond
	early := 0
	for _, tm := range rec.snapshotTimes() {
		if tm.Sub(start) < earlyThreshold {
			early++
		}
	}
	if early > 0 {
		t.Errorf("early (<%s) requests = %d, want 0: the limiter's initial burst must be drained, "+
			"not granted instantly", earlyThreshold, early)
	}
}

func TestGet_RateNeverExceeded(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewTLSServer(okHandler(rec))
	defer srv.Close()

	ft := newFakeTransport(map[string]string{"getonbrd.example.test": realAddrOf(srv)})
	run := fastRun()
	run.GlobalConcurrency, run.PerHostConcurrency = 50, 50
	const requests = 4
	const per = 600 * time.Millisecond // 150ms between tokens: ample room over mutex/scheduling overhead
	limits := newFixtureLimits(run, SourceLimit{
		Key: "getonbrd", Kind: "board", Host: "getonbrd.example.test",
		Rate: Rate{Requests: requests, Per: per}, Attribution: "Get on Board", Enabled: true,
	})
	// The limiter drains its first token after this, so no request can leave before created+interval.
	created := time.Now()
	c := NewClient(limits)
	c.httpClient.Transport = ft

	const total = 3 * requests
	fire := func() {
		var wg sync.WaitGroup
		for range total {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := c.Get(context.Background(), "getonbrd", "https://getonbrd.example.test/jobs"); err != nil {
					t.Errorf("Get() = %v, want nil", err)
				}
			}()
		}
		wg.Wait()
	}

	// Warm up: let every concurrent connection this batch size needs get
	// established once, so the timed batch below measures the rate
	// limiter's spacing, not TLS handshake jitter racing against it.
	fire()
	rec.reset()

	fire()

	if rec.hitCount() != total {
		t.Fatalf("hitCount = %d, want %d", rec.hitCount(), total)
	}
	// Both batches count: the limiter's schedule runs on across them.
	sent := ft.sentTimes()
	if len(sent) != 2*total {
		t.Fatalf("%d requests left the client, want %d", len(sent), 2*total)
	}
	assertNeverGrantedEarly(t, sent, created.Add(per/requests), per/requests)
}

func TestGet_PerHostConcurrencyCapHeld(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewTLSServer(slowHandler(rec, 80*time.Millisecond))
	defer srv.Close()

	ft := newFakeTransport(map[string]string{"greenhouse.example.test": realAddrOf(srv)})
	run := fastRun()
	run.GlobalConcurrency, run.PerHostConcurrency = 10, 3
	limits := newFixtureLimits(run, SourceLimit{
		Key: "greenhouse", Kind: "ats", Host: "greenhouse.example.test",
		Rate: Rate{Requests: 100, Per: time.Millisecond}, Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	const total = 9
	var wg sync.WaitGroup
	for range total {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.Get(context.Background(), "greenhouse", "https://greenhouse.example.test/jobs")
		}()
	}
	wg.Wait()

	if rec.peakInFlight() > run.PerHostConcurrency {
		t.Errorf("peakInFlight = %d, want at most %d", rec.peakInFlight(), run.PerHostConcurrency)
	}
	if rec.peakInFlight() != run.PerHostConcurrency {
		t.Errorf("peakInFlight = %d, want exactly %d (the gate should have been saturated)",
			rec.peakInFlight(), run.PerHostConcurrency)
	}
}

func TestGet_GlobalConcurrencyCapHeld(t *testing.T) {
	// One recorder shared by both hosts' handlers, so its peak is the
	// combined in-flight count across hosts -- not merely the max of two
	// per-host peaks, which a per-host-only implementation could satisfy
	// without any global gate at all.
	shared := &recorder{}
	aSrv := httptest.NewTLSServer(slowHandler(shared, 80*time.Millisecond))
	defer aSrv.Close()
	bSrv := httptest.NewTLSServer(slowHandler(shared, 80*time.Millisecond))
	defer bSrv.Close()

	ft := newFakeTransport(map[string]string{
		"a.example.test": realAddrOf(aSrv),
		"b.example.test": realAddrOf(bSrv),
	})
	run := fastRun()
	run.GlobalConcurrency, run.PerHostConcurrency = 3, 3
	limits := newFixtureLimits(run,
		SourceLimit{Key: "a", Kind: "ats", Host: "a.example.test",
			Rate: Rate{Requests: 100, Per: time.Millisecond}, Enabled: true},
		SourceLimit{Key: "b", Kind: "ats", Host: "b.example.test",
			Rate: Rate{Requests: 100, Per: time.Millisecond}, Enabled: true},
	)
	c := NewClient(limits)
	c.httpClient.Transport = ft

	var wg sync.WaitGroup
	launch := func(key, url string, n int) {
		for range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _ = c.Get(context.Background(), key, url)
			}()
		}
	}
	launch("a", "https://a.example.test/jobs", 4)
	launch("b", "https://b.example.test/jobs", 4)
	wg.Wait()

	// Eight requests across two hosts, each individually allowed up to 3
	// at a time, must never together exceed 3 in flight; a per-host-only
	// implementation would allow up to 6 (3 per host) simultaneously.
	combinedPeak := shared.peakInFlight()
	if combinedPeak > run.GlobalConcurrency {
		t.Errorf("combined peakInFlight = %d, want at most %d", combinedPeak, run.GlobalConcurrency)
	}
	if combinedPeak != run.GlobalConcurrency {
		t.Errorf("combined peakInFlight = %d, want exactly %d (the global gate should have been saturated)",
			combinedPeak, run.GlobalConcurrency)
	}
}

func TestGet_ContextCancellationReleasesWaitersPromptly(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewTLSServer(slowHandler(rec, 5*time.Second))
	defer srv.Close()

	ft := newFakeTransport(map[string]string{"greenhouse.example.test": realAddrOf(srv)})
	run := fastRun()
	run.GlobalConcurrency, run.PerHostConcurrency = 1, 1
	limits := newFixtureLimits(run, SourceLimit{
		Key: "greenhouse", Kind: "ats", Host: "greenhouse.example.test",
		Rate: Rate{Requests: 100, Per: time.Millisecond}, Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	// Saturate the one slot with a long-running request.
	go func() { _, _ = c.Get(context.Background(), "greenhouse", "https://greenhouse.example.test/jobs") }()
	time.Sleep(50 * time.Millisecond) // let it start and occupy the slot

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := c.Get(ctx, "greenhouse", "https://greenhouse.example.test/jobs")
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("Get(cancelled while waiting) = nil error, want ctx's error")
	}
	if elapsed > time.Second {
		t.Errorf("Get(cancelled while waiting) took %s, want released promptly near the 60ms timeout", elapsed)
	}
}

// --- T018: retries, backoff and 429 ----------------------------------------

func TestGet_RetryAfterHonoured(t *testing.T) {
	var mu sync.Mutex
	var hitTimes []time.Time
	hits := 0

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		hitTimes = append(hitTimes, time.Now())
		hits++
		first := hits == 1
		mu.Unlock()

		if first {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	ft := newFakeTransport(map[string]string{"getonbrd.example.test": realAddrOf(srv)})
	run := fastRun()
	run.TaskTimeout = 10 * time.Second
	limits := newFixtureLimits(run, SourceLimit{
		Key: "getonbrd", Kind: "board", Host: "getonbrd.example.test",
		Rate: Rate{Requests: 100, Per: time.Millisecond}, Attribution: "Get on Board", Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	ctx, cancel := context.WithTimeout(context.Background(), run.TaskTimeout)
	defer cancel()

	body, err := c.Get(ctx, "getonbrd", "https://getonbrd.example.test/jobs")
	if err != nil {
		t.Fatalf("Get() = %v, want nil after the honoured wait", err)
	}
	if string(body) != "ok" {
		t.Errorf("body = %q, want %q", body, "ok")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(hitTimes) != 2 {
		t.Fatalf("hits = %d, want 2 (one 429, one success)", len(hitTimes))
	}
	if gap := hitTimes[1].Sub(hitTimes[0]); gap < time.Second {
		t.Errorf("gap between attempts = %s, want at least 1s (the stated Retry-After)", gap)
	}
}

func TestGet_RetryAfterExceedingBudgetFailsFast(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "10")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	ft := newFakeTransport(map[string]string{"getonbrd.example.test": realAddrOf(srv)})
	run := fastRun()
	limits := newFixtureLimits(run, SourceLimit{
		Key: "getonbrd", Kind: "board", Host: "getonbrd.example.test",
		Rate: Rate{Requests: 100, Per: time.Millisecond}, Attribution: "Get on Board", Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := c.Get(ctx, "getonbrd", "https://getonbrd.example.test/jobs")
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("Get() = nil error, want a failure for a stated wait longer than the task budget")
	}
	// The fast path: failing well under the 200ms deadline. A select on
	// ctx.Done() alone would also return around the 200ms mark -- the
	// same observable outcome a too-loose bound here would miss -- so
	// this asserts the budget check fires immediately rather than
	// waiting out the context.
	if elapsed >= 50*time.Millisecond {
		t.Errorf(
			"Get() took %s, want well under the 200ms deadline (failing fast on the budget check, not waiting it out)",
			elapsed,
		)
	}
	if !strings.Contains(err.Error(), "budget") {
		t.Errorf("error %q does not name the exceeded task budget", err.Error())
	}
}

func TestGet_AttemptsBoundedOnPersistentFailure(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewTLSServer(statusHandler(rec, http.StatusInternalServerError))
	defer srv.Close()

	ft := newFakeTransport(map[string]string{"ashby.example.test": realAddrOf(srv)})
	run := fastRun()
	run.MaxAttempts = 3
	limits := newFixtureLimits(run, SourceLimit{
		Key: "ashby", Kind: "ats", Host: "ashby.example.test",
		Rate: Rate{Requests: 100, Per: time.Millisecond}, Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	_, err := c.Get(context.Background(), "ashby", "https://ashby.example.test/jobs")
	if err == nil {
		t.Fatal("Get() = nil error, want a failure after exhausting max_attempts against a persistent 500")
	}
	if rec.hitCount() != run.MaxAttempts {
		t.Errorf("hitCount = %d, want exactly %d (max_attempts)", rec.hitCount(), run.MaxAttempts)
	}
	for _, want := range []string{"ashby", "https://ashby.example.test/jobs", "500"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err.Error(), want)
		}
	}
}

// TestGet_RetriesRespectTheRateLimiter proves NFR-004 ("0 requests
// exceed a source's published rate") across a retried sequence, not
// just the first attempt: a source returning a persistent 5xx is
// retried up to max_attempts times, and the observed arrival times of
// all of them -- the first attempt and every retry -- must still fit
// the source's published rate. Before the fix this held for the first
// attempt only (the limiter turn was taken once before the whole Get
// call), so a run retrying through 5xx could reach up to max_attempts
// times the published rate; doWithRetry now takes one limiter turn
// before every attempt, including retries (client.go).
func TestGet_RetriesRespectTheRateLimiter(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewTLSServer(statusHandler(rec, http.StatusInternalServerError))
	defer srv.Close()

	ft := newFakeTransport(map[string]string{"ashby.example.test": realAddrOf(srv)})
	run := fastRun()
	run.MaxAttempts = 3
	// The rate's interval (1 request/second) sits well above the
	// backoff between retries (a few hundred ms at most, see backoff in
	// client.go): a retry that bypasses the limiter lands only a
	// backoff apart from the previous attempt -- far inside this
	// interval -- so a bypass is caught with margin to spare, without
	// this test flaking on a slower or more loaded machine.
	const requests = 1
	const per = time.Second
	limits := newFixtureLimits(run, SourceLimit{
		Key: "ashby", Kind: "ats", Host: "ashby.example.test",
		Rate: Rate{Requests: requests, Per: per}, Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	_, err := c.Get(context.Background(), "ashby", "https://ashby.example.test/jobs")
	if err == nil {
		t.Fatal("Get() = nil error, want a failure after exhausting max_attempts against a persistent 500")
	}
	if rec.hitCount() != run.MaxAttempts {
		t.Fatalf("hitCount = %d, want exactly %d (max_attempts)", rec.hitCount(), run.MaxAttempts)
	}

	// Each consecutive attempt, retries included, must land close to
	// the source's published interval (requests/per) apart -- not
	// merely assertRateNotExceeded's 10ms tolerance, which this
	// coarse-grained, single-token-per-second case can graze by sheer
	// timer scheduling even when correct (observed: a genuinely correct
	// run spaced attempts ~990ms-1010ms apart against a 1000ms target).
	// 300ms is generous against that jitter while staying far tighter
	// than what a limiter bypassed on retry would show: the backoff
	// between attempts here is at most a few hundred ms (backoffUnit is
	// 200ms, see client.go), so a bypass lands attempts well inside
	// this margin, not merely outside it.
	const margin = 300 * time.Millisecond
	bound := per/requests - margin
	times := rec.snapshotTimes()
	for i := 1; i < len(times); i++ {
		if gap := times[i].Sub(times[i-1]); gap < bound {
			t.Errorf(
				"gap between attempt %d and %d = %s, want at least %s (the source's published rate, retries included)",
				i,
				i+1,
				gap,
				bound,
			)
		}
	}
}

func TestGet_404IsNotRetried(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewTLSServer(statusHandler(rec, http.StatusNotFound))
	defer srv.Close()

	ft := newFakeTransport(map[string]string{"greenhouse.example.test": realAddrOf(srv)})
	run := fastRun()
	run.MaxAttempts = 3
	limits := newFixtureLimits(run, SourceLimit{
		Key: "greenhouse", Kind: "ats", Host: "greenhouse.example.test",
		Rate: Rate{Requests: 100, Per: time.Millisecond}, Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	_, err := c.Get(context.Background(), "greenhouse", "https://greenhouse.example.test/jobs")
	if err == nil {
		t.Fatal("Get() = nil error, want an error for a 404")
	}
	if rec.hitCount() != 1 {
		t.Errorf("hitCount = %d, want 1 (a 404 is a dead target, not a transient fault, and must not be retried)",
			rec.hitCount())
	}
	// The exhaustion error must report the real attempt count, not
	// Limits.Run.MaxAttempts: a non-retried 404 made exactly one
	// attempt, and "3 attempt(s)" here would be false.
	if !strings.Contains(err.Error(), "1 attempt") {
		t.Errorf("error %q does not report 1 attempt", err.Error())
	}
}

// challengeClient serves handler on a JSON-API source with company hosts and
// returns a client allowed on both of them.
func challengeClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	ft := newFakeTransport(map[string]string{
		"vendor.example.test": realAddrOf(srv), "careers.acme.example.test": realAddrOf(srv),
	})
	run := fastRun()
	run.MaxAttempts = 3
	c := NewClient(newFixtureLimits(run, SourceLimit{
		Key: "workday", Kind: "ats", Host: "vendor.example.test", CompanyHosts: []string{"careers.acme.example.test"},
		Rate: Rate{Requests: 100, Per: time.Millisecond}, Enabled: true,
	}))
	c.httpClient.Transport = ft
	return c
}

// A bot-challenge page fails at once, never retried: an HTML 429 to a JSON
// call, or any error page asking to enable JavaScript.
func TestJSON_ChallengePageIsNotRetried(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"html 429": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=UTF-8")
			w.WriteHeader(http.StatusTooManyRequests)
		},
		"enable javascript 503": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("<p>Enable JavaScript and cookies to continue</p>"))
		},
	}
	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			rec := &recorder{}
			c := challengeClient(t, func(w http.ResponseWriter, r *http.Request) {
				defer rec.record()()
				h(w, r)
			})
			_, err := c.JSON(context.Background(), "workday", "https://vendor.example.test/jobs", []byte(`{}`))
			if err == nil || !strings.Contains(err.Error(), "bot challenge") {
				t.Fatalf("JSON() = %v, want a bot challenge error", err)
			}
			if rec.hitCount() != 1 {
				t.Errorf("hitCount = %d, want 1", rec.hitCount())
			}
		})
	}
}

// An HTML 429 to a plain GET is a web host's rate limit and is retried.
func TestGet_HTML429IsStillRetried(t *testing.T) {
	rec := &recorder{}
	c := challengeClient(t, func(w http.ResponseWriter, _ *http.Request) {
		defer rec.record()()
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	if _, err := c.Get(context.Background(), "workday", "https://vendor.example.test/jobs"); err == nil {
		t.Fatal("Get() = nil error, want the 429")
	}
	if rec.hitCount() != 3 {
		t.Errorf("hitCount = %d, want 3 attempts", rec.hitCount())
	}
}

// JSON posts its body with JSON headers, and reaches a configured company host.
func TestJSON_PostsWithJSONHeadersToACompanyHost(t *testing.T) {
	var method, accept, contentType, body string
	c := challengeClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		method, accept, contentType, body = r.Method, r.Header.Get("Accept"), r.Header.Get("Content-Type"), string(b)
		_, _ = w.Write([]byte(`{}`))
	})
	if _, err := c.JSON(
		context.Background(),
		"workday",
		"https://careers.acme.example.test/jobs",
		[]byte(`{"a":1}`),
	); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || accept != "application/json" || contentType != "application/json" ||
		body != `{"a":1}` {
		t.Errorf("got %s Accept=%q Content-Type=%q body=%q", method, accept, contentType, body)
	}
	if _, err := c.JSON(context.Background(), "workday", "https://careers.other.example.test/jobs", nil); err == nil {
		t.Error("JSON(unconfigured company host) = nil error, want the allowlist to refuse it")
	}
}

// --- T015: timeout and body cap --------------------------------------------

func TestGet_PerRequestTimeoutFailsAtConfiguredBound(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewTLSServer(slowHandler(rec, 2*time.Second))
	defer srv.Close()

	ft := newFakeTransport(map[string]string{"lever.example.test": realAddrOf(srv)})
	run := fastRun()
	run.RequestTimeout = 100 * time.Millisecond
	run.MaxAttempts = 1 // isolate the single-attempt timeout from retries
	limits := newFixtureLimits(run, SourceLimit{
		Key: "lever", Kind: "ats", Host: "lever.example.test",
		Rate: Rate{Requests: 100, Per: time.Millisecond}, Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	start := time.Now()
	_, err := c.Get(context.Background(), "lever", "https://lever.example.test/jobs")
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("Get() = nil error, want a timeout for a source that never answers in time")
	}
	if elapsed > time.Second {
		t.Errorf("Get() took %s, want failing near the 100ms request_timeout, not the handler's 2s delay", elapsed)
	}
}

// getBody serves an n-byte body through the shared client and returns what Get read.
func getBody(t *testing.T, n int) []byte {
	t.Helper()
	payload := []byte(strings.Repeat("x", n))
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	t.Cleanup(srv.Close)

	ft := newFakeTransport(map[string]string{"getonbrd.example.test": realAddrOf(srv)})
	run := fastRun()
	run.RequestTimeout = 5 * time.Second
	limits := newFixtureLimits(run, SourceLimit{
		Key: "getonbrd", Kind: "board", Host: "getonbrd.example.test",
		Rate: Rate{Requests: 100, Per: time.Millisecond}, Attribution: "Get on Board", Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	body, err := c.Get(context.Background(), "getonbrd", "https://getonbrd.example.test/jobs")
	if err != nil && !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Get() = %v, want nil or ErrTooLarge", err)
	}
	if errors.Is(err, ErrTooLarge) {
		return nil
	}
	return body
}

// A reply over the cap is an error of its own, never a truncated body that
// later fails to decode; a reply of exactly the cap is read whole.
func TestGet_OverLongBodyIsTooLarge(t *testing.T) {
	if body := getBody(t, maxResponseBytes+4096); body != nil {
		t.Errorf("len(body) = %d, want ErrTooLarge and no body", len(body))
	}
	if body := getBody(t, maxResponseBytes); len(body) != maxResponseBytes {
		t.Errorf("len(body) = %d, want exactly %d", len(body), maxResponseBytes)
	}
}

// TestGet_LargeGreenhouseBoardReadWhole: real Greenhouse boards with
// content=true reply with 2.5 to 4.9 MB (dev ingest, 2026-12-05); the old
// 2 MiB cap cut them and the reply failed to decode.
func TestGet_LargeGreenhouseBoardReadWhole(t *testing.T) {
	const n = 5 << 20 // over the old 2 MiB cap and the largest board seen
	if body := getBody(t, n); len(body) != n {
		t.Errorf("len(body) = %d, want %d: a 5 MiB board reply must be read whole", len(body), n)
	}
}

func TestGet_EveryRequestCarriesTheContact(t *testing.T) {
	var mu sync.Mutex
	var gotUA string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotUA = r.Header.Get("User-Agent")
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ft := newFakeTransport(map[string]string{"greenhouse.example.test": realAddrOf(srv)})
	run := fastRun()
	run.UserAgentContact = "hola@techlatam.dev"
	limits := newFixtureLimits(run, SourceLimit{
		Key: "greenhouse", Kind: "ats", Host: "greenhouse.example.test",
		Rate: Rate{Requests: 100, Per: time.Millisecond}, Enabled: true,
	})
	c := NewClient(limits)
	c.httpClient.Transport = ft

	if _, err := c.Get(context.Background(), "greenhouse", "https://greenhouse.example.test/jobs"); err != nil {
		t.Fatalf("Get() = %v, want nil", err)
	}
	mu.Lock()
	ua := gotUA
	mu.Unlock()
	if !strings.Contains(ua, run.UserAgentContact) {
		t.Errorf("User-Agent %q does not contain the configured contact %q", ua, run.UserAgentContact)
	}
}

// --- T020: a posting's own URL is not fetchable (SSRF boundary) -----------

// TestGet_PostingEmbeddedURLsRefusedForEverySourceKey builds, for every
// configured source key, a fixture posting whose body names two URLs an
// adapter might be tempted to follow: one on a host that simply is not
// this client's own configured host (an off-list ATS or board), and one
// on a classic SSRF target, a link-local address real cloud metadata
// services use. Both must be refused before any dial, for every key, and
// the positive control -- the posting's own source host -- must still
// succeed in the same test, so a client that refuses everything cannot
// pass (this work package's non-negotiable rule).
func TestGet_PostingEmbeddedURLsRefusedForEverySourceKey(t *testing.T) {
	type fixture struct {
		sourceKey string
		ownHost   string
	}
	fixtures := []fixture{
		{"greenhouse", "greenhouse.example.test"},
		{"lever", "lever.example.test"},
		{"ashby", "ashby.example.test"},
		{"getonbrd", "getonbrd.example.test"},
	}

	recs := make(map[string]*recorder, len(fixtures))
	routes := make(map[string]string, len(fixtures))
	sources := make([]SourceLimit, 0, len(fixtures))
	for _, f := range fixtures {
		rec := &recorder{}
		srv := httptest.NewTLSServer(okHandler(rec))
		defer srv.Close()
		recs[f.sourceKey] = rec
		routes[f.ownHost] = realAddrOf(srv)
		sources = append(sources, SourceLimit{
			Key: f.sourceKey, Kind: "ats", Host: f.ownHost,
			Rate: Rate{Requests: 100, Per: time.Millisecond}, Enabled: true,
		})
	}
	// Neither malicious URL's host is routed: a dial attempt against
	// either would hit fakeTransport's refusal, proving it was never
	// reached even if checkAllowed had a bug.
	ft := newFakeTransport(routes)
	limits := newFixtureLimits(fastRun(), sources...)
	c := NewClient(limits)
	c.httpClient.Transport = ft

	for _, f := range fixtures {
		t.Run(f.sourceKey, func(t *testing.T) {
			// A URL taken from a posting body, pointing at a board or ATS
			// that simply is not this client's own configured host.
			offList := "https://attacker-controlled.example.test/evil"
			// A URL taken from a posting body, pointing at a plausible
			// internal address (AWS's instance-metadata service is the
			// canonical real-world SSRF target at this exact address).
			// https, not http, so this case is refused by the allowlist's
			// host check, as T020 intends, rather than by the earlier
			// scheme check.
			internal := "https://169.254.169.254/latest/meta-data/"
			// A loopback address: the other classic SSRF target, also
			// refused by the host check rather than the scheme check.
			loopback := "https://127.0.0.1/admin"

			before := ft.dialCount()
			if _, err := c.Get(context.Background(), f.sourceKey, offList); err == nil {
				t.Errorf("Get(%s, off-list posting URL) = nil error, want a rejection", f.sourceKey)
			}
			if _, err := c.Get(context.Background(), f.sourceKey, internal); err == nil {
				t.Errorf("Get(%s, link-local posting URL) = nil error, want a rejection", f.sourceKey)
			}
			if _, err := c.Get(context.Background(), f.sourceKey, loopback); err == nil {
				t.Errorf("Get(%s, loopback posting URL) = nil error, want a rejection", f.sourceKey)
			}
			if ft.dialCount() != before {
				t.Errorf("dialCount changed from %d to %d: a posting-embedded URL must never be dialed",
					before, ft.dialCount())
			}

			// Positive control, same fixture: the source's own host still succeeds.
			ownURL := "https://" + f.ownHost + "/jobs"
			if _, err := c.Get(context.Background(), f.sourceKey, ownURL); err != nil {
				t.Errorf("Get(%s, its own host) = %v, want nil", f.sourceKey, err)
			}
			if recs[f.sourceKey].hitCount() != 1 {
				t.Errorf("hitCount for %s = %d, want 1", f.sourceKey, recs[f.sourceKey].hitCount())
			}
		})
	}
}

// --- supporting sanity: parseRetryAfter and backoff ------------------------

func TestParseRetryAfter_SecondsAndDate(t *testing.T) {
	if got := parseRetryAfter(""); got != 0 {
		t.Errorf("parseRetryAfter(%q) = %s, want 0", "", got)
	}
	if got := parseRetryAfter("5"); got != 5*time.Second {
		t.Errorf("parseRetryAfter(%q) = %s, want 5s", "5", got)
	}
	future := time.Now().Add(3 * time.Second).UTC().Format(http.TimeFormat)
	got := parseRetryAfter(future)
	if got <= 0 || got > 4*time.Second {
		t.Errorf("parseRetryAfter(%q) = %s, want roughly 3s", future, got)
	}
}

func TestBackoff_GrowsWithAttempt(t *testing.T) {
	first := backoff(1)
	fifth := backoff(5)
	if first >= fifth {
		t.Errorf("backoff(1) = %s, backoff(5) = %s; want growth with attempt", first, fifth)
	}
}

// TestGet_RateNeverExceededAfterIdle: a pause refills a token bucket; with a bucket the size of the published rate,
// the batch after the pause got that many requests at once plus the refill, double the rate in one window.
func TestGet_RateNeverExceededAfterIdle(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewTLSServer(okHandler(rec))
	defer srv.Close()

	ft := newFakeTransport(map[string]string{"getonbrd.example.test": realAddrOf(srv)})
	const requests = 4
	const per = 600 * time.Millisecond
	warmConnections(t, ft, "https://getonbrd.example.test/warm", 2*requests)

	run := fastRun()
	run.GlobalConcurrency, run.PerHostConcurrency = 50, 50
	c := NewClient(newFixtureLimits(run, SourceLimit{
		Key: "getonbrd", Kind: "board", Host: "getonbrd.example.test",
		Rate: Rate{Requests: requests, Per: per}, Attribution: "Get on Board", Enabled: true,
	}))
	c.httpClient.Transport = ft

	time.Sleep(per + per/2) // idle: the bucket refills
	rec.reset()
	ft.resetSent()
	// The bucket holds one token now, no more: the k-th request leaves no earlier than idleEnd+k*interval.
	idleEnd := time.Now()

	var wg sync.WaitGroup
	for range 2 * requests {
		wg.Go(func() { _, _ = c.Get(context.Background(), "getonbrd", "https://getonbrd.example.test/jobs") })
	}
	wg.Wait()

	assertNeverGrantedEarly(t, ft.sentTimes(), idleEnd, per/requests)
}
