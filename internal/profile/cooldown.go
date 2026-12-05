// Package profile keeps one person's search profile (profile.v1): the CV part,
// limited to one change per cooldown with a short correction window after each
// change, and the preferences, changeable at any time. See docs/ARCHITECTURE.md §5.
package profile

import "time"

// State is what the 30-day rule needs to know about the stored profile.
type State struct {
	HasCV           bool       // a CV part has been accepted before
	UploadedAt      *time.Time // the change that started the running cooldown
	CorrectionUntil *time.Time // end of its correction window
	NextAllowed     *time.Time // end of its cooldown
}

// Decision is the outcome of one CV-part change.
type Decision struct {
	Allowed        bool
	StartsCooldown bool // a change outside any window: it moves all three dates
	// NextAllowed is the date the next change is allowed: the new one when the change
	// starts a cooldown, the stored one otherwise.
	NextAllowed time.Time
	// CorrectionUntil is the end of the correction window, new when the change starts a cooldown.
	CorrectionUntil time.Time
}

// Decide applies the rule. A CV-part change is accepted when there is no CV
// yet, or the correction window of the last change is still open, or its
// cooldown has ended. A change inside the window does not move the dates. The
// window is open until, and not at, CorrectionUntil; the cooldown ends at, and
// not after, NextAllowed.
func Decide(now time.Time, st State, cooldown, window time.Duration) Decision {
	fresh := Decision{
		Allowed:         true,
		StartsCooldown:  true,
		NextAllowed:     now.Add(cooldown),
		CorrectionUntil: now.Add(window),
	}
	if !st.HasCV || st.NextAllowed == nil {
		return fresh
	}

	kept := Decision{NextAllowed: *st.NextAllowed}
	if st.CorrectionUntil != nil {
		kept.CorrectionUntil = *st.CorrectionUntil
	}

	switch {
	case st.CorrectionUntil != nil && now.Before(*st.CorrectionUntil):
		kept.Allowed = true

		return kept
	case !now.Before(*st.NextAllowed):
		return fresh
	}

	return kept // blocked: Allowed is false
}
