// Package lambdarun lets a command run as an AWS Lambda handler. It is the one place that imports aws-lambda-go
// (business logic never imports cloud SDKs; docs/ARCHITECTURE.md §3).
package lambdarun

import (
	"context"
	"os"

	"github.com/aws/aws-lambda-go/lambda"
)

// Active reports whether the process was started by the Lambda runtime, which sets AWS_LAMBDA_RUNTIME_API.
func Active() bool { return os.Getenv("AWS_LAMBDA_RUNTIME_API") != "" }

// Start serves invocations with handler until the runtime stops the process. A returned error ends that
// invocation as a function error; it never exits the process. The invocation's trace header is never read: a trace
// is opened only by our own entry points, within the monthly budget (internal/platform/tracing).
func Start(handler func(context.Context) error) { lambda.Start(handler) }
