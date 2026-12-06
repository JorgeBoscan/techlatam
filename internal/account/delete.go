package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/platform/mailer"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Postgres error codes for a delete blocked by a foreign key: ON DELETE RESTRICT (admin_audit rows keep the
// account alive) reports restrict_violation; a NO ACTION key would report foreign_key_violation.
const (
	restrictViolation   = "23001"
	foreignKeyViolation = "23503"
)

// deletedNotes is the plain-text note sent after a deletion, by the user's locale. English is the fallback.
var deletedNotes = map[string]struct{ subject, body string }{
	"en": {"Your TechLatam account was deleted", "Your TechLatam account and its data were deleted."},
	"es": {"Tu cuenta de TechLatam fue eliminada", "Tu cuenta de TechLatam y sus datos fueron eliminados."},
	"pt": {"Sua conta do TechLatam foi excluida", "Sua conta do TechLatam e seus dados foram excluidos."},
}

// Delete removes the account and its sign-in identity.
//
// Order: the database first, then the identity. With the identity first, a failed database step would leave a user
// who can no longer sign in to retry and data that nobody can delete. With the database first, an identity failure
// leaves a tombstone, and the retry (id.Deleted) finishes the job.
func (s *Service) Delete(ctx context.Context, id auth.Identity) error {
	if id.Admin {
		return ErrAdmin
	}

	var gone store.User

	if !id.Deleted {
		u, err := s.deleteRows(ctx, id)
		if err != nil {
			return err
		}

		gone = u
	}

	if err := s.cfg.Deleter.DeleteIdentity(ctx, id.Username); err != nil {
		// The kind only: the provider's error text may carry the user name.
		s.cfg.Log.ErrorContext(ctx, "identity deletion failed", "kind", fmt.Sprintf("%T", err))

		return ErrIncomplete
	}

	if !id.Deleted { // on a retry the address is gone
		s.sendNote(ctx, gone)
	}

	return nil
}

// deleteRows deletes the user (every user table cascades) and remembers the subject, in one transaction. It returns
// the row as it was, for the note.
func (s *Service) deleteRows(ctx context.Context, id auth.Identity) (store.User, error) {
	tx, err := s.cfg.Pool.Begin(ctx)
	if err != nil {
		return store.User{}, fmt.Errorf("begin: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	q := store.New(tx)
	pgID := pgtype.UUID{Bytes: id.UserID, Valid: true}

	u, err := q.GetUserByID(ctx, pgID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return store.User{}, fmt.Errorf("read user: %w", err)
	}

	if _, err = q.DeleteUser(ctx, pgID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && (pgErr.Code == restrictViolation || pgErr.Code == foreignKeyViolation) {
			return store.User{}, ErrAdmin // admin_audit is ON DELETE RESTRICT; the transaction rolls back
		}

		return store.User{}, fmt.Errorf("delete user: %w", err)
	}

	ttl := int32(s.cfg.TombstoneTTLMinutes) //nolint:gosec // config bounds it to 1440
	if err = q.InsertDeletedSubject(ctx, id.Subject); err != nil {
		return store.User{}, fmt.Errorf("remember subject: %w", err)
	}

	if err = q.PurgeDeletedSubjects(ctx, ttl); err != nil {
		return store.User{}, fmt.Errorf("purge subjects: %w", err)
	}

	return u, tx.Commit(ctx)
}

// sendNote is best effort: a failure is logged without the address and never fails the request.
func (s *Service) sendNote(ctx context.Context, u store.User) {
	if u.Email == "" {
		return
	}

	note, ok := deletedNotes[u.Locale]
	if !ok {
		note = deletedNotes["en"]
	}

	err := s.cfg.Mailer.Send(ctx, mailer.Message{
		From: s.cfg.MailFrom, To: []string{u.Email}, Subject: note.subject, Body: note.body,
	})
	if err != nil {
		s.cfg.Log.WarnContext(ctx, "deletion note not sent")
	}
}
