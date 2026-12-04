package secrets

import (
	"context"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
)

type answeringClient struct{}

func (answeringClient) GetParameter(
	context.Context, *ssm.GetParameterInput, ...func(*ssm.Options),
) (*ssm.GetParameterOutput, error) {
	return &ssm.GetParameterOutput{Parameter: &types.Parameter{Value: aws.String("v")}}, nil
}

// The production reader must give up after exactly 5 seconds, loading the AWS
// configuration included. The test reads the deadline the client factory gets
// and does not wait for it.
func TestReadParameter_AppliesAFiveSecondLimitFromTheStart(t *testing.T) {
	var deadline time.Time
	var hasDeadline bool
	old := productionClient
	productionClient = func(ctx context.Context) (ParameterClient, error) {
		deadline, hasDeadline = ctx.Deadline()
		return answeringClient{}, nil
	}
	t.Cleanup(func() { productionClient = old })

	before := time.Now()
	if _, err := ReadParameter(context.Background(), "/techlatam/dev/database_url"); err != nil {
		t.Fatalf("ReadParameter() = %v", err)
	}
	after := time.Now()

	if !hasDeadline {
		t.Fatal("ReadParameter() gave the client factory a context with no time limit")
	}
	if deadline.Before(before.Add(5*time.Second)) || deadline.After(after.Add(5*time.Second)) {
		t.Errorf("limit ends %v after the call began, want exactly 5s", deadline.Sub(before))
	}
}
