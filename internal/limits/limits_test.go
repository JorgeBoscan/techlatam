package limits

import (
	"testing"
	"time"
)

func TestPolicy_For(t *testing.T) {
	p := NewPolicy(10, 200).WithAIRunsPerMonth(1).WithCVCooldown(30*24*time.Hour, time.Hour)

	want := Limits{
		AddedJobsPerDay:    10,
		AddedJobsTotal:     200,
		AIRunsPerMonth:     1,
		CVCooldown:         30 * 24 * time.Hour,
		CVCorrectionWindow: time.Hour,
	}
	if got := p.For(false); got != want {
		t.Errorf("For(false) = %+v, want %+v", got, want)
	}

	if got := p.For(true); got != (Limits{SkipAIGate: true, CVExempt: true, SkipOnboardingCVCap: true}) {
		t.Errorf("For(true) = %+v, want no caps and the explicit exemptions for an admin", got)
	}
}

// A zero Limits is "no policy was given", never an exemption (FR-020): both flags are false until For(true) sets them.
func TestLimits_ZeroValueIsNotExempt(t *testing.T) {
	var zero Limits
	if zero.CVExempt || zero.SkipAIGate || zero.SkipOnboardingCVCap {
		t.Errorf("zero Limits = %+v, want no exemption", zero)
	}

	p := NewPolicy(10, 200) // no cooldown configured: a plain user still is not exempt
	if got := p.For(false); got.CVExempt || got.SkipAIGate || got.SkipOnboardingCVCap {
		t.Errorf("For(false) = %+v, want no exemption even with no cooldown configured", got)
	}
}

func TestPolicy_WithAIRunsPerMonthKeepsTheOriginal(t *testing.T) {
	base := NewPolicy(10, 200)
	_ = base.WithAIRunsPerMonth(5)

	if got := base.For(false).AIRunsPerMonth; got != 0 {
		t.Errorf("the original policy changed: %d", got)
	}
}

func TestPolicy_WithCVCooldownKeepsTheOriginal(t *testing.T) {
	base := NewPolicy(10, 200)
	_ = base.WithCVCooldown(time.Hour, time.Minute)

	if got := base.For(false).CVCooldown; got != 0 {
		t.Errorf("the original policy changed: %v", got)
	}
}

// F22: an ordinary user gets the configured tailorings per month, an admin none (no cap), and the setter keeps the
// original policy.
func TestPolicy_TailoringsPerMonth(t *testing.T) {
	base := NewPolicy(10, 200)
	p := base.WithTailoringsPerMonth(3)

	if got := p.For(false).TailoringsPerMonth; got != 3 {
		t.Errorf("user TailoringsPerMonth = %d, want 3", got)
	}

	if got := p.For(true).TailoringsPerMonth; got != 0 {
		t.Errorf("admin TailoringsPerMonth = %d, want 0 (no cap)", got)
	}

	if got := base.For(false).TailoringsPerMonth; got != 0 {
		t.Errorf("the original policy changed: %d", got)
	}
}

// v1-38: an ordinary caller gets the three rate limits, an admin none (the only place the role skips them), and the
// setter keeps the original policy.
func TestPolicy_RateLimits(t *testing.T) {
	base := NewPolicy(10, 200)
	p := base.WithRateLimits(120, 60, 500)

	got := p.For(false)
	if got.APICallsPerMinute != 120 || got.MCPCallsPerHour != 60 || got.MCPJobsPerDay != 500 {
		t.Errorf("For(false) = %+v, want 120 API calls a minute, 60 MCP calls an hour, 500 MCP jobs a day", got)
	}

	if got := p.For(true); got.APICallsPerMinute != 0 || got.MCPCallsPerHour != 0 || got.MCPJobsPerDay != 0 {
		t.Errorf("For(true) = %+v, want no rate limit for an admin", got)
	}

	if got := base.For(false); got.APICallsPerMinute != 0 || got.MCPCallsPerHour != 0 || got.MCPJobsPerDay != 0 {
		t.Errorf("the original policy changed: %+v", got)
	}
}

// v1-38: the per-user MCP caps come with the ordinary caller's limits and an admin gets none, through For only.
func TestPolicy_UserMCPLimits(t *testing.T) {
	base := NewPolicy(10, 200).WithRateLimits(120, 60, 500)
	p := base.WithUserMCPLimits(90, 700)

	if got := p.For(false); got.MCPCallsPerHourPerUser != 90 || got.MCPJobsPerDayPerUser != 700 {
		t.Errorf("For(false) = %+v, want 90 calls an hour and 700 jobs a day per user", got)
	}

	if got := p.For(true); got.MCPCallsPerHourPerUser != 0 || got.MCPJobsPerDayPerUser != 0 {
		t.Errorf("For(true) = %+v, want no per-user limit for an admin", got)
	}

	if got := base.For(false); got.MCPCallsPerHourPerUser != 0 || got.MCPJobsPerDayPerUser != 0 {
		t.Errorf("the original policy changed: %+v", got)
	}
}
