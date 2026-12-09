package oauth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// TokenRequest is the token endpoint's form, as sent.
type TokenRequest struct {
	GrantType, Code, RedirectURI, ClientID, CodeVerifier, RefreshToken, Scope, Resource string
}

// Tokens is the token endpoint's answer.
type Tokens struct {
	AccessToken, RefreshToken string
	ExpiresIn                 int
}

type issued struct {
	pair Tokens
	id   uuid.UUID
}

// validate refuses a token request with a missing parameter or an unknown grant type.
func (r TokenRequest) validate() *Error {
	var required map[string]string

	switch r.GrantType {
	case tokenKind:
		required = map[string]string{
			codeKey: r.Code, "redirect_uri": r.RedirectURI, "client_id": r.ClientID, "code_verifier": r.CodeVerifier,
		}
	case refreshKind:
		required = map[string]string{"refresh_token": r.RefreshToken, "client_id": r.ClientID}
	case "":
		return fail(CodeInvalidRequest, "grant_type is required.")
	default:
		return fail(CodeUnsupportedGrantType, "Use authorization_code or refresh_token.")
	}

	for name, value := range required {
		if value == "" {
			return fail(CodeInvalidRequest, name+" is required.")
		}
	}

	return nil
}

// Exchange answers the token endpoint: an authorization code or a refresh token for a new pair of tokens. A refusal
// is an *Error; anything else is a server fault.
func (s *Service) Exchange(ctx context.Context, req TokenRequest) (Tokens, error) {
	if err := req.validate(); err != nil {
		return Tokens{}, err
	}

	client, err := s.q.GetOAuthClient(ctx, req.ClientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tokens{}, fail(CodeInvalidClient, "Unknown client.")
	}

	if err != nil {
		return Tokens{}, fmt.Errorf("oauth: get client: %w", err)
	}

	if req.Resource != "" && req.Resource != s.cfg.MCPURL {
		return Tokens{}, fail(CodeInvalidTarget, "Unknown resource.")
	}

	if req.GrantType == refreshKind {
		return s.refresh(ctx, req, client)
	}

	return s.exchangeCode(ctx, req, client)
}

// revokeReplay is a code that was already used: the connection it issued is revoked.
func (s *Service) revokeReplay(ctx context.Context, codeHash string) error {
	if used, gerr := s.q.GetOAuthRequestByCodeHash(ctx, text(codeHash)); gerr == nil && used.TokenID.Valid {
		if rerr := s.q.RevokeTokenByID(
			ctx,
			store.RevokeTokenByIDParams{ID: used.TokenID, RevokedAt: ts(s.now())},
		); rerr != nil {
			slog.ErrorContext(ctx, "oauth: revoke after code replay failed", "err", rerr)
		}
	}

	return fail(CodeInvalidGrant, "The code is not valid.")
}

// checkCode applies every binding of a burned code: client, redirect address, expiry and the PKCE verifier.
func (s *Service) checkCode(row store.OauthRequest, req TokenRequest) error {
	switch {
	case row.ClientID != req.ClientID,
		row.RedirectUri != req.RedirectURI,
		!row.CodeExpiresAt.Valid || !row.CodeExpiresAt.Time.After(s.now()),
		!verifyPKCE(req.CodeVerifier, row.CodeChallenge):
		return fail(CodeInvalidGrant, "The code is not valid.")
	case req.Resource != "" && req.Resource != row.Resource:
		return fail(CodeInvalidTarget, "Unknown resource.")
	default:
		return nil
	}
}

// exchangeCode burns the code and issues its connection in one transaction. A parallel replay blocks on the burnt
// row until the link is committed, so it always finds the connection to revoke; a server fault rolls the burn back.
// A code refused by its checks stays burnt.
func (s *Service) exchangeCode(ctx context.Context, req TokenRequest, client store.OauthClient) (Tokens, error) {
	codeHash := auth.HashToken(req.Code)

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Tokens{}, fmt.Errorf("oauth: begin: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }() // a no-op after Commit

	q := s.q.WithTx(tx)

	row, err := q.UseOAuthCode(ctx, store.UseOAuthCodeParams{CodeHash: text(codeHash), UsedAt: ts(s.now())})
	if errors.Is(err, pgx.ErrNoRows) {
		_ = tx.Rollback(ctx)

		return Tokens{}, s.revokeReplay(ctx, codeHash)
	}

	if err != nil {
		return Tokens{}, fmt.Errorf("oauth: use code: %w", err)
	}

	tokens, err := s.grant(ctx, q, row, req, client)

	var refused *Error
	if err != nil && !errors.As(err, &refused) {
		return Tokens{}, err
	}

	if cerr := tx.Commit(ctx); cerr != nil {
		return Tokens{}, fmt.Errorf("oauth: commit: %w", cerr)
	}

	if err != nil {
		return Tokens{}, err
	}

	if err = s.q.TouchOAuthClient(
		ctx,
		store.TouchOAuthClientParams{ID: client.ID, LastUsedAt: ts(s.now())},
	); err != nil {
		slog.WarnContext(ctx, "oauth: client use not recorded")
	}

	return tokens.pair, nil
}

// grant checks a burnt code and its owner, then issues the connection, inside the exchange's transaction.
func (s *Service) grant(
	ctx context.Context, q *store.Queries, row store.OauthRequest, req TokenRequest, client store.OauthClient,
) (issued, error) {
	if err := s.checkCode(row, req); err != nil {
		return issued{}, err
	}
	// The account may have been paused or deleted since the user approved.
	user, err := q.GetUserByID(ctx, row.UserID)
	if err != nil || user.Status != string(auth.StatusActive) {
		return issued{}, fail(CodeInvalidGrant, "The code is not valid.")
	}

	return s.issue(ctx, q, row, client)
}

// newPair makes an access token and a refresh token, with the hashes to store.
func (s *Service) newPair() (pair Tokens, accessHash, refreshHash string, err error) {
	access, accessHash, err := auth.NewToken()
	if err != nil {
		return Tokens{}, "", "", err
	}

	suffix, err := randomString(codeBytes)
	if err != nil {
		return Tokens{}, "", "", err
	}

	refresh := RefreshPrefix + suffix

	return Tokens{AccessToken: access, RefreshToken: refresh, ExpiresIn: s.accessSeconds()},
		accessHash, auth.HashToken(refresh), nil
}

// issue creates the connection: one api_tokens row holding the hashes of both tokens, linked to the request
// that was approved (in the same statement, so a failed link leaves no orphan row).
func (s *Service) issue(
	ctx context.Context, q *store.Queries, req store.OauthRequest, client store.OauthClient,
) (issued, error) {
	pair, accessHash, refreshHash, err := s.newPair()
	if err != nil {
		return issued{}, err
	}

	now := s.now()
	id := uuid.New()

	err = q.CreateOAuthToken(ctx, store.CreateOAuthTokenParams{
		ID: pgUUID(
			id,
		),
		UserID:           req.UserID,
		RequestID:        req.ID,
		Name:             client.Name,
		Hash:             accessHash,
		ClientID:         text(client.ID),
		Scope:            text(Scope),
		ExpiresAt:        ts(now.Add(s.cfg.AccessTTL)),
		RefreshHash:      text(refreshHash),
		RefreshExpiresAt: ts(now.Add(s.cfg.RefreshTTL)),
	})
	if err != nil {
		return issued{}, fmt.Errorf("oauth: create token: %w", err)
	}

	return issued{pair: pair, id: id}, nil
}

// refresh rotates the pair in one statement. Presenting the previous refresh token again means it leaked, so the
// whole connection is revoked.
func (s *Service) refresh(ctx context.Context, req TokenRequest, client store.OauthClient) (Tokens, error) {
	if req.Scope != "" && req.Scope != Scope {
		return Tokens{}, fail(CodeInvalidScope, "Only the mcp scope exists.")
	}

	pair, accessHash, refreshHash, err := s.newPair()
	if err != nil {
		return Tokens{}, err
	}

	now := s.now()
	oldHash := auth.HashToken(req.RefreshToken)

	_, err = s.q.RotateOAuthRefresh(ctx, store.RotateOAuthRefreshParams{
		OldRefreshHash: text(oldHash), ClientID: text(client.ID), NewHash: accessHash,
		NewExpiresAt: ts(now.Add(s.cfg.AccessTTL)), NewRefreshHash: text(refreshHash),
		NewRefreshExpiresAt: ts(now.Add(s.cfg.RefreshTTL)), Now: ts(now),
	})
	if err == nil {
		return pair, nil
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		return Tokens{}, fmt.Errorf("oauth: rotate refresh: %w", err)
	}

	if _, rerr := s.q.RevokeOAuthByPreviousRefresh(ctx, store.RevokeOAuthByPreviousRefreshParams{
		PreviousRefreshHash: text(oldHash), RevokedAt: ts(now),
	}); rerr != nil {
		slog.ErrorContext(ctx, "oauth: revoke after refresh reuse failed", "err", rerr)
	}

	return Tokens{}, fail(CodeInvalidGrant, "The refresh token is not valid.")
}

// Revoke ends the connection the token (access or refresh) belongs to, when it belongs to clientID. An unknown token
// or another client's is not an error (RFC 7009).
func (s *Service) Revoke(ctx context.Context, token, clientID string) error {
	_, err := s.q.RevokeOAuthToken(ctx, store.RevokeOAuthTokenParams{
		Hash: auth.HashToken(token), ClientID: text(clientID), RevokedAt: ts(s.now()),
	})
	if err != nil {
		return fmt.Errorf("oauth: revoke: %w", err)
	}

	return nil
}
