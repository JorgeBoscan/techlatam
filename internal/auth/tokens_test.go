// Integration tests for tokens.go against TEST_DATABASE_URL. They cover the four properties NFR-006 names
// (hash-only storage, revoked refusal, one user never reaching another's token, never admin) and the rest of
// the token life cycle.
package auth

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// tokenUser inserts an account and returns its id.
func tokenUser(t *testing.T, pool *pgxpool.Pool, status string) uuid.UUID {
	t.Helper()

	id := uuid.New()

	_, err := pool.Exec(context.Background(),
		`INSERT INTO users (id, email, status) VALUES ($1, $2, $3)`, id, id.String()+"@example.test", status)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}

	return id
}

// adminStatus is what RequireAdmin answers for id.
func adminStatus(id Identity) int {
	h := NewAdminGuard(verified)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }),
	)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/v1/admin/users", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(WithIdentity(req.Context(), id)))

	return rec.Code
}

func newTokens(pool *pgxpool.Pool) *Tokens { return NewTokens(store.New(pool)) }

func TestNewToken_PrefixedRandomAndHashed(t *testing.T) {
	seen := map[string]bool{}

	for range 50 {
		plain, hash, err := NewToken()
		if err != nil {
			t.Fatalf("NewToken: %v", err)
		}

		if !strings.HasPrefix(plain, TokenPrefix) {
			t.Fatalf("token %q has no %q prefix", plain, TokenPrefix)
		}
		// 32 random bytes, base64url without padding: 43 characters after the prefix (256 bits, NFR-006).
		if got := len(plain) - len(TokenPrefix); got != 43 {
			t.Fatalf("token has %d characters after the prefix, want 43", got)
		}

		if hash != HashToken(plain) || hash == plain || strings.Contains(hash, plain) {
			t.Fatalf("hash %q is not the SHA-256 of the token", hash)
		}

		if seen[plain] {
			t.Fatal("two tokens were equal")
		}

		seen[plain] = true
	}
}

// Mutation proof 1 (NFR-006): only the hash is stored, and neither the database nor the log holds the value.
func TestCreate_StoresOnlyTheHashAndLogsNothing(t *testing.T) {
	pool := accountsPool(t)
	user := tokenUser(t, pool, "active")

	var logs bytes.Buffer

	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	tokens := newTokens(pool)

	created, err := tokens.Create(context.Background(), user, "laptop")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if !strings.HasPrefix(created.Token, TokenPrefix) || created.Name != "laptop" {
		t.Fatalf("Create returned %+v", created)
	}

	if _, err := tokens.Verify(context.Background(), created.Token); err != nil {
		t.Fatalf("Verify: %v", err)
	}

	var rows string
	if err := pool.QueryRow(context.Background(), `SELECT coalesce(string_agg(t::text, ' '), '') FROM api_tokens t`).
		Scan(&rows); err != nil {
		t.Fatalf("scan api_tokens: %v", err)
	}

	if strings.Contains(rows, created.Token) {
		t.Fatal("the token value is stored in api_tokens")
	}

	if !strings.Contains(rows, HashToken(created.Token)) {
		t.Fatal("the stored row does not hold the token's hash")
	}

	if strings.Contains(logs.String(), created.Token) {
		t.Fatal("the token value was logged")
	}
}

func TestVerify_ReturnsTheOwnersPersonalTokenIdentityAndRecordsUse(t *testing.T) {
	pool := accountsPool(t)
	user := tokenUser(t, pool, "active")
	tokens := newTokens(pool)

	created, err := tokens.Create(context.Background(), user, "a")
	if err != nil {
		t.Fatal(err)
	}

	id, err := tokens.Verify(context.Background(), created.Token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}

	if id.UserID != user || id.Method != MethodPersonalToken || id.Status != StatusActive {
		t.Fatalf("identity = %+v", id)
	}

	list, err := tokens.List(context.Background(), user)
	if err != nil || len(list) != 1 || list[0].LastUsedAt == nil {
		t.Fatalf("List = %+v, %v; want one token with last_used_at set", list, err)
	}
}

func TestVerify_RefusesMalformedAndUnknown(t *testing.T) {
	pool := accountsPool(t)
	tokens := newTokens(pool)

	plain, _, err := NewToken() // well formed but never stored
	if err != nil {
		t.Fatal(err)
	}

	for _, bearer := range []string{"", "nonsense", TokenPrefix, "dev-user", plain} {
		if _, err := tokens.Verify(context.Background(), bearer); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("Verify(%q) error = %v, want ErrUnauthenticated", bearer, err)
		}
	}
}

// Mutation proof 2 (NFR-006): a revoked token is refused.
func TestVerify_RefusesARevokedToken(t *testing.T) {
	pool := accountsPool(t)
	user := tokenUser(t, pool, "active")
	tokens := newTokens(pool)

	created, err := tokens.Create(context.Background(), user, "a")
	if err != nil {
		t.Fatal(err)
	}

	if err := tokens.Revoke(context.Background(), user, created.ID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}

	if _, err := tokens.Verify(context.Background(), created.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("Verify after revoke = %v, want ErrUnauthenticated", err)
	}
}

func TestVerify_RefusesADeletedOwner(t *testing.T) {
	pool := accountsPool(t)
	tokens := newTokens(pool)
	user := tokenUser(t, pool, "deleted")

	created, err := tokens.Create(context.Background(), user, "a")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := tokens.Verify(context.Background(), created.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("Verify for a deleted owner = %v, want ErrUnauthenticated", err)
	}
}

// F21 (FULL, auth): a paused owner's token is a valid credential the caller refuses by status, so MCP answers 403 and
// not 401: the person can tell their account is paused. Covers a personal access token and an OAuth access token.
func TestVerify_ReportsAPausedOwnerSoTheCallerCanRefuseItAs403(t *testing.T) {
	pool := accountsPool(t)
	tokens := newTokens(pool)
	user := tokenUser(t, pool, "paused")

	created, err := tokens.Create(context.Background(), user, "a")
	if err != nil {
		t.Fatal(err)
	}

	id, err := tokens.Verify(context.Background(), created.Token)
	if err != nil || id.Status != StatusPaused || id.Admin {
		t.Fatalf("Verify for a paused owner = %+v, %v; want StatusPaused, no admin, no error", id, err)
	}

	// An OAuth access token is the same api_tokens row with a client and the MCP scope.
	oauthTok := oauthConnection(t, pool, user, OAuthScope, time.Now().Add(time.Hour))

	id, err = tokens.Verify(context.Background(), oauthTok)
	if err != nil || id.Status != StatusPaused || !id.OAuth {
		t.Fatalf("Verify for a paused owner's OAuth token = %+v, %v; want StatusPaused over OAuth", id, err)
	}
}

func TestVerify_ReportsAWaitlistedOwnerSoTheCallerCanRefuseIt(t *testing.T) {
	pool := accountsPool(t)
	user := tokenUser(t, pool, "waitlist")
	tokens := newTokens(pool)

	created, err := tokens.Create(context.Background(), user, "a")
	if err != nil {
		t.Fatal(err)
	}

	id, err := tokens.Verify(context.Background(), created.Token)
	if err != nil || id.Status != StatusWaitlist {
		t.Fatalf("Verify = %+v, %v; want a waitlist identity", id, err)
	}
}

// A live token of a banned owner is reported with StatusBanned, so the MCP door answers account_suspended; once the
// ban has revoked it, it is simply unauthenticated.
func TestVerify_ReportsABannedOwnerAndRefusesItsRevokedToken(t *testing.T) {
	pool := accountsPool(t)
	user := tokenUser(t, pool, "active")
	tokens := newTokens(pool)

	created, err := tokens.Create(context.Background(), user, "a")
	if err != nil {
		t.Fatal(err)
	}

	if _, err = pool.Exec(context.Background(),
		"UPDATE users SET status = 'banned', status_before_ban = 'active' WHERE id = $1", user); err != nil {
		t.Fatal(err)
	}

	id, err := tokens.Verify(context.Background(), created.Token)
	if err != nil || id.Status != StatusBanned || id.Admin {
		t.Fatalf("Verify = %+v, %v; want a non-admin banned identity", id, err)
	}

	if _, err = pool.Exec(context.Background(), "UPDATE api_tokens SET revoked_at = now()"); err != nil {
		t.Fatal(err)
	}

	if _, err = tokens.Verify(context.Background(), created.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("revoked token of a banned owner: err = %v, want ErrUnauthenticated", err)
	}
}

// Mutation proof 4 (NFR-006): a token identity is never an admin, even for a user an admin session would
// make one, and RequireAdmin refuses it.
func TestVerify_NeverReturnsAnAdminIdentity(t *testing.T) {
	pool := accountsPool(t)
	user := tokenUser(t, pool, "active")
	tokens := newTokens(pool)

	created, err := tokens.Create(context.Background(), user, "a")
	if err != nil {
		t.Fatal(err)
	}

	id, err := tokens.Verify(context.Background(), created.Token)
	if err != nil {
		t.Fatal(err)
	}

	if id.Admin || id.Method != MethodPersonalToken {
		t.Fatalf("token identity = %+v; want Method personal token and Admin false", id)
	}

	if got := adminStatus(id); got != 403 {
		t.Fatalf("RequireAdmin answered %d for a token identity, want 403", got)
	}
}

// Mutation proof 3 (NFR-006): one user's token does not list, revoke or resolve to another user's.
func TestTokens_OneUsersTokenNeverTouchesAnothers(t *testing.T) {
	pool := accountsPool(t)
	alice, bob := tokenUser(t, pool, "active"), tokenUser(t, pool, "active")
	tokens := newTokens(pool)

	a, err := tokens.Create(context.Background(), alice, "alice")
	if err != nil {
		t.Fatal(err)
	}

	b, err := tokens.Create(context.Background(), bob, "bob")
	if err != nil {
		t.Fatal(err)
	}

	if id, verr := tokens.Verify(context.Background(), a.Token); verr != nil || id.UserID != alice {
		t.Fatalf("alice's token resolved to %v, %v", id.UserID, verr)
	}

	if id, verr := tokens.Verify(context.Background(), b.Token); verr != nil || id.UserID != bob {
		t.Fatalf("bob's token resolved to %v, %v", id.UserID, verr)
	}

	if rerr := tokens.Revoke(context.Background(), alice, b.ID); !errors.Is(rerr, ErrTokenNotFound) {
		t.Fatalf("alice revoking bob's token = %v, want ErrTokenNotFound", rerr)
	}

	if _, verr := tokens.Verify(context.Background(), b.Token); verr != nil {
		t.Fatalf("bob's token stopped working after alice tried to revoke it: %v", verr)
	}

	list, err := tokens.List(context.Background(), alice)
	if err != nil || len(list) != 1 || list[0].ID != a.ID {
		t.Fatalf("alice's list = %+v, %v", list, err)
	}
}

func TestRevoke_SecondTimeAndUnknownAreNotFoundAndListHidesRevoked(t *testing.T) {
	pool := accountsPool(t)
	user := tokenUser(t, pool, "active")
	tokens := newTokens(pool)

	created, err := tokens.Create(context.Background(), user, "a")
	if err != nil {
		t.Fatal(err)
	}

	if err := tokens.Revoke(context.Background(), user, created.ID); err != nil {
		t.Fatal(err)
	}

	for _, id := range []uuid.UUID{created.ID, uuid.New()} {
		if err := tokens.Revoke(context.Background(), user, id); !errors.Is(err, ErrTokenNotFound) {
			t.Errorf("Revoke(%v) = %v, want ErrTokenNotFound", id, err)
		}
	}

	if list, _ := tokens.List(context.Background(), user); len(list) != 0 {
		t.Fatalf("List after revoke = %+v, want none", list)
	}
}

func TestTouch_AtMostOncePerMinute(t *testing.T) {
	pool := accountsPool(t)
	user := tokenUser(t, pool, "active")
	tokens := newTokens(pool)

	created, err := tokens.Create(context.Background(), user, "a")
	if err != nil {
		t.Fatal(err)
	}

	lastUsed := func() time.Time {
		var at pgtype.Timestamptz
		if err := pool.QueryRow(context.Background(), `SELECT last_used_at FROM api_tokens WHERE id = $1`, created.ID).
			Scan(&at); err != nil {
			t.Fatal(err)
		}

		return at.Time
	}

	if _, err := tokens.Verify(context.Background(), created.Token); err != nil {
		t.Fatal(err)
	}

	first := lastUsed()
	if first.IsZero() {
		t.Fatal("last_used_at was not recorded")
	}

	if _, err := tokens.Verify(context.Background(), created.Token); err != nil {
		t.Fatal(err)
	}

	if !lastUsed().Equal(first) {
		t.Fatal("last_used_at moved again within a minute")
	}
}

// oauthConnection inserts an OAuth connection (an api_tokens row with a client) for the user and returns the access
// token. scope and expiresAt are the row's.
func oauthConnection(t *testing.T, pool *pgxpool.Pool, user uuid.UUID, scope string, expiresAt time.Time) string {
	t.Helper()

	ctx := context.Background()
	clientID := "tlc_" + uuid.NewString()

	if _, err := pool.Exec(
		ctx,
		`INSERT INTO oauth_clients (id, name, redirect_uris) VALUES ($1, 'c', ARRAY['https://c.test/cb'])`,
		clientID,
	); err != nil {
		t.Fatalf("insert client: %v", err)
	}

	plain, hash, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}

	if _, err = pool.Exec(
		ctx,
		`INSERT INTO api_tokens (id, user_id, name, hash, client_id, scope, expires_at)
		 VALUES ($1, $2, 'c', $3, $4, $5, $6)`,
		uuid.New(),
		user,
		hash,
		clientID,
		scope,
		expiresAt,
	); err != nil {
		t.Fatalf("insert oauth token: %v", err)
	}

	return plain
}

// Mutation proof (FR-011): an OAuth access token past its expiry is refused, a personal token in the same fixture
// still verifies (FR-015 positive control), and neither is ever admin.
func TestVerify_OAuthExpiryRefusedPersonalTokenUnaffected(t *testing.T) {
	pool := accountsPool(t)
	user := tokenUser(t, pool, "active")
	tokens := newTokens(pool)
	now := time.Now()
	tokens.now = func() time.Time { return now }

	personal, err := tokens.Create(context.Background(), user, "laptop")
	if err != nil {
		t.Fatal(err)
	}

	live := oauthConnection(t, pool, user, OAuthScope, now.Add(time.Hour))
	expired := oauthConnection(t, pool, user, OAuthScope, now.Add(-time.Second))
	atTheSecond := oauthConnection(t, pool, user, OAuthScope, now)

	for name, tok := range map[string]string{"personal": personal.Token, "live oauth": live} {
		id, verr := tokens.Verify(context.Background(), tok)
		if verr != nil || id.Admin || id.Method != MethodPersonalToken || id.UserID != user {
			t.Errorf("%s token: %+v, %v; want the owner, not admin", name, id, verr)
		}
	}

	for name, tok := range map[string]string{"expired": expired, "expiring now": atTheSecond} {
		if _, verr := tokens.Verify(context.Background(), tok); !errors.Is(verr, ErrUnauthenticated) {
			t.Errorf("%s oauth token: %v, want ErrUnauthenticated", name, verr)
		}
	}
}

// Mutation proof (C-001): a connection whose scope is not the MCP one is refused.
func TestVerify_OAuthConnectionForAnotherScopeIsRefused(t *testing.T) {
	pool := accountsPool(t)
	user := tokenUser(t, pool, "active")
	tokens := newTokens(pool)

	other := oauthConnection(t, pool, user, "admin", time.Now().Add(time.Hour))
	if _, err := tokens.Verify(context.Background(), other); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("a connection with another scope verified: %v", err)
	}
}

// Identity.OAuth is what the MCP server's admin rule starts from: true for an OAuth connection's access token, false
// for a personal access token.
func TestVerify_OAuthFlagTrueOnlyForAnOAuthConnection(t *testing.T) {
	pool := accountsPool(t)
	user := tokenUser(t, pool, "active")
	tokens := newTokens(pool)

	personal, err := tokens.Create(context.Background(), user, "laptop")
	if err != nil {
		t.Fatal(err)
	}

	oauth := oauthConnection(t, pool, user, OAuthScope, time.Now().Add(time.Hour))

	for name, tc := range map[string]struct {
		token string
		want  bool
	}{"personal": {personal.Token, false}, "oauth": {oauth, true}} {
		id, verr := tokens.Verify(context.Background(), tc.token)
		if verr != nil || id.OAuth != tc.want {
			t.Errorf("%s token: OAuth = %v (err %v), want %v", name, id.OAuth, verr, tc.want)
		}
	}
}
