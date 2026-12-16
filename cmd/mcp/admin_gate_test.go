package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/auth/totp"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/oauth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// The RFC 7636 appendix B pair.
	pkceVerifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	pkceChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
)

// gate is the real second-factor service, the real OAuth service and the real admin rule of the MCP server over one
// database, with one dev admin account that has an enrolled factor.
type gate struct {
	t       *testing.T
	pool    *pgxpool.Pool
	factor  *auth.SecondFactor
	oauth   *oauth.Service
	tokens  *auth.Tokens
	isAdmin func(context.Context, auth.Identity) bool
	admin   auth.Identity
	secret  []byte
	// confirmed is whether the enrolment was already confirmed by a first session.
	confirmed bool
}

func newGate(t *testing.T) *gate {
	t.Helper()

	_, pool := migratedPool(t)
	factor, err := auth.NewSecondFactor(pool, bytes.Repeat([]byte{3}, totp.KeyBytes))
	if err != nil {
		t.Fatal(err)
	}

	svc := oauth.New(pool, oauth.Config{
		APIURL: apiURL, SiteURL: "https://site.example.test", MCPURL: publicURL, AccessTTL: time.Hour,
		RefreshTTL: 720 * time.Hour, CodeTTL: time.Minute, RequestTTL: 10 * time.Minute,
		UnusedClientTTL: 24 * time.Hour, RegistrationsPerHour: 100,
	}).WithSecondFactor(factor)

	g := &gate{
		t: t, pool: pool, factor: factor, oauth: svc, tokens: auth.NewTokens(store.New(pool)),
		isAdmin: newAdminCheck(&config.Config{AuthMode: config.AuthModeDev}, pool,
			slog.New(slog.NewTextHandler(io.Discard, nil))),
	}

	id := uuid.New()
	if _, err = pool.Exec(context.Background(),
		`INSERT INTO users (id, email, status) VALUES ($1, $2, 'active')`, id, auth.DevAdminEmail); err != nil {
		t.Fatal(err)
	}

	g.admin = auth.Identity{UserID: id, Method: auth.MethodSession, Admin: true, Status: auth.StatusActive}

	b32, _, err := factor.StartEnrolment(context.Background(), g.admin, auth.DevAdminEmail)
	if err != nil {
		t.Fatal(err)
	}

	if g.secret, err = totp.Decode(b32); err != nil {
		t.Fatal(err)
	}

	return g
}

// session is the admin in one sign-in session. When verified, the session presents a code: the first one confirms
// the enrolment, a later one is the next step's code (inside the window, never used).
func (g *gate) session(id string, verified bool) auth.Identity {
	g.t.Helper()

	who := g.admin
	who.SessionID = id

	if !verified {
		return who
	}

	var err error
	if g.confirmed {
		err = g.factor.Verify(context.Background(), who, totp.At(g.secret, totp.Step(time.Now())+1))
	} else {
		err = g.factor.Confirm(context.Background(), who, totp.At(g.secret, totp.Step(time.Now())))
		g.confirmed = true
	}

	if err != nil {
		g.t.Fatalf("verify session %s: %v", id, err)
	}

	return who
}

// connect runs the OAuth flow as who and returns the connection's identity as the MCP server sees it, and its refresh
// token.
func (g *gate) connect(who auth.Identity) (id auth.Identity, refresh string) {
	g.t.Helper()

	ctx := context.Background()

	client, err := g.oauth.Register(ctx, oauth.RegisterRequest{
		ClientName: "gate client", RedirectURIs: []string{"https://client.test/cb"},
	})
	if err != nil {
		g.t.Fatal(err)
	}

	loc := g.oauth.Authorize(ctx, oauth.AuthorizeParams{
		ResponseType: "code", ClientID: client.ID, RedirectURI: client.RedirectURIs[0], CodeChallenge: pkceChallenge,
		CodeChallengeMethod: "S256", State: "s",
	})

	u, err := url.Parse(loc)
	if err != nil {
		g.t.Fatal(err)
	}

	request := uuid.MustParse(u.Query().Get("request"))

	to, err := g.oauth.Approve(ctx, request, who)
	if err != nil {
		g.t.Fatalf("approve: %v", err)
	}

	back, err := url.Parse(to)
	if err != nil {
		g.t.Fatal(err)
	}

	tk, err := g.oauth.Exchange(ctx, oauth.TokenRequest{
		GrantType: "authorization_code", Code: back.Query().Get("code"), RedirectURI: client.RedirectURIs[0],
		ClientID: client.ID, CodeVerifier: pkceVerifier,
	})
	if err != nil {
		g.t.Fatalf("exchange: %v", err)
	}

	id, err = g.tokens.Verify(ctx, tk.AccessToken)
	if err != nil {
		g.t.Fatal(err)
	}

	return id, tk.RefreshToken + "|" + client.ID
}

// Admin tier (FULL): FR-012 / D2 through the real services. The admin tool is offered only to a connection approved
// from a code-verified website session, and a refresh keeps the grant.
func TestAdminTool_NeedsAVerifiedApproval(t *testing.T) {
	g := newGate(t)
	ctx := context.Background()

	granted, refresh := g.connect(g.session("session-1", true))
	if !g.isAdmin(ctx, granted) {
		t.Fatal("a connection approved from a verified session, with a factor, is not an admin")
	}

	// Approved from a session that never presented a code: no grant, whatever the factor says.
	ungranted, _ := g.connect(g.session("session-2", false))
	if g.isAdmin(ctx, ungranted) {
		t.Error("a connection approved from an unverified session is an admin")
	}

	// A refresh rotates the tokens on the same connection: the grant stays.
	parts := strings.SplitN(refresh, "|", 2)

	tk, err := g.oauth.Exchange(ctx, oauth.TokenRequest{
		GrantType: "refresh_token", RefreshToken: parts[0], ClientID: parts[1],
	})
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}

	rotated, err := g.tokens.Verify(ctx, tk.AccessToken)
	if err != nil {
		t.Fatal(err)
	}

	if rotated.TokenID != granted.TokenID || !g.isAdmin(ctx, rotated) {
		t.Error("a refreshed connection lost its grant")
	}

	// A revoked connection is never an admin.
	if _, err = g.pool.Exec(ctx, `UPDATE api_tokens SET revoked_at = now()`); err != nil {
		t.Fatal(err)
	}

	if g.isAdmin(ctx, rotated) {
		t.Error("a revoked connection is an admin")
	}
}

// Admin tier (FULL): FR-012 / D2. A maintainer reset of the factor takes the admin tool away on the next check.
func TestAdminTool_RefusedAfterTheFactorIsReset(t *testing.T) {
	g := newGate(t)
	ctx := context.Background()

	granted, _ := g.connect(g.session("session-1", true))
	if !g.isAdmin(ctx, granted) {
		t.Fatal("the fixture connection is not an admin before the reset")
	}

	if _, err := g.pool.Exec(ctx, `DELETE FROM admin_second_factors WHERE user_id = $1`, g.admin.UserID); err != nil {
		t.Fatal(err)
	}

	if g.isAdmin(ctx, granted) {
		t.Error("the admin tool is still offered after the factor was reset")
	}
}
