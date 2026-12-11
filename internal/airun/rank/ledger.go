package rank

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

var _ airun.Ledger = Ledger{}

// Ledger is airun.Ledger: one ai_usage row per model call, success, retry or failure (FR-016). The row keeps the
// subject key, not the user, as the thing that survives the account: ai_usage.user_id is cleared when the user is
// deleted and the row stays, so this month's global spend never shrinks.
type Ledger struct{ s *Service }

// Record implements airun.Ledger. A ranking's rows take the subject key from the ranking row (the ranking job has no
// request identity); any other row takes it from the signed-in session, and has none when there is none.
func (l Ledger) Record(ctx context.Context, e airun.UsageEntry) error {
	key, err := l.subjectKeyFor(ctx, e)
	if err != nil {
		return err
	}

	params := store.InsertAIUsageParams{
		ID:           pgUUID(uuid.New()),
		Purpose:      string(e.Purpose),
		Model:        e.Model,
		InputTokens:  int32(e.Usage.InputTokens),  //nolint:gosec // token counts are small
		OutputTokens: int32(e.Usage.OutputTokens), //nolint:gosec // token counts are small
		CostUsd:      e.Usage.CostUSD,
		SubjectKey:   key,
		Succeeded:    e.Succeeded,
	}

	if e.UserID != uuid.Nil {
		params.UserID = pgUUID(e.UserID)
	}

	if e.RankingID != nil {
		params.AiRankingID = pgUUID(*e.RankingID)
	}

	if err = l.s.Queries.InsertAIUsage(ctx, params); err != nil {
		return fmt.Errorf("rank: writing the usage ledger: %w", err)
	}

	return nil
}

func (l Ledger) subjectKeyFor(ctx context.Context, e airun.UsageEntry) ([]byte, error) {
	if e.RankingID != nil {
		row, err := l.s.Queries.GetAIRankingByID(ctx, pgUUID(*e.RankingID))
		if err == nil {
			return row.SubjectKey, nil
		}

		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("rank: reading the ranking for the ledger: %w", err)
		}
		// The ranking was deleted while it ran (the account went): the spend is still recorded, without a key.
		return nil, nil
	}

	if id, ok := auth.FromContext(ctx); ok && id.Method == auth.MethodSession {
		// No key is better than a wrong one: a session with no provider id, or no secret, records the row without one.
		key, err := l.s.subjectKey(ctx, airun.User{ID: id.UserID, Username: id.Username, Admin: id.Admin})
		if err == nil {
			return key, nil
		}
	}

	return nil, nil
}
