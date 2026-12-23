package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// actionOpenProfile is the admin_audit action of one support read of a profile (F11).
const actionOpenProfile = "user.open_profile"

// OpenProfileResult is what an admin gets when opening a profile: the stored profile.v1, nil when there is none.
type OpenProfileResult struct {
	Profile *profile.Document
}

// OpenProfile reads one user's stored profile for support (F11). The reason is checked before anything is read, and
// the audit row is written in the same transaction as the read: if either fails, no profile is returned. Nothing
// here logs the reason, the email or the profile.
func (s *AdminUsers) OpenProfile(
	ctx context.Context, actor auth.Identity, targetID uuid.UUID, reason string,
) (OpenProfileResult, error) {
	reason, err := cleanReason(reason)
	if err != nil {
		return OpenProfileResult{}, err
	}

	tx, err := s.cfg.Pool.Begin(ctx)
	if err != nil {
		return OpenProfileResult{}, fmt.Errorf("open profile: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	q := store.New(tx)

	target, err := q.GetUserByID(ctx, toPG(targetID))
	if errors.Is(err, pgx.ErrNoRows) {
		return OpenProfileResult{}, ErrUserNotFound
	}

	if err != nil {
		return OpenProfileResult{}, fmt.Errorf("open profile: load user: %w", err)
	}

	doc, found, err := profile.Read(ctx, q, targetID)
	if err != nil {
		return OpenProfileResult{}, err
	}

	if err = s.audit(ctx, q, actor.UserID, actionOpenProfile, target.ID, reason, nil); err != nil {
		return OpenProfileResult{}, err
	}

	if err = tx.Commit(ctx); err != nil {
		return OpenProfileResult{}, fmt.Errorf("open profile: commit: %w", err)
	}

	if !found {
		return OpenProfileResult{}, nil
	}

	return OpenProfileResult{Profile: &doc}, nil
}
