package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// TokenPrefix starts every personal access token, so a secret scanner can recognise one.
	TokenPrefix = "tlk_"

	// OAuthScope is the one scope an OAuth connection carries: access to the MCP tools, the one resource the
	// authorization server issues tokens for. Verify refuses a connection with any other scope.
	OAuthScope = "mcp"

	tokenBytes   = 32 // 256 bits of randomness (NFR-006)
	maxTokenName = 100
)

// ErrTokenNotFound means the token is not the caller's, does not exist, or is already revoked (one answer
// for all three, so nothing leaks about other people's tokens).
var ErrTokenNotFound = errors.New("auth: token not found")

// ErrInvalidTokenName means the name is empty or longer than the contract allows.
var ErrInvalidTokenName = errors.New("auth: invalid token name")

// tokenStatus are the owner statuses whose token is still a valid credential: the caller applies its own rule to
// each. A deleted owner's token is unauthenticated (the rows are gone with the account).
var tokenStatus = map[Status]bool{StatusActive: true, StatusWaitlist: true, StatusPaused: true, StatusBanned: true}

// Tokens creates, lists, revokes and verifies personal access tokens. Only a SHA-256 hash is ever stored.
type Tokens struct {
	q       *store.Queries
	now     func() time.Time
	touched *stampGate // last_used_at is stamped at most once per tokenTouchGate per token in this process
}

// CreatedToken is a new token. Token is the plaintext: it exists here once and is never stored.
type CreatedToken struct {
	ID        uuid.UUID
	Name      string
	CreatedAt time.Time
	Token     string
}

// TokenInfo is a stored token as listed. It has no value and no hash.
type TokenInfo struct {
	ID         uuid.UUID
	Name       string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// BearerFromHeader extracts the token from an Authorization header value ("Bearer <token>"), for the callers
// outside this package that read tokens (the MCP server).
func BearerFromHeader(header string) (string, bool) { return bearerToken(header) }

// NewTokens builds a Tokens over the store.
func NewTokens(q *store.Queries) *Tokens {
	return &Tokens{q: q, now: time.Now, touched: newStampGate(tokenTouchGate, time.Now)}
}

// NewToken returns a new random token and its hash.
func NewToken() (plaintext, hash string, err error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("auth: generate token: %w", err)
	}

	plaintext = TokenPrefix + base64.RawURLEncoding.EncodeToString(raw)

	return plaintext, HashToken(plaintext), nil
}

// HashToken is the hex SHA-256 of a token: what the database stores and looks up.
func HashToken(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))

	return hex.EncodeToString(sum[:])
}

// Create makes a token for the user. The returned value is the only copy of the plaintext.
func (t *Tokens) Create(ctx context.Context, userID uuid.UUID, name string) (CreatedToken, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxTokenName {
		return CreatedToken{}, ErrInvalidTokenName
	}

	plaintext, hash, err := NewToken()
	if err != nil {
		return CreatedToken{}, err
	}

	row, err := t.q.CreateToken(ctx, store.CreateTokenParams{
		ID: toPG(uuid.New()), UserID: toPG(userID), Name: name, Hash: hash,
	})
	if err != nil {
		return CreatedToken{}, fmt.Errorf("auth: create token: %w", err)
	}

	return CreatedToken{ID: toUUID(row.ID), Name: row.Name, CreatedAt: row.CreatedAt.Time, Token: plaintext}, nil
}

// List returns the user's live tokens, newest first.
func (t *Tokens) List(ctx context.Context, userID uuid.UUID) ([]TokenInfo, error) {
	rows, err := t.q.ListTokens(ctx, toPG(userID))
	if err != nil {
		return nil, fmt.Errorf("auth: list tokens: %w", err)
	}

	out := make([]TokenInfo, 0, len(rows))

	for _, r := range rows {
		info := TokenInfo{ID: toUUID(r.ID), Name: r.Name, CreatedAt: r.CreatedAt.Time}
		if r.LastUsedAt.Valid {
			used := r.LastUsedAt.Time
			info.LastUsedAt = &used
		}

		out = append(out, info)
	}

	return out, nil
}

// Revoke ends one of the user's own tokens at once. ErrTokenNotFound when it is not theirs, unknown, or revoked.
func (t *Tokens) Revoke(ctx context.Context, userID, tokenID uuid.UUID) error {
	n, err := t.q.RevokeToken(ctx, store.RevokeTokenParams{ID: toPG(tokenID), UserID: toPG(userID)})
	if err != nil {
		return fmt.Errorf("auth: revoke token: %w", err)
	}

	if n == 0 {
		return ErrTokenNotFound
	}

	return nil
}

// refusedOAuth is true for an OAuth connection whose access token has expired or whose scope is not the MCP one.
// A personal token (no client) has neither field and is never refused here.
func (t *Tokens) refusedOAuth(row store.GetTokenByHashRow) bool {
	if row.ExpiresAt.Valid && !row.ExpiresAt.Time.After(t.now()) {
		return true
	}

	return row.ClientID.Valid && row.Scope.String != OAuthScope
}

// Verify turns a presented token into the owner's identity, or ErrUnauthenticated for a malformed, unknown or
// revoked or expired token, an OAuth connection for another resource, or an owner who is deleted. The identity is
// never an admin. A waitlisted, paused or banned owner is returned with StatusWaitlist, StatusPaused or StatusBanned,
// so the caller applies its own rule: a paused owner is refused 403 as inactive (F21), not 401 as unauthenticated,
// so the person can tell their account is paused; a ban revokes the tokens, so a live token of a banned owner is a
// race, refused as suspended.
func (t *Tokens) Verify(ctx context.Context, bearer string) (Identity, error) {
	if !strings.HasPrefix(bearer, TokenPrefix) {
		return Identity{}, ErrUnauthenticated
	}

	row, err := t.q.GetTokenByHash(ctx, HashToken(bearer))
	if errors.Is(err, pgx.ErrNoRows) {
		return Identity{}, ErrUnauthenticated
	}

	if err != nil {
		return Identity{}, fmt.Errorf("auth: look up token: %w", err)
	}

	status := Status(row.UserStatus)
	if row.RevokedAt.Valid || !tokenStatus[status] || t.refusedOAuth(row) {
		return Identity{}, ErrUnauthenticated
	}

	// A failed touch must not refuse a valid token: last_used_at is a convenience for the owner.
	if id := toUUID(row.ID); t.touched.allow(id) {
		if t.q.TouchToken(ctx, row.ID) != nil {
			t.touched.forget(id)
		}
	}

	return Identity{
		UserID:  toUUID(row.UserID),
		TokenID: toUUID(row.ID),
		Method:  MethodPersonalToken,
		Admin:   false,
		OAuth:   row.ClientID.Valid,
		Status:  status,
	}, nil
}
