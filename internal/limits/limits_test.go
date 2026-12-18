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

	if got := p.For(true); got != (Limits{SkipAIGate: true, CVExempt: true}) {
		t.Errorf("For(true) = %+v, want no caps and the two explicit exemptions for an admin", got)
	}
}

// A zero Limits is "no policy was given", never an exemption (FR-020): both flags are false until For(true) sets them.
func TestLimits_ZeroValueIsNotExempt(t *testing.T) {
	var zero Limits
	if zero.CVExempt || zero.SkipAIGate {
		t.Errorf("zero Limits = %+v, want no exemption", zero)
	}

	p := NewPolicy(10, 200) // no cooldown configured: a plain user still is not exempt
	if got := p.For(false); got.CVExempt || got.SkipAIGate {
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
