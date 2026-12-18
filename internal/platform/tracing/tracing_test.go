package tracing

import (
	"context"
	"testing"
)

func TestFromConfig_OffIsNoop(t *testing.T) {
	t.Setenv("AWS_XRAY_DAEMON_ADDRESS", "127.0.0.1:2000") // even with a daemon address, off means off

	if _, ok := FromConfig(false).(Noop); !ok {
		t.Fatalf("FromConfig(false) is not Noop")
	}
}

func TestFromConfig_OnWithoutDaemonIsNoop(t *testing.T) {
	t.Setenv("AWS_XRAY_DAEMON_ADDRESS", "")

	if _, ok := FromConfig(true).(Noop); !ok {
		t.Fatalf("FromConfig(true) without a daemon address is not Noop")
	}
}

func TestFromConfig_OnWithDaemonIsXRay(t *testing.T) {
	t.Setenv("AWS_XRAY_DAEMON_ADDRESS", "127.0.0.1:2000")

	if _, ok := FromConfig(true).(*XRay); !ok {
		t.Fatalf("FromConfig(true) with a daemon address is not the X-Ray exporter")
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
