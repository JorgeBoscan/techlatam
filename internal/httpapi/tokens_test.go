package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
)

// tokenAPI is the real handler chain (dev sessions) with the real token service.
type tokenAPI struct {
	t      *testing.T
	pool   *pgxpool.Pool
	tokens *auth.Tokens
	h      http.Handler
}

func newTokenAPI(t *testing.T) *tokenAPI {
	t.Helper()

	pool := testPool(t)
	tokens := auth.NewTokens(queries(pool))
	h, _ := NewHandler(
		NewServer(queries(pool), WithTokens(tokens)),
		MiddlewaresWithPause(realAuth(pool, auth.Uncapped{}), nil, verifiedStates{})...)

	return &tokenAPI{t: t, pool: pool, tokens: tokens, h: h}
}

// send calls the API as the dev session bearer ("dev-user" or "dev-admin").
func (f *tokenAPI) send(bearer, method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()

	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+bearer)

	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)

	return rec
}

func (f *tokenAPI) create(bearer, name string) PersonalTokenCreated {
	f.t.Helper()

	rec := f.send(bearer, http.MethodPost, "/v1/me/tokens", `{"name":"`+name+`"}`)
	if rec.Code != http.StatusCreated {
		f.t.Fatalf("create: status %d, body %s", rec.Code, rec.Body)
	}

	var out PersonalTokenCreated
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		f.t.Fatal(err)
	}

	return out
}

func (f *tokenAPI) list(bearer string) (raw string, tokens []PersonalToken) {
	f.t.Helper()

	rec := f.send(bearer, http.MethodGet, "/v1/me/tokens", "")
	if rec.Code != http.StatusOK {
		f.t.Fatalf("list: status %d, body %s", rec.Code, rec.Body)
	}

	var out struct {
		Tokens []PersonalToken `json:"tokens"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		f.t.Fatal(err)
	}

	return rec.Body.String(), out.Tokens
}

func TestTokens_CreateListRevoke(t *testing.T) {
	f := newTokenAPI(t)

	created := f.create("dev-user", "my laptop")
	if !strings.HasPrefix(created.Token, auth.TokenPrefix) || created.Name != "my laptop" {
		t.Fatalf("created = %+v", created)
	}

	raw, list := f.list("dev-user")
	if len(list) != 1 || list[0].Id != created.Id || list[0].Name != "my laptop" {
		t.Fatalf("list = %s", raw)
	}

	if strings.Contains(raw, created.Token) || strings.Contains(raw, auth.HashToken(created.Token)) {
		t.Fatal("the list response carries the token value or its hash")
	}

	rec := f.send("dev-user", http.MethodDelete, "/v1/me/tokens/"+created.Id.String(), "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: status %d, body %s", rec.Code, rec.Body)
	}

	if _, list = f.list("dev-user"); len(list) != 0 {
		t.Fatalf("list after revoke = %+v, want none", list)
	}

	// A second revoke and an unknown id answer the same 404.
	for _, id := range []string{created.Id.String(), uuid.NewString()} {
		rec := f.send("dev-user", http.MethodDelete, "/v1/me/tokens/"+id, "")
		if rec.Code != http.StatusNotFound || errBody(t, rec).Error.Code != "not_found" {
			t.Errorf("revoke %s: status %d, body %s", id, rec.Code, rec.Body)
		}
	}
}

func TestTokens_AnotherUsersTokenIsA404AndStaysAlive(t *testing.T) {
	f := newTokenAPI(t)
	bobs := f.create("dev-admin", "bob")

	if rec := f.send(
		"dev-user",
		http.MethodDelete,
		"/v1/me/tokens/"+bobs.Id.String(),
		"",
	); rec.Code != http.StatusNotFound {
		t.Fatalf("revoking another user's token: status %d, want 404", rec.Code)
	}

	if _, list := f.list("dev-user"); len(list) != 0 {
		t.Fatalf("one user's list shows another's tokens: %+v", list)
	}

	if _, err := f.tokens.Verify(context.Background(), bobs.Token); err != nil {
		t.Fatalf("the other user's token was revoked: %v", err)
	}
}

func TestTokens_CreateRefusesBadBodies(t *testing.T) {
	f := newTokenAPI(t)

	bodies := []string{
		``, `{}`, `{"name":""}`, `{"name":"   "}`, `{"name":"` + strings.Repeat("x", 101) + `"}`,
		`{"name":"a","extra":1}`, `not json`,
	}

	for _, body := range bodies {
		rec := f.send("dev-user", http.MethodPost, "/v1/me/tokens", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("body %.30q: status %d, want 400", body, rec.Code)
		}
	}
}

func TestTokens_AnswersAreNoStore(t *testing.T) {
	f := newTokenAPI(t)

	for _, rec := range []*httptest.ResponseRecorder{
		f.send("dev-user", http.MethodPost, "/v1/me/tokens", `{"name":"a"}`),
		f.send("dev-user", http.MethodGet, "/v1/me/tokens", ""),
	} {
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", got)
		}
	}
}

// FR-025: a request signed in with a personal token cannot create tokens.
func TestTokens_APersonalTokenCannotCreateTokens(t *testing.T) {
	pool := testPool(t)
	tokens := auth.NewTokens(queries(pool))
	owner := insertTokenOwner(t, pool)

	created, err := tokens.Create(context.Background(), owner, "a")
	if err != nil {
		t.Fatal(err)
	}

	id, err := tokens.Verify(context.Background(), created.Token) // the identity a token sign-in gives
	if err != nil {
		t.Fatal(err)
	}

	h, _ := NewHandler(NewServer(queries(pool), WithTokens(tokens)), identityAuth(id))

	rec := call(h, http.MethodPost, "/v1/me/tokens", "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("create as a personal token: status %d, want 403 (body %s)", rec.Code, rec.Body)
	}

	if list := mustList(t, tokens, owner); len(list) != 1 {
		t.Fatalf("the owner has %d tokens, want the one they started with", len(list))
	}
}

// Mutation proof 4 (NFR-006): the identity a real token gives never reaches /v1/admin/*.
func TestAdminRoutes_RefuseTheIdentityOfARealToken(t *testing.T) {
	pool := testPool(t)
	tokens := auth.NewTokens(queries(pool))
	owner := insertTokenOwner(t, pool)

	created, err := tokens.Create(context.Background(), owner, "a")
	if err != nil {
		t.Fatal(err)
	}

	id, err := tokens.Verify(context.Background(), created.Token)
	if err != nil {
		t.Fatal(err)
	}

	h, routes := NewHandler(NewServer(queries(pool)), MiddlewaresWithPause(identityAuth(id), nil, verifiedStates{})...)

	for _, f := range sweepAdmin(h, adminRoutes(t, routes), []sweepCase{{"real personal token", "", is403}}) {
		t.Error(f)
	}
}

// jobs.ApplicationStatuses (which cannot import this package) must be exactly the generated enum.
func TestApplicationStatuses_MatchTheContractEnum(t *testing.T) {
	for _, s := range jobs.ApplicationStatuses {
		if !ApplicationStatus(s).Valid() {
			t.Errorf("jobs.ApplicationStatuses has %q, which the contract's ApplicationStatus does not", s)
		}
	}

	src, err := os.ReadFile("openapi.gen.go")
	if err != nil {
		t.Fatal(err)
	}

	declared := regexp.MustCompile(`(?m)^\s+ApplicationStatus\w+\s+ApplicationStatus = "`).FindAll(src, -1)
	if len(declared) != len(jobs.ApplicationStatuses) {
		t.Fatalf("the contract declares %d application statuses, jobs.ApplicationStatuses has %d",
			len(declared), len(jobs.ApplicationStatuses))
	}
}

func insertTokenOwner(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()

	id := uuid.New()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO users (id, email) VALUES ($1, $2)`, id, id.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}

	return id
}

func mustList(t *testing.T, tokens *auth.Tokens, user uuid.UUID) []auth.TokenInfo {
	t.Helper()

	list, err := tokens.List(context.Background(), user)
	if err != nil {
		t.Fatal(err)
	}

	return list
}
