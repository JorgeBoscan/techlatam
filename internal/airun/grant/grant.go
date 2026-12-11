// Package grant is the admin's pass through the AI run's eligibility gate and new-account cap (F12, FR-010 to FR-013).
// It implements httpapi.AIGrantService. A grant skips nothing else: the monthly allowance, the budget and the kill
// switch still apply, which the ranking guards decide.
package grant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/account"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The admin_audit actions of a grant and of its removal.
const (
	ActionGrant  = "users.ai_grant"
	ActionRevoke = "users.ai_revoke"

	targetUser = "user"
)

var _ httpapi.AIGrantService = (*Service)(nil)

// Service grants and revokes the pass.
type Service struct{ pool *pgxpool.Pool }

// New returns the service.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Grant gives the account the pass. Granting an account that has it changes nothing, and is audited all the same.
func (s *Service) Grant(ctx context.Context, actor auth.Identity, userID uuid.UUID, note string) error {
	return s.change(ctx, actor, userID, note, ActionGrant, func(ctx context.Context, q *store.Queries) (int64, error) {
		return q.InsertAIGrant(ctx, pgtype.UUID{Bytes: userID, Valid: true})
	})
}

// Revoke takes the pass away. Revoking an account that has none changes nothing, and is audited all the same.
func (s *Service) Revoke(ctx context.Context, actor auth.Identity, userID uuid.UUID, note string) error {
	return s.change(ctx, actor, userID, note, ActionRevoke, func(ctx context.Context, q *store.Queries) (int64, error) {
		return q.DeleteAIGrant(ctx, pgtype.UUID{Bytes: userID, Valid: true})
	})
}

// change runs the change and writes its audit row in one transaction: neither happens without the other.
func (s *Service) change(
	ctx context.Context,
	actor auth.Identity,
	userID uuid.UUID,
	note, action string,
	do func(ctx context.Context, q *store.Queries) (int64, error),
) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("grant: starting the transaction: %w", err)
	}

	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }() // a no-op after the commit

	q := store.New(tx)
	target := pgtype.UUID{Bytes: userID, Valid: true}

	if _, err = q.GetUserByID(ctx, target); errors.Is(err, pgx.ErrNoRows) {
		return account.ErrUserNotFound
	} else if err != nil {
		return fmt.Errorf("grant: reading the account: %w", err)
	}

	changed, err := do(ctx, q)
	if err != nil {
		return fmt.Errorf("grant: %s: %w", action, err)
	}

	details, err := json.Marshal(map[string]bool{"changed": changed > 0})
	if err != nil {
		return fmt.Errorf("grant: audit details: %w", err)
	}

	if _, err = q.CreateAdminAuditEntry(ctx, store.CreateAdminAuditEntryParams{
		ID: pgtype.UUID{Bytes: uuid.New(), Valid: true}, AdminUserID: pgtype.UUID{Bytes: actor.UserID, Valid: true},
		Action: action, TargetType: targetUser, TargetID: pgtype.Text{String: userID.String(), Valid: true},
		Reason: strings.TrimSpace(note), DetailsJson: details,
	}); err != nil {
		return fmt.Errorf("grant: audit %s: %w", action, err)
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("grant: committing: %w", err)
	}

	return nil
}
