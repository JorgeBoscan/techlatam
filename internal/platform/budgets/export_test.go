package budgets

import "time"

// SetClock lets a test step time over the cache's ttl.
func (s *Source) SetClock(now func() time.Time) { s.now = now }
