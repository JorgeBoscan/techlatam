package cognito

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

type verifyEnv struct {
	t   testing.TB
	key *rsa.PrivateKey
	srv *jwksServer
	clk *clock
	v   *Verifier
}

func newEnv(t testing.TB) *verifyEnv {
	t.Helper()
	k := genKey(t, 2048)
	s := newJWKSServer(t, rsaJWK("k1", &k.PublicKey))
	c := &clock{testNow}
	return &verifyEnv{t: t, key: k, srv: s, clk: c, v: newTestVerifier(s, c)}
}

func (e *verifyEnv) token(edit func(jwt.MapClaims)) string { return mint(e.t, e.key, "k1", edit) }

func TestVerifyAcceptsGoodToken(t *testing.T) {
	e := newEnv(t)
	got, err := e.v.Verify(context.Background(), mint(t, e.key, "k1", func(m jwt.MapClaims) {
		m["cognito:groups"] = []string{"admins", "beta"}
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "sub-123" || got.Email != "ana@example.com" || !got.EmailVerified ||
		len(got.Groups) != 2 || got.Groups[0] != "admins" {
		t.Fatalf("claims wrong: %#v", got.Subject)
	}
}

func TestVerifyUsernameComesFromCognitoUsername(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct{ name, claim, want string }{
		{"federated", "google_123", "google_123"},
		{"native", "sub-123", "sub-123"},
		{"absent", "", ""},
	} {
		tok := mint(t, e.key, "k1", func(m jwt.MapClaims) {
			if tc.claim != "" {
				m["cognito:username"] = tc.claim
			}
		})
		got, err := e.v.Verify(context.Background(), tok)
		if err != nil || got.Username != tc.want || got.Subject != "sub-123" {
			t.Fatalf(
				"%s: Username = %q (want %q), Subject = %q, err %v",
				tc.name,
				got.Username,
				tc.want,
				got.Subject,
				err,
			)
		}
	}
}

func TestVerifyEmailVerifiedForms(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		v    any
		want bool
	}{{true, true}, {"true", true}, {false, false}, {"false", false}, {nil, false}, {1, false}} {
		tok := mint(t, e.key, "k1", func(m jwt.MapClaims) { m["email_verified"] = tc.v })
		got, err := e.v.Verify(context.Background(), tok)
		if err != nil || got.EmailVerified != tc.want {
			t.Fatalf("email_verified=%v: got %v err %v", tc.v, got.EmailVerified, err)
		}
	}
}

func TestProductionURLComesFromConfigOnly(t *testing.T) {
	v := New(Config{Region: "eu-west-1", UserPoolID: "eu-west-1_Abc", AppClientID: "c"})
	want := "https://cognito-idp.eu-west-1.amazonaws.com/eu-west-1_Abc/.well-known/jwks.json"
	if v.keys.url != want {
		t.Fatalf("url=%q", v.keys.url)
	}
}

func TestVerifyRejects(t *testing.T) {
	e := newEnv(t)
	other := genKey(t, 2048)
	pubDER, _ := x509.MarshalPKIXPublicKey(&e.key.PublicKey)
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	edit := func(f func(jwt.MapClaims)) string { return mint(t, e.key, "k1", f) }
	del := func(k string) string { return edit(func(m jwt.MapClaims) { delete(m, k) }) }
	set := func(k string, v any) string { return edit(func(m jwt.MapClaims) { m[k] = v }) }
	valid := edit(nil)
	parts := strings.Split(valid, ".")
	forged := base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"` + testIssuer + `","aud":"` + testClient +
		`","token_use":"id","sub":"admin","exp":` + fmt.Sprint(testNow.Add(time.Hour).Unix()) + `}`))
	noneTok := jwt.NewWithClaims(jwt.SigningMethodNone, goodClaims())
	noneTok.Header["kid"] = "k1"
	noneStr, _ := noneTok.SignedString(jwt.UnsafeAllowNoneSignatureType)
	cases := map[string]string{
		"alg none":               noneStr,
		"HS256 with public key":  sign(t, jwt.SigningMethodHS256, pubPEM, "k1", goodClaims()),
		"HS256 with DER key":     sign(t, jwt.SigningMethodHS256, pubDER, "k1", goodClaims()),
		"RS384 instead of RS256": sign(t, jwt.SigningMethodRS384, e.key, "k1", goodClaims()),
		"wrong issuer":           set("iss", "https://cognito-idp.us-east-1.amazonaws.com/us-east-1_Other"),
		"wrong audience":         set("aud", "someone-else"),
		"missing audience":       del("aud"),
		"access token":           set("token_use", "access"),
		"missing token_use":      del("token_use"),
		"expired by 61 s":        set("exp", testNow.Add(-61*time.Second).Unix()),
		"iat 61 s in future":     set("iat", testNow.Add(61*time.Second).Unix()),
		"missing exp":            del("exp"),
		"missing sub":            del("sub"),
		"empty sub":              set("sub", ""),
		"tampered payload":       parts[0] + "." + forged + "." + parts[2],
		"signed by another key":  mint(t, other, "k1", nil),
		"unknown kid":            mint(t, e.key, "nope", nil),
		"missing kid":            sign(t, jwt.SigningMethodRS256, e.key, "", goodClaims()),
		"empty bearer":           "",
		"one dot":                "abc.def",
		"three dots":             "a.b.c.d",
		"opaque personal token":  "tl_0123456789abcdef",
		"garbage parts":          "a.b.c",
	}
	// Fixed short reasons per jwt sentinel; the rest only need to be refused.
	wantReason := map[string]string{
		"wrong issuer": "issuer", "wrong audience": "audience", "expired by 61 s": "expired",
		"iat 61 s in future": "not yet valid", "tampered payload": "signature", "garbage parts": "malformed",
		"unknown kid": "unverifiable", "signed by another key": "signature",
	}
	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := e.v.Verify(context.Background(), tok)
			if !errors.Is(err, auth.ErrUnauthenticated) {
				t.Fatalf("err=%v, want ErrUnauthenticated", err)
			}
			assertNoLeak(t, err, tok)
			if want := wantReason[name]; want != "" && !strings.Contains(err.Error(), want) {
				t.Fatalf("err=%q, want reason %q", err, want)
			}
		})
	}
}

// Tokens that cannot be Cognito's must not cost a key fetch.
func TestVerifyNoFetchForUnusableTokens(t *testing.T) {
	e := newEnv(t)
	missingKid := sign(t, jwt.SigningMethodRS256, e.key, "", goodClaims())
	for name, tok := range map[string]string{"missing kid": missingKid, "opaque": "tl_0123", "two parts": "a.b"} {
		if _, err := e.v.Verify(context.Background(), tok); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatalf("%s: err=%v", name, err)
		}
	}
	if h := e.srv.hits.Load(); h != 0 {
		t.Fatalf("hits=%d, want 0", h)
	}
	_, err := e.v.Verify(context.Background(), "tl_0123")
	if err == nil || !strings.Contains(err.Error(), "not a JWT") {
		t.Fatalf("err=%v", err)
	}
}

func TestVerifyTimeBoundaries(t *testing.T) {
	e := newEnv(t)
	for name, edit := range map[string]func(jwt.MapClaims){
		"expired 59 s ago": func(m jwt.MapClaims) { m["exp"] = testNow.Add(-59 * time.Second).Unix() },
		"iat 59 s ahead":   func(m jwt.MapClaims) { m["iat"] = testNow.Add(59 * time.Second).Unix() },
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := e.v.Verify(context.Background(), mint(t, e.key, "k1", edit)); err != nil {
				t.Fatalf("within leeway but refused: %v", err)
			}
		})
	}
}

// assertNoLeak fails when err.Error() holds the bearer or a value from the default test claims.
func assertNoLeak(t *testing.T, err error, bearer string) {
	t.Helper()
	for _, secret := range []string{"ana@example.com", "sub-123", bearer} {
		if secret != "" && strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaks %q: %v", secret, err)
		}
	}
}

func TestVerifyErrorsHoldNoClaimValues(t *testing.T) {
	e := newEnv(t)
	tok := mint(t, e.key, "k1", func(m jwt.MapClaims) { m["token_use"] = "access" })
	_, err := e.v.Verify(context.Background(), tok)
	if !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("err=%v", err)
	}
	assertNoLeak(t, err, tok)
}

func TestVerifyOutage(t *testing.T) {
	e := newEnv(t)
	e.srv.set(500)
	for range 2 {
		tok := e.token(nil)
		_, err := e.v.Verify(context.Background(), tok)
		if !errors.Is(err, auth.ErrUnavailable) || errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatalf("err=%v, want ErrUnavailable only", err)
		}
		assertNoLeak(t, err, tok)
	}
	if h := e.srv.hits.Load(); h != 1 {
		t.Fatalf("hits=%d, want 1: failed fetch retried", h)
	}
}

// A 3xx from the JWKS host must be refused, never followed, whether the client is the default or an injected one.
func TestJWKSFetchNeverFollowsRedirects(t *testing.T) {
	k := genKey(t, 2048)
	for name, injected := range map[string]bool{"default client": false, "injected client": true} {
		t.Run(name, func(t *testing.T) {
			target := newJWKSServer(t, rsaJWK("k1", &k.PublicKey))
			redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, target.URL, http.StatusFound)
			}))
			t.Cleanup(redirect.Close)
			cfg := Config{
				Region: testRegion, UserPoolID: testPool, AppClientID: testClient,
				Now: (&clock{testNow}).now, jwksURL: redirect.URL,
			}
			var client *http.Client
			if injected {
				client = redirect.Client()
				cfg.HTTPClient = client
			}
			_, err := New(cfg).Verify(context.Background(), mint(t, k, "k1", nil))
			if !errors.Is(err, auth.ErrUnavailable) {
				t.Fatalf("err=%v, want ErrUnavailable", err)
			}
			if h := target.hits.Load(); h != 0 {
				t.Fatalf("redirect target got %d hits", h)
			}
			if client != nil && client.CheckRedirect != nil {
				t.Fatal("New mutated the caller's client")
			}
		})
	}
}

func TestVerifyUnknownKidFlood(t *testing.T) {
	e := newEnv(t)
	hdr := base64.RawURLEncoding.EncodeToString
	payload := hdr([]byte(`{"sub":"x"}`))
	for i := range 1000 {
		tok := hdr([]byte(fmt.Sprintf(`{"alg":"RS256","kid":"rnd-%d"}`, i))) + "." + payload + "." + hdr([]byte("sig"))
		if _, err := e.v.Verify(context.Background(), tok); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatalf("err=%v", err)
		}
	}
	if h := e.srv.hits.Load(); h != 1 {
		t.Fatalf("hits=%d, want 1 (NFR-004)", h)
	}
}

func TestVerifyRotation(t *testing.T) {
	e := newEnv(t)
	k2 := genKey(t, 2048)
	if _, err := e.v.Verify(context.Background(), e.token(nil)); err != nil {
		t.Fatal(err)
	}
	e.srv.set(200, rsaJWK("k1", &e.key.PublicKey), rsaJWK("k2", &k2.PublicKey))
	e.clk.t = e.clk.t.Add(61 * time.Second)
	// Tokens minted at testNow are now 61 s old; they are still valid for an hour.
	if _, err := e.v.Verify(context.Background(), mint(t, k2, "k2", nil)); err != nil {
		t.Fatalf("rotated key refused after 61 s: %v", err)
	}
}

func BenchmarkVerify(b *testing.B) {
	e := newEnv(b)
	tok := mint(b, e.key, "k1", nil)
	ctx := context.Background()
	if _, err := e.v.Verify(ctx, tok); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		if _, err := e.v.Verify(ctx, tok); err != nil {
			b.Fatal(err)
		}
	}
}

func TestVerifyExternalIDIsTheGoogleAccountID(t *testing.T) {
	e := newEnv(t)
	google := []any{map[string]any{"providerName": "Google", "userId": "1098765", "providerType": "Google"}}
	other := []any{map[string]any{"providerName": "Facebook", "userId": "555"}}
	text := `[{"userId":"1098765","providerName":"Google","primary":"true"}]`

	for _, tc := range []struct {
		name       string
		identities any
		username   string
		want       string
	}{
		{"the identities claim", google, "Google_1098765", "1098765"},
		{"the claim wins over the user name", google, "Google_other", "1098765"},
		{"the claim as JSON text", text, "x", "1098765"},
		{"a malformed claim falls back to the user name", "{not json", "Google_42", "42"},
		{"no claim: the Google_ user name", nil, "Google_42", "42"},
		{"another provider is not Google", other, "Facebook_555", ""},
		{"a native account has none", nil, "sub-123", ""},
		{"no user name has none", nil, "", ""},
	} {
		tok := mint(t, e.key, "k1", func(m jwt.MapClaims) {
			if tc.identities != nil {
				m["identities"] = tc.identities
			}

			if tc.username != "" {
				m["cognito:username"] = tc.username
			}
		})

		got, err := e.v.Verify(context.Background(), tok)
		if err != nil || got.ExternalID != tc.want {
			t.Errorf("%s: ExternalID = %q (want %q), err %v", tc.name, got.ExternalID, tc.want, err)
		}
	}
}

// Admin tier (FULL): the second factor binds to the sign-in session, which the ID token names in origin_jti. A token
// without one has no session id (the guard then never counts it as verified).
func TestVerifySessionIDIsTheOriginJTI(t *testing.T) {
	e := newEnv(t)

	with := mint(t, e.key, "k1", func(m jwt.MapClaims) { m["origin_jti"] = "session-1" })
	without := mint(t, e.key, "k1", func(m jwt.MapClaims) { delete(m, "origin_jti") })
	notText := mint(t, e.key, "k1", func(m jwt.MapClaims) { m["origin_jti"] = 42 })

	for _, tc := range []struct{ name, token, want string }{
		{"present", with, "session-1"}, {"missing", without, ""}, {"not a string", notText, ""},
	} {
		got, err := e.v.Verify(context.Background(), tc.token)
		if err != nil || got.SessionID != tc.want {
			t.Errorf("%s: SessionID = %q (want %q), err %v", tc.name, got.SessionID, tc.want, err)
		}
	}
}

func TestVerifyNameClaim(t *testing.T) {
	e := newEnv(t)

	for _, tc := range []struct {
		name  string
		claim any
		want  string
	}{
		{"plain", "Ana Pérez", "Ana Pérez"},
		{"cleaned", "  \u202eAna\u200b   Pérez ", "Ana Pérez"},
		{"absent", nil, ""},
		{"blank", " \u200b ", ""},
		{"number", 42, ""},
		{"object", map[string]any{"first": "Ana"}, ""},
		{"list", []any{"Ana"}, ""},
		{"bool", true, ""},
	} {
		tok := mint(t, e.key, "k1", func(m jwt.MapClaims) {
			if tc.claim != nil {
				m["name"] = tc.claim
			}
		})

		got, err := e.v.Verify(context.Background(), tok)
		if err != nil || got.Name != tc.want {
			t.Errorf("%s: Name = %q (want %q), err %v", tc.name, got.Name, tc.want, err)
		}
	}
}
