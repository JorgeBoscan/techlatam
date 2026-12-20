package rank

import (
	"context"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// GrantAIRunConsent is POST /v1/ai-run/consent: it records consent to the current text version (append-only; a grant
// that is already current adds nothing). Consent is a choice the user makes on the page, never pre-ticked.
func (s *Service) GrantAIRunConsent(
	ctx context.Context, _ httpapi.GrantAIRunConsentRequestObject,
) (httpapi.GrantAIRunConsentResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return httpapi.GrantAIRunConsent401JSONResponse{UnauthorizedJSONResponse: unauthorizedBody()}, nil
	}

	model, ok := s.model(ctx)
	if !ok {
		return httpapi.GrantAIRunConsent503JSONResponse{
			AuthUnavailableOrPausedJSONResponse: serviceError(ReasonUnavailable),
		}, nil
	}

	have, err := s.consented(ctx, pgUUID(user.ID), model.ConsentTextVersion)
	if err == nil && !have {
		err = s.Queries.InsertAIRunConsent(ctx, store.InsertAIRunConsentParams{
			ID: pgUUID(uuid.New()), UserID: pgUUID(user.ID), Granted: true, TextVersion: model.ConsentTextVersion,
		})
	}

	if err != nil {
		s.Log.ErrorContext(ctx, "ai run: the consent could not be saved", "error", err)

		return httpapi.GrantAIRunConsent503JSONResponse{
			AuthUnavailableOrPausedJSONResponse: serviceError(ReasonUnavailable),
		}, nil
	}

	return httpapi.GrantAIRunConsent204Response{}, nil
}

// WithdrawAIRunConsent is DELETE /v1/ai-run/consent: it records the withdrawal and deletes the user's
// cv_contents in one
// transaction (FR-003). It works whether or not the AI is configured: it is the user's right.
func (s *Service) WithdrawAIRunConsent(
	ctx context.Context, _ httpapi.WithdrawAIRunConsentRequestObject,
) (httpapi.WithdrawAIRunConsentResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return httpapi.WithdrawAIRunConsent401JSONResponse{UnauthorizedJSONResponse: unauthorizedBody()}, nil
	}

	if err := s.withdraw(ctx, user); err != nil {
		s.Log.ErrorContext(ctx, "ai run: the consent could not be withdrawn", "error", err)

		return httpapi.WithdrawAIRunConsent503JSONResponse{
			AuthUnavailableJSONResponse: httpapi.AuthUnavailableJSONResponse{Body: errorBody(ReasonUnavailable)},
		}, nil
	}

	return httpapi.WithdrawAIRunConsent204Response{}, nil
}

func (s *Service) withdraw(ctx context.Context, user airun.User) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err //nolint:wrapcheck // logged by the caller, which names the step
	}

	defer func() { _ = tx.Rollback(ctx) }()

	q := store.New(tx)

	version := s.withdrawalVersion(ctx, q, user)
	if err = q.InsertAIRunConsent(ctx, store.InsertAIRunConsentParams{
		ID: pgUUID(uuid.New()), UserID: pgUUID(user.ID), Granted: false, TextVersion: version,
	}); err != nil {
		return err //nolint:wrapcheck // as above
	}

	if err = q.DeleteCVContents(ctx, pgUUID(user.ID)); err != nil {
		return err //nolint:wrapcheck // as above
	}

	return tx.Commit(ctx) //nolint:wrapcheck // as above
}

// withdrawalVersion is the text version the withdrawal row carries: the current one, or the one last agreed to when no
// model is configured.
func (s *Service) withdrawalVersion(ctx context.Context, q *store.Queries, user airun.User) string {
	if m, ok := s.model(ctx); ok {
		return m.ConsentTextVersion
	}

	if c, err := q.LatestAIRunConsent(ctx, pgUUID(user.ID)); err == nil {
		return c.TextVersion
	}

	return "none"
}
