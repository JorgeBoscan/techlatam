package main

import (
	"context"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/config"
)

// The consent receipts of a deleted or reset account are hashed with the AI run's subject-key secret (v1-26 C-002):
// the account service is handed that secret, read from its parameter in AWS and from the environment locally.
func TestSubjectSecret_IsTheAIRunsSecret(t *testing.T) {
	old := readAIParameter
	readAIParameter = func(_ context.Context, name string) (string, error) { return "value-of-" + name, nil }

	t.Cleanup(func() { readAIParameter = old })

	inAWS := &config.Config{ //nolint:gosec // a fake parameter name, not a credential
		AISubjectKeySecretParameter: "arn:aws:ssm:us-east-2:000000000000:parameter/t/subject",
	}
	if got, err := subjectSecret(
		inAWS,
	)(
		context.Background(),
	); err != nil ||
		got != "value-of-"+inAWS.AISubjectKeySecretParameter {
		t.Errorf("secret in AWS = %q, %v", got, err)
	}

	local := &config.Config{AISubjectKeySecret: "local-secret"}
	if got, err := subjectSecret(local)(context.Background()); err != nil || got != "local-secret" {
		t.Errorf("secret locally = %q, %v", got, err)
	}
}
