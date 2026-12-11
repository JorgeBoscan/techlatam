// Package secrets exposes configuration-held secret values behind the Secrets interface (docs/ARCHITECTURE.md §3).
// Locally a secret is the plain value in the git-ignored .env; in AWS the same setting holds the name of an SSM
// parameter, read on first use through ReadParameter (ssm.go). Real values never live in the repository (C-010).
package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/JorgeBoscan/techlatam/internal/config"
)

// Secrets is the two secrets the monthly AI run needs. An empty value with a nil error means "not configured": the AI
// features read that as "unavailable", never as a failure (AGENTS.md "Product guardrails"). A non-nil error means the
// secret is configured but could not be read; callers refuse the request and ask again later.
type Secrets interface {
	// AIProviderAPIKey returns the AI provider key.
	AIProviderAPIKey(ctx context.Context) (string, error)
	// AISubjectKeySecret returns the secret of the HMAC that makes the subject key (FR-017).
	AISubjectKeySecret(ctx context.Context) (string, error)
}

// Reader fetches a decrypted parameter store value; ReadParameter is the production one.
type Reader func(ctx context.Context, name string) (string, error)

// ConfigSecrets takes each secret from its plain config value, or else from the parameter its *_PARAMETER setting
// names. A value read from a parameter is kept after the first successful read (the Lambda lives for many requests);
// a failed read is not kept, so the next call tries again. Errors name the parameter and never the value.
type ConfigSecrets struct {
	cfg  *config.Config
	read Reader

	mu     sync.Mutex
	cached map[string]string
}

// New returns the Secrets for cfg. read may be nil when no parameter is configured (local runs).
func New(cfg *config.Config, read Reader) *ConfigSecrets {
	return &ConfigSecrets{cfg: cfg, read: read, cached: map[string]string{}}
}

// AIProviderAPIKey implements Secrets.
func (s *ConfigSecrets) AIProviderAPIKey(ctx context.Context) (string, error) {
	return s.value(ctx, s.cfg.AIProviderAPIKey, s.cfg.AIProviderAPIKeyParameter)
}

// AISubjectKeySecret implements Secrets.
func (s *ConfigSecrets) AISubjectKeySecret(ctx context.Context) (string, error) {
	return s.value(ctx, s.cfg.AISubjectKeySecret, s.cfg.AISubjectKeySecretParameter)
}

func (s *ConfigSecrets) value(ctx context.Context, plain, parameter string) (string, error) {
	if plain != "" {
		return plain, nil
	}

	if parameter == "" {
		return "", nil
	}

	if s.read == nil {
		return "", errors.New("secrets: a parameter is configured but no reader was given")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if v, ok := s.cached[parameter]; ok {
		return v, nil
	}

	v, err := s.read(ctx, parameter)
	if err != nil {
		return "", fmt.Errorf("secrets: %w", err)
	}

	if strings.TrimSpace(v) == "" {
		return "", fmt.Errorf("secrets: parameter %s: no value", parameter)
	}

	s.cached[parameter] = strings.TrimSpace(v)

	return s.cached[parameter], nil
}
