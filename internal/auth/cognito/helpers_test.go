package cognito

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	testRegion = "us-east-1"
	testPool   = "us-east-1_TestPool"
	testClient = "test-client-id"
	testIssuer = "https://cognito-idp.us-east-1.amazonaws.com/us-east-1_TestPool"
)

var testNow = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

// jwksServer serves a chosen key set and counts requests.
type jwksServer struct {
	*httptest.Server
	hits atomic.Int64
	mu   sync.Mutex
	keys []map[string]any
	code int
	pad  int // trailing spaces after the JSON, to test the body limit
	// delay holds every answer back, so concurrent callers overlap inside one fetch.
	delay time.Duration
	// stream makes the server answer 200 with an endless body; sent counts the bytes it managed to write.
	stream bool
	sent   atomic.Int64
}

// clock is a movable fake time source.
type clock struct{ t time.Time }

func genKey(t testing.TB, bits int) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func rsaJWK(kid string, pub *rsa.PublicKey) map[string]any {
	return map[string]any{
		"kid": kid, "kty": "RSA", "alg": "RS256", "use": "sig",
		"n": base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}
}

func streamForever(w http.ResponseWriter, r *http.Request, sent *atomic.Int64) {
	chunk := make([]byte, 64<<10)
	for r.Context().Err() == nil {
		n, err := w.Write(chunk)
		sent.Add(int64(n))
		if err != nil {
			return
		}
	}
}

func newJWKSServer(t testing.TB, keys ...map[string]any) *jwksServer {
	t.Helper()
	s := &jwksServer{keys: keys, code: http.StatusOK}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits.Add(1)
		time.Sleep(s.delay)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.stream {
			streamForever(w, r, &s.sent)
			return
		}
		w.WriteHeader(s.code) // the keys are sent even with an error status: only the status may refuse them
		body, _ := json.Marshal(map[string]any{"keys": s.keys})
		_, _ = w.Write(body)
		_, _ = fmt.Fprintf(w, "%*s", s.pad, "")
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *jwksServer) set(code int, keys ...map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code, s.keys = code, keys
}

func (c *clock) now() time.Time { return c.t }

func newTestVerifier(s *jwksServer, c *clock) *Verifier {
	return New(Config{
		Region: testRegion, UserPoolID: testPool, AppClientID: testClient,
		HTTPClient: s.Client(), Now: c.now, jwksURL: s.URL,
	})
}

// goodClaims is a valid ID token payload at testNow.
func goodClaims() jwt.MapClaims {
	return jwt.MapClaims{
		"iss": testIssuer, "aud": testClient, "token_use": "id", "sub": "sub-123",
		"email": "ana@example.com", "email_verified": true,
		"iat": testNow.Unix(), "exp": testNow.Add(time.Hour).Unix(),
	}
}

func sign(t testing.TB, m jwt.SigningMethod, key any, kid string, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(m, claims)
	tok.Header["kid"] = kid
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func mint(t testing.TB, key *rsa.PrivateKey, kid string, edit func(jwt.MapClaims)) string {
	t.Helper()
	c := goodClaims()
	if edit != nil {
		edit(c)
	}
	return sign(t, jwt.SigningMethodRS256, key, kid, c)
}
