package profile

import (
	"testing"
	"time"
)

func TestDecide(t *testing.T) {
	const (
		cooldown = 30 * 24 * time.Hour
		window   = 24 * time.Hour
	)

	t0 := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	correction, next := t0.Add(window), t0.Add(cooldown)
	prior := State{HasCV: true, UploadedAt: &t0, CorrectionUntil: &correction, NextAllowed: &next}

	tests := []struct {
		name             string
		now              time.Time
		st               State
		wantAllowed      bool
		wantStarts       bool
		wantNext         time.Time
		wantCorrectionTo time.Time
	}{
		{"first CV", t0, State{}, true, true, t0.Add(cooldown), t0.Add(window)},
		{
			"preferences came first: still a first CV",
			t0,
			State{UploadedAt: nil},
			true,
			true,
			t0.Add(cooldown),
			t0.Add(window),
		},
		{"hour 3 is inside the window", t0.Add(3 * time.Hour), prior, true, false, next, correction},
		{"one second before the window closes", correction.Add(-time.Second), prior, true, false, next, correction},
		{"exactly at CorrectionUntil the window is closed", correction, prior, false, false, next, correction},
		{"day 2 is blocked and names the date", t0.Add(48 * time.Hour), prior, false, false, next, correction},
		{"one second before NextAllowed", next.Add(-time.Second), prior, false, false, next, correction},
		{"exactly at NextAllowed starts a new cooldown", next, prior, true, true, next.Add(cooldown), next.Add(window)},
		{"day 31 starts a new cooldown", t0.Add(31 * 24 * time.Hour), prior, true, true,
			t0.Add(31 * 24 * time.Hour).Add(cooldown), t0.Add(31 * 24 * time.Hour).Add(window)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Decide(tc.now, tc.st, cooldown, window)
			if got.Allowed != tc.wantAllowed || got.StartsCooldown != tc.wantStarts {
				t.Fatalf("Decide = allowed %v starts %v, want allowed %v starts %v",
					got.Allowed, got.StartsCooldown, tc.wantAllowed, tc.wantStarts)
			}

			if !got.NextAllowed.Equal(tc.wantNext) {
				t.Errorf("NextAllowed = %v, want %v", got.NextAllowed, tc.wantNext)
			}

			if !got.CorrectionUntil.Equal(tc.wantCorrectionTo) {
				t.Errorf("CorrectionUntil = %v, want %v", got.CorrectionUntil, tc.wantCorrectionTo)
			}
		})
	}
}

func TestDecide_WindowOfZeroNeverOpens(t *testing.T) {
	t0 := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	next := t0.Add(time.Hour)
	st := State{HasCV: true, UploadedAt: &t0, CorrectionUntil: &t0, NextAllowed: &next}

	if got := Decide(t0, st, time.Hour, 0); got.Allowed {
		t.Fatal("a zero window allowed a change at the moment of the last one")
	}
}
