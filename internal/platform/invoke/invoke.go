// Package invoke starts a ranking out of request (F12, FR-010): in AWS an asynchronous Lambda invoke of the airank
// function, locally a goroutine in the same process. It is the only place the AI run uses an AWS SDK (C-004). The
// payload is the ranking's id and nothing else, so no profile, CV or job text travels with it.
package invoke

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

// Invoker starts the ranking whose id it is given. It returns once the ranking is started, not finished.
type Invoker interface {
	Start(ctx context.Context, rankingID string) error
}

// Payload is what the Lambda receives; cmd/api's airank event has the same JSON shape.
type Payload struct {
	RankingID string `json:"ranking_id"`
}

// Local runs the ranking in this process, in a goroutine that outlives the request.
type Local struct {
	Run     func(ctx context.Context, rankingID string) error
	Timeout time.Duration
	Log     *slog.Logger
	// Wait lets a test wait for the goroutines; nil in production.
	Wait *sync.WaitGroup
}

// API is the one Lambda call the invoker needs; tests pass a fake.
type API interface {
	Invoke(ctx context.Context, in *lambda.InvokeInput, opts ...func(*lambda.Options)) (*lambda.InvokeOutput, error)
}

// Lambda invokes the configured function asynchronously (InvocationType Event). The function name comes from
// configuration, never from a request.
type Lambda struct {
	Function string
	// New builds the client on first use; nil uses the default AWS credential chain and region.
	New func(ctx context.Context) (API, error)

	once   sync.Mutex
	client API
}

// Start implements Invoker.
func (l Local) Start(ctx context.Context, rankingID string) error {
	if l.Wait != nil {
		l.Wait.Add(1)
	}

	go func() {
		if l.Wait != nil {
			defer l.Wait.Done()
		}

		// The request is over once Start returns, so the ranking gets a context of its own with a limit.
		runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), l.Timeout)
		defer cancel()

		if err := l.Run(runCtx, rankingID); err != nil && l.Log != nil {
			l.Log.Error("ai ranking: run failed", "error", err)
		}
	}()

	return nil
}

// Start implements Invoker.
func (l *Lambda) Start(ctx context.Context, rankingID string) error {
	api, err := l.api(ctx)
	if err != nil {
		return err
	}

	payload, err := json.Marshal(Payload{RankingID: rankingID})
	if err != nil {
		return fmt.Errorf("invoke: %w", err)
	}

	out, err := api.Invoke(ctx, &lambda.InvokeInput{
		FunctionName: &l.Function, InvocationType: types.InvocationTypeEvent, Payload: payload,
	})
	if err != nil {
		return errors.New("invoke: the ranking function could not be invoked")
	}

	if out.StatusCode != http.StatusAccepted {
		return fmt.Errorf("invoke: the ranking function answered status %d", out.StatusCode)
	}

	return nil
}

func (l *Lambda) api(ctx context.Context) (API, error) {
	l.once.Lock()
	defer l.once.Unlock()

	if l.client != nil {
		return l.client, nil
	}

	build := l.New
	if build == nil {
		build = newClient
	}

	c, err := build(ctx)
	if err != nil {
		return nil, fmt.Errorf("invoke: %w", err)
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
