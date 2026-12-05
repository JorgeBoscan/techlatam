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
	h := RequireAdmin(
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

func TestVerify_RefusesAPausedOrDeletedOwner(t *testing.T) {
	pool := accountsPool(t)
	tokens := newTokens(pool)

	for _, status := range []string{"paused", "deleted"} {
		user := tokenUser(t, pool, status)

		created, err := tokens.Create(context.Background(), user, "a")
		if err != nil {
			t.Fatal(err)
		}

		if _, err := tokens.Verify(context.Background(), created.Token); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("Verify for a %s owner = %v, want ErrUnauthenticated", status, err)
		}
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
