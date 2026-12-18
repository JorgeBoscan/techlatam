package lambdarun

import (
	"context"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
)

const header = "Root=1-5759e988-bd862e3fe1be46a994272793;Parent=53995c3f42cd8ad8;Sampled=1"

// aws-lambda-go stores the invocation's trace header under the plain string key "x-amzn-trace-id".
func TestWithTrace_CarriesTheInvocationHeader(t *testing.T) {
	// aws-lambda-go's own key
	ctx := context.WithValue(context.Background(), "x-amzn-trace-id", header) //nolint:staticcheck // see above

	if got := tracing.TraceHeader(withTrace(ctx)); got != header {
		t.Errorf("trace header = %q, want %q", got, header)
	}
}

func TestWithTrace_WithoutAHeaderLeavesTheContext(t *testing.T) {
	ctx := context.Background()

	if got := withTrace(ctx); got != ctx || tracing.TraceHeader(got) != "" {
		t.Errorf("withTrace changed a context that has no header")
	}
}
