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

	if got := p.For(true); got != (Limits{}) {
		t.Errorf("For(true) = %+v, want no limits for an admin", got)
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
