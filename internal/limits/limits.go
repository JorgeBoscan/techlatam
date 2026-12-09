// Package limits is the one place that decides what a user may do per day and in total (ARCHITECTURE §16). Today it
// holds only the added-jobs limits (F18); the rate-limit mission extends it. Admins are exempt here and nowhere
// else, so no handler checks a role to skip a limit.
package limits

// Limits are one caller's caps. Zero means no limit.
type Limits struct{ AddedJobsPerDay, AddedJobsTotal int }

// Policy holds the configured caps for ordinary users.
type Policy struct{ addedPerDay, addedTotal int }

// NewPolicy builds the policy from the configured per-day and total caps of added jobs.
func NewPolicy(perDay, total int) Policy { return Policy{addedPerDay: perDay, addedTotal: total} }

// For returns the caps of a caller: none for an admin, the configured ones otherwise. MCP personal tokens are never
// admin, so callers pass admin=false for them.
func (p Policy) For(admin bool) Limits {
	if admin {
		return Limits{}
	}

	return Limits{AddedJobsPerDay: p.addedPerDay, AddedJobsTotal: p.addedTotal}
}
