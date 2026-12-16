package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const actionLetIn = "user.let_in"

// LetIn moves a waitlisted account to active and audits it with the optional note, in one transaction. It never reads
// the user cap: the cap only places new sign-ups, and an admin may take the active count over it. Any status but
// waitlist is ErrStateConflict. The note was validated by the caller.
func (s *AdminUsers) LetIn(
	ctx context.Context, actor auth.Identity, targetID uuid.UUID, note string,
) (store.AdminGetUserRow, error) {
	tx, err := s.cfg.Pool.Begin(ctx)
	if err != nil {
		return store.AdminGetUserRow{}, fmt.Errorf("let in: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	q := store.New(tx)

	if _, err = q.GetUserForUpdate(ctx, toPG(targetID)); errors.Is(err, pgx.ErrNoRows) {
		return store.AdminGetUserRow{}, ErrUserNotFound
	} else if err != nil {
		return store.AdminGetUserRow{}, fmt.Errorf("let in: lock user: %w", err)
	}

	row, err := q.LetInUser(ctx, toPG(targetID))
	if errors.Is(err, pgx.ErrNoRows) {
		return store.AdminGetUserRow{}, ErrStateConflict
	}

	if err != nil {
		return store.AdminGetUserRow{}, fmt.Errorf("let in: set status: %w", err)
	}

	if err = s.audit(ctx, q, actor.UserID, actionLetIn, row.ID, note,
		map[string]any{"previous_status": "waitlist"}); err != nil {
		return store.AdminGetUserRow{}, err
	}

	if err = tx.Commit(ctx); err != nil {
		return store.AdminGetUserRow{}, fmt.Errorf("let in: commit: %w", err)
	}

	return store.New(s.cfg.Pool).AdminGetUser(ctx, row.ID)
}
