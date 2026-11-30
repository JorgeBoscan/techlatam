// Package scheduler triggers recurring work behind the Scheduler interface
// (docs/ARCHITECTURE.md §3). The local implementation is a time.Ticker
// (the same as `make ingest` / a dev-server ticker); an AWS implementation
// (EventBridge) is a later mission's adapter behind this same interface.
// No product behaviour lives here (C-002): callers decide what fn does.
package scheduler

import (
	"context"
	"fmt"
	"time"
)

// Scheduler runs fn repeatedly on an interval until the context is done.
type Scheduler interface {
	// Run blocks, calling fn every interval until ctx is cancelled, then
	// returns ctx.Err().
	Run(ctx context.Context, interval time.Duration, fn func(context.Context)) error
}

// TickerScheduler is the local Scheduler, a thin wrapper over time.Ticker.
type TickerScheduler struct{}

// NewTickerScheduler returns the local Scheduler.
func NewTickerScheduler() TickerScheduler {
	return TickerScheduler{}
}

// Run implements Scheduler.
func (TickerScheduler) Run(ctx context.Context, interval time.Duration, fn func(context.Context)) error {
	if interval <= 0 {
		return fmt.Errorf("scheduler: interval must be positive, got %s", interval)
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			fn(ctx)
		}
	}
}
