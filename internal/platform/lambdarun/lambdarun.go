// Package lambdarun lets a command run as an AWS Lambda handler. It is the one place that imports aws-lambda-go
// (business logic never imports cloud SDKs; docs/ARCHITECTURE.md §3).
package lambdarun

import (
	"context"
	"os"

	"github.com/aws/aws-lambda-go/lambda"

	"github.com/JorgeBoscan/techlatam/internal/platform/tracing"
)

// Active reports whether the process was started by the Lambda runtime, which sets AWS_LAMBDA_RUNTIME_API.
func Active() bool { return os.Getenv("AWS_LAMBDA_RUNTIME_API") != "" }

// Start serves invocations with handler until the runtime stops the process. A returned error ends that
// invocation as a function error; it never exits the process.
func Start(handler func(context.Context) error) {
	lambda.Start(func(ctx context.Context) error { return handler(withTrace(ctx)) })
}

// withTrace hands the invocation's trace header (aws-lambda-go keeps it under the plain string key "x-amzn-trace-id")
// to the tracing package, so the run's spans hang under the Lambda's own segment.
func withTrace(ctx context.Context) context.Context {
	h, _ := ctx.Value("x-amzn-trace-id").(string)

	return tracing.WithTraceHeader(ctx, h)
}
