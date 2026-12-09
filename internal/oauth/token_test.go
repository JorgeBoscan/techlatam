package oauth

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

func (e *env) exchange(req TokenRequest) (Tokens, error) {
	return e.svc.Exchange(context.Background(), req)
}

func (e *env) refreshReq(c Client, refresh string) TokenRequest {
	return TokenRequest{GrantType: "refresh_token", RefreshToken: refresh, ClientID: c.ID}
}

func (e *env) verify(t *testing.T, token string) error {
	t.Helper()

	id, err := e.toks.Verify(context.Background(), token)
	if err == nil && id.Admin {
		t.Fatal("an OAuth token verified as admin")
	}

	return err
}

func TestExchange_HappyPath(t *testing.T) {
	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")
	tk := e.tokens(t, c, who)

	if !strings.HasPrefix(tk.AccessToken, "tlk_") || !strings.HasPrefix(tk.RefreshToken, "tlr_") ||
		tk.ExpiresIn != 3600 {
		t.Fatalf("tokens = %+v, want tlk_ access, tlr_ refresh, 3600 s", tk)
	}

	if err := e.verify(t, tk.AccessToken); err != nil {
		t.Errorf("the issued access token does not verify: %v", err)
	}

	var name, scope, hash string
	row := `SELECT name, scope, hash FROM api_tokens WHERE client_id = $1`
	if err := e.pool.QueryRow(context.Background(), row, c.ID).
		Scan(&name, &scope, &hash); err != nil || name != "Test client" ||
		scope != "mcp" ||
		strings.Contains(hash, "tlk_") {
		t.Errorf("row = %q %q %q, %v; want the client's name, scope mcp and only a hash", name, scope, hash, err)
	}
}

func TestExchange_RefusesBadCodes(t *testing.T) {
	e := newEnv(t)
	c, other, who := e.client(t), e.client(t, "https://other.test/cb"), e.user(t, "active")

	for name, tc := range map[string]struct {
		edit func(*TokenRequest)
		want string
		wait time.Duration
	}{
		"wrong verifier": {func(r *TokenRequest) { r.CodeVerifier = strings.Repeat("a", 43) }, CodeInvalidGrant, 0},
		"wrong client":   {func(r *TokenRequest) { r.ClientID = other.ID }, CodeInvalidGrant, 0},
		"wrong redirect": {func(r *TokenRequest) { r.RedirectURI = "https://client.test/cb/" }, CodeInvalidGrant, 0},
		"unknown client": {func(r *TokenRequest) { r.ClientID = "tlc_nope" }, CodeInvalidClient, 0},
		"expired code":   {func(*TokenRequest) {}, CodeInvalidGrant, 61 * time.Second},
		"foreign resource": {
			func(r *TokenRequest) { r.Resource = "https://other.test/mcp" }, CodeInvalidTarget, 0,
		},
		"no verifier": {func(r *TokenRequest) { r.CodeVerifier = "" }, CodeInvalidRequest, 0},
	} {
		req := e.tokenReq(c, e.code(t, c, who))
		tc.edit(&req)
		e.clk.t = e.clk.t.Add(tc.wait)

		if _, err := e.exchange(req); oauthCode(err) != tc.want {
			t.Errorf("%s: err = %v, want %s", name, err, tc.want)
		}
	}

	if _, err := e.exchange(
		TokenRequest{GrantType: "password", ClientID: c.ID},
	); oauthCode(
		err,
	) != CodeUnsupportedGrantType {
		t.Errorf("password grant: %v", err)
	}

	if _, err := e.exchange(TokenRequest{ClientID: c.ID}); oauthCode(err) != CodeInvalidRequest {
		t.Errorf("no grant type: %v", err)
	}
}

func TestExchange_ResourceMayBeSent(t *testing.T) {
	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")
	req := e.tokenReq(c, e.code(t, c, who))
	req.Resource = testMCP

	if _, err := e.exchange(req); err != nil {
		t.Errorf("the right resource was refused: %v", err)
	}
}

// Mutation proof: a code works once.
func TestExchange_CodeIsSingleUse(t *testing.T) {
	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")
	req := e.tokenReq(c, e.code(t, c, who))

	if _, err := e.exchange(req); err != nil {
		t.Fatalf("first exchange: %v", err)
	}

	if _, err := e.exchange(req); oauthCode(err) != CodeInvalidGrant {
		t.Errorf("second exchange: %v, want invalid_grant", err)
	}
}

// Mutation proof: presenting a used code again revokes the connection it issued.
func TestExchange_ReplayRevokesTheFirstConnection(t *testing.T) {
	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")
	req := e.tokenReq(c, e.code(t, c, who))

	first, err := e.exchange(req)
	if err != nil {
		t.Fatalf("first exchange: %v", err)
	}

	if err = e.verify(t, first.AccessToken); err != nil {
		t.Fatalf("first token should work before the replay: %v", err)
	}

	if _, err = e.exchange(req); oauthCode(err) != CodeInvalidGrant {
		t.Fatalf("replay: %v, want invalid_grant", err)
	}

	if err = e.verify(t, first.AccessToken); err == nil {
		t.Error("the first access token still verifies after the code was replayed")
	}

	if _, err = e.exchange(e.refreshReq(c, first.RefreshToken)); oauthCode(err) != CodeInvalidGrant {
		t.Errorf("the first refresh token still works after the replay: %v", err)
	}
}

func TestExchange_RefusesAnOwnerWhoIsNoLongerActive(t *testing.T) {
	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")
	req := e.tokenReq(c, e.code(t, c, who))

	if _, err := e.pool.Exec(
		context.Background(),
		`UPDATE users SET status = 'paused' WHERE id = $1`,
		who.UserID,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := e.exchange(req); oauthCode(err) != CodeInvalidGrant {
		t.Errorf("exchange for a paused owner: %v, want invalid_grant", err)
	}
}

// Mutation proof: refresh rotates; the old refresh token stops working.
func TestRefresh_Rotates(t *testing.T) {
	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")
	first := e.tokens(t, c, who)

	second, err := e.exchange(e.refreshReq(c, first.RefreshToken))
	if err != nil || second.RefreshToken == first.RefreshToken || second.AccessToken == first.AccessToken {
		t.Fatalf("refresh = %+v, %v; want a new pair", second, err)
	}

	if err = e.verify(t, second.AccessToken); err != nil {
		t.Errorf("the new access token does not verify: %v", err)
	}

	if err = e.verify(t, first.AccessToken); err == nil {
		t.Error("the old access token still verifies after the refresh")
	}

	if _, err = e.exchange(e.refreshReq(c, first.RefreshToken)); oauthCode(err) != CodeInvalidGrant {
		t.Errorf("the old refresh token was accepted again: %v", err)
	}
}

// Mutation proof: using the previous refresh token again revokes the whole connection.
func TestRefresh_ReuseRevokesTheConnection(t *testing.T) {
	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")
	first := e.tokens(t, c, who)

	second, err := e.exchange(e.refreshReq(c, first.RefreshToken))
	if err != nil {
		t.Fatal(err)
	}

	if _, err = e.exchange(e.refreshReq(c, first.RefreshToken)); oauthCode(err) != CodeInvalidGrant {
		t.Fatalf("reuse: %v, want invalid_grant", err)
	}

	if err = e.verify(t, second.AccessToken); err == nil {
		t.Error("the connection still works after its previous refresh token was reused")
	}

	if _, err = e.exchange(e.refreshReq(c, second.RefreshToken)); oauthCode(err) != CodeInvalidGrant {
		t.Errorf("the current refresh token still works after the reuse: %v", err)
	}
}

// Mutation proof: the refresh token expires when idle.
func TestRefresh_Expires(t *testing.T) {
	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")
	first := e.tokens(t, c, who)
	e.clk.t = e.clk.t.Add(721 * time.Hour)

	if _, err := e.exchange(e.refreshReq(c, first.RefreshToken)); oauthCode(err) != CodeInvalidGrant {
		t.Errorf("refresh after the idle lifetime: %v, want invalid_grant", err)
	}
}

func TestRefresh_BoundToItsClientAndScope(t *testing.T) {
	e := newEnv(t)
	c, other, who := e.client(t), e.client(t, "https://other.test/cb"), e.user(t, "active")
	first := e.tokens(t, c, who)

	if _, err := e.exchange(e.refreshReq(other, first.RefreshToken)); oauthCode(err) != CodeInvalidGrant {
		t.Errorf("another client's refresh: %v, want invalid_grant", err)
	}

	req := e.refreshReq(c, first.RefreshToken)
	req.Scope = "admin"

	if _, err := e.exchange(req); oauthCode(err) != CodeInvalidScope {
		t.Errorf("foreign scope: %v, want invalid_scope", err)
	}

	req.Scope, req.Resource = "", "https://other.test/mcp"
	if _, err := e.exchange(req); oauthCode(err) != CodeInvalidTarget {
		t.Errorf("foreign resource: %v, want invalid_target", err)
	}
}

// Mutation proof: a revoked connection cannot refresh.
func TestRefresh_RevokedConnectionIsRefused(t *testing.T) {
	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")
	first := e.tokens(t, c, who)

	if _, err := e.pool.Exec(
		context.Background(),
		`UPDATE api_tokens SET revoked_at = now() WHERE client_id = $1`,
		c.ID,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := e.exchange(e.refreshReq(c, first.RefreshToken)); oauthCode(err) != CodeInvalidGrant {
		t.Errorf("refresh of a revoked connection: %v, want invalid_grant", err)
	}
}

func TestRefresh_RefusesAnOwnerWhoIsNoLongerActive(t *testing.T) {
	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")
	first := e.tokens(t, c, who)

	if _, err := e.pool.Exec(
		context.Background(),
		`UPDATE users SET status = 'paused' WHERE id = $1`,
		who.UserID,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := e.exchange(e.refreshReq(c, first.RefreshToken)); oauthCode(err) != CodeInvalidGrant {
		t.Errorf("refresh for a paused owner: %v, want invalid_grant", err)
	}
}

func TestRevoke(t *testing.T) {
	e := newEnv(t)
	c, other, who := e.client(t), e.client(t, "https://other.test/cb"), e.user(t, "active")
	ctx := context.Background()
	tk := e.tokens(t, c, who)

	// Another client's call, and an unknown token, do nothing and are not errors.
	for _, call := range []func() error{
		func() error { return e.svc.Revoke(ctx, tk.AccessToken, other.ID) },
		func() error { return e.svc.Revoke(ctx, "tlk_unknown", c.ID) },
	} {
		if err := call(); err != nil {
			t.Errorf("revoke: %v", err)
		}
	}

	if err := e.verify(t, tk.AccessToken); err != nil {
		t.Fatalf("a revoke by another client ended the connection: %v", err)
	}

	if err := e.svc.Revoke(ctx, tk.RefreshToken, c.ID); err != nil { // by the refresh token
		t.Fatal(err)
	}

	if err := e.verify(t, tk.AccessToken); err == nil {
		t.Error("the access token still verifies after its refresh token was revoked")
	}

	tk = e.tokens(t, c, who)
	if err := e.svc.Revoke(ctx, tk.AccessToken, c.ID); err != nil { // by the access token
		t.Fatal(err)
	}

	if _, err := e.exchange(e.refreshReq(c, tk.RefreshToken)); oauthCode(err) != CodeInvalidGrant {
		t.Errorf("refresh after revoking by access token: %v", err)
	}
}

func TestVerify_OAuthIsNeverAdminAndAdminSessionsGetNoAdminToken(t *testing.T) {
	e := newEnv(t)
	c := e.client(t)
	admin := e.user(t, "active")
	admin.Admin = true

	tk := e.tokens(t, c, admin)

	id, err := e.toks.Verify(context.Background(), tk.AccessToken)
	if err != nil || id.Admin || id.Method != auth.MethodPersonalToken || id.UserID != admin.UserID {
		t.Errorf("identity = %+v, %v; want the same user as a non-admin token identity", id, err)
	}
}

// Burning the code and issuing its connection are one transaction: a replay racing the first exchange waits for
// the link, so it always finds and revokes the connection, and no token from a replayed code stays live.
func TestExchange_ParallelReplayNeverLeavesALiveToken(t *testing.T) {
	const parallel = 8

	e := newEnv(t)
	c, who := e.client(t), e.user(t, "active")

	for range 5 {
		req := e.tokenReq(c, e.code(t, c, who))

		var (
			wg      sync.WaitGroup
			mu      sync.Mutex
			granted []Tokens
		)

		start := make(chan struct{})

		for range parallel {
			wg.Go(func() {
				<-start

				if got, err := e.exchange(req); err == nil {
					mu.Lock()
					granted = append(granted, got)
					mu.Unlock()
				}
			})
		}

		close(start)
		wg.Wait()

		for _, g := range granted {
			if e.verify(t, g.AccessToken) == nil {
				t.Fatalf("%d grants from one replayed code; one still verifies", len(granted))
			}
		}
	}
}
