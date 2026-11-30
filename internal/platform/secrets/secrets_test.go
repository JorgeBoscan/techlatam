package secrets_test

import (
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
)

var _ secrets.Secrets = (*secrets.EnvSecrets)(nil) // compile-time interface conformance.

func TestEnvSecrets_AIProviderAPIKey(t *testing.T) {
	cases := []struct {
		name string
		key  string
	}{
		{"unset shows as unavailable, never an error", ""},
		{"set key is returned as-is", "fake-test-key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := secrets.NewEnvSecrets(&config.Config{AIProviderAPIKey: tc.key})
			if got := s.AIProviderAPIKey(); got != tc.key {
				t.Errorf("AIProviderAPIKey() = %q, want %q", got, tc.key)
			}
		})
	}
}
