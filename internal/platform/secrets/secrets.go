// Package secrets exposes configuration-held secret values behind the
// Secrets interface (docs/ARCHITECTURE.md §3). The local implementation
// reads an already-loaded config.Config, which itself reads the
// environment — real values live only in the git-ignored .env, never
// committed (C-010). An AWS implementation (SSM Parameter Store) is a
// later mission's adapter behind this same interface.
package secrets

import "github.com/JorgeBoscan/techlatam/internal/config"

// Secrets is kept to exactly the one secret this mission's config loads:
// an interface with one method and one implementation is correct here
// because the second implementation (SSM) is a known requirement, not
// speculation (AGENTS.md "Keep it simple").
type Secrets interface {
	// AIProviderAPIKey returns the configured AI provider key, or "" when
	// none is set. The AI features (F12, F22) must treat "" as
	// "unavailable", never as an error (AGENTS.md "Product guardrails").
	AIProviderAPIKey() string
}

// EnvSecrets reads secret values from an already-validated config.Config.
type EnvSecrets struct {
	cfg *config.Config
}

// NewEnvSecrets returns a Secrets backed by cfg.
func NewEnvSecrets(cfg *config.Config) *EnvSecrets {
	return &EnvSecrets{cfg: cfg}
}

// AIProviderAPIKey implements Secrets.
func (s *EnvSecrets) AIProviderAPIKey() string {
	return s.cfg.AIProviderAPIKey
}
