package tracing

import (
	"context"
	"testing"
)

func TestFromConfig_OffIsNoop(t *testing.T) {
	b := grants(-1)
	t.Setenv("AWS_XRAY_DAEMON_ADDRESS", "127.0.0.1:2000") // even with a daemon address, off means off

	if _, ok := FromConfig(false, b).(Noop); !ok {
		t.Fatalf("FromConfig(false, b) is not Noop")
	}
}

func TestFromConfig_OnWithoutDaemonIsNoop(t *testing.T) {
	b := grants(-1)
	t.Setenv("AWS_XRAY_DAEMON_ADDRESS", "")

	if _, ok := FromConfig(true, b).(Noop); !ok {
		t.Fatalf("FromConfig(true, b) without a daemon address is not Noop")
	}
}

func TestFromConfig_OnWithDaemonIsXRay(t *testing.T) {
	b := grants(-1)
	t.Setenv("AWS_XRAY_DAEMON_ADDRESS", "127.0.0.1:2000")

	if _, ok := FromConfig(true, b).(*XRay); !ok {
		t.Fatalf("FromConfig(true, b) with a daemon address is not the X-Ray exporter")
	}
}

func TestNoop_ReturnsTheSameContext(t *testing.T) {
	ctx := context.Background()

	got, span := Noop{}.Start(ctx, "x", Attr{Key: KeyTool, Value: "t"})
	span.SetAttr(Attr{Key: KeyOutcome, Value: "ok"})
	span.End(nil)

	if got != ctx {
		t.Fatalf("Noop.Start changed the context")
	}
}

// NFR-001: a span with tracing off costs at most 1 microsecond.
func BenchmarkNoopSpan(b *testing.B) {
	ctx := context.Background()
	attrs := Attr{Key: KeyTool, Value: "list_new_jobs"}

	b.ReportAllocs()

	for b.Loop() {
		_, span := Noop{}.Start(ctx, "tool", attrs)
		span.End(nil)
	}
}

// Falsifier (f): with tracing off, or on without a daemon, a root never asks the budget (no query: NFR-002).
func TestFromConfig_OffNeverAsksTheBudget(t *testing.T) {
	t.Setenv("AWS_XRAY_DAEMON_ADDRESS", "127.0.0.1:2000")

	for _, tracer := range []func(Budget) Tracer{
		func(b Budget) Tracer { return FromConfig(false, b) },
		func(b Budget) Tracer {
			t.Setenv("AWS_XRAY_DAEMON_ADDRESS", "")

			return FromConfig(true, b)
		},
	} {
		b := grants(-1)
		tr := tracer(b)

		ctx, span := tr.StartRoot(context.Background(), "http")
		_, child := tr.Start(ctx, "db")
		child.End(nil)
		span.End(nil)

		if b.calls.Load() != 0 {
			t.Errorf("%T asked the budget %d times, want 0", tr, b.calls.Load())
		}
	}
}

func TestLateBudget_GrantsNothingUntilSet(t *testing.T) {
	var l LateBudget

	if l.Grant(context.Background()) {
		t.Error("an unset LateBudget granted")
	}

	l.Set(grants(1))

	if !l.Grant(context.Background()) || l.Grant(context.Background()) {
		t.Error("a set LateBudget must pass its budget's answers through")
	}
}
