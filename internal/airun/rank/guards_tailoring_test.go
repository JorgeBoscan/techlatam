package rank_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/limits"
)

const tailoringVersion = "2026-12-tailor-1"

// tailoringEnv is a service whose active model carries a tailoring text version and whose policy gives 3 tailorings.
func tailoringEnv(t *testing.T) *env {
	t.Helper()

	e := newEnvWithPolicy(t, limits.NewPolicy(10, 200).WithAIRunsPerMonth(1).WithTailoringsPerMonth(3))
	e.setTailoringVersion(tailoringVersion)

	return e
}

func (e *env) setTailoringVersion(v string) {
	e.set.mu.Lock()
	defer e.set.mu.Unlock()

	e.set.global.AI.Models[0].TailoringConsentTextVersion = v
}

func (e *env) tailoringConsent(u user, granted bool, version string) {
	e.t.Helper()

	if _, err := e.pool.Exec(context.Background(),
		"INSERT INTO consents (id, user_id, purpose, granted, text_version) "+
			"VALUES (gen_random_uuid(), $1, 'tailoring', $2, $3)", u.id, granted, version); err != nil {
		e.t.Fatal(err)
	}
}

// ledger records n tailoring calls through the shared ledger, as the tailoring service does.
func (e *env) ledger(u user, purpose airun.Purpose, succeeded bool, n int) {
	e.t.Helper()

	for range n {
		err := e.svc.Shared().Ledger.Record(u.ctx(), airun.UsageEntry{
			UserID: u.id, Purpose: purpose, Model: modelID, Succeeded: succeeded,
		})
		if err != nil {
			e.t.Fatal(err)
		}
	}
}

// guard runs the shared guards for tailoring and returns the refusal reason ("" when allowed).
func (e *env) guard(u user, purpose airun.Purpose) string {
	e.t.Helper()

	err := e.svc.Shared().Guards.Check(
		u.ctx(),
		airun.User{ID: u.id, Username: "Google_" + u.externalID, Admin: u.admin},
		purpose,
	)
	if err == nil {
		return ""
	}

	var r *airun.Refusal
	if errors.As(err, &r) {
		return r.Reason
	}

	e.t.Fatalf("guards could not decide: %v", err)

	return ""
}

// A new account with no profile and no active days passes: the F12 eligibility gate and cap do not apply to tailoring.
func TestTailoringGuards_AllowedWithConsentAndNoGate(t *testing.T) {
	e := tailoringEnv(t)
	u := e.addPlainUser("g-t1", false, e.now)
	e.tailoringConsent(u, true, tailoringVersion)

	if got := e.guard(u, airun.PurposeTailoring); got != "" {
		t.Errorf("refused %q, want allowed", got)
	}
}

// The consent guard (full rigour): no tailoring consent is refused, and an ai_run consent is not one.
func TestTailoringGuards_NoTailoringConsentIsRefused(t *testing.T) {
	e := tailoringEnv(t)
	u := e.addPlainUser("g-t2", false, e.now)

	if got := e.guard(u, airun.PurposeTailoring); got != "no_consent" {
		t.Errorf("no consent at all: %q, want no_consent", got)
	}

	e.consent(u, consentVersion) // the AI run consent, at its own current version

	if got := e.guard(u, airun.PurposeTailoring); got != "no_consent" {
		t.Errorf("an ai_run consent: %q, want no_consent", got)
	}

	e.tailoringConsent(u, true, "an-older-version")

	if got := e.guard(u, airun.PurposeTailoring); got != "no_consent" {
		t.Errorf("an older text version: %q, want no_consent", got)
	}

	e.tailoringConsent(u, true, tailoringVersion)

	if got := e.guard(u, airun.PurposeTailoring); got != "" {
		t.Errorf("a current grant: %q, want allowed", got)
	}

	e.tailoringConsent(u, false, tailoringVersion)

	if got := e.guard(u, airun.PurposeTailoring); got != "no_consent" {
		t.Errorf("a withdrawal: %q, want no_consent", got)
	}
}

// The tailoring consent does not stand in for the AI run's (one consent per purpose).
func TestTailoringGuards_TheTailoringConsentIsNotTheAIRunConsent(t *testing.T) {
	e := tailoringEnv(t)
	u := e.addUser("g-t3", false)
	e.tailoringConsent(u, true, tailoringVersion)

	if got := e.guard(u, airun.PurposeAIRank); got != "no_consent" {
		t.Errorf("ai_rank with only a tailoring consent: %q, want no_consent", got)
	}
}

// A model entry with no tailoring text version leaves tailoring unavailable, even for a user with a consent row.
func TestTailoringGuards_NoTextVersionIsUnavailable(t *testing.T) {
	e := tailoringEnv(t)
	u := e.addPlainUser("g-t4", false, e.now)
	e.tailoringConsent(u, true, "")
	e.tailoringConsent(u, true, tailoringVersion)
	e.setTailoringVersion("")

	if got := e.guard(u, airun.PurposeTailoring); got != "unavailable" {
		t.Errorf("no tailoring text version: %q, want unavailable", got)
	}
}

// The order is pause, budget, consent, allowance: each refusal beats the ones after it.
func TestTailoringGuards_TheOrderIsPauseBudgetConsentAllowance(t *testing.T) {
	e := tailoringEnv(t)
	u := e.addPlainUser("g-t5", false, e.now)
	e.ledger(u, airun.PurposeTailoring, true, 3) // the allowance is used up, and there is no consent

	if got := e.guard(u, airun.PurposeTailoring); got != "no_consent" {
		t.Errorf("no consent and used up: %q, want no_consent (consent comes before the allowance)", got)
	}

	e.tailoringConsent(u, true, tailoringVersion)

	if got := e.guard(u, airun.PurposeTailoring); got != "used" {
		t.Errorf("consent and used up: %q, want used", got)
	}

	e.budget.err = aibudget.ErrBudgetSpent

	if got := e.guard(u, airun.PurposeTailoring); got != "budget" {
		t.Errorf("budget spent: %q, want budget (before consent and allowance)", got)
	}

	e.set.paused = true

	if got := e.guard(u, airun.PurposeTailoring); got != "paused" {
		t.Errorf("paused: %q, want paused (before the budget)", got)
	}
}

// The allowance (full rigour) is counted from the spend ledger: successful tailorings this month, not tailorings rows.
func TestTailoringGuards_TheAllowanceComesFromTheLedger(t *testing.T) {
	e := tailoringEnv(t)
	u := e.addPlainUser("g-t6", false, e.now)
	e.tailoringConsent(u, true, tailoringVersion)

	// Failed attempts and other purposes never count.
	e.ledger(u, airun.PurposeTailoring, false, 5)
	e.ledger(u, airun.PurposeAIRank, true, 5)
	e.ledger(u, airun.PurposeCVRead, true, 5)

	if got := e.guard(u, airun.PurposeTailoring); got != "" {
		t.Fatalf("only failures and other purposes in the ledger: %q, want allowed", got)
	}

	// Tailorings rows without ledger entries are not spend: deleting them (a withdrawal) must not matter either way.
	e.ledger(u, airun.PurposeTailoring, true, 2)

	if got := e.guard(u, airun.PurposeTailoring); got != "" {
		t.Fatalf("2 of 3 in the ledger: %q, want allowed", got)
	}

	e.ledger(u, airun.PurposeTailoring, true, 1)

	if got := e.guard(u, airun.PurposeTailoring); got != "used" {
		t.Errorf("3 of 3 in the ledger: %q, want used", got)
	}

	var rows int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM tailorings").
		Scan(&rows); err != nil ||
		rows != 0 {
		t.Fatalf("tailorings rows = %d, %v; the test must be refused with none", rows, err)
	}
}

// Withdraw then re-grant leaves the ledger, so the allowance stays used (SC-003 at the guard).
func TestTailoringGuards_WithdrawAndRegrantDoNotResetTheAllowance(t *testing.T) {
	e := tailoringEnv(t)
	u := e.addPlainUser("g-t7", false, e.now)
	e.tailoringConsent(u, true, tailoringVersion)
	e.ledger(u, airun.PurposeTailoring, true, 3)
	e.tailoringConsent(u, false, tailoringVersion)
	time.Sleep(2 * time.Millisecond) // consents are ordered by created_at
	e.tailoringConsent(u, true, tailoringVersion)

	if got := e.guard(u, airun.PurposeTailoring); got != "used" {
		t.Errorf("after withdraw and re-grant: %q, want used", got)
	}
}

// An admin has no allowance, but the budget and the pause apply to everyone.
func TestTailoringGuards_AnAdminHasNoAllowanceButTheBudgetAndPauseApply(t *testing.T) {
	e := tailoringEnv(t)
	admin := e.addPlainUser("g-t8", true, e.now)
	e.tailoringConsent(admin, true, tailoringVersion)
	e.ledger(admin, airun.PurposeTailoring, true, 5)

	if got := e.guard(admin, airun.PurposeTailoring); got != "" {
		t.Errorf("admin with 5 tailorings: %q, want allowed", got)
	}

	e.budget.err = aibudget.ErrBudgetSpent

	if got := e.guard(admin, airun.PurposeTailoring); got != "budget" {
		t.Errorf("admin with the budget spent: %q, want budget", got)
	}

	e.budget.err = nil
	e.set.paused = true

	if got := e.guard(admin, airun.PurposeTailoring); got != "paused" {
		t.Errorf("admin while paused: %q, want paused", got)
	}
}

// Tailorings and rankings have separate allowances.
func TestTailoringGuards_TheAllowancesAreSeparate(t *testing.T) {
	e := tailoringEnv(t)
	u := e.addUser("g-t9", false)
	e.consent(u, consentVersion)
	e.tailoringConsent(u, true, tailoringVersion)

	e.ledger(u, airun.PurposeAIRank, true, 1) // the one monthly run is used

	if got := e.guard(u, airun.PurposeAIRank); got != "used" {
		t.Errorf("ai_rank after its run: %q, want used", got)
	}

	if got := e.guard(u, airun.PurposeTailoring); got != "" {
		t.Errorf("tailoring after a ranking: %q, want allowed", got)
	}

	e.ledger(u, airun.PurposeTailoring, true, 3)

	if got := e.guard(u, airun.PurposeAIRank); got != "used" || e.guard(u, airun.PurposeTailoring) != "used" {
		t.Errorf("both used: ai_rank %q", got)
	}
}
