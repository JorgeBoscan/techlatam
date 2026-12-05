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

	tokenBytes   = 32 // 256 bits of randomness (NFR-006)
	maxTokenName = 100
)

// ErrTokenNotFound means the token is not the caller's, does not exist, or is already revoked (one answer
// for all three, so nothing leaks about other people's tokens).
var ErrTokenNotFound = errors.New("auth: token not found")

// ErrInvalidTokenName means the name is empty or longer than the contract allows.
var ErrInvalidTokenName = errors.New("auth: invalid token name")

// Tokens creates, lists, revokes and verifies personal access tokens. Only a SHA-256 hash is ever stored.
type Tokens struct{ q *store.Queries }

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
func NewTokens(q *store.Queries) *Tokens { return &Tokens{q: q} }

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

// Verify turns a presented token into the owner's identity, or ErrUnauthenticated for a malformed, unknown or
// revoked token or an owner who is paused or deleted. The identity is never an admin. A waitlisted owner is
// returned with StatusWaitlist, so the caller applies its own waitlist rule.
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
	if row.RevokedAt.Valid || (status != StatusActive && status != StatusWaitlist) {
		return Identity{}, ErrUnauthenticated
	}

	// A failed touch must not refuse a valid token: last_used_at is a convenience for the owner.
	_ = t.q.TouchToken(ctx, row.ID)

	return Identity{UserID: toUUID(row.UserID), Method: MethodPersonalToken, Admin: false, Status: status}, nil
}
