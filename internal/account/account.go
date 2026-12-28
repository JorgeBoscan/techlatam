// Package account holds the account rights behind /v1/me: deleting the account (with the sign-in identity) and
// exporting everything stored about it. Both walk the same schema-derived list of user-keyed tables, so a table added
// later is covered without a code change here.
package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

var (
	// ErrAdmin means an admin account cannot be deleted here (maps to 409 admin_cannot_delete).
	ErrAdmin = errors.New("admin cannot delete own account")
	// ErrIncomplete means the data is deleted but the sign-in identity is not yet (maps to 503
	// deletion_incomplete); the caller retries and the retry finishes.
	ErrIncomplete = errors.New("data deleted, identity not yet removed")
)

// IdentityDeleter signs the user out everywhere and removes their sign-in identity (Cognito in AWS). An identity
// that is already gone is success (nil), so a retry can finish the job.
type IdentityDeleter interface {
	DeleteIdentity(ctx context.Context, username string) error
}

// Config is what Service needs.
type Config struct {
	Pool    *pgxpool.Pool
	Deleter IdentityDeleter
	// TombstoneTTLMinutes is the sign-in (ID) token lifetime: how long a deleted account's subject is remembered.
	TombstoneTTLMinutes int
	// SubjectSecret reads the AI subject-key secret, which hashes the Google id in a consent receipt
	// (internal/subjectkey). An empty value with a nil error means "not configured", and an error means it could not
	// be read: either way no receipt is kept and the deletion still goes ahead (the error is logged at ERROR level).
	SubjectSecret func(ctx context.Context) (string, error)
	Log           *slog.Logger
}

// Service deletes and exports accounts.
type Service struct {
	cfg Config
}

// New builds a Service.
func New(cfg Config) *Service { return &Service{cfg: cfg} }

// UpdateSettings sets the locale and/or theme the caller gave (nil leaves a field as it is) and returns the updated
// row. The database CHECK constraints are the last line of defence; the HTTP layer validates the values first.
func (s *Service) UpdateSettings(ctx context.Context, userID uuid.UUID, locale, theme *string) (store.User, error) {
	arg := store.UpdateUserSettingsParams{ID: pgtype.UUID{Bytes: userID, Valid: true}}
	if locale != nil {
		arg.Locale = pgtype.Text{String: *locale, Valid: true}
	}

	if theme != nil {
		arg.Theme = pgtype.Text{String: *theme, Valid: true}
	}

	u, err := store.New(s.cfg.Pool).UpdateUserSettings(ctx, arg)
	if err != nil {
		return store.User{}, fmt.Errorf("update settings: %w", err)
	}

	return u, nil
}
