package limits

import "testing"

func TestPolicy_For(t *testing.T) {
	p := NewPolicy(10, 200)

	if got := p.For(false); got != (Limits{AddedJobsPerDay: 10, AddedJobsTotal: 200}) {
		t.Errorf("For(false) = %+v, want 10 per day and 200 in total", got)
	}

	if got := p.For(true); got != (Limits{}) {
		t.Errorf("For(true) = %+v, want no limits for an admin", got)
	}
}
