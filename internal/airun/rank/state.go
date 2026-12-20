package rank

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// GetAIRunState is GET /v1/ai-run: what the AI run page shows for the caller. It never calls the model.
func (s *Service) GetAIRunState(
	ctx context.Context, _ httpapi.GetAIRunStateRequestObject,
) (httpapi.GetAIRunStateResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return httpapi.GetAIRunState401JSONResponse{UnauthorizedJSONResponse: unauthorizedBody()}, nil
	}

	model, ok := s.model(ctx)
	if !ok {
		// No model configured: the page shows "unavailable" and nothing else can be said about the run.
		return httpapi.GetAIRunState503JSONResponse{
			AuthUnavailableJSONResponse: httpapi.AuthUnavailableJSONResponse{Body: errorBody(ReasonUnavailable)},
		}, nil
	}

	st, err := s.buildState(ctx, user, model)
	if err != nil {
		s.Log.ErrorContext(ctx, "ai run: the state could not be read", "error", err)

		return httpapi.GetAIRunState503JSONResponse{
			AuthUnavailableJSONResponse: httpapi.AuthUnavailableJSONResponse{Body: errorBody(ReasonUnavailable)},
		}, nil
	}

	return httpapi.GetAIRunState200JSONResponse(st), nil
}

func (s *Service) buildState(ctx context.Context, user airun.User, model settings.AIModel) (httpapi.AIRunState, error) {
	var st httpapi.AIRunState

	st.Processor = processorOf(model)
	st.ResetsOn = openapi_types.Date{Time: monthStart(s.Now()).AddDate(0, 1, 0)}

	if limit := s.Policy.For(user.Admin).AIRunsPerMonth; limit > 0 {
		st.Limit = &limit
	}

	consent, err := s.consentOf(ctx, user, model)
	if err != nil {
		return st, err
	}

	st.Consent = consent
	st.Cv = s.cvStateOf(ctx, user)

	latest, err := s.latestRanking(ctx, user)
	if err != nil {
		return st, err
	}

	st.LatestRanking = latest

	used, err := s.usedOrZero(ctx, user)
	if err != nil {
		return st, err
	}

	st.Used = used
	st.State = s.stateOf(ctx, user, latest, used)

	return s.withAbuseState(ctx, user, st)
}

// withAbuseState adds the gate and the cap to the state (FR-009). A settings set without either block shows
// `unavailable` over the states that would let a run start; running, used, paused and budget keep their priority.
func (s *Service) withAbuseState(
	ctx context.Context,
	user airun.User,
	st httpapi.AIRunState,
) (httpapi.AIRunState, error) {
	el, capState, ok, err := s.abuseState(ctx, user)
	if err != nil {
		return st, err
	}

	st.Eligibility, st.NewAccountCap = el, capState

	switch st.State {
	case httpapi.AIRunStateStateAvailable, httpapi.AIRunStateStateFailed, httpapi.AIRunStateStateNoMatches:
		if !ok {
			st.State = httpapi.AIRunStateStateUnavailable
		}
	}

	return st, nil
}

func processorOf(m settings.AIModel) httpapi.AIRunProcessor {
	p := httpapi.AIRunProcessor{Maker: m.Maker, RetentionCopy: m.RetentionCopy}
	for _, h := range m.Hosts {
		p.Hosts = append(p.Hosts, struct {
			Name string `json:"name"`
		}{Name: h.Name})
	}

	return p
}

func (s *Service) consentOf(
	ctx context.Context,
	user airun.User,
	model settings.AIModel,
) (httpapi.AIRunConsent, error) {
	out := httpapi.AIRunConsent{CurrentTextVersion: model.ConsentTextVersion}

	c, err := s.Queries.LatestAIRunConsent(ctx, pgUUID(user.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}

	if err != nil {
		return out, fmt.Errorf("rank: reading the consent: %w", err)
	}

	out.Granted = c.Granted && c.TextVersion == model.ConsentTextVersion
	if out.Granted {
		out.GrantedAt = &c.CreatedAt.Time
	}

	if c.Granted {
		out.TextVersion = &c.TextVersion
	}

	return out, nil
}

// cvStateOf is when the CV part may next be replaced and the end of the correction window, for the page's CV card. An
// admin has no cooldown (the profile rules), so shows no next date. A profile that cannot be read shows neither.
func (s *Service) cvStateOf(ctx context.Context, user airun.User) httpapi.AIRunCVState {
	var out httpapi.AIRunCVState

	res, err := s.Profiles.Get(ctx, user.ID)
	if err != nil {
		if !errors.Is(err, profile.ErrNotFound) {
			s.Log.WarnContext(ctx, "ai run: the profile dates could not be read", "error", err)
		}

		return out
	}

	if s.Policy.For(user.Admin).CVExempt { // exempt through limits.Policy: no dates to show
		return out
	}

	now := s.Now()

	if t := res.Dates.CorrectionUntil; t != nil && t.After(now) {
		out.CorrectionUntil = t
	}

	if t := res.Dates.NextAllowed; t != nil && t.After(now) {
		out.NextUploadOn = &openapi_types.Date{Time: t.UTC()}
	}

	return out
}

func (s *Service) latestRanking(ctx context.Context, user airun.User) (*httpapi.AIRunLatest, error) {
	row, err := s.Queries.LatestAIRankingThisMonth(ctx, pgUUID(user.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // no ranking this month is a normal answer, not an error
	}

	if err != nil {
		return nil, fmt.Errorf("rank: reading the latest ranking: %w", err)
	}

	row, err = s.failIfStuck(ctx, row)
	if err != nil {
		return nil, err
	}

	return &httpapi.AIRunLatest{
		Id: openapi_types.UUID(row.ID.Bytes), Month: row.Month.Time.Format("2006-01"),
		Status: httpapi.AIRunLatestStatus(row.Status), CreatedAt: row.CreatedAt.Time,
	}, nil
}

// failIfStuck is the poll's timeout (NFR-002): a ranking still running after StuckAfter is failed here, so no sweeper
// is needed. The row it returns is the current one.
func (s *Service) failIfStuck(ctx context.Context, row store.AiRanking) (store.AiRanking, error) {
	if row.Status != "running" || s.Now().Sub(row.CreatedAt.Time) < StuckAfter {
		return row, nil
	}

	failed, err := s.Queries.FailStaleAIRanking(ctx, store.FailStaleAIRankingParams{
		ID: row.ID, MaxAgeSeconds: StuckAfter.Seconds(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// It finished (or failed) between the read and the update: read it again.
		return s.Queries.GetAIRankingByID(ctx, row.ID)
	}

	if err != nil {
		return row, fmt.Errorf("rank: failing a stuck ranking: %w", err)
	}

	return failed, nil
}

// usedOrZero is this month's successful runs of the person. A person whose provider id is unknown (no subject key) has
// none counted, and cannot start a run either: the guard refuses them.
func (s *Service) usedOrZero(ctx context.Context, user airun.User) (int, error) {
	n, err := s.usedThisMonth(ctx, user)
	if errors.Is(err, ErrNoSubject) {
		return 0, nil
	}

	return n, err
}

// stateOf maps the run to the page's state. Running and used come first (the stored ranking shows under them); the
// pause and the budget stop a new run; a failed last run and an empty match list are shown as such.
func (s *Service) stateOf(
	ctx context.Context, user airun.User, latest *httpapi.AIRunLatest, used int,
) httpapi.AIRunStateState {
	switch {
	case latest != nil && latest.Status == httpapi.AIRunLatestStatusRunning:
		return httpapi.AIRunStateStateRunning
	case s.Policy.For(user.Admin).AIRunsPerMonth > 0 && used >= s.Policy.For(user.Admin).AIRunsPerMonth:
		return httpapi.AIRunStateStateUsed
	}

	if blocked, state := s.globalBlock(ctx); blocked {
		return state
	}

	if latest != nil && latest.Status == httpapi.AIRunLatestStatusFailed {
		return httpapi.AIRunStateStateFailed
	}

	if _, err := s.topMatchIDs(ctx, user); err != nil && errors.As(err, new(*airun.Refusal)) {
		return httpapi.AIRunStateStateNoMatches
	}

	return httpapi.AIRunStateStateAvailable
}

// globalBlock is true, with the page state to show, when the pause, the budget or a missing model stops a new run.
func (s *Service) globalBlock(ctx context.Context) (bool, httpapi.AIRunStateState) {
	_, err := s.checkGlobal(ctx)
	if err == nil {
		return false, ""
	}

	var r *airun.Refusal
	if errors.As(err, &r) && r.Reason != ReasonUnavailable {
		return true, httpapi.AIRunStateStatePaused
	}

	return true, httpapi.AIRunStateStateUnavailable
}
