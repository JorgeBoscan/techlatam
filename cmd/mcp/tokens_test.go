//go:build !stdio

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/mcpserver"
	"github.com/JorgeBoscan/techlatam/internal/oauth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// bearer adds a token to every request.
type bearer struct{ token string }

func (b bearer) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+b.token)

	return http.DefaultTransport.RoundTrip(req)
}

// migratedPool resets TEST_DATABASE_URL to the migrated schema. Skips when the variable is unset.
// ponytail: seventh copy of this helper; extract a testdb package when the next one is needed.
func migratedPool(t *testing.T) (string, *pgxpool.Pool) {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; start the local Postgres (make up) to run this test")
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	for _, q := range []string{"DROP SCHEMA public CASCADE", "CREATE SCHEMA public"} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	// #nosec G204 G702 -- dsn comes from TEST_DATABASE_URL, a developer-controlled local setting.
	if out, err := exec.CommandContext(ctx, "go", "tool", "goose", "-dir", "../../internal/store/migrations",
		"postgres", dsn, "up").CombinedOutput(); err != nil {
		t.Fatalf("apply migrations: %v\n%s", err, out)
	}

	return dsn, pool
}

// FR-026 through the real run: a token holder gets the tools, and only as themself; no token, a made-up one
// and a revoked one are refused.
func TestRun_ServesTheToolsToATokenHolder(t *testing.T) {
	dsn, pool := migratedPool(t)
	tokens := auth.NewTokens(store.New(pool))

	owner := uuid.New()
	if _, err := pool.Exec(
		context.Background(),
		"INSERT INTO users (id, email) VALUES ($1, $2)",
		owner,
		"o@example.test",
	); err != nil {
		t.Fatal(err)
	}

	created, err := tokens.Create(context.Background(), owner, "assistant")
	if err != nil {
		t.Fatal(err)
	}

	port, _ := startMCP(t, publicURL, "aws", map[string]string{"DATABASE_URL": dsn})
	endpoint := "http://" + localAddr(port) + "/mcp"

	connect := func(token string) (*mcp.ClientSession, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		t.Cleanup(cancel)

		client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil)

		return client.Connect(ctx, &mcp.StreamableClientTransport{
			Endpoint: endpoint, HTTPClient: &http.Client{Transport: bearer{token}},
		}, nil)
	}

	session, err := connect(created.Token)
	if err != nil {
		t.Fatalf("a valid token was refused: %v", err)
	}

	t.Cleanup(func() { _ = session.Close() })

	listed, err := session.ListTools(context.Background(), nil)
	if err != nil || len(listed.Tools) != len(mcpserver.ToolNames()) {
		t.Fatalf("ListTools = %v, %v; want the %d tools", listed, err, len(mcpserver.ToolNames()))
	}

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_profile"})
	first, _ := res.Content[0].(*mcp.TextContent)
	if err != nil || !res.IsError || first == nil || !strings.Contains(first.Text, "set_profile") {
		t.Fatalf("get_profile for a user with no profile = %+v, %v; want the 'call set_profile' tool error", res, err)
	}

	for _, token := range []string{"", "nonsense", auth.TokenPrefix + "unknown"} {
		if s, err := connect(token); err == nil {
			_ = s.Close()

			t.Errorf("token %q was accepted", token)
		}
	}

	if err := tokens.Revoke(context.Background(), owner, created.ID); err != nil {
		t.Fatal(err)
	}

	if s, err := connect(created.Token); err == nil {
		_ = s.Close()

		t.Error("a revoked token was accepted")
	}
}

// apiServer is the API with the OAuth endpoints, in process, over the dev sign-in ("Bearer dev-user" is a website
// session). It shares the database with the real MCP run the test also starts.
func apiServer(t *testing.T, pool *pgxpool.Pool, mcpURL string) *httptest.Server {
	t.Helper()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	authn, err := auth.Middleware(auth.Config{
		Verifier: auth.DevVerifier{}, Admins: auth.NewEmailAdmins(auth.DevAdminEmail),
		Accounts: auth.NewAccounts(pool, auth.Uncapped{}, log), Public: httpapi.PublicRoutes(), Log: log,
	})
	if err != nil {
		t.Fatal(err)
	}

	q := store.New(pool)
	svc := oauth.New(pool, oauth.Config{
		APIURL: apiURL, SiteURL: "https://site.example.test", MCPURL: mcpURL, AccessTTL: time.Hour,
		RefreshTTL: 720 * time.Hour, CodeTTL: time.Minute, RequestTTL: 10 * time.Minute,
		UnusedClientTTL: 24 * time.Hour, RegistrationsPerHour: 100,
	})
	handler, _ := httpapi.NewHandler(
		httpapi.NewServer(q, httpapi.WithOAuth(svc), httpapi.WithTokens(auth.NewTokens(q))),
		httpapi.MiddlewaresWithPause(authn, nil)...,
	)
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	return srv
}

// do sends one request and returns the status, headers and decoded JSON body. It never follows redirects.
func do(
	t *testing.T,
	method, target string,
	headers map[string]string,
	body string,
) (int, http.Header, map[string]any) {
	t.Helper()

	req, err := http.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}

	for k, v := range headers {
		req.Header.Set(k, v)
	}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = resp.Body.Close() }()

	var doc map[string]any

	_ = json.NewDecoder(resp.Body).Decode(&doc) // some answers have no body

	return resp.StatusCode, resp.Header, doc
}

func str(doc map[string]any, key string) string { s, _ := doc[key].(string); return s }

// T009 / SC-002: a scripted client does the whole flow: 401 challenge -> protected-resource metadata -> authorization
// server metadata -> register -> authorize -> approve (website session) -> token -> MCP tools/list -> refresh ->
// revoke from the website -> 401.
func TestRun_OAuthRoundTrip(t *testing.T) {
	dsn, pool := migratedPool(t)
	api := apiServer(t, pool, publicURL)
	port, _ := startMCP(t, publicURL, "aws", map[string]string{"DATABASE_URL": dsn})
	mcpBase := "http://" + localAddr(port)

	// 1. The refused call says where to look.
	status, hdr, _ := do(t, http.MethodPost, mcpBase+"/mcp", map[string]string{"Host": publicHost}, "{}")
	if status != http.StatusUnauthorized || hdr.Get("WWW-Authenticate") != challenge {
		t.Fatalf("unauthenticated MCP call = %d %q, want 401 %q", status, hdr.Get("WWW-Authenticate"), challenge)
	}

	// 2. Protected-resource metadata names the authorization server; its metadata names the endpoints.
	_, _, prm := do(t, http.MethodGet, mcpBase+"/.well-known/oauth-protected-resource/mcp", nil, "")
	if servers, _ := prm["authorization_servers"].([]any); len(servers) != 1 || servers[0] != apiURL {
		t.Fatalf("protected-resource metadata = %v", prm)
	}

	_, _, meta := do(t, http.MethodGet, api.URL+"/.well-known/oauth-authorization-server", nil, "")
	if str(meta, "issuer") != apiURL || str(meta, "token_endpoint") != apiURL+"/v1/oauth/token" {
		t.Fatalf("authorization server metadata = %v", meta)
	}

	// 3. Register, authorize (to the consent page), approve with the website session.
	status, _, client := do(
		t,
		http.MethodPost,
		api.URL+"/v1/oauth/register",
		map[string]string{"Content-Type": "application/json"},
		`{"client_name":"Round trip","redirect_uris":["https://client.example.test/cb"]}`,
	)
	if status != http.StatusCreated {
		t.Fatalf("register = %d %v", status, client)
	}

	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	challengeS256 := "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	q := url.Values{
		"response_type": {
			"code",
		},
		"client_id":             {str(client, "client_id")},
		"redirect_uri":          {"https://client.example.test/cb"},
		"code_challenge":        {challengeS256},
		"code_challenge_method": {"S256"},
		"state":                 {"xyz"},
		"resource":              {publicURL},
	}

	status, hdr, _ = do(t, http.MethodGet, api.URL+"/v1/oauth/authorize?"+q.Encode(), nil, "")
	loc, _ := url.Parse(hdr.Get("Location"))
	requestID := loc.Query().Get("request")

	if status != http.StatusFound || loc.Host != "site.example.test" || requestID == "" {
		t.Fatalf("authorize = %d %q, want a redirect to the consent page", status, hdr.Get("Location"))
	}

	session := map[string]string{"Authorization": "Bearer dev-user"}

	status, _, approved := do(t, http.MethodPost, api.URL+"/v1/oauth/requests/"+requestID+"/approve", session, "")
	back, _ := url.Parse(str(approved, "redirect_to"))

	if status != http.StatusOK || back.Host != "client.example.test" || back.Query().Get("state") != "xyz" ||
		back.Query().Get("iss") != apiURL {
		t.Fatalf("approve = %d %v", status, approved)
	}

	// 4. Token, then the MCP tools with it.
	form := url.Values{
		"grant_type": {
			"authorization_code",
		},
		"code":          {back.Query().Get("code")},
		"client_id":     {str(client, "client_id")},
		"redirect_uri":  {"https://client.example.test/cb"},
		"code_verifier": {verifier},
		"resource":      {publicURL},
	}
	formHeader := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}

	status, hdr, tok := do(t, http.MethodPost, api.URL+"/v1/oauth/token", formHeader, form.Encode())
	if status != http.StatusOK || hdr.Get("Cache-Control") != "no-store" || str(tok, "token_type") != "Bearer" {
		t.Fatalf("token = %d %v %v", status, hdr, tok)
	}

	listTools := func(token string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		s, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil).
			Connect(ctx, &mcp.StreamableClientTransport{
				Endpoint: mcpBase + "/mcp", HTTPClient: &http.Client{Transport: bearer{token}},
			}, nil)
		if err != nil {
			return err
		}

		defer func() { _ = s.Close() }()

		listed, err := s.ListTools(ctx, nil)
		if err == nil && len(listed.Tools) != len(mcpserver.ToolNames()) {
			err = fmt.Errorf("%d tools, want %d", len(listed.Tools), len(mcpserver.ToolNames()))
		}

		return err
	}

	if err := listTools(str(tok, "access_token")); err != nil {
		t.Fatalf("tools/list with the OAuth token: %v", err)
	}

	// 5. Refresh: the new token works, the old one does not.
	refresh := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {str(tok, "refresh_token")},
		"client_id":     {str(client, "client_id")},
	}

	status, _, tok2 := do(t, http.MethodPost, api.URL+"/v1/oauth/token", formHeader, refresh.Encode())
	if status != http.StatusOK || listTools(str(tok2, "access_token")) != nil ||
		listTools(str(tok, "access_token")) == nil {
		t.Fatalf("refresh = %d %v; want a working new token and a refused old one", status, tok2)
	}

	// 6. The connection is listed on the website as an ordinary token; revoking it there ends MCP access at once.
	_, _, list := do(t, http.MethodGet, api.URL+"/v1/me/tokens", session, "")
	tokens, _ := list["tokens"].([]any)

	first, _ := tokens[0].(map[string]any)
	if len(tokens) != 1 || str(first, "name") != "Round trip" {
		t.Fatalf("GET /v1/me/tokens = %v, want the one connection named Round trip", list)
	}

	if status, _, _ = do(
		t,
		http.MethodDelete,
		api.URL+"/v1/me/tokens/"+str(first, "id"),
		session,
		"",
	); status != http.StatusNoContent {
		t.Fatalf("revoke = %d", status)
	}

	if err := listTools(str(tok2, "access_token")); err == nil {
		t.Error("the revoked connection still reaches the MCP tools")
	}

	status, hdr, _ = do(t, http.MethodPost, mcpBase+"/mcp",
		map[string]string{"Host": publicHost, "Authorization": "Bearer " + str(tok2, "access_token")}, "{}")
	if status != http.StatusUnauthorized || hdr.Get("WWW-Authenticate") != challenge+`, error="invalid_token"` {
		t.Errorf("revoked token = %d %q, want 401 with invalid_token", status, hdr.Get("WWW-Authenticate"))
	}

	// The OAuth token is no website session: the API refuses it everywhere.
	if status, _, _ = do(
		t,
		http.MethodGet,
		api.URL+"/v1/me",
		map[string]string{"Authorization": "Bearer " + str(tok2, "access_token")},
		"",
	); status != http.StatusUnauthorized {
		t.Errorf("GET /v1/me with an OAuth token = %d, want 401", status)
	}
}
