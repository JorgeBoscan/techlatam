package usage

import "time"

// SetClock replaces the clock of a buffered counter, for tests.
func (c *Counter) SetClock(now func() time.Time) { c.now = now }
