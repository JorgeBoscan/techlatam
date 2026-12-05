package settings

import "time"

// ActiveSetCheckInterval and SetClock are the two seams the auth source's tests
// need: the interval to step over, and a clock they control.
const ActiveSetCheckInterval = activeSetCheckInterval

func (a *AuthSource) SetClock(now func() time.Time) { a.now = now }
