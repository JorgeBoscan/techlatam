package pass

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// purgeReceipts removes the consent receipts kept more than days ago (FR-006), as the last step of the pass: it rides
// the daily ingest schedule. A failure is logged and retried by the next run; it never fails the pass, which has
// nothing to do with consent. days <= 0 purges nothing.
func purgeReceipts(ctx context.Context, q *store.Queries, w io.Writer, now time.Time, days int) {
	if days <= 0 {
		return
	}

	n, err := q.PurgeConsentReceipts(ctx, pgtype.Timestamptz{Time: now.AddDate(0, 0, -days), Valid: true})
	if err != nil {
		slog.Error("ingest: consent receipt purge failed", "error", safeText(err))

		return
	}

	_, _ = fmt.Fprintf(w, "consent receipts: %d purged\n", n)
}
