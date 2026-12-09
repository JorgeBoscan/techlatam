package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	testSite = "https://site.test"
	testAPI  = "https://api.test"
	testMCP  = "https://mcp.test/mcp"
	// The RFC 7636 appendix B pair.
	rfcVerifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	rfcChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
)

var migrateOnce sync.Once

type clock struct{ t time.Time }

type env struct {
	svc  *Service
	pool *pgxpool.Pool
	clk  *clock
	toks *auth.Tokens
}

// testPool resets TEST_DATABASE_URL to the migrated schema once per test binary. Skips when it is unset.
// ponytail: fifth copy of this helper; extract a testdb package when the next package needs it.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	t.Cleanup(pool.Close)

	migrateOnce.Do(func() {
		for _, q := range []string{"DROP SCHEMA public CASCADE", "CREATE SCHEMA public"} {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}

		// #nosec G204 G702 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
		cmd := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "../store/migrations", "postgres", dsn, "up")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("apply migrations: %v\n%s", err, out)
		}
	})

	if _, err := pool.Exec(ctx, "TRUNCATE users, oauth_clients CASCADE"); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	return pool
}

func (c *clock) now() time.Time { return c.t }

func newEnv(t *testing.T) *env {
	t.Helper()

	pool := testPool(t)
	q := store.New(pool)
	svc := New(pool, Config{
		APIURL:               testAPI + "/",
		SiteURL:              testSite + "/",
		MCPURL:               testMCP,
		AccessTTL:            time.Hour,
		RefreshTTL:           720 * time.Hour,
		CodeTTL:              time.Minute,
		RequestTTL:           10 * time.Minute,
		UnusedClientTTL:      24 * time.Hour,
		RegistrationsPerHour: 100,
	})
	clk := &clock{t: time.Now()}
	svc.now = clk.now

	return &env{svc: svc, pool: pool, clk: clk, toks: auth.NewTokens(q)}
}

func (e *env) user(t *testing.T, status string) auth.Identity {
	t.Helper()

	id := uuid.New()
	if _, err := e.pool.Exec(
		context.Background(),
		`INSERT INTO users (id, email, status) VALUES ($1, $2, $3)`,
		id,
		id.String()+"@example.test",
		status,
	); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	return auth.Identity{UserID: id, Method: auth.MethodSession, Status: auth.Status(status)}
}

func (e *env) client(t *testing.T, redirects ...string) Client {
	t.Helper()

	if len(redirects) == 0 {
		redirects = []string{"https://client.test/cb"}
	}

	c, err := e.svc.Register(context.Background(), RegisterRequest{ClientName: "Test client", RedirectURIs: redirects})
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	return c
}

func (e *env) authorizeParams(c Client) AuthorizeParams {
	return AuthorizeParams{
		ResponseType: "code", ClientID: c.ID, RedirectURI: c.RedirectURIs[0], CodeChallenge: rfcChallenge,
		CodeChallengeMethod: "S256", State: "st4te",
	}
}

func query(t *testing.T, loc string) url.Values {
	t.Helper()

	u, err := url.Parse(loc)
	if err != nil {
		t.Fatalf("parse %q: %v", loc, err)
	}

	return u.Query()
}

// request authorizes and returns the pending request's id.
func (e *env) request(t *testing.T, c Client) uuid.UUID {
	t.Helper()

	loc := e.svc.Authorize(context.Background(), e.authorizeParams(c))
	if !strings.HasPrefix(loc, testSite+"/oauth?request=") {
		t.Fatalf("authorize went to %q, want the consent page", loc)
	}

	return uuid.MustParse(query(t, loc).Get("request"))
}

// code runs authorize and approve and returns the code.
func (e *env) code(t *testing.T, c Client, who auth.Identity) string {
	t.Helper()

	to, err := e.svc.Approve(context.Background(), e.request(t, c), who)
	if err != nil {
		t.Fatalf("approve: %v", err)
	}

	return query(t, to).Get("code")
}

func (e *env) tokenReq(c Client, code string) TokenRequest {
	return TokenRequest{
		GrantType:    "authorization_code",
		Code:         code,
		RedirectURI:  c.RedirectURIs[0],
		ClientID:     c.ID,
		CodeVerifier: rfcVerifier,
	}
}

// tokens runs the whole flow up to the token response.
func (e *env) tokens(t *testing.T, c Client, who auth.Identity) Tokens {
	t.Helper()

	tk, err := e.svc.Exchange(context.Background(), e.tokenReq(c, e.code(t, c, who)))
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}

	return tk
}

func oauthCode(err error) string {
	var oe *Error
	if errors.As(err, &oe) {
		return oe.Code
	}

	return ""
}

func TestValidRedirect(t *testing.T) {
	good := []string{
		"https://client.test/cb", "https://client.test:8443/cb?x=1", "http://localhost:3000/cb",
		"http://127.0.0.1:5173/callback", "http://[::1]:9999/cb", "http://localhost/cb",
	}
	bad := []string{
		"",
		"javascript:alert(1)",
		"myapp://callback",
		"http://example.com/cb",
		"https://client.test/cb#frag",
		"https://client.test/cb#",
		"https://user:pw@client.test/cb",
		"/relative",
		"https:///nohost",
		"ftp://client.test/x",
		"http://localhost.evil.test/cb",
		"https://client.test/" + strings.Repeat("a", 2000),
	}

	for _, u := range good {
		if !validRedirect(u) {
			t.Errorf("validRedirect(%q) = false, want true", u)
		}
	}

	for _, u := range bad {
		if validRedirect(u) {
			t.Errorf("validRedirect(%q) = true, want false", u)
		}
	}
}

func TestVerifyPKCE_RFC7636Vector(t *testing.T) {
	if !verifyPKCE(rfcVerifier, rfcChallenge) {
		t.Fatal("the RFC 7636 appendix B pair must verify")
	}

	sum := sha256.Sum256([]byte(strings.Repeat("a", 128)))
	long := base64.RawURLEncoding.EncodeToString(sum[:])

	for name, c := range map[string]struct{ v, ch string }{
		"wrong verifier":  {"dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXl", rfcChallenge},
		"too short":       {"short", rfcChallenge},
		"too long":        {strings.Repeat("a", 129), long},
		"bad characters":  {strings.Repeat("a", 42) + "!", rfcChallenge},
		"plain challenge": {rfcVerifier, rfcVerifier},
	} {
		if verifyPKCE(c.v, c.ch) {
			t.Errorf("%s verified", name)
		}
	}
}

func TestRegister_RedirectRules(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	for name, req := range map[string]RegisterRequest{
		"custom scheme": {RedirectURIs: []string{"myapp://cb"}},
		"plain http":    {RedirectURIs: []string{"http://example.com/cb"}},
		"none":          {},
		"six": {RedirectURIs: []string{
			"https://a.test/1", "https://a.test/2", "https://a.test/3", "https://a.test/4", "https://a.test/5",
			"https://a.test/6",
		}},
		"one bad among good": {RedirectURIs: []string{"https://a.test/1", "javascript:x"}},
	} {
		if _, err := e.svc.Register(ctx, req); oauthCode(err) != CodeInvalidRedirectURI {
			t.Errorf("%s: err = %v, want %s", name, err, CodeInvalidRedirectURI)
		}
	}

	ok := []string{"https://a.test/cb"}
	for name, req := range map[string]RegisterRequest{
		"client secret auth": {RedirectURIs: ok, AuthMethod: "client_secret_basic"},
		"implicit grant":     {RedirectURIs: ok, GrantTypes: []string{"implicit"}},
		"token response":     {RedirectURIs: ok, ResponseTypes: []string{"token"}},
	} {
		if _, err := e.svc.Register(ctx, req); oauthCode(err) != CodeInvalidClientMetadata {
			t.Errorf("%s: err = %v, want %s", name, err, CodeInvalidClientMetadata)
		}
	}
}

func TestRegister_NameIsCleaned(t *testing.T) {
	e := newEnv(t)

	for in, want := range map[string]string{
		"":                        "MCP client",
		"  \u202eEvil\u202c\x00 ": "Evil",
		strings.Repeat("é", 150):  strings.Repeat("é", 100),
	} {
		c, err := e.svc.Register(
			context.Background(),
			RegisterRequest{ClientName: in, RedirectURIs: []string{"https://a.test/cb"}},
		)
		if err != nil || c.Name != want || !strings.HasPrefix(c.ID, "tlc_") || len(c.ID) != 26 {
			t.Errorf(
				"Register(%q) = %q %q, %v; want name %q and a tlc_ id of 22 characters",
				in,
				c.Name,
				c.ID,
				err,
				want,
			)
		}
	}
}

func TestRegister_HourlyCap(t *testing.T) {
	e := newEnv(t)
	e.svc.cfg.RegistrationsPerHour = 2
	e.client(t)
	e.client(t)

	_, err := e.svc.Register(context.Background(), RegisterRequest{RedirectURIs: []string{"https://a.test/cb"}})
	if oauthCode(err) != CodeTemporarilyUnavailable {
		t.Fatalf("third registration in the hour: err = %v, want %s", err, CodeTemporarilyUnavailable)
	}

	e.clk.t = e.clk.t.Add(61 * time.Minute)
	e.client(t) // the hour has passed
}

func TestRegister_PrunesOnlyUnusedClients(t *testing.T) {
	e := newEnv(t)
	used, unused := e.client(t), e.client(t)
	e.tokens(t, used, e.user(t, "active"))

	e.clk.t = e.clk.t.Add(25 * time.Hour)
	e.client(t) // registering prunes

	if _, err := e.svc.q.GetOAuthClient(context.Background(), used.ID); err != nil {
		t.Errorf("a client with a connection was pruned: %v", err)
	}

	if _, err := e.svc.q.GetOAuthClient(context.Background(), unused.ID); err == nil {
		t.Error("an unused client older than the TTL was kept")
	}
}

func TestAuthorize_Routing(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	ctx := context.Background()
	siteErr := testSite + "/oauth?error=invalid_request"

	// Mutation proof: unknown client -> our page, never the client's address.
	bad := e.authorizeParams(c)
	bad.ClientID = "tlc_unknown"
	bad.ResponseType = "token" // otherwise bad too: still our page
	if got := e.svc.Authorize(ctx, bad); got != siteErr {
		t.Errorf("unknown client went to %q, want %q", got, siteErr)
	}

	// Mutation proof: exact redirect match. A prefix, a different query and a trailing slash all fail.
	for _, r := range []string{
		"https://client.test/cb/", "https://client.test/cb?x=1", "https://client.test/c", "https://client.test", "",
	} {
		p := e.authorizeParams(c)
		p.RedirectURI = r
		p.CodeChallenge = "" // also otherwise bad
		if got := e.svc.Authorize(ctx, p); got != siteErr {
			t.Errorf("redirect %q went to %q, want %q", r, got, siteErr)
		}
	}

	for name, tc := range map[string]struct {
		edit func(*AuthorizeParams)
		want string
	}{
		"response type": {func(p *AuthorizeParams) { p.ResponseType = "token" }, CodeUnsupportedResponseType},
		"no challenge":  {func(p *AuthorizeParams) { p.CodeChallenge = "" }, CodeInvalidRequest},
		"plain method":  {func(p *AuthorizeParams) { p.CodeChallengeMethod = "plain" }, CodeInvalidRequest},
		"no method":     {func(p *AuthorizeParams) { p.CodeChallengeMethod = "" }, CodeInvalidRequest},
		"long state":    {func(p *AuthorizeParams) { p.State = strings.Repeat("s", 1001) }, CodeInvalidRequest},
		"scope":         {func(p *AuthorizeParams) { p.Scope = "admin" }, CodeInvalidScope},
		"resource":      {func(p *AuthorizeParams) { p.Resource = "https://other.test/mcp" }, CodeInvalidTarget},
	} {
		p := e.authorizeParams(c)
		tc.edit(&p)
		q := query(t, e.svc.Authorize(ctx, p))
		got := e.svc.Authorize(ctx, p)

		if !strings.HasPrefix(got, "https://client.test/cb?") || q.Get("error") != tc.want || q.Get("iss") != testAPI {
			t.Errorf("%s: went to %q, want the client's address with error=%s and iss=%s", name, got, tc.want, testAPI)
		}

		if wantState := p.State; len(wantState) <= 1000 && q.Get("state") != wantState {
			t.Errorf("%s: state = %q, want it returned", name, q.Get("state"))
		}
	}

	ok := e.authorizeParams(c)
	ok.Scope, ok.Resource = "mcp", testMCP
	if got := e.svc.Authorize(ctx, ok); !strings.HasPrefix(got, testSite+"/oauth?request=") {
		t.Errorf("valid request went to %q", got)
	}
}

func TestAuthorize_KeepsTheRegisteredQuery(t *testing.T) {
	e := newEnv(t)
	c := e.client(t, "https://client.test/cb?tenant=a")
	p := e.authorizeParams(c)
	p.ResponseType = "token"

	q := query(t, e.svc.Authorize(context.Background(), p))
	if q.Get("tenant") != "a" || q.Get("error") != CodeUnsupportedResponseType {
		t.Errorf("query = %v, want the registered tenant=a kept next to the error", q)
	}
}

func TestApproveAndDeny(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	who := e.user(t, "active")
	ctx := context.Background()

	id := e.request(t, c)

	info, err := e.svc.GetRequest(ctx, id, who)
	if err != nil || info.ClientName != "Test client" || info.RedirectHost != "client.test" || info.Loopback ||
		info.Scope != "mcp" {
		t.Fatalf("GetRequest = %+v, %v", info, err)
	}

	to, err := e.svc.Approve(ctx, id, who)
	if err != nil {
		t.Fatalf("Approve: %v", err)
	}

	q := query(t, to)
	if q.Get("code") == "" || q.Get("state") != "st4te" || q.Get("iss") != testAPI {
		t.Errorf("redirect_to = %q, want code, state and iss", to)
	}

	// A request is decided once.
	if _, err = e.svc.Approve(ctx, id, who); !errors.Is(err, ErrNotFound) {
		t.Errorf("second approve: %v, want ErrNotFound", err)
	}

	if _, err = e.svc.Deny(ctx, id, who); !errors.Is(err, ErrNotFound) {
		t.Errorf("deny after approve: %v, want ErrNotFound", err)
	}

	if _, err = e.svc.GetRequest(ctx, id, who); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetRequest after approve: %v, want ErrNotFound", err)
	}

	denied := e.request(t, c)

	to, err = e.svc.Deny(ctx, denied, who)
	if q = query(
		t,
		to,
	); err != nil || q.Get("error") != CodeAccessDenied || q.Get("state") != "st4te" ||
		q.Get("code") != "" {
		t.Errorf("Deny = %q, %v; want access_denied with state and no code", to, err)
	}

	if _, err = e.svc.Approve(ctx, denied, who); !errors.Is(err, ErrNotFound) {
		t.Errorf("approve after deny: %v, want ErrNotFound", err)
	}
}

func TestApprove_Expired(t *testing.T) {
	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")
	id := e.request(t, c)
	e.clk.t = e.clk.t.Add(11 * time.Minute)

	if _, err := e.svc.Approve(context.Background(), id, who); !errors.Is(err, ErrNotFound) {
		t.Errorf("approve after the request expired: %v, want ErrNotFound", err)
	}
}

// Mutation proofs: approve needs an active account; approve needs a website session, not a personal token.
func TestApprove_RefusesInactiveAccountsAndPersonalTokens(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	ctx := context.Background()

	for _, status := range []string{"waitlist", "paused"} {
		who := e.user(t, status)
		who.Status = auth.Status(status)

		if _, err := e.svc.Approve(ctx, e.request(t, c), who); !errors.Is(err, ErrInactive) {
			t.Errorf("%s account approve: %v, want ErrInactive", status, err)
		}
	}

	pat := e.user(t, "active")
	pat.Method = auth.MethodPersonalToken

	for name, call := range map[string]func(uuid.UUID) error{
		"approve": func(id uuid.UUID) error { _, err := e.svc.Approve(ctx, id, pat); return err },
		"deny":    func(id uuid.UUID) error { _, err := e.svc.Deny(ctx, id, pat); return err },
		"get":     func(id uuid.UUID) error { _, err := e.svc.GetRequest(ctx, id, pat); return err },
	} {
		if err := call(e.request(t, c)); !errors.Is(err, ErrNotSession) {
			t.Errorf("%s with a personal token: %v, want ErrNotSession", name, err)
		}
	}

	var n int
	decided := `SELECT count(*) FROM oauth_requests WHERE code_hash IS NOT NULL OR denied_at IS NOT NULL`
	if err := e.pool.QueryRow(ctx, decided).Scan(&n); err != nil ||
		n != 0 {
		t.Errorf("%d requests were decided by refused callers (err %v), want none", n, err)
	}
}

func TestRequestInfo_LoopbackClient(t *testing.T) {
	e := newEnv(t)
	c := e.client(t, "http://127.0.0.1:5173/cb")

	info, err := e.svc.GetRequest(context.Background(), e.request(t, c), e.user(t, "active"))
	if err != nil || !info.Loopback || info.RedirectHost != "127.0.0.1" {
		t.Errorf("GetRequest = %+v, %v; want loopback with host 127.0.0.1", info, err)
	}
}
