package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/oauth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	oSite      = "https://site.test"
	oAPI       = "https://api.test"
	oMCP       = "https://mcp.test/mcp"
	oVerifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	oChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	oRedirect  = "https://client.test/cb"
	oForm      = "application/x-www-form-urlencoded"
)

type oauthRig struct {
	h    http.Handler
	pool *pgxpool.Pool
}

// newOAuthRig is the API with the OAuth endpoints over the real sign-in middleware (dev verifier).
func newOAuthRig(t *testing.T) *oauthRig {
	t.Helper()

	pool := testPool(t)
	if _, err := pool.Exec(context.Background(), "TRUNCATE oauth_clients CASCADE"); err != nil {
		t.Fatal(err)
	}

	q := store.New(pool)
	svc := oauth.New(pool, oauth.Config{
		APIURL: oAPI, SiteURL: oSite, MCPURL: oMCP, AccessTTL: time.Hour, RefreshTTL: 720 * time.Hour,
		CodeTTL: time.Minute, RequestTTL: 10 * time.Minute, UnusedClientTTL: 24 * time.Hour, RegistrationsPerHour: 100,
	})
	h, _ := NewHandler(NewServer(q, WithOAuth(svc), WithTokens(auth.NewTokens(q))),
		MiddlewaresWithPause(realAuth(pool, capOf(100)), nil, verifiedStates{})...)

	return &oauthRig{h: h, pool: pool}
}

// send serves one request with an optional body, content type and bearer.
func (r *oauthRig) send(method, target, contentType, bearer, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, req)

	return rec
}

// sval is a string member of a decoded JSON object ("" when absent or not a string).
func sval(m map[string]any, key string) string {
	s, _ := m[key].(string)

	return s
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q is not JSON: %v", rec.Body, err)
	}

	return m
}

func (r *oauthRig) register(t *testing.T) string {
	t.Helper()

	rec := r.send(http.MethodPost, "/v1/oauth/register", "application/json", "",
		`{"client_name":"Rig","redirect_uris":["`+oRedirect+`"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register = %d %s", rec.Code, rec.Body)
	}

	return sval(decode(t, rec), "client_id")
}

func authorizeQuery(clientID string) url.Values {
	return url.Values{
		"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {oRedirect},
		"code_challenge": {oChallenge}, "code_challenge_method": {"S256"}, "state": {"s"},
	}
}

// approve runs authorize and approve as the given dev session, and returns the code.
func (r *oauthRig) approve(t *testing.T, clientID, session string) string {
	t.Helper()

	rec := r.send(http.MethodGet, "/v1/oauth/authorize?"+authorizeQuery(clientID).Encode(), "", "", "")
	loc, _ := url.Parse(rec.Header().Get("Location"))

	if rec.Code != http.StatusFound || loc.Query().Get("request") == "" {
		t.Fatalf("authorize = %d %q", rec.Code, rec.Header().Get("Location"))
	}

	rec = r.send(http.MethodPost, "/v1/oauth/requests/"+loc.Query().Get("request")+"/approve", "", session, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("approve = %d %s", rec.Code, rec.Body)
	}

	back, _ := url.Parse(sval(decode(t, rec), "redirect_to"))

	return back.Query().Get("code")
}

func tokenForm(clientID, code string) string {
	return url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "client_id": {clientID}, "redirect_uri": {oRedirect},
		"code_verifier": {oVerifier},
	}.Encode()
}

func TestOAuth_MetadataDocument(t *testing.T) {
	r := newOAuthRig(t)
	rec := r.send(http.MethodGet, "/.well-known/oauth-authorization-server", "", "", "")
	doc := decode(t, rec)

	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("metadata = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	for key, want := range map[string]string{
		"issuer": oAPI, "authorization_endpoint": oAPI + "/v1/oauth/authorize",
		"token_endpoint":        oAPI + "/v1/oauth/token",
		"registration_endpoint": oAPI + "/v1/oauth/register", "revocation_endpoint": oAPI + "/v1/oauth/revoke",
	} {
		if doc[key] != want {
			t.Errorf("%s = %v, want %s", key, doc[key], want)
		}
	}

	methods, _ := doc["code_challenge_methods_supported"].([]any)
	if doc["authorization_response_iss_parameter_supported"] != true || len(methods) != 1 || methods[0] != "S256" {
		t.Errorf("metadata = %v, want iss support and S256 only", doc)
	}
}

func TestOAuth_RegisterAnswersInTheOAuthErrorShape(t *testing.T) {
	r := newOAuthRig(t)

	rec := r.send(
		http.MethodPost,
		"/v1/oauth/register",
		"application/json",
		"",
		`{"redirect_uris":["http://example.com/cb"]}`,
	)
	if body := decode(t, rec); rec.Code != http.StatusBadRequest || body["error"] != "invalid_redirect_uri" {
		t.Errorf("bad redirect = %d %v, want 400 with the RFC 7591 error", rec.Code, body)
	}

	rec = r.send(
		http.MethodPost,
		"/v1/oauth/register",
		"application/json",
		"",
		`{"redirect_uris":["`+oRedirect+`"],"token_endpoint_auth_method":"client_secret_post"}`,
	)
	if body := decode(t, rec); rec.Code != http.StatusBadRequest || body["error"] != "invalid_client_metadata" {
		t.Errorf("secret auth = %d %v", rec.Code, body)
	}

	rec = r.send(
		http.MethodPost,
		"/v1/oauth/register",
		"application/json",
		"",
		`{"client_name":"`+strings.Repeat("a", 17<<10)+`"}`,
	)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversize register body = %d, want 413", rec.Code)
	}

	rec = r.send(http.MethodPost, "/v1/oauth/register", "application/json", "", `not json`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("garbage register body = %d, want 400", rec.Code)
	}
}

func TestOAuth_AuthorizeAlwaysRedirects(t *testing.T) {
	r := newOAuthRig(t)
	id := r.register(t)

	good := r.send(http.MethodGet, "/v1/oauth/authorize?"+authorizeQuery(id).Encode(), "", "", "")
	if loc := good.Header().
		Get("Location"); good.Code != http.StatusFound ||
		!strings.HasPrefix(loc, oSite+"/oauth?request=") {
		t.Errorf("valid authorize = %d %q", good.Code, loc)
	}

	q := authorizeQuery(id)
	q.Set("redirect_uri", oRedirect+"/other")

	bad := r.send(http.MethodGet, "/v1/oauth/authorize?"+q.Encode(), "", "", "")
	if loc := bad.Header().
		Get("Location"); bad.Code != http.StatusFound ||
		loc != oSite+"/oauth?error=invalid_request" {
		t.Errorf("unregistered redirect = %d %q, want our error page", bad.Code, loc)
	}

	q = authorizeQuery(id)
	q.Set("code_challenge_method", "plain")

	soft := r.send(http.MethodGet, "/v1/oauth/authorize?"+q.Encode(), "", "", "")
	if loc := soft.Header().
		Get("Location"); !strings.HasPrefix(loc, oRedirect+"?") ||
		!strings.Contains(loc, "error=invalid_request") ||
		!strings.Contains(loc, "iss=") {
		t.Errorf("plain challenge = %d %q, want the client's address with the error", soft.Code, loc)
	}

	none := r.send(http.MethodGet, "/v1/oauth/authorize", "", "", "")
	if loc := none.Header().
		Get("Location"); none.Code != http.StatusFound ||
		loc != oSite+"/oauth?error=invalid_request" {
		t.Errorf("no parameters = %d %q", none.Code, loc)
	}
}

func TestOAuth_TokenAndRevokeHTTP(t *testing.T) {
	r := newOAuthRig(t)
	id := r.register(t)
	code := r.approve(t, id, "dev-user")

	rec := r.send(http.MethodPost, "/v1/oauth/token", oForm, "", tokenForm(id, code))
	body := decode(t, rec)

	h := rec.Header()
	if rec.Code != http.StatusOK || h.Get("Cache-Control") != "no-store" || h.Get("Pragma") != "no-cache" ||
		h.Get("Content-Type") != "application/json" || body["token_type"] != "Bearer" || body["scope"] != "mcp" ||
		body["expires_in"] != float64(3600) || !strings.HasPrefix(sval(body, "access_token"), "tlk_") ||
		!strings.HasPrefix(sval(body, "refresh_token"), "tlr_") {
		t.Fatalf("token = %d %v %v", rec.Code, rec.Header(), body)
	}

	// The same code again: an OAuth error, never the project's error body, and never cached.
	rec = r.send(http.MethodPost, "/v1/oauth/token", oForm, "", tokenForm(id, code))
	if body = decode(
		t,
		rec,
	); rec.Code != http.StatusBadRequest || body["error"] != "invalid_grant" ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("replayed code = %d %v", rec.Code, body)
	}

	// Parameters in the URL are not read; a JSON body is not a form.
	rec = r.send(http.MethodPost, "/v1/oauth/token?"+tokenForm(id, code), oForm, "", "")
	if decode(t, rec)["error"] != "invalid_request" {
		t.Errorf("token with the form in the query = %d %s, want invalid_request", rec.Code, rec.Body)
	}

	rec = r.send(http.MethodPost, "/v1/oauth/token", oForm, "", "grant_type=x&"+strings.Repeat("a", 17<<10)+"=1")
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversize token body = %d, want 413", rec.Code)
	}

	rec = r.send(http.MethodPost, "/v1/oauth/revoke", oForm, "", "token=tlk_nothing&client_id="+id)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("revoke of an unknown token = %d, want 200", rec.Code)
	}
}

func TestOAuth_ConsentRoutesNeedAWebsiteSession(t *testing.T) {
	r := newOAuthRig(t)
	id := r.register(t)

	auth0 := r.send(http.MethodGet, "/v1/oauth/authorize?"+authorizeQuery(id).Encode(), "", "", "")
	loc, _ := url.Parse(auth0.Header().Get("Location"))
	path := "/v1/oauth/requests/" + loc.Query().Get("request")

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, path}, {http.MethodPost, path + "/approve"}, {http.MethodPost, path + "/deny"},
	} {
		if rec := r.send(route.method, route.path, "", "", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a session = %d, want 401", route.method, route.path, rec.Code)
		}

		// A personal access token never approves (it is also not a session, so the middleware refuses it first).
		if rec := r.send(route.method, route.path, "", "tlk_whatever", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s with a personal token = %d, want 401", route.method, route.path, rec.Code)
		}
	}

	if rec := r.send(
		http.MethodGet,
		path,
		"",
		"dev-user",
		"",
	); rec.Code != http.StatusOK ||
		decode(t, rec)["client_name"] != "Rig" {
		t.Errorf("GET request as a session = %d %s", rec.Code, rec.Body)
	}

	zero := "/v1/oauth/requests/00000000-0000-0000-0000-000000000000"
	for _, bad := range []string{"/v1/oauth/requests/not-a-uuid", zero} {
		want := map[string]int{"not-a-uuid": http.StatusBadRequest}
		code := http.StatusNotFound

		if c, ok := want[bad[strings.LastIndex(bad, "/")+1:]]; ok {
			code = c
		}

		if rec := r.send(http.MethodGet, bad, "", "dev-user", ""); rec.Code != code {
			t.Errorf("GET %s = %d, want %d", bad, rec.Code, code)
		}
	}
}

func TestOAuth_PausedAccountsCannotApprove(t *testing.T) {
	r := newOAuthRig(t)
	id := r.register(t)

	// The dev user signs in once (creating the account), then is paused.
	r.send(http.MethodGet, "/v1/me", "", "dev-user", "")

	if _, err := r.pool.Exec(
		context.Background(),
		`UPDATE users SET status = 'paused' WHERE email = $1`,
		auth.DevUserEmail,
	); err != nil {
		t.Fatal(err)
	}

	rec := r.send(http.MethodGet, "/v1/oauth/authorize?"+authorizeQuery(id).Encode(), "", "", "")
	loc, _ := url.Parse(rec.Header().Get("Location"))

	rec = r.send(http.MethodPost, "/v1/oauth/requests/"+loc.Query().Get("request")+"/approve", "", "dev-user", "")
	if rec.Code != http.StatusForbidden {
		t.Errorf("approve by a paused account = %d, want 403", rec.Code)
	}

	var n int
	if err := r.pool.QueryRow(context.Background(), `SELECT count(*) FROM oauth_requests WHERE code_hash IS NOT NULL`).
		Scan(&n); err != nil ||
		n != 0 {
		t.Errorf("%d codes were issued to a paused account (%v)", n, err)
	}
}

// Mutation proof (C-002): an admin who approves gets a token that is not an admin token, and the API refuses it.
func TestOAuth_AdminApprovalGivesANonAdminToken(t *testing.T) {
	r := newOAuthRig(t)
	id := r.register(t)

	rec := r.send(http.MethodPost, "/v1/oauth/token", oForm, "", tokenForm(id, r.approve(t, id, "dev-admin")))
	access := sval(decode(t, rec), "access_token")

	// Positive control: the admin session passes the admin guard (an unbuilt route answers 501 behind it).
	if rec = r.send(http.MethodGet, "/v1/admin/users", "", "dev-admin", ""); rec.Code != http.StatusNotImplemented {
		t.Fatalf(
			"the admin session itself = %d, want 501 past the guard (else the refusals below prove nothing)",
			rec.Code,
		)
	}

	for _, path := range []string{"/v1/admin/users", "/v1/me", "/v1/jobs", "/v1/me/tokens"} {
		if rec = r.send(http.MethodGet, path, "", access, ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s with an OAuth token = %d, want 401: it is not a website session", path, rec.Code)
		}
	}

	id2, err := auth.NewTokens(store.New(r.pool)).Verify(context.Background(), access)
	if err != nil || id2.Admin || id2.Method != auth.MethodPersonalToken {
		t.Errorf("Verify = %+v, %v; want a non-admin token identity", id2, err)
	}
}

func TestOAuth_RoutesAnswer501WithoutTheService(t *testing.T) {
	h, _ := NewHandler(
		NewServer(nil),
		MiddlewaresWithPause(identityAuth(auth.Identity{Method: auth.MethodSession}), nil, verifiedStates{})...)

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/.well-known/oauth-authorization-server"}, {http.MethodPost, "/v1/oauth/register"},
		{http.MethodGet, "/v1/oauth/authorize"}, {http.MethodPost, "/v1/oauth/token"},
		{http.MethodPost, "/v1/oauth/revoke"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), route.method, route.path, nil))

		if rec.Code != http.StatusNotImplemented {
			t.Errorf("%s %s = %d, want 501", route.method, route.path, rec.Code)
		}
	}
}

// TestOAuth_InvalidUTF8FormIsInvalidRequest: a form value that is not valid UTF-8 never reaches the database.
func TestOAuth_InvalidUTF8FormIsInvalidRequest(t *testing.T) {
	r := newOAuthRig(t)
	id := r.register(t)

	for _, target := range []string{"/v1/oauth/token", "/v1/oauth/revoke"} {
		form := "grant_type=authorization_code&code=%FF&token=%FF&client_id=" + id
		rec := r.send(http.MethodPost, target, oForm, "", form)
		if rec.Code != http.StatusBadRequest || decode(t, rec)["error"] != "invalid_request" {
			t.Errorf("%s with invalid UTF-8 = %d %s, want 400 invalid_request", target, rec.Code, rec.Body)
		}
	}
}
