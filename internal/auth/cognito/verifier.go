// Package cognito verifies Cognito ID tokens locally against the user pool's signing keys.
package cognito

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

const leeway = 60 * time.Second

// googleProvider is the providerName Cognito gives the Google identity provider, and the prefix of the user name it
// gives a Google user (`Google_<id>`).
const googleProvider = "Google"

var _ auth.Verifier = (*Verifier)(nil)

// reasons maps the jwt sentinels to fixed short texts, so an error never carries jwt's own message (which can
// quote token content). The first match wins.
var reasons = []struct {
	err  error
	text string
}{
	{jwt.ErrTokenExpired, "token expired"},
	{jwt.ErrTokenNotValidYet, "token not yet valid"},
	{jwt.ErrTokenUsedBeforeIssued, "token not yet valid"},
	{jwt.ErrTokenInvalidIssuer, "wrong issuer"},
	{jwt.ErrTokenInvalidAudience, "wrong audience"},
	{jwt.ErrTokenSignatureInvalid, "bad signature"},
	{jwt.ErrTokenMalformed, "malformed token"},
	{jwt.ErrTokenUnverifiable, "unverifiable token"},
}

// Config is everything the verifier needs. The issuer and the JWKS URL are derived from Region and UserPoolID
// only; nothing in a request or token can change them.
type Config struct {
	Region      string
	UserPoolID  string
	AppClientID string
	HTTPClient  *http.Client
	Now         func() time.Time

	jwksURL string // tests only: unexported, so no other package can point the fetch elsewhere
}

// Verifier implements auth.Verifier for Cognito ID tokens.
type Verifier struct {
	parser *jwt.Parser
	keys   *keyCache
}

// New builds a verifier. A nil HTTPClient or Now falls back to http.DefaultClient and time.Now.
func New(cfg Config) *Verifier {
	issuer := "https://cognito-idp." + cfg.Region + ".amazonaws.com/" + cfg.UserPoolID
	url := issuer + "/.well-known/jwks.json"
	if cfg.jwksURL != "" {
		url = cfg.jwksURL
	}
	now, client := cfg.Now, cfg.HTTPClient
	if now == nil {
		now = time.Now
	}
	client = noRedirects(client)
	return &Verifier{
		keys: newKeyCache(client, url, now),
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{"RS256"}),
			jwt.WithIssuer(issuer),
			jwt.WithAudience(cfg.AppClientID),
			jwt.WithLeeway(leeway),
			jwt.WithExpirationRequired(),
			jwt.WithIssuedAt(),
			jwt.WithTimeFunc(now),
		),
	}
}

// noRedirects returns a copy of c (the default client when nil) that never follows a redirect: a 3xx from the
// JWKS host is then a non-200 and is refused. The caller's client is not modified.
func noRedirects(c *http.Client) *http.Client {
	if c == nil {
		c = http.DefaultClient
	}
	cp := *c
	cp.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &cp
}

func reasonFor(err error) string {
	for _, r := range reasons {
		if errors.Is(err, r.err) {
			return r.text
		}
	}
	return "invalid token"
}

// Verify checks the bearer and returns its claims. Errors wrap auth.ErrUnauthenticated or auth.ErrUnavailable
// and never contain claim values.
func (v *Verifier) Verify(ctx context.Context, bearer string) (auth.Claims, error) {
	if strings.Count(bearer, ".") != 2 {
		return auth.Claims{}, fmt.Errorf("%w: not a JWT", auth.ErrUnauthenticated)
	}
	mc := jwt.MapClaims{}
	_, err := v.parser.ParseWithClaims(bearer, mc, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, errors.New("missing kid")
		}
		return v.keys.get(ctx, kid)
	})
	if err != nil {
		if errors.Is(err, auth.ErrUnavailable) {
			return auth.Claims{}, fmt.Errorf("%w: signing keys unavailable", auth.ErrUnavailable)
		}
		return auth.Claims{}, fmt.Errorf("%w: %s", auth.ErrUnauthenticated, reasonFor(err))
	}
	return claimsFrom(mc)
}

func claimsFrom(mc jwt.MapClaims) (auth.Claims, error) {
	if use, _ := mc["token_use"].(string); use != "id" {
		return auth.Claims{}, fmt.Errorf("%w: not an ID token", auth.ErrUnauthenticated)
	}
	sub, _ := mc["sub"].(string)
	if sub == "" {
		return auth.Claims{}, fmt.Errorf("%w: missing subject", auth.ErrUnauthenticated)
	}
	email, _ := mc["email"].(string)
	name, _ := mc["name"].(string) // a non-string claim counts as absent
	// cognito:username is the sub for native users and "<provider>_<id>" (google_123) for federated ones; account
	// deletion needs it, and may be empty (the deleter refuses an empty one).
	username, _ := mc["cognito:username"].(string)
	// origin_jti is the id of the sign-in the token descends from: constant across refresh-token renewals.
	sessionID, _ := mc["origin_jti"].(string)
	c := auth.Claims{SessionID: sessionID,
		Subject: sub, Username: username, Email: email, EmailVerified: isTrue(mc["email_verified"]),
		Name:       auth.CleanDisplayName(name),
		ExternalID: googleID(mc["identities"], username),
	}
	if groups, ok := mc["cognito:groups"].([]any); ok {
		for _, g := range groups {
			if s, ok := g.(string); ok {
				c.Groups = append(c.Groups, s)
			}
		}
	}
	return c, nil
}

// googleID is the person's Google account id: the userId of the Google entry of the identities claim (a list, which
// some flows send as its JSON text), or else the part of a `Google_<id>` user name after the prefix. Empty when the
// token has neither (a native account).
func googleID(identities any, username string) string {
	var entries []any

	switch v := identities.(type) {
	case []any:
		entries = v
	case string:
		if json.Unmarshal([]byte(v), &entries) != nil {
			entries = nil
		}
	}

	for _, e := range entries {
		m, _ := e.(map[string]any)
		if name, _ := m["providerName"].(string); name == googleProvider {
			if id, _ := m["userId"].(string); id != "" {
				return id
			}
		}
	}

	if id, ok := strings.CutPrefix(username, googleProvider+"_"); ok {
		return id
	}

	return ""
}

// isTrue accepts the bool Cognito sends and the string "true" some flows produce.
func isTrue(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "true"
	}
	return false
}
