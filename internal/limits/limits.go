// Package limits is the one place that decides what a user may do per day, per month and in total (ARCHITECTURE §16).
// It holds the added-jobs limits (F18), the monthly AI run allowance (F12) and the CV cooldown (F3); the rate-limit
// mission extends it. Admins are exempt here and nowhere else, so no handler checks a role to skip a limit.
package limits

import "time"

// Limits are one caller's caps. Zero means no limit; a zero CVCooldown means no CV cooldown and no correction window.
type Limits struct {
	AddedJobsPerDay, AddedJobsTotal, AIRunsPerMonth int
	CVCooldown, CVCorrectionWindow                  time.Duration
}

// Policy holds the configured caps for ordinary users.
type Policy struct {
	addedPerDay, addedTotal, aiRuns int
	cvCooldown, cvWindow            time.Duration
}

// NewPolicy builds the policy from the configured per-day and total caps of added jobs.
func NewPolicy(perDay, total int) Policy { return Policy{addedPerDay: perDay, addedTotal: total} }

// WithAIRunsPerMonth returns the policy with an ordinary user's monthly AI run allowance set.
func (p Policy) WithAIRunsPerMonth(n int) Policy {
	p.aiRuns = n

	return p
}

// WithCVCooldown returns the policy with an ordinary user's CV cooldown and correction window set.
func (p Policy) WithCVCooldown(cooldown, window time.Duration) Policy {
	p.cvCooldown, p.cvWindow = cooldown, window

	return p
}

// For returns the caps of a caller: none for an admin, the configured ones otherwise. MCP personal tokens are never
// admin, so callers pass admin=false for them.
func (p Policy) For(admin bool) Limits {
	if admin {
		return Limits{}
	}

	return Limits{
		AddedJobsPerDay: p.addedPerDay, AddedJobsTotal: p.addedTotal, AIRunsPerMonth: p.aiRuns,
		CVCooldown: p.cvCooldown, CVCorrectionWindow: p.cvWindow,
	}
}
