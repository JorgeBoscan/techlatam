package rank

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

var _ airun.Guards = Guards{}

// Guards is airun.Guards: the checks that must pass before any CV read or model call (AGENTS.md "Product guardrails").
// The order is fixed: the service pause, the global budget, that the AI is configured, the abuse settings, the user's
// consent at the current text version, the eligibility gate and the new-account cap, and last the monthly allowance.
// Pause, budget, consent and the allowance apply to everyone, an admin and an account with a grant included (the
// allowance only because limits.Policy gives an admin none); only the gate and the cap are skipped, through
// limits.Policy's SkipAIGate or a grant (never a role check here).
type Guards struct{ s *Service }

// Check implements airun.Guards. It returns an *airun.Refusal when the answer is no, and any other error when it could
// not decide: the caller refuses then too (fail closed).
func (g Guards) Check(ctx context.Context, user airun.User, _ airun.Purpose) error {
	model, err := g.s.checkGlobal(ctx)
	if err != nil {
		return err
	}

	// The abuse settings come before consent so that a set without them refuses as `unavailable` for everyone.
	if _, _, err = g.s.abuseSettings(ctx); err != nil {
		return err
	}

	if err = g.s.checkConsent(ctx, user, model); err != nil {
		return err
	}

	if err = g.s.checkAbuse(ctx, user); err != nil {
		return err
	}

	return g.s.checkAllowance(ctx, user)
}

// checkGlobal is the part of the guards that needs no user: the pause, the budget and that a model and a key exist.
// The ranking job runs it before every call too, so a pause or a spent budget stops a run that was already started.
func (s *Service) checkGlobal(ctx context.Context) (settings.AIModel, error) {
	if s.Settings.Paused(ctx) {
		return settings.AIModel{}, &airun.Refusal{Reason: ReasonPaused}
	}

	if err := s.Budget.Check(ctx); err != nil {
		if errors.Is(err, aibudget.ErrBudgetSpent) {
			return settings.AIModel{}, &airun.Refusal{Reason: ReasonBudget}
		}

		return settings.AIModel{}, fmt.Errorf("rank: the budget could not be read: %w", err)
	}

	model, ok := s.model(ctx)
	if !ok {
		return settings.AIModel{}, &airun.Refusal{Reason: ReasonUnavailable}
	}

	key, err := s.Secrets.AIProviderAPIKey(ctx)
	if err != nil {
		return settings.AIModel{}, fmt.Errorf("rank: the provider key could not be read: %w", err)
	}

	if key == "" {
		return settings.AIModel{}, &airun.Refusal{Reason: ReasonUnavailable}
	}

	return model, nil
}

// consented reports whether the user's latest ai_run consent is a grant at the current text version. An older version
// counts as no consent, so the page asks again.
func (s *Service) consented(ctx context.Context, userID pgtype.UUID, version string) (bool, error) {
	c, err := s.Queries.LatestAIRunConsent(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("rank: reading the consent: %w", err)
	}

	return c.Granted && c.TextVersion == version, nil
}

func (s *Service) checkConsent(ctx context.Context, user airun.User, model settings.AIModel) error {
	ok, err := s.consented(ctx, pgUUID(user.ID), model.ConsentTextVersion)
	if err != nil {
		return err
	}

	if !ok {
		return &airun.Refusal{Reason: ReasonNoConsent}
	}

	return nil
}

// checkAllowance counts the person's successful rankings this month by subject key and compares them with the limits
// policy. No allowance in the policy (an admin) is no check, and the person's key is not even derived.
func (s *Service) checkAllowance(ctx context.Context, user airun.User) error {
	allowed := s.Policy.For(user.Admin).AIRunsPerMonth
	if allowed == 0 {
		return nil
	}

	used, err := s.usedThisMonth(ctx, user)
	if err != nil {
		return err
	}

	if used >= allowed {
		return &airun.Refusal{Reason: ReasonUsed}
	}

	return nil
}

// usedThisMonth is how many successful rankings the person has this month, across account deletions.
func (s *Service) usedThisMonth(ctx context.Context, user airun.User) (int, error) {
	key, err := s.subjectKey(ctx, user)
	if err != nil {
		return 0, err
	}

	s.purgeEarlierMonths(ctx)

	n, err := s.Queries.CountAIRunsThisMonth(ctx, key)
	if err != nil {
		return 0, fmt.Errorf("rank: counting this month's runs: %w", err)
	}

	return int(n), nil
}

// purgeEarlierMonths clears the subject key from rows of past months (FR-017), once per process and month. A failure is
// logged and retried by the next call; the key is only abuse prevention, so it never blocks a run.
func (s *Service) purgeEarlierMonths(ctx context.Context) {
	month := s.Now().UTC().Format("2006-01")

	s.purgeMu.Lock()
	defer s.purgeMu.Unlock()

	if s.purgedWhen == month {
		return
	}

	_, err := s.Queries.PurgeAISubjectKeys(ctx)
	if err == nil {
		_, err = s.Queries.PurgeAIRankingSubjectKeys(ctx)
	}

	if err != nil {
		s.Log.WarnContext(ctx, "ai run: the subject-key purge failed", "error", err)

		return
	}

	s.purgedWhen = month
}
