package ingestrun_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"

	"github.com/JorgeBoscan/techlatam/internal/platform/ingestrun"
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

func lambdaWith(api *fakeAPI) *ingestrun.Lambda {
	return &ingestrun.Lambda{
		Function: "techlatam-dev-ingest",
		New:      func(context.Context) (ingestrun.API, error) { return api, nil },
	}
}

// The invoke is asynchronous (Event), goes to the configured function and carries the source key and nothing else.
// (Mutation proof: a second field in Payload makes the byte comparison fail.)
func TestLambda_InvokesAsynchronouslyWithOnlyTheSource(t *testing.T) {
	api := &fakeAPI{status: 202}

	if err := lambdaWith(api).Start(context.Background(), "greenhouse", ""); err != nil {
		t.Fatal(err)
	}

	if *api.in.FunctionName != "techlatam-dev-ingest" {
		t.Errorf("function %q, want the configured one", *api.in.FunctionName)
	}

	if api.in.InvocationType != types.InvocationTypeEvent {
		t.Errorf("invocation type %q, want Event", api.in.InvocationType)
	}

	if got := string(api.in.Payload); got != `{"rerun_source":"greenhouse"}` {
		t.Errorf("payload = %s, want exactly {\"rerun_source\":\"greenhouse\"}", got)
	}
}

// A one-company check adds the board id to the payload, and a re-run of a whole source leaves it out.
// (Mutation proof: dropping omitempty makes the source re-run's payload carry an empty rerun_board.)
func TestLambda_PayloadCarriesTheBoardOnlyForACheck(t *testing.T) {
	api := &fakeAPI{status: 202}

	if err := lambdaWith(api).Start(context.Background(), "greenhouse", "acme"); err != nil {
		t.Fatal(err)
	}

	if got := string(api.in.Payload); got != `{"rerun_source":"greenhouse","rerun_board":"acme"}` {
		t.Errorf("payload = %s", got)
	}
}

func TestLambda_FailuresAreErrorsWithFixedText(t *testing.T) {
	err := lambdaWith(
		&fakeAPI{err: errors.New("AccessDenied: arn:aws:lambda:secret")},
	).Start(context.Background(), "x", "")
	if err == nil || err.Error() != "ingestrun: the ingest function could not be invoked" {
		t.Errorf("invoke error = %v, want a fixed message", err)
	}

	if err = lambdaWith(&fakeAPI{status: 200}).Start(context.Background(), "x", ""); err == nil {
		t.Error("a status other than 202 was accepted")
	}

	broken := &ingestrun.Lambda{
		Function: "f",
		New:      func(context.Context) (ingestrun.API, error) { return nil, errors.New("no region") },
	}
	if err = broken.Start(context.Background(), "x", ""); err == nil {
		t.Error("a client that cannot be built was accepted")
	}
}

// The re-run outlives the request that started it.
func TestLocal_RunsAfterTheRequestContextIsCancelled(t *testing.T) {
	var wg sync.WaitGroup

	got := make(chan string, 1)
	ctxErr := make(chan error, 1)

	local := ingestrun.Local{
		Run: func(ctx context.Context, source, board string) error {
			time.Sleep(20 * time.Millisecond)

			ctxErr <- ctx.Err()
			got <- source + "/" + board

			return nil
		},
		Timeout: time.Minute,
		Wait:    &wg,
	}

	ctx, cancel := context.WithCancel(context.Background())
	if err := local.Start(ctx, "lever", "acme"); err != nil {
		t.Fatal(err)
	}

	cancel()
	wg.Wait()

	if s := <-got; s != "lever/acme" {
		t.Errorf("ran %q, want lever/acme", s)
	}

	if err := <-ctxErr; err != nil {
		t.Errorf("the run's context was already done: %v", err)
	}
}

func TestLocal_StartReturnsBeforeTheRunEnds(t *testing.T) {
	var wg sync.WaitGroup

	release := make(chan struct{})
	local := ingestrun.Local{
		Run:     func(context.Context, string, string) error { <-release; return nil },
		Timeout: time.Minute,
		Wait:    &wg,
	}

	if err := local.Start(context.Background(), "x", ""); err != nil {
		t.Fatal(err)
	}

	close(release)
	wg.Wait()
}
