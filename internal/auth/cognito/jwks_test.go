package cognito

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

func fetch(t *testing.T, s *jwksServer) (map[string]*rsa.PublicKey, error) {
	t.Helper()
	return fetchKeys(context.Background(), s.Client(), s.URL)
}

func TestFetchKeysAcceptsRSA(t *testing.T) {
	k := genKey(t, 2048)
	s := newJWKSServer(t, rsaJWK("a", &k.PublicKey))
	keys, err := fetch(t, s)
	if err != nil || len(keys) != 1 || keys["a"] == nil {
		t.Fatalf("keys=%v err=%v", keys, err)
	}
}

func TestFetchKeysRejects(t *testing.T) {
	good := genKey(t, 2048)
	small := genKey(t, 1024)
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ecJWK := map[string]any{
		"kid": "ec", "kty": "EC", "use": "sig", "crv": "P-256",
		"x": base64.RawURLEncoding.EncodeToString(ec.X.Bytes()),
		"y": base64.RawURLEncoding.EncodeToString(ec.Y.Bytes()),
	}
	// An EC key that also carries RSA-looking n and e must still be refused: kty decides.
	ecAsRSA := rsaJWK("ec2", &good.PublicKey)
	ecAsRSA["kty"] = "EC"
	encOnly := rsaJWK("enc", &good.PublicKey)
	encOnly["use"] = "enc"
	bigExp := rsaJWK("bige", &good.PublicKey)
	bigExp["e"] = base64.RawURLEncoding.EncodeToString([]byte{1, 0, 0, 0, 0}) // 2^32
	cases := map[string]map[string]any{
		"EC key": ecJWK, "EC key with RSA fields": ecAsRSA, "1024-bit key": rsaJWK("small", &small.PublicKey),
		"use=enc": encOnly, "huge exponent": bigExp,
	}
	for name, k := range cases {
		t.Run(name, func(t *testing.T) {
			if keys, err := fetch(t, newJWKSServer(t, k)); err == nil {
				t.Fatalf("accepted: %v", keys)
			}
		})
	}
}

func TestFetchKeysSkipsBadKeepsGood(t *testing.T) {
	good, small := genKey(t, 2048), genKey(t, 1024)
	s := newJWKSServer(t, rsaJWK("small", &small.PublicKey), rsaJWK("good", &good.PublicKey))
	keys, err := fetch(t, s)
	if err != nil || len(keys) != 1 || keys["good"] == nil {
		t.Fatalf("keys=%v err=%v", keys, err)
	}
}

func TestFetchKeysEmptyAndNon200(t *testing.T) {
	s := newJWKSServer(t)
	if _, err := fetch(t, s); err == nil {
		t.Fatal("empty key set accepted")
	}
	k := genKey(t, 2048)
	s.set(http.StatusInternalServerError, rsaJWK("a", &k.PublicKey))
	if keys, err := fetch(t, s); err == nil {
		t.Fatalf("500 accepted with %d keys", len(keys))
	}
}

// An endless body must be cut off at the limit, not read until the timeout.
func TestFetchKeysStopsReadingAtLimit(t *testing.T) {
	s := newJWKSServer(t)
	s.stream = true
	if _, err := fetch(t, s); err == nil {
		t.Fatal("endless body accepted")
	}
	if n := s.sent.Load(); n > 8<<20 {
		t.Fatalf("client let the server send %d bytes", n)
	}
}

// The padding keeps the JSON valid after truncation, so only the size check can refuse it.
func TestFetchKeysBodyLimit(t *testing.T) {
	k := genKey(t, 2048)
	for name, pad := range map[string]int{"just over 64 KiB": 64<<10 + 1, "3 MB": 3 << 20} {
		t.Run(name, func(t *testing.T) {
			s := newJWKSServer(t, rsaJWK("a", &k.PublicKey))
			s.pad = pad
			if keys, err := fetch(t, s); err == nil {
				t.Fatalf("accepted %d keys", len(keys))
			}
		})
	}
	s := newJWKSServer(t, rsaJWK("a", &k.PublicKey))
	s.pad = 8 << 10
	if _, err := fetch(t, s); err != nil {
		t.Fatalf("a small padded body must pass: %v", err)
	}
}

// A client that disconnects on a cold start must not make the shared fetch fail for everyone else.
func TestFetchKeysSurvivesCancelledContext(t *testing.T) {
	k := genKey(t, 2048)
	s := newJWKSServer(t, rsaJWK("a", &k.PublicKey))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	keys, err := fetchKeys(ctx, s.Client(), s.URL)
	if err != nil || keys["a"] == nil {
		t.Fatalf("cancelled request context aborted the fetch: keys=%v err=%v", keys, err)
	}
	kc := cacheFor(newJWKSServer(t, rsaJWK("a", &k.PublicKey)), &clock{testNow})
	if got, err := kc.get(ctx, "a"); err != nil || got == nil {
		t.Fatalf("cache.get with a cancelled context: got=%v err=%v", got, err)
	}
}

// A key server that never answers must end at the fetch limit, not hold the request (and the cache lock) open.
// The server would answer with valid keys after 8 s, so a fetch with no limit succeeds and fails this test.
// This test takes about 5 s: the limit is a constant and has no injected value.
func TestFetchKeysEndsAtTheFetchLimitWhenTheServerNeverAnswers(t *testing.T) {
	k := genKey(t, 2048)
	body, err := json.Marshal(map[string]any{"keys": []map[string]any{rsaJWK("a", &k.PublicKey)}})
	if err != nil {
		t.Fatal(err)
	}
	const lateAnswer = 8 * time.Second
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done(): // the client gave up
		case <-time.After(lateAnswer):
			_, _ = w.Write(body)
		}
	}))
	t.Cleanup(srv.Close)

	start := time.Now()
	keys, err := fetchKeys(context.Background(), srv.Client(), srv.URL)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatalf("a server that never answered gave keys %v after %v", keys, elapsed)
	}
	if elapsed < fetchTimeout-time.Second || elapsed > fetchTimeout+2*time.Second {
		t.Fatalf("fetch ended after %v, want about %v", elapsed, fetchTimeout)
	}
}

// cmd/api builds the verifier with no HTTPClient (the default client, which
// has no timeout of its own): the key fetch still ends at fetchTimeout.
func TestNilHTTPClientFetchEndsAtTheFetchLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done() // never answers
	}))
	t.Cleanup(srv.Close)
	v := New(Config{Region: "us-east-1", UserPoolID: "p", AppClientID: "c", jwksURL: srv.URL})

	start := time.Now()
	_, err := v.keys.get(context.Background(), "any")
	if elapsed := time.Since(
		start,
	); err == nil || elapsed < fetchTimeout-time.Second ||
		elapsed > fetchTimeout+2*time.Second {
		t.Fatalf("get = %v after %v, want an error at about %v", err, elapsed, fetchTimeout)
	}
}

// A redirect is not an answer, even when its body is a valid key set.
func TestFetchKeysRefusesRedirectStatusesWithAValidBody(t *testing.T) {
	k := genKey(t, 2048)
	for _, code := range []int{
		http.StatusMovedPermanently, http.StatusFound, http.StatusNotModified,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect,
	} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			s := newJWKSServer(t, rsaJWK("a", &k.PublicKey))
			s.set(code, rsaJWK("a", &k.PublicKey))
			if keys, err := fetch(t, s); err == nil {
				t.Fatalf("status %d accepted with %d keys", code, len(keys))
			}
		})
	}
}

func cacheFor(s *jwksServer, c *clock) *keyCache { return newKeyCache(s.Client(), s.URL, c.now) }

func TestCacheLazyFetchThenHeld(t *testing.T) {
	k := genKey(t, 2048)
	s := newJWKSServer(t, rsaJWK("a", &k.PublicKey))
	kc := cacheFor(s, &clock{testNow})
	for range 3 {
		if got, err := kc.get(context.Background(), "a"); err != nil || got == nil {
			t.Fatalf("got=%v err=%v", got, err)
		}
	}
	if h := s.hits.Load(); h != 1 {
		t.Fatalf("hits=%d, want 1", h)
	}
}

func TestCacheUnknownKidFloodFetchesOnce(t *testing.T) {
	k := genKey(t, 2048)
	s := newJWKSServer(t, rsaJWK("a", &k.PublicKey))
	kc := cacheFor(s, &clock{testNow})
	for i := range 1000 {
		_, err := kc.get(context.Background(), fmt.Sprintf("random-%d", i))
		if !errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatalf("err=%v", err)
		}
	}
	if h := s.hits.Load(); h != 1 {
		t.Fatalf("hits=%d, want 1 (NFR-004)", h)
	}
}

// Many requests at once: a slow server keeps the first fetch in flight while the rest arrive, so any gap in the
// lock lets more than one of them through (NFR-004).
func TestCacheConcurrentUnknownKidFloodFetchesOnce(t *testing.T) {
	k := genKey(t, 2048)
	s := newJWKSServer(t, rsaJWK("a", &k.PublicKey))
	s.delay = 100 * time.Millisecond
	kc := cacheFor(s, &clock{testNow})
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range 200 {
		wg.Go(func() {
			<-start
			kid := fmt.Sprintf("random-%d", i)
			if _, err := kc.get(context.Background(), kid); !errors.Is(err, auth.ErrUnauthenticated) {
				t.Errorf("err=%v", err)
			}
		})
	}
	close(start)
	wg.Wait()
	if h := s.hits.Load(); h != 1 {
		t.Fatalf("hits=%d, want 1 (NFR-004)", h)
	}
}

func TestCacheFailedFetchNotRetriedUntilInterval(t *testing.T) {
	s := newJWKSServer(t)
	s.set(http.StatusInternalServerError)
	clk := &clock{testNow}
	kc := cacheFor(s, clk)
	for range 3 {
		if _, err := kc.get(context.Background(), "a"); !errors.Is(err, auth.ErrUnavailable) {
			t.Fatalf("err=%v, want ErrUnavailable", err)
		}
	}
	if h := s.hits.Load(); h != 1 {
		t.Fatalf("hits=%d, want 1: a failed fetch was retried", h)
	}
	k := genKey(t, 2048)
	s.set(http.StatusOK, rsaJWK("a", &k.PublicKey))
	clk.t = clk.t.Add(59 * time.Second)
	if _, err := kc.get(context.Background(), "a"); !errors.Is(err, auth.ErrUnavailable) || s.hits.Load() != 1 {
		t.Fatalf("refetched at 59 s: err=%v hits=%d", err, s.hits.Load())
	}
	clk.t = clk.t.Add(2 * time.Second)
	if _, err := kc.get(context.Background(), "a"); err != nil || s.hits.Load() != 2 {
		t.Fatalf("recovery at 61 s: err=%v hits=%d", err, s.hits.Load())
	}
}

func TestCacheRotation(t *testing.T) {
	a, b := genKey(t, 2048), genKey(t, 2048)
	s := newJWKSServer(t, rsaJWK("a", &a.PublicKey))
	clk := &clock{testNow}
	kc := cacheFor(s, clk)
	if _, err := kc.get(context.Background(), "a"); err != nil {
		t.Fatal(err)
	}
	s.set(http.StatusOK, rsaJWK("a", &a.PublicKey), rsaJWK("b", &b.PublicKey))
	clk.t = clk.t.Add(59 * time.Second)
	if _, err := kc.get(context.Background(), "b"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("at 59 s err=%v", err)
	}
	clk.t = clk.t.Add(2 * time.Second)
	if _, err := kc.get(context.Background(), "b"); err != nil {
		t.Fatalf("at 61 s err=%v", err)
	}
}

// A failed refresh must not throw away keys already held.
func TestCacheKeepsKeysWhenRefreshFails(t *testing.T) {
	a := genKey(t, 2048)
	s := newJWKSServer(t, rsaJWK("a", &a.PublicKey))
	clk := &clock{testNow}
	kc := cacheFor(s, clk)
	if _, err := kc.get(context.Background(), "a"); err != nil {
		t.Fatal(err)
	}
	s.set(http.StatusInternalServerError)
	clk.t = clk.t.Add(2 * time.Minute)
	if _, err := kc.get(context.Background(), "unknown"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("err=%v", err)
	}
	if _, err := kc.get(context.Background(), "a"); err != nil {
		t.Fatalf("held key lost: %v", err)
	}
}
