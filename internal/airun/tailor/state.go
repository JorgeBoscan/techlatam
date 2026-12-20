package tailor

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// GetTailoringState is GET /v1/tailor: the caller's consent, allowance and whether a CV is stored. It never calls the
// model.
func (s *Service) GetTailoringState(
	ctx context.Context, _ httpapi.GetTailoringStateRequestObject,
) (httpapi.GetTailoringStateResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return httpapi.GetTailoringState401JSONResponse{UnauthorizedJSONResponse: unauthorized()}, nil
	}

	st, err := s.state(ctx, user)
	if err != nil {
		s.log().ErrorContext(ctx, "tailor: the state could not be read", "class", stateClass(err))

		return httpapi.GetTailoringState503JSONResponse{
			AuthUnavailableJSONResponse: httpapi.AuthUnavailableJSONResponse{Body: errorBody(reasonUnavailable)},
		}, nil
	}

	return httpapi.GetTailoringState200JSONResponse(st), nil
}

// state is what the Tailoring page and the Privacy center show. With no tailoring text version in the settings the
// feature is unavailable (an error here, answered 503).
func (s *Service) state(ctx context.Context, user airun.User) (httpapi.TailoringState, error) {
	version := s.Shared.Model().TailoringConsentTextVersion
	if version == "" {
		return httpapi.TailoringState{}, errNotConfigured
	}

	consent, err := s.consentOf(ctx, user, version)
	if err != nil {
		return httpapi.TailoringState{}, err
	}

	allowance, err := s.allowance(ctx, user)
	if err != nil {
		return httpapi.TailoringState{}, err
	}

	_, err = s.Queries.GetCVContent(ctx, pgUUID(user.ID))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return httpapi.TailoringState{}, fmt.Errorf("tailor: reading the CV content: %w", err)
	}

	return httpapi.TailoringState{Consent: consent, Allowance: allowance, HasCvContent: err == nil}, nil
}

// allowance is this month's tailorings of the person and the policy's limit (absent for an admin).
func (s *Service) allowance(ctx context.Context, user airun.User) (httpapi.TailoringAllowance, error) {
	used, err := s.Used.Used(ctx, user, airun.PurposeTailoring)
	if err != nil {
		return httpapi.TailoringAllowance{}, fmt.Errorf("tailor: counting this month's tailorings: %w", err)
	}

	out := httpapi.TailoringAllowance{Used: used, ResetsAt: nextMonth(s.now())}
	if limit := s.Policy.For(user.Admin).TailoringsPerMonth; limit > 0 {
		out.Limit = &limit
	}

	return out, nil
}

// nextMonth is the first instant of the UTC month after now's.
func nextMonth(now time.Time) time.Time {
	n := now.UTC()

	return time.Date(n.Year(), n.Month()+1, 1, 0, 0, 0, 0, time.UTC)
}

func (s *Service) consentOf(ctx context.Context, user airun.User, version string) (httpapi.AIRunConsent, error) {
	out := httpapi.AIRunConsent{CurrentTextVersion: version}

	c, err := s.Queries.LatestTailoringConsent(ctx, pgUUID(user.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}

	if err != nil {
		return out, fmt.Errorf("tailor: reading the consent: %w", err)
	}

	out.Granted = c.Granted && c.TextVersion == version
	if out.Granted {
		out.GrantedAt = &c.CreatedAt.Time
	}

	if c.Granted {
		out.TextVersion = &c.TextVersion
	}

	return out, nil
}

// GrantTailoringConsent is POST /v1/tailor/consent: it records consent to the current text version (append-only; a
// grant that is already current adds nothing). Never pre-ticked: the person chooses it on the page.
func (s *Service) GrantTailoringConsent(
	ctx context.Context, _ httpapi.GrantTailoringConsentRequestObject,
) (httpapi.GrantTailoringConsentResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return httpapi.GrantTailoringConsent401JSONResponse{UnauthorizedJSONResponse: unauthorized()}, nil
	}

	if err := s.grant(ctx, user); err != nil {
		s.log().ErrorContext(ctx, "tailor: the consent could not be saved", "class", stateClass(err))

		return httpapi.GrantTailoringConsent503JSONResponse{
			AuthUnavailableOrPausedJSONResponse: serviceError(reasonUnavailable),
		}, nil
	}

	return httpapi.GrantTailoringConsent204Response{}, nil
}

func (s *Service) grant(ctx context.Context, user airun.User) error {
	version := s.Shared.Model().TailoringConsentTextVersion
	if version == "" {
		return errNotConfigured
	}

	c, err := s.consentOf(ctx, user, version)
	if err != nil || c.Granted {
		return err
	}

	return s.insertConsent(ctx, s.Queries, user.ID, true, version)
}

func (s *Service) insertConsent(
	ctx context.Context,
	q *store.Queries,
	id uuid.UUID,
	granted bool,
	version string,
) error {
	err := q.InsertTailoringConsent(ctx, store.InsertTailoringConsentParams{
		ID: pgUUID(uuid.New()), UserID: pgUUID(id), Granted: granted, TextVersion: version,
	})
	if err != nil {
		return fmt.Errorf("tailor: recording the consent: %w", err)
	}

	return nil
}

// WithdrawTailoringConsent is DELETE /v1/tailor/consent: it records the withdrawal and deletes the person's tailoring
// records in one transaction. The spend ledger stays, so the monthly allowance is not reset by withdrawing and granting
// again. It works whether or not tailoring is configured: it is the person's right.
func (s *Service) WithdrawTailoringConsent(
	ctx context.Context, _ httpapi.WithdrawTailoringConsentRequestObject,
) (httpapi.WithdrawTailoringConsentResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return httpapi.WithdrawTailoringConsent401JSONResponse{UnauthorizedJSONResponse: unauthorized()}, nil
	}

	if err := s.withdraw(ctx, user); err != nil {
		s.log().ErrorContext(ctx, "tailor: the consent could not be withdrawn", "class", stateClass(err))

		return httpapi.WithdrawTailoringConsent503JSONResponse{
			AuthUnavailableJSONResponse: httpapi.AuthUnavailableJSONResponse{Body: errorBody(reasonUnavailable)},
		}, nil
	}

	return httpapi.WithdrawTailoringConsent204Response{}, nil
}

func (s *Service) withdraw(ctx context.Context, user airun.User) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("tailor: starting the withdrawal: %w", err)
	}

	defer func() { _ = tx.Rollback(ctx) }()

	q := store.New(tx)
	if err = s.insertConsent(ctx, q, user.ID, false, s.withdrawalVersion(ctx, q, user)); err != nil {
		return err
	}

	if err = q.DeleteTailorings(ctx, pgUUID(user.ID)); err != nil {
		return fmt.Errorf("tailor: deleting the tailoring records: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("tailor: committing the withdrawal: %w", err)
	}

	return nil
}

// withdrawalVersion is the text version the withdrawal row carries: the current one, or the one last agreed to when
// tailoring is not configured.
func (s *Service) withdrawalVersion(ctx context.Context, q *store.Queries, user airun.User) string {
	if v := s.Shared.Model().TailoringConsentTextVersion; v != "" {
		return v
	}

	if c, err := q.LatestTailoringConsent(ctx, pgUUID(user.ID)); err == nil {
		return c.TextVersion
	}

	return "none"
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

// stateClass says why a state, grant or withdrawal failed, never what the error held.
func stateClass(err error) string {
	if errors.Is(err, errNotConfigured) {
		return "not_configured"
	}

	return "database"
}
