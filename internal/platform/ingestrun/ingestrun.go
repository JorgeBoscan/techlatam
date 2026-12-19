// Package ingestrun starts collection for one source, or for one company of it, out of a request (v1-21, v1-41): in
// AWS an asynchronous Lambda invoke of the ingest function, locally a goroutine in the same process. It is the only
// place the admin Sources tab uses an AWS SDK. The payload is the source key and, for a one-company check, that
// company's board id, and nothing else; the caller validates both against the configured sources and companies first,
// and the ingest pass validates them again before any request.
package ingestrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
)

// Starter starts collection for one source, or, with a board id, for that one company of it (the admin "Check"). It
// returns once the run is started, not finished.
type Starter interface {
	Start(ctx context.Context, source, board string) error
}

// Payload is what the ingest Lambda receives. The field is not called "source": the daily EventBridge event the same
// function receives has a top-level "source" ("aws.events"). RerunBoard is set only for a one-company check.
type Payload struct {
	RerunSource string `json:"rerun_source"`
	RerunBoard  string `json:"rerun_board,omitempty"`
}

// Local runs the source in this process, in a goroutine that outlives the request.
type Local struct {
	Run     func(ctx context.Context, source, board string) error
	Timeout time.Duration
	Log     *slog.Logger
	// Wait lets a test wait for the goroutines; nil in production.
	Wait *sync.WaitGroup
}

// API is the one Lambda call the starter needs; tests pass a fake.
type API interface {
	Invoke(ctx context.Context, in *lambda.InvokeInput, opts ...func(*lambda.Options)) (*lambda.InvokeOutput, error)
}

// Lambda invokes the configured function asynchronously (InvocationType Event). The function name comes from
// configuration, never from a request.
type Lambda struct {
	Function string
	// New builds the client on first use; nil uses the default AWS credential chain and region.
	New func(ctx context.Context) (API, error)

	mu     sync.Mutex
	client API
}

// Start implements Starter.
func (l Local) Start(ctx context.Context, source, board string) error {
	if l.Wait != nil {
		l.Wait.Add(1)
	}

	go func() {
		if l.Wait != nil {
			defer l.Wait.Done()
		}

		// The request is over once Start returns, so the run gets a context of its own with a limit.
		runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), l.Timeout)
		defer cancel()

		if err := l.Run(runCtx, source, board); err != nil && l.Log != nil {
			l.Log.Error("source re-run: run failed", "error", err)
		}
	}()

	return nil
}

// Start implements Starter. The error text never quotes what AWS said.
func (l *Lambda) Start(ctx context.Context, source, board string) error {
	api, err := l.api(ctx)
	if err != nil {
		return err
	}

	payload, err := json.Marshal(Payload{RerunSource: source, RerunBoard: board})
	if err != nil {
		return fmt.Errorf("ingestrun: %w", err)
	}

	out, err := api.Invoke(ctx, &lambda.InvokeInput{
		FunctionName: &l.Function, InvocationType: types.InvocationTypeEvent, Payload: payload,
	})
	if err != nil {
		return errors.New("ingestrun: the ingest function could not be invoked")
	}

	if out.StatusCode != http.StatusAccepted {
		return fmt.Errorf("ingestrun: the ingest function answered status %d", out.StatusCode)
	}

	return nil
}

func (l *Lambda) api(ctx context.Context) (API, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.client != nil {
		return l.client, nil
	}

	build := l.New
	if build == nil {
		build = newClient
	}

	c, err := build(ctx)
	if err != nil {
		return nil, fmt.Errorf("ingestrun: %w", err)
	}

	l.client = c

	return c, nil
}

func newClient(ctx context.Context) (API, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, errors.New("load AWS configuration")
	}

	return lambda.NewFromConfig(cfg), nil
}
