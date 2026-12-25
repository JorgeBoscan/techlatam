package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/subjectkey"
)

// actionReset is the admin_audit action of a reset.
const actionReset = "user.reset"

// ResetResult is the account after a reset.
type ResetResult struct {
	User store.AdminGetUserRow
}

// Reset deletes everything targetID holds and sets its language and theme back to the defaults, keeping the account,
// its sign-in identity, role, status and AI usage. Any account can be reset, the acting admin's own included. The
// lock, the delete and the audit row are one transaction; no identity-provider call, no mail.
func (s *AdminUsers) Reset(ctx context.Context, actor auth.Identity, targetID uuid.UUID) (ResetResult, error) {
	tx, err := s.cfg.Pool.Begin(ctx)
	if err != nil {
		return ResetResult{}, fmt.Errorf("reset: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	q := store.New(tx)

	locked, err := q.GetUserForUpdate(ctx, toPG(targetID))
	if errors.Is(err, pgx.ErrNoRows) {
		return ResetResult{}, ErrUserNotFound
	}

	if err != nil {
		return ResetResult{}, fmt.Errorf("reset: lock user: %w", err)
	}

	// The receipts come first: ResetUserData deletes the consents they are made from. The target's Google id is in
	// the sign-in name stored at their own sign-in (the actor here is the admin, not the target).
	if err = keepConsentReceipts(ctx, q, s.cfg.Log, s.cfg.SubjectSecret, locked.ID,
		subjectkey.GoogleID(auth.Identity{}, locked.CognitoUsername.String)); err != nil {
		return ResetResult{}, fmt.Errorf("reset: %w", err)
	}

	if err = ResetData(ctx, q, locked.ID); err != nil {
		return ResetResult{}, fmt.Errorf("reset: %w", err)
	}

	if err = s.audit(ctx, q, actor.UserID, actionReset, locked.ID, "",
		map[string]any{"self": targetID == actor.UserID}); err != nil {
		return ResetResult{}, err
	}

	if err = tx.Commit(ctx); err != nil {
		return ResetResult{}, fmt.Errorf("reset: commit: %w", err)
	}

	row, err := store.New(s.cfg.Pool).AdminGetUser(ctx, locked.ID)
	if err != nil {
		return ResetResult{}, fmt.Errorf("reset: reload user: %w", err)
	}

	return ResetResult{User: row}, nil
}

// ResetData deletes everything one account holds and puts its language and theme back to the defaults. It is the two
// statements of a reset and nothing else (no receipts, no audit row), shared with the restore replay
// (cmd/admin/restorereplay.go), which redoes a reset on a restored database. added_jobs (F18) may only be named in
// 21_added_jobs.sql, so it is its own statement.
func ResetData(ctx context.Context, q *store.Queries, userID pgtype.UUID) error {
	if err := q.DeleteAddedJobsForUser(ctx, userID); err != nil {
		return fmt.Errorf("delete added jobs: %w", err)
	}

	if err := q.ResetUserData(ctx, userID); err != nil {
		return fmt.Errorf("delete data: %w", err)
	}

	return nil
}
