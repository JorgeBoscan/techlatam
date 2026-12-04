package cognito

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"sync"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

const (
	fetchTimeout   = 5 * time.Second
	maxJWKSBytes   = 64 << 10
	minModulusBits = 2048
	maxExponent    = 1 << 31
	minFetchGap    = 60 * time.Second
)

type jwk struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// keyCache holds the signing keys and refetches at most once per minInterval.
type keyCache struct {
	client      *http.Client
	url         string
	now         func() time.Time
	minInterval time.Duration

	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	lastFetch time.Time
	fetched   bool
}

// fetchKeys downloads the JWKS at url (a configured URL, never one taken from a token) and returns the usable
// RSA signature keys by kid.
func fetchKeys(ctx context.Context, client *http.Client, url string) (map[string]*rsa.PublicKey, error) {
	// The fetch is shared by every caller and cached for a minute, so it must not die with the one request that
	// triggered it (a client that disconnects on a cold start would otherwise cost everyone a minute of 503s).
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("jwks request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("jwks fetch: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jwks fetch: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxJWKSBytes))
	if err != nil {
		return nil, fmt.Errorf("jwks read: %w", err)
	}
	if len(body) >= maxJWKSBytes {
		return nil, errors.New("jwks body too large")
	}
	return parseKeys(body)
}

func parseKeys(body []byte) (map[string]*rsa.PublicKey, error) {
	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.Unmarshal(body, &set); err != nil {
		return nil, fmt.Errorf("jwks parse: %w", err)
	}
	keys := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if k.Kty != "RSA" || (k.Use != "" && k.Use != "sig") || k.Kid == "" {
			continue
		}
		if pub := k.publicKey(); pub != nil {
			keys[k.Kid] = pub
		}
	}
	if len(keys) == 0 {
		return nil, errors.New("jwks has no usable keys")
	}
	return keys, nil
}

// publicKey returns nil for a malformed, short or oversized-exponent key.
func (k jwk) publicKey() *rsa.PublicKey {
	nb, err1 := base64.RawURLEncoding.DecodeString(k.N)
	eb, err2 := base64.RawURLEncoding.DecodeString(k.E)
	if err1 != nil || err2 != nil {
		return nil
	}
	n, e := new(big.Int).SetBytes(nb), new(big.Int).SetBytes(eb)
	if n.BitLen() < minModulusBits || !e.IsInt64() || e.Int64() < 3 || e.Int64() >= maxExponent {
		return nil
	}
	return &rsa.PublicKey{N: n, E: int(e.Int64())}
}

func newKeyCache(client *http.Client, url string, now func() time.Time) *keyCache {
	return &keyCache{client: client, url: url, now: now, minInterval: minFetchGap}
}

// get returns the key for kid. A miss refetches, but only if the last fetch (successful or not) is at least
// minInterval old, so a flood of random kids or a dead endpoint costs one fetch a minute.
// ponytail: the mutex is held across the fetch, so concurrent misses wait for one fetch; fine at v0 scale.
func (c *keyCache) get(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if k, ok := c.keys[kid]; ok {
		return k, nil
	}
	if !c.fetched || c.now().Sub(c.lastFetch) >= c.minInterval {
		keys, err := fetchKeys(ctx, c.client, c.url)
		c.fetched, c.lastFetch = true, c.now()
		if err == nil {
			c.keys = keys
		} else if len(c.keys) == 0 {
			return nil, fmt.Errorf("%w: %w", auth.ErrUnavailable, err)
		}
		if k, ok := c.keys[kid]; ok {
			return k, nil
		}
	}
	if len(c.keys) == 0 {
		return nil, fmt.Errorf("%w: no signing keys held", auth.ErrUnavailable)
	}
	return nil, fmt.Errorf("%w: unknown signing key", auth.ErrUnauthenticated)
}
