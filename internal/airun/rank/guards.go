package rank

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

var _ airun.Guards = Guards{}

// aiRunRules are the CV read's and the ranking's: the ai_run consent and the monthly run allowance, with the gate.
var aiRunRules = purposeRules{
	textVersion: func(m settings.AIModel) string { return m.ConsentTextVersion },
	consent: func(ctx context.Context, q *store.Queries, user pgtype.UUID) (bool, string, error) {
		c, err := q.LatestAIRunConsent(ctx, user)

		return c.Granted, c.TextVersion, err //nolint:wrapcheck // consented wraps it
	},
	allowance: func(l limits.Limits) int { return l.AIRunsPerMonth },
	count: func(ctx context.Context, q *store.Queries, key []byte) (int32, error) {
		return q.CountAIRunsThisMonth(ctx, key) //nolint:wrapcheck // usedThisMonth wraps it
	},
	abuse: true,
}

// onboardingCVRules are a CV read that saves nothing (onboarding): the AI run's, except that no monthly allowance
// counts, the gate applies only once the person's profile is complete, and the per-user read cap applies.
var onboardingCVRules = func() purposeRules {
	r := aiRunRules
	r.allowance = func(limits.Limits) int { return 0 }
	r.gateOnlyWhenOnboarded = true
	r.readCap = true

	return r
}()

// tailoringRules are CV tailoring's (F22): the tailoring consent and the monthly tailoring allowance, counted from the
// spend ledger, with no eligibility gate.
var tailoringRules = purposeRules{
	textVersion: func(m settings.AIModel) string { return m.TailoringConsentTextVersion },
	consent: func(ctx context.Context, q *store.Queries, user pgtype.UUID) (bool, string, error) {
		c, err := q.LatestTailoringConsent(ctx, user)

		return c.Granted, c.TextVersion, err //nolint:wrapcheck // consented wraps it
	},
	allowance: func(l limits.Limits) int { return l.TailoringsPerMonth },
	count: func(ctx context.Context, q *store.Queries, key []byte) (int32, error) {
		return q.CountTailoringsThisMonth(ctx, key) //nolint:wrapcheck // usedThisMonth wraps it
	},
}

// Guards is airun.Guards: the checks that must pass before any CV read or model call (AGENTS.md "Product guardrails").
// The order is fixed: the service pause, the global budget, that the AI is configured, the abuse settings, the user's
// consent at the current text version, the eligibility gate and the new-account cap, and last the monthly allowance.
// Pause, budget, consent and the allowance apply to everyone, an admin and an account with a grant included (the
// allowance only because limits.Policy gives an admin none); only the gate and the cap are skipped, through
// limits.Policy's SkipAIGate or a grant (never a role check here).
//
// The purpose picks what differs inside that one order (rulesFor): which consent and text version, which allowance, and
// whether the F12 abuse gate applies. CV tailoring (F22) has its own consent, text version and allowance and no gate.
type Guards struct{ s *Service }

// purposeRules is what differs between the purposes behind the one guard order.
type purposeRules struct {
	// textVersion is the consent text version of the active model; empty means the purpose is not configured.
	textVersion func(settings.AIModel) string
	// consent reads the user's latest consent of this purpose.
	consent func(ctx context.Context, q *store.Queries, user pgtype.UUID) (granted bool, version string, err error)
	// allowance is the monthly allowance in the policy; zero is no cap.
	allowance func(limits.Limits) int
	// count is the successful uses of the allowance this month, by subject key.
	count func(ctx context.Context, q *store.Queries, key []byte) (int32, error)
	// abuse is true when the F12 eligibility gate and new-account cap apply.
	abuse bool
	// gateOnlyWhenOnboarded skips the gate and the new-account cap while the person's profile is incomplete.
	gateOnlyWhenOnboarded bool
	// readCap applies the per-user cap on successful CV reads in a rolling 24 hours.
	readCap bool
}

// rulesFor is the rules of a purpose: tailoring and the no-save onboarding read have their own, every other purpose is
// the AI run's.
func rulesFor(p airun.Purpose) purposeRules {
	switch p {
	case airun.PurposeTailoring:
		return tailoringRules
	case airun.PurposeCVReadOnboarding:
		return onboardingCVRules
	default:
		return aiRunRules
	}
}

// Check implements airun.Guards. It returns an *airun.Refusal when the answer is no, and any other error when it could
// not decide: the caller refuses then too (fail closed).
func (g Guards) Check(ctx context.Context, user airun.User, purpose airun.Purpose) error {
	rules := rulesFor(purpose)

	model, err := g.s.checkGlobal(ctx)
	if err != nil {
		return err
	}

	// The abuse settings come before consent so that a set without them refuses as `unavailable` for everyone.
	if rules.abuse {
		if _, _, err = g.s.abuseSettings(ctx); err != nil {
			return err
		}
	}

	if err = g.s.checkConsent(ctx, user, model, rules); err != nil {
		return err
	}

	if err = g.s.checkGate(ctx, user, rules); err != nil {
		return err
	}

	if err = g.s.checkAllowance(ctx, user, rules); err != nil {
		return err
	}

	return g.s.checkReadCap(ctx, user, rules)
}

// checkGate is the eligibility gate and new-account cap, where the purpose has them. The onboarding read has them only
// once the person's profile is complete: before that the read is how the profile gets filled.
func (s *Service) checkGate(ctx context.Context, user airun.User, rules purposeRules) error {
	if !rules.abuse {
		return nil
	}

	if rules.gateOnlyWhenOnboarded {
		p, err := s.Queries.GetProfile(ctx, pgUUID(user.ID))
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("rank: reading the profile: %w", err)
		}

		if !profile.Complete(p.CvJson, p.PrefsJson) {
			return nil
		}
	}

	return s.checkAbuse(ctx, user)
}

// checkReadCap refuses as `used` when the person has already made the settings' ai.onboarding_cv_reads_per_day
// successful CV reads in the last 24 hours, counted by subject key like the monthly allowance. An admin has no cap
// (through limits.Policy).
func (s *Service) checkReadCap(ctx context.Context, user airun.User, rules purposeRules) error {
	if !rules.readCap || s.Policy.For(user.Admin).SkipOnboardingCVCap {
		return nil
	}

	g, err := s.Settings.ActiveGlobal(ctx)
	if err != nil {
		return fmt.Errorf("rank: reading the settings: %w", err)
	}

	key, err := s.subjectKey(ctx, user)
	if err != nil {
		return err
	}

	n, err := s.Queries.CountCVReadsSince(ctx, store.CountCVReadsSinceParams{
		SubjectKey: key, Since: pgtype.Timestamptz{Time: s.Now().Add(-hoursPerDay * time.Hour), Valid: true},
	})
	if err != nil {
		return fmt.Errorf("rank: counting the CV reads: %w", err)
	}

	if int(n) >= g.AI.OnboardingCVReads() {
		return &airun.Refusal{Reason: ReasonUsed}
	}

	return nil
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
	return s.consentedTo(ctx, aiRunRules, userID, version)
}

// consentedTo is consented for one purpose's consent.
func (s *Service) consentedTo(
	ctx context.Context,
	rules purposeRules,
	userID pgtype.UUID,
	version string,
) (bool, error) {
	granted, have, err := rules.consent(ctx, s.Queries, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("rank: reading the consent: %w", err)
	}

	return granted && have == version, nil
}

// checkConsent refuses as `unavailable` when the purpose has no text version in the active model (not configured),
// and as `no_consent` when the user's consent is not a grant at that version.
func (s *Service) checkConsent(ctx context.Context, user airun.User, model settings.AIModel, rules purposeRules) error {
	version := rules.textVersion(model)
	if version == "" {
		return &airun.Refusal{Reason: ReasonUnavailable}
	}

	ok, err := s.consentedTo(ctx, rules, pgUUID(user.ID), version)
	if err != nil {
		return err
	}

	if !ok {
		return &airun.Refusal{Reason: ReasonNoConsent}
	}

	return nil
}

// checkAllowance counts the person's successful uses of the purpose this month by subject key and compares them with
// the limits policy. No allowance in the policy (an admin) is no check, and the person's key is not even derived.
func (s *Service) checkAllowance(ctx context.Context, user airun.User, rules purposeRules) error {
	allowed := rules.allowance(s.Policy.For(user.Admin))
	if allowed == 0 {
		return nil
	}

	used, err := s.usedFor(ctx, user, rules)
	if err != nil {
		return err
	}

	if used >= allowed {
		return &airun.Refusal{Reason: ReasonUsed}
	}

	return nil
}

// Used is how many successful uses of purpose's allowance the person has this month (tailorings for
// airun.PurposeTailoring, rankings otherwise), across account deletions and consent withdrawals: it counts the spend
// ledger, as the guards do. A person whose provider id is unknown has none counted (and the guards refuse them), so a
// state page can still be drawn.
func (s *Service) Used(ctx context.Context, user airun.User, purpose airun.Purpose) (int, error) {
	n, err := s.usedFor(ctx, user, rulesFor(purpose))
	if errors.Is(err, ErrNoSubject) {
		return 0, nil
	}

	return n, err
}

// usedThisMonth is how many successful rankings the person has this month.
func (s *Service) usedThisMonth(ctx context.Context, user airun.User) (int, error) {
	return s.usedFor(ctx, user, aiRunRules)
}

// usedFor is how many successful uses of one purpose's allowance the person has this month.
func (s *Service) usedFor(ctx context.Context, user airun.User, rules purposeRules) (int, error) {
	key, err := s.subjectKey(ctx, user)
	if err != nil {
		return 0, err
	}

	s.purgeEarlierMonths(ctx)

	n, err := rules.count(ctx, s.Queries, key)
	if err != nil {
		return 0, fmt.Errorf("rank: counting this month's uses: %w", err)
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
