package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

// ParameterTimeout is the time limit for one startup read, loading the AWS
// configuration included. A Lambda that cannot reach the parameter store
// should fail its start quickly, not hang until the platform kills it.
const ParameterTimeout = 5 * time.Second

// productionClient is NewSSMClient; a test in this package swaps it to see the
// limit ReadParameter really applies, without waiting for it.
var productionClient ClientFactory = NewSSMClient

// ParameterClient is the one SSM call the reader needs; tests pass a fake.
type ParameterClient interface {
	GetParameter(
		ctx context.Context, in *ssm.GetParameterInput, opts ...func(*ssm.Options),
	) (*ssm.GetParameterOutput, error)
}

// ClientFactory builds the client. It runs inside the time limit because
// loading the AWS configuration can itself wait on the network.
type ClientFactory func(ctx context.Context) (ParameterClient, error)

// NewSSMClient is the production ClientFactory: the default AWS credential
// chain and region (the Lambda role and its environment).
func NewSSMClient(ctx context.Context) (ParameterClient, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load AWS configuration: %w", err)
	}
	return ssm.NewFromConfig(cfg), nil
}

// ReadParameter reads and decrypts the named parameter with the production
// client and ParameterTimeout.
func ReadParameter(ctx context.Context, name string) (string, error) {
	return Read(ctx, productionClient, name, ParameterTimeout)
}

// Read fetches the decrypted value of the parameter called name, giving up
// after limit. Every error names the parameter and never its value.
func Read(ctx context.Context, newClient ClientFactory, name string, limit time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	client, err := newClient(ctx)
	if err != nil {
		return "", fmt.Errorf("parameter %s: %w", name, err)
	}
	out, err := client.GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(name), WithDecryption: aws.Bool(true)})
	if err != nil {
		return "", fmt.Errorf("parameter %s: read failed: %w", name, err)
	}
	if out == nil || out.Parameter == nil || strings.TrimSpace(aws.ToString(out.Parameter.Value)) == "" {
		return "", errors.New("parameter " + name + ": no value")
	}
	return aws.ToString(out.Parameter.Value), nil
}
