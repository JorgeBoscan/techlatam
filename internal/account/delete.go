package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/subjectkey"
)

// Postgres error codes for a delete blocked by a foreign key: ON DELETE RESTRICT (admin_audit rows keep the
// account alive) reports restrict_violation; a NO ACTION key would report foreign_key_violation.
const (
	restrictViolation   = "23001"
	foreignKeyViolation = "23503"
)

// Delete removes the account and its sign-in identity.
//
// Order: the database first, then the identity. With the identity first, a failed database step would leave a user
// who can no longer sign in to retry and data that nobody can delete. With the database first, an identity failure
// leaves a tombstone, and the retry (id.Deleted) finishes the job.
func (s *Service) Delete(ctx context.Context, id auth.Identity) error {
	if id.Admin {
		return ErrAdmin
	}

	if !id.Deleted {
		if err := s.deleteRows(ctx, id); err != nil {
			return err
		}
	}

	if err := s.cfg.Deleter.DeleteIdentity(ctx, id.Username); err != nil {
		// The kind only: the provider's error text may carry the user name.
		s.cfg.Log.ErrorContext(ctx, "identity deletion failed", "kind", fmt.Sprintf("%T", err))

		return ErrIncomplete
	}

	return nil
}

// deleteRows deletes the user (every user table cascades) and remembers the subject, in one transaction.
func (s *Service) deleteRows(ctx context.Context, id auth.Identity) error {
	tx, err := s.cfg.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	q := store.New(tx)
	pgID := pgtype.UUID{Bytes: id.UserID, Valid: true}

	// The receipts come first: DeleteUser cascades to the consents they are made from.
	if err = keepConsentReceipts(ctx, q, s.cfg.Log, s.cfg.SubjectSecret, pgID,
		subjectkey.GoogleID(id, id.Username)); err != nil {
		return err
	}

	if _, err = q.DeleteUser(ctx, pgID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && (pgErr.Code == restrictViolation || pgErr.Code == foreignKeyViolation) {
			return ErrAdmin // admin_audit is ON DELETE RESTRICT; the transaction rolls back
		}

		return fmt.Errorf("delete user: %w", err)
	}

	ttl := int32(s.cfg.TombstoneTTLMinutes) //nolint:gosec // config bounds it to 1440
	if err = q.InsertDeletedSubject(ctx, id.Subject); err != nil {
		return fmt.Errorf("remember subject: %w", err)
	}

	if err = q.PurgeDeletedSubjects(ctx, ttl); err != nil {
		return fmt.Errorf("purge subjects: %w", err)
	}

	return tx.Commit(ctx)
}
