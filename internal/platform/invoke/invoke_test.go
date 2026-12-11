package invoke_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"

	"github.com/JorgeBoscan/techlatam/internal/platform/invoke"
)

type fakeAPI struct {
	in     *lambda.InvokeInput
	status int32
	err    error
}

func (f *fakeAPI) Invoke(
	_ context.Context,
	in *lambda.InvokeInput,
	_ ...func(*lambda.Options),
) (*lambda.InvokeOutput, error) {
	f.in = in

	return &lambda.InvokeOutput{StatusCode: f.status}, f.err
}

func lambdaWith(api *fakeAPI) *invoke.Lambda {
	return &invoke.Lambda{
		Function: "techlatam-dev-airank",
		New:      func(context.Context) (invoke.API, error) { return api, nil },
	}
}

// The invoke is asynchronous (Event) and carries the ranking id and nothing else.
func TestLambda_InvokesAsynchronouslyWithOnlyTheID(t *testing.T) {
	api := &fakeAPI{status: 202}

	if err := lambdaWith(api).Start(context.Background(), "11111111-2222-3333-4444-555555555555"); err != nil {
		t.Fatal(err)
	}

	if *api.in.FunctionName != "techlatam-dev-airank" || api.in.InvocationType != types.InvocationTypeEvent {
		t.Errorf("function %q, type %q", *api.in.FunctionName, api.in.InvocationType)
	}

	var got map[string]string
	if err := json.Unmarshal(api.in.Payload, &got); err != nil || len(got) != 1 ||
		got["ranking_id"] != "11111111-2222-3333-4444-555555555555" {
		t.Errorf("payload = %s, want only ranking_id", api.in.Payload)
	}
}

func TestLambda_FailuresAreErrors(t *testing.T) {
	if err := lambdaWith(
		&fakeAPI{err: errors.New("AccessDenied: arn:aws:lambda:secret")},
	).Start(context.Background(), "x"); err == nil ||
		err.Error() != "invoke: the ranking function could not be invoked" {
		t.Errorf("invoke error = %v, want a fixed message", err)
	}

	if err := lambdaWith(&fakeAPI{status: 200}).Start(context.Background(), "x"); err == nil {
		t.Error("a status other than 202 was accepted")
	}

	broken := &invoke.Lambda{
		Function: "f",
		New:      func(context.Context) (invoke.API, error) { return nil, errors.New("no region") },
	}
	if err := broken.Start(context.Background(), "x"); err == nil {
		t.Error("a client that cannot be built was accepted")
	}
}

func TestLocal_RunsTheRankingInTheBackgroundAfterTheRequestEnds(t *testing.T) {
	var wg sync.WaitGroup

	ran := make(chan string, 1)
	ctx, cancel := context.WithCancel(context.Background())
	l := invoke.Local{Wait: &wg, Timeout: time.Second, Run: func(c context.Context, id string) error {
		time.Sleep(20 * time.Millisecond) // the request context is cancelled meanwhile
		if c.Err() != nil {
			t.Errorf("the ranking's context ended with the request: %v", c.Err())
		}

		ran <- id

		return nil
	}}

	if err := l.Start(ctx, "abc"); err != nil {
		t.Fatal(err)
	}

	cancel()
	wg.Wait()

	if got := <-ran; got != "abc" {
		t.Errorf("ran %q", got)
	}
}
