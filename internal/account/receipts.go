package account

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/subjectkey"
)

// keepConsentReceipts keeps one pseudonymous receipt per consent record of the user, inside the caller's deletion or
// reset transaction and before the consents go (FR-003, FR-004). The receipt holds the keyed hash of the Google id (the
// AI quota's scheme), the key's fingerprint, and the record's purpose, text version, grant or withdrawal and date;
// nothing else, and no link to the account. A receipt never blocks a data right (workspace ruling 2026-12-16): with no
// Google id, no configured secret, or a secret that cannot be read, nothing is kept and one line without personal data
// is logged (the unreadable secret at ERROR level, with the error's type and never its text, so an alarm can count it),
// and the deletion or reset goes ahead. Only a failed INSERT returns an error: the transaction is already aborted then.
func keepConsentReceipts(
	ctx context.Context,
	q *store.Queries,
	log *slog.Logger,
	secret func(context.Context) (string, error),
	userID pgtype.UUID,
	googleID string,
) error {
	if googleID == "" {
		log.WarnContext(ctx, "consent receipt not kept: no Google id for the account", "reason", "no_google_id")

		return nil
	}

	var key string

	if secret != nil {
		var err error
		if key, err = secret(ctx); err != nil {
			// The kind only: the provider's error text may carry a parameter name or worse.
			log.ErrorContext(
				ctx,
				"consent receipt not kept",
				"reason",
				"secret_unreadable",
				"kind",
				fmt.Sprintf("%T", err),
			)

			return nil
		}
	}

	if key == "" {
		log.WarnContext(
			ctx,
			"consent receipt not kept: the subject-key secret is not configured",
			"reason",
			"no_secret",
		)

		return nil
	}

	if _, err := q.KeepConsentReceipts(ctx, store.KeepConsentReceiptsParams{
		SubjectKey: subjectkey.Key(key, googleID), KeyFingerprint: subjectkey.Fingerprint(key), UserID: userID,
	}); err != nil {
		return fmt.Errorf("keep consent receipts: %w", err)
	}

	return nil
}
