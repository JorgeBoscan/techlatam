package lambdarun

import (
	"context"

	"github.com/aws/aws-lambda-go/lambda"
)

// StartWithEvent is Start for a handler that takes the invocation's JSON payload as an Event.
func StartWithEvent[Event any](handler func(context.Context, Event) error) {
	lambda.Start(func(ctx context.Context, ev Event) error { return handler(withTrace(ctx), ev) })
}
