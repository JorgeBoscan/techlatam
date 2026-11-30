// Package config loads and validates the application's environment-variable
// configuration (AGENTS.md "Secrets": real values live only in the
// git-ignored .env; see docs/ARCHITECTURE.md §3, "Secrets"). It is the one
// place that reads the environment for this purpose, so a missing or
// malformed value fails fast at startup, naming every problem at once,
// rather than surfacing deep inside a request.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Auth modes allowed for AUTH_MODE (docs/ARCHITECTURE.md §3: dev login
// locally, Cognito + Google on AWS).
const (
	AuthModeDev = "dev"
	AuthModeAWS = "aws"
)

const envFileName = ".env"
const envExampleFileName = ".env.example"

// sensitive and notSensitive mark whether a url() key's raw value may carry
// a credential (a DSN) and so must never appear in an error message: a
// malformed DSN is a plausible hand-edit (missing scheme, a password with a
// space), and on AWS the value is the real Neon password from SSM, so this
// same path would otherwise write it into a startup log (C-010; T008).
//
// required and optional mark whether the key must be set at all: everything
// but TEST_DATABASE_URL is required, since the test database is a
// developer and CI concern (AGENTS.md "Worktrees"), not something a
// production process needs to start.
const (
	sensitive    = true
	notSensitive = false
	required     = true
	optional     = false
)

var validAuthModes = []string{AuthModeDev, AuthModeAWS}

var validLogLevels = []string{"debug", "info", "warn", "error"}

// Config holds every setting the application reads from the environment.
// AIProviderAPIKey is the only optional field: empty by default, meaning
// the AI features (F12, F22) are unavailable rather than broken.
type Config struct {
	DatabaseURL        string
	TestDatabaseURL    string
	SMTPHost           string
	SMTPPort           int
	MailFrom           string
	SiteURL            string
	APIURL             string
	MCPURL             string
	APIPort            int
	MCPPort            int
	AuthMode           string
	AIProviderAPIKey   string
	AIMonthlyBudgetUSD float64
	DataDir            string
	BlobstoreDir       string
	LogLevel           string
}

// validator accumulates every validation failure instead of stopping at
// the first, per FR-003 and this WP's "report all missing keys at once".
type validator struct {
	getenv func(string) string
	errs   []string
}

// Load reads and validates the configuration from the process environment.
// On failure it reports every missing or invalid key at once, not just the
// first (a contributor fixing five keys one error at a time is five
// restarts).
func Load() (*Config, error) {
	return load(os.Getenv, envFileExists)
}

func envFileExists() bool {
	_, err := os.Stat(envFileName)
	return err == nil
}

// load is the tested seam behind Load: the environment lookup and the
// .env-exists check are both injected so config_test.go can exercise every
// validation path without touching the real environment or filesystem.
func load(getenv func(string) string, envExists func() bool) (*Config, error) {
	v := &validator{getenv: getenv}

	cfg := &Config{
		DatabaseURL: v.url("DATABASE_URL", required, sensitive),
		// Optional: the test database is a developer and CI concern
		// (AGENTS.md "Worktrees"), not something a production process
		// needs to start.
		TestDatabaseURL:    v.url("TEST_DATABASE_URL", optional, sensitive),
		SMTPHost:           v.required("SMTP_HOST"),
		SMTPPort:           v.port("SMTP_PORT"),
		MailFrom:           v.required("MAIL_FROM"),
		SiteURL:            v.url("SITE_URL", required, notSensitive),
		APIURL:             v.url("API_URL", required, notSensitive),
		MCPURL:             v.url("MCP_URL", required, notSensitive),
		APIPort:            v.port("API_PORT"),
		MCPPort:            v.port("MCP_PORT"),
		AuthMode:           v.enum("AUTH_MODE", validAuthModes),
		AIProviderAPIKey:   getenv("AI_PROVIDER_API_KEY"), // optional; empty means "unavailable", never invalid.
		AIMonthlyBudgetUSD: v.nonNegativeFloat("AI_MONTHLY_BUDGET_USD"),
		DataDir:            v.required("DATA_DIR"),
		BlobstoreDir:       v.required("BLOBSTORE_DIR"),
		LogLevel:           v.enum("LOG_LEVEL", validLogLevels),
	}

	if len(v.errs) == 0 {
		return cfg, nil
	}
	return nil, buildError(v.errs, envExists())
}

// buildError assembles the multi-key error. When .env itself is missing
// (the worktree case: it is git-ignored, so a fresh worktree never
// inherits it), that is almost always the real cause of every other
// failure, so it is named first and explicitly.
func buildError(errs []string, envExists bool) error {
	if !envExists {
		hint := fmt.Sprintf(
			"%s is missing; copy the example file first: cp %s %s",
			envFileName,
			envExampleFileName,
			envFileName,
		)
		errs = append([]string{hint}, errs...)
	}
	return fmt.Errorf("config: invalid environment:\n  %s", strings.Join(errs, "\n  "))
}

// String implements fmt.Stringer and redacts anything secret-shaped
// (AGENTS.md "Security"; C-010): the credential portion of both database
// DSNs, and the AI provider key is reported only as set or unset. Any
// future logging helper on Config must do the same.
func (c *Config) String() string {
	return fmt.Sprintf(
		"Config{DatabaseURL:%s TestDatabaseURL:%s SMTPHost:%s SMTPPort:%d MailFrom:%s "+
			"SiteURL:%s APIURL:%s MCPURL:%s APIPort:%d MCPPort:%d AuthMode:%s "+
			"AIProviderAPIKey:%s AIMonthlyBudgetUSD:%g DataDir:%s BlobstoreDir:%s LogLevel:%s}",
		RedactDSN(c.DatabaseURL), RedactDSN(c.TestDatabaseURL), c.SMTPHost, c.SMTPPort, c.MailFrom,
		c.SiteURL, c.APIURL, c.MCPURL, c.APIPort, c.MCPPort, c.AuthMode,
		redactSecret(c.AIProviderAPIKey), c.AIMonthlyBudgetUSD, c.DataDir, c.BlobstoreDir, c.LogLevel,
	)
}

// RedactDSN returns dsn with any embedded user:password removed, safe to
// include in a log line or a wrapped error (C-010). Used by
// internal/platform/db so a connection failure never prints a password.
func RedactDSN(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil {
		return "(unparseable)"
	}
	u.User = nil
	return u.String()
}

func redactSecret(v string) string {
	if v == "" {
		return "(unset)"
	}
	return "(set)"
}

func (v *validator) required(key string) string {
	val := strings.TrimSpace(v.getenv(key))
	if val == "" {
		v.errs = append(v.errs, key+" is required but not set")
	}
	return val
}

func (v *validator) port(key string) int {
	raw := v.required(key)
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 65535 {
		v.errs = append(v.errs, fmt.Sprintf("%s must be a port number between 1 and 65535, got %q", key, raw))
		return 0
	}
	return n
}

func (v *validator) nonNegativeFloat(key string) float64 {
	raw := v.required(key)
	if raw == "" {
		return 0
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || f < 0 {
		v.errs = append(v.errs, fmt.Sprintf("%s must be a non-negative number, got %q", key, raw))
		return 0
	}
	return f
}

func (v *validator) enum(key string, allowed []string) string {
	raw := v.required(key)
	if raw == "" {
		return ""
	}
	for _, a := range allowed {
		if raw == a {
			return raw
		}
	}
	v.errs = append(v.errs, fmt.Sprintf("%s must be one of %s, got %q", key, strings.Join(allowed, ", "), raw))
	return raw
}

func (v *validator) url(key string, isRequired, isSensitive bool) string {
	var raw string
	if isRequired {
		raw = v.required(key)
	} else {
		raw = strings.TrimSpace(v.getenv(key))
	}
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		if isSensitive {
			v.errs = append(v.errs, fmt.Sprintf("%s must be a valid URL with a scheme and host", key))
		} else {
			v.errs = append(v.errs, fmt.Sprintf("%s must be a valid URL with a scheme and host, got %q", key, raw))
		}
		return ""
	}
	return raw
}
