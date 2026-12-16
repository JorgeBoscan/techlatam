package rank

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const hoursPerDay = 24

// missingItem is one unmet eligibility condition, in the shape the state answer carries.
type missingItem = struct {
	Condition httpapi.AIRunEligibilityMissingCondition `json:"condition"`
	Have      int                                      `json:"have"`
	Need      int                                      `json:"need"`
}

// abuseSettings is the live eligibility and new-account settings (a refresh applies to the next run). Either one
// missing is a refusal with the unavailable reason: an earlier release's stored set has neither, and there is no
// default in code (fail closed).
func (s *Service) abuseSettings(ctx context.Context) (settings.AIEligibility, settings.AINewAccounts, error) {
	g, err := s.Settings.ActiveGlobal(ctx)
	if err != nil {
		return settings.AIEligibility{}, settings.AINewAccounts{}, fmt.Errorf("rank: reading the settings: %w", err)
	}

	if g.AI.Eligibility == nil || g.AI.NewAccounts == nil {
		return settings.AIEligibility{}, settings.AINewAccounts{}, &airun.Refusal{Reason: ReasonUnavailable}
	}

	return *g.AI.Eligibility, *g.AI.NewAccounts, nil
}

// passesGate is true for an admin (through limits.Policy, never a role check here) and for an account with an
// ai_grants row: neither the eligibility gate nor the new-account cap applies to them.
func (s *Service) passesGate(ctx context.Context, q *store.Queries, user airun.User) (bool, error) {
	if s.Policy.For(user.Admin).SkipAIGate {
		return true, nil
	}

	_, err := q.GetAIGrant(ctx, pgUUID(user.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("rank: reading the grant: %w", err)
	}

	return true, nil
}

// unmet lists the eligibility conditions the account does not meet yet: its age, a complete profile (the check
// /v1/me uses) and its active days.
func (s *Service) unmet(
	ctx context.Context, q *store.Queries, u store.User, el settings.AIEligibility,
) ([]missingItem, error) {
	out := make([]missingItem, 0, 3) //nolint:mnd // one slot per condition

	age := int(s.Now().Sub(u.CreatedAt.Time) / (hoursPerDay * time.Hour))
	if age < el.MinAccountDays {
		out = append(
			out,
			missingItem{
				Condition: httpapi.AIRunEligibilityMissingConditionAccountAge,
				Have:      max(age, 0),
				Need:      el.MinAccountDays,
			},
		)
	}

	p, err := q.GetProfile(ctx, u.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("rank: reading the profile: %w", err)
	}

	if !profile.Complete(p.CvJson, p.PrefsJson) {
		out = append(out, missingItem{Condition: httpapi.AIRunEligibilityMissingConditionOnboarding, Have: 0, Need: 1})
	}

	days, err := q.CountActiveDays(ctx, u.ID)
	if err != nil {
		return nil, fmt.Errorf("rank: counting the active days: %w", err)
	}

	if int(days) < el.MinActiveDays {
		out = append(
			out,
			missingItem{
				Condition: httpapi.AIRunEligibilityMissingConditionActiveDays,
				Have:      int(days),
				Need:      el.MinActiveDays,
			},
		)
	}

	return out, nil
}

// isNew is whether the account is younger than the new-account age.
func (s *Service) isNew(u store.User, na settings.AINewAccounts) bool {
	return u.CreatedAt.Time.After(s.Now().Add(-time.Duration(na.AgeDays) * hoursPerDay * time.Hour))
}

// capFull is whether today's runs by new accounts have reached the daily cap. Read with q, it is exact only inside the
// transaction that holds the cap lock.
func (s *Service) capFull(ctx context.Context, q *store.Queries, na settings.AINewAccounts) (bool, error) {
	n, err := q.CountNewAccountRunsToday(ctx, int32(na.AgeDays)) //nolint:gosec // a validated, small number of days
	if err != nil {
		return false, fmt.Errorf("rank: counting today's new-account runs: %w", err)
	}

	return int(n) >= na.DailyRuns, nil
}

// nextMidnight is the start of the next UTC day: when the daily cap resets.
func nextMidnight(now time.Time) time.Time {
	n := now.UTC()

	return time.Date(n.Year(), n.Month(), n.Day()+1, 0, 0, 0, 0, time.UTC)
}

// checkAbuse is the guard's gate and cap, run for every run and CV read before any CV, model or ledger work. It is a
// pre-check: the cap is decided for good by lockedCap in the transaction that stores the ranking.
func (s *Service) checkAbuse(ctx context.Context, user airun.User) error {
	el, na, err := s.abuseSettings(ctx)
	if err != nil {
		return err
	}

	pass, err := s.passesGate(ctx, s.Queries, user)
	if err != nil || pass {
		return err
	}

	u, err := s.Queries.GetUserByID(ctx, pgUUID(user.ID))
	if err != nil {
		return fmt.Errorf("rank: reading the account: %w", err)
	}

	missing, err := s.unmet(ctx, s.Queries, u, el)
	if err != nil {
		return err
	}

	if len(missing) > 0 {
		return &airun.Refusal{Reason: ReasonNotEligible}
	}

	if !s.isNew(u, na) {
		return nil
	}

	full, err := s.capFull(ctx, s.Queries, na)
	if err != nil {
		return err
	}

	if full {
		return &airun.Refusal{Reason: ReasonNewAccountCap}
	}

	return nil
}

// lockedCap is the cap's final check, made in the transaction that inserts the ranking: it takes the cap lock, then
// counts, so two starts cannot both take the last slot (NFR-004). Accounts the cap does not apply to never lock. It
// reads only through q: a second pool connection here would starve the pool when many starts wait on the lock.
func (s *Service) lockedCap(ctx context.Context, q *store.Queries, user airun.User) error {
	_, na, err := s.abuseSettings(ctx)
	if err != nil {
		return err
	}

	pass, err := s.passesGate(ctx, q, user)
	if err != nil || pass {
		return err
	}

	u, err := q.GetUserByID(ctx, pgUUID(user.ID))
	if err != nil {
		return fmt.Errorf("rank: reading the account: %w", err)
	}

	if !s.isNew(u, na) {
		return nil
	}

	if err = q.LockNewAccountCap(ctx); err != nil {
		return fmt.Errorf("rank: taking the cap lock: %w", err)
	}

	full, err := s.capFull(ctx, q, na)
	if err != nil {
		return err
	}

	if full {
		return &airun.Refusal{Reason: ReasonNewAccountCap}
	}

	return nil
}

// abuseState is what the state answer says about the gate and the cap. ok is false when the settings lack either
// block: the page then shows `unavailable`.
func (s *Service) abuseState(
	ctx context.Context, user airun.User,
) (el httpapi.AIRunEligibility, capState httpapi.AIRunNewAccountCap, ok bool, err error) {
	el.Missing = make([]missingItem, 0)

	elSet, na, err := s.abuseSettings(ctx)
	if err != nil {
		var r *airun.Refusal
		if errors.As(err, &r) {
			return el, capState, false, nil
		}

		return el, capState, false, err
	}

	pass, err := s.passesGate(ctx, s.Queries, user)
	if err != nil {
		return el, capState, false, err
	}

	if pass {
		el.Eligible = true

		return el, capState, true, nil
	}

	u, err := s.Queries.GetUserByID(ctx, pgUUID(user.ID))
	if err != nil {
		return el, capState, false, fmt.Errorf("rank: reading the account: %w", err)
	}

	el.Missing, err = s.unmet(ctx, s.Queries, u, elSet)
	if err != nil {
		return el, capState, false, err
	}

	el.Eligible = len(el.Missing) == 0
	if !el.Eligible || !s.isNew(u, na) {
		return el, capState, true, nil
	}

	capState.Full, err = s.capFull(ctx, s.Queries, na)
	if capState.Full {
		t := nextMidnight(s.Now())
		capState.ResetsAt = &t
	}

	return el, capState, true, err
}
