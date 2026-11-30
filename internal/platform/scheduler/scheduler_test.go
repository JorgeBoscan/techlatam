package scheduler_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/platform/scheduler"
)

var _ scheduler.Scheduler = scheduler.TickerScheduler{} // compile-time interface conformance.

func TestTickerScheduler_RunCallsFnUntilCancelled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	var calls atomic.Int32
	err := scheduler.NewTickerScheduler().Run(ctx, 5*time.Millisecond, func(context.Context) {
		calls.Add(1)
	})

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Run() = %v, want context.DeadlineExceeded", err)
	}
	if calls.Load() == 0 {
		t.Error("fn was never called before the context expired")
	}
}

func TestTickerScheduler_RunRejectsNonPositiveInterval(t *testing.T) {
	err := scheduler.NewTickerScheduler().Run(context.Background(), 0, func(context.Context) {})
	if err == nil {
		t.Fatal("Run() = nil error for a zero interval, want an error")
	}
}
