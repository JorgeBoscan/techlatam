// Package limits is the one place that decides what a user may do per day, per month and in total (ARCHITECTURE §16).
// It holds the added-jobs limits (F18), the monthly AI run allowance (F12) and the CV cooldown (F3); the rate-limit
// mission extends it. Admins are exempt here and nowhere else, so no handler checks a role to skip a limit.
package limits

import "time"

// Limits are one caller's caps. Zero means no limit; a zero CVCooldown means no CV cooldown and no correction window.
// The two exemptions are explicit and false by default, so a zero Limits is never read as an admin's (fail closed).
type Limits struct {
	AddedJobsPerDay, AddedJobsTotal, AIRunsPerMonth int
	// TailoringsPerMonth is the monthly CV tailoring allowance (F22); zero (an admin) is no cap.
	TailoringsPerMonth             int
	CVCooldown, CVCorrectionWindow time.Duration
	// SkipAIGate skips the AI run's eligibility gate and new-account cap. The monthly allowance, the budget and the
	// kill switch are not part of it.
	SkipAIGate bool
	// CVExempt skips the CV cooldown and its stored dates.
	CVExempt bool
}

// Policy holds the configured caps for ordinary users.
type Policy struct {
	addedPerDay, addedTotal, aiRuns, tailorings int
	cvCooldown, cvWindow                        time.Duration
}

// NewPolicy builds the policy from the configured per-day and total caps of added jobs.
func NewPolicy(perDay, total int) Policy { return Policy{addedPerDay: perDay, addedTotal: total} }

// WithAIRunsPerMonth returns the policy with an ordinary user's monthly AI run allowance set.
func (p Policy) WithAIRunsPerMonth(n int) Policy {
	p.aiRuns = n

	return p
}

// WithTailoringsPerMonth returns the policy with an ordinary user's monthly CV tailoring allowance set.
func (p Policy) WithTailoringsPerMonth(n int) Policy {
	p.tailorings = n

	return p
}

// WithCVCooldown returns the policy with an ordinary user's CV cooldown and correction window set.
func (p Policy) WithCVCooldown(cooldown, window time.Duration) Policy {
	p.cvCooldown, p.cvWindow = cooldown, window

	return p
}

// For returns the caps of a caller: none and both exemptions for an admin, the configured caps otherwise. MCP
// personal tokens are never admin, so callers pass admin=false for them.
func (p Policy) For(admin bool) Limits {
	if admin {
		return Limits{SkipAIGate: true, CVExempt: true}
	}

	return Limits{
		AddedJobsPerDay: p.addedPerDay, AddedJobsTotal: p.addedTotal, AIRunsPerMonth: p.aiRuns,
		TailoringsPerMonth: p.tailorings,
		CVCooldown:         p.cvCooldown, CVCorrectionWindow: p.cvWindow,
	}
}
