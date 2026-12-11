package rank

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const uniqueViolation = "23505"

// StartAIRun is POST /v1/ai-run: the guards, then the user's top matches, then a running ranking and the async start.
// Nothing is counted here: only a ranking that finishes successfully uses the month's run.
func (s *Service) StartAIRun(
	ctx context.Context, _ httpapi.StartAIRunRequestObject,
) (httpapi.StartAIRunResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return httpapi.StartAIRun401JSONResponse{UnauthorizedJSONResponse: unauthorizedBody()}, nil
	}

	if err := (Guards{s}).Check(ctx, user, airun.PurposeAIRank); err != nil {
		return startRefusal(s.refusalReason(ctx, err)), nil
	}

	ids, err := s.topMatchIDs(ctx, user)
	if err != nil {
		return startRefusal(s.refusalReason(ctx, err)), nil
	}

	id, err := s.startRanking(ctx, user, s.ModelEntry().ID, ids)
	if err != nil {
		return startRefusal(s.refusalReason(ctx, err)), nil
	}

	return httpapi.StartAIRun202JSONResponse{RankingId: id}, nil
}

// refusalReason is the reason to answer with: a refusal's own, or `unavailable` for an error that could not decide.
// Such an error is logged without its text (it can name a parameter) beyond a short summary.
func (s *Service) refusalReason(ctx context.Context, err error) string {
	var r *airun.Refusal
	if errors.As(err, &r) {
		return r.Reason
	}

	s.Log.ErrorContext(ctx, "ai run: a check could not be made", "error", err)

	return ReasonUnavailable
}

// topMatchIDs is the ids of the user's best TopMatches regular matches, best first. No profile or no match is a
// refusal.
func (s *Service) topMatchIDs(ctx context.Context, user airun.User) ([]uuid.UUID, error) {
	page, err := s.Matches.List(ctx, user.ID, jobs.Query{Limit: TopMatches, Sort: jobs.SortMatch})
	if errors.Is(err, jobs.ErrProfileRequired) {
		return nil, &airun.Refusal{Reason: ReasonNoMatches}
	}

	if err != nil {
		return nil, fmt.Errorf("rank: listing the matches: %w", err)
	}

	if len(page.Items) == 0 {
		return nil, &airun.Refusal{Reason: ReasonNoMatches}
	}

	ids := make([]uuid.UUID, 0, len(page.Items))
	for _, it := range page.Items {
		ids = append(ids, it.ID)
	}

	return ids, nil
}

// startRanking stores the running ranking, with the subject key the ranking job reads, and starts it. The unique
// indexes make a second concurrent start (same user, or same person under another account) a `running` refusal. A start
// that cannot be made fails the ranking at once, so the user is never left on a run that will not happen.
func (s *Service) startRanking(
	ctx context.Context, user airun.User, model string, ids []uuid.UUID,
) (uuid.UUID, error) {
	key, err := s.subjectKey(ctx, user)
	if err != nil {
		return uuid.Nil, err
	}

	pgIDs := make([]pgtype.UUID, 0, len(ids))
	for _, id := range ids {
		pgIDs = append(pgIDs, pgUUID(id))
	}

	id := uuid.New()

	err = s.insertRanking(ctx, user, store.InsertAIRankingParams{
		ID: pgUUID(id), UserID: pgUUID(user.ID), InputJobIds: pgIDs, Model: model, SubjectKey: key,
	})
	if err != nil {
		return uuid.Nil, err
	}

	if err = s.Invoker.Start(ctx, id.String()); err != nil {
		if _, failErr := s.Queries.FailAIRanking(
			context.WithoutCancel(
				ctx,
			),
			store.FailAIRankingParams{ID: pgUUID(id), ErrorCode: pgtype.Text{String: codeUnavailable, Valid: true}},
		); failErr != nil && !errors.Is(failErr, pgx.ErrNoRows) {
			s.Log.ErrorContext(ctx, "ai run: a ranking that could not start was not closed", "error", failErr)
		}

		return uuid.Nil, fmt.Errorf("rank: starting the ranking: %w", err)
	}

	return id, nil
}

// insertRanking stores the running ranking in one transaction with the new-account cap's final check: the cap lock is
// taken, today's runs are counted, and only then is the row inserted, so the lock covers the count and the insert.
func (s *Service) insertRanking(ctx context.Context, user airun.User, p store.InsertAIRankingParams) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("rank: starting the transaction: %w", err)
	}

	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }() // a no-op after the commit

	q := s.Queries.WithTx(tx)

	if err = s.lockedCap(ctx, q, user); err != nil {
		return err
	}

	if _, err = q.InsertAIRanking(ctx, p); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return &airun.Refusal{Reason: ReasonRunning}
		}

		return fmt.Errorf("rank: storing the ranking: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("rank: committing the ranking: %w", err)
	}

	return nil
}
