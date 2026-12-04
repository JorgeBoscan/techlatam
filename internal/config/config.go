// Package config loads and validates the application's environment-variable
// configuration (AGENTS.md "Secrets": real values live only in the
// git-ignored .env; see docs/ARCHITECTURE.md §3, "Secrets"). It is the one
// place that reads the environment for this purpose, so a missing or
// malformed value fails fast at startup, naming every problem at once,
// rather than surfacing deep inside a request.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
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

// lambdaEnvKey is set by AWS Lambda and never in a developer's shell. It is
// read only to decide whether the ".env is missing" hint makes sense.
const lambdaEnvKey = "AWS_LAMBDA_FUNCTION_NAME"

// DatabaseSource is not an environment variable. Passed to Load, it means
// "this program needs a database address, from exactly one of DATABASE_URL
// (local) or DATABASE_URL_PARAMETER (AWS: the name of the SSM parameter that
// holds it)". Naming DATABASE_URL instead means that setting only.
const DatabaseSource = "DATABASE_SOURCE"

const (
	keyDatabaseURL      = "DATABASE_URL"
	keyDatabaseURLParam = "DATABASE_URL_PARAMETER"
	sensitive           = true
	notSensitive        = false
)

// DATABASE_URL_PARAMETER is a parameter store name (letters, digits and _ . / -,
// at most 1011 characters) or the full ARN of an SSM parameter, which
// GetParameter accepts in its Name field. Either is passed on unchanged.
const maxParameterNameLen = 1011

var (
	ssmParameterName = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
	ssmParameterARN  = regexp.MustCompile(
		`^arn:aws(?:-[a-z]+)*:ssm:[a-z0-9-]+:[0-9]{12}:parameter/([A-Za-z0-9_.-][A-Za-z0-9_./-]*)$`)
)

var validAuthModes = []string{AuthModeDev, AuthModeAWS}

var validLogLevels = []string{"debug", "info", "warn", "error"}

var settings = []setting{
	{keyDatabaseURL, true, func(v *validator, c *Config, k string) { c.DatabaseURL = v.url(k, sensitive) }},
	{
		keyDatabaseURLParam,
		false,
		func(v *validator, c *Config, k string) { c.DatabaseURLParameter = v.parameterName(k) },
	},
	{"TEST_DATABASE_URL", false, func(v *validator, c *Config, k string) { c.TestDatabaseURL = v.url(k, sensitive) }},
	{"SMTP_HOST", true, func(v *validator, c *Config, k string) { c.SMTPHost = v.value(k) }},
	{"SMTP_PORT", true, func(v *validator, c *Config, k string) { c.SMTPPort = v.port(k) }},
	{"MAIL_FROM", true, func(v *validator, c *Config, k string) { c.MailFrom = v.value(k) }},
	{"SITE_URL", true, func(v *validator, c *Config, k string) { c.SiteURL = v.url(k, notSensitive) }},
	{"API_URL", true, func(v *validator, c *Config, k string) { c.APIURL = v.url(k, notSensitive) }},
	{"MCP_URL", true, func(v *validator, c *Config, k string) { c.MCPURL = v.url(k, notSensitive) }},
	{"API_PORT", true, func(v *validator, c *Config, k string) { c.APIPort = v.port(k) }},
	{"MCP_PORT", true, func(v *validator, c *Config, k string) { c.MCPPort = v.port(k) }},
	{"AUTH_MODE", true, func(v *validator, c *Config, k string) { c.AuthMode = v.enum(k, validAuthModes) }},
	// Optional: empty means "unavailable", never invalid.
	{"AI_PROVIDER_API_KEY", false, func(v *validator, c *Config, k string) { c.AIProviderAPIKey = v.getenv(k) }},
	{
		"AI_MONTHLY_BUDGET_USD",
		true,
		func(v *validator, c *Config, k string) { c.AIMonthlyBudgetUSD = v.nonNegativeFloat(k) },
	},
	{"DATA_DIR", true, func(v *validator, c *Config, k string) { c.DataDir = v.value(k) }},
	{"BLOBSTORE_DIR", true, func(v *validator, c *Config, k string) { c.BlobstoreDir = v.value(k) }},
	{"LOG_LEVEL", true, func(v *validator, c *Config, k string) { c.LogLevel = v.enum(k, validLogLevels) }},
}

// Config holds every setting the application reads from the environment.
// A setting a program did not require may be empty: AIProviderAPIKey (empty
// means the AI features, F12 and F22, are unavailable rather than broken),
// TestDatabaseURL (a developer and CI concern) and DatabaseURLParameter.
type Config struct {
	DatabaseURL          string
	DatabaseURLParameter string
	TestDatabaseURL      string
	SMTPHost             string
	SMTPPort             int
	MailFrom             string
	SiteURL              string
	APIURL               string
	MCPURL               string
	APIPort              int
	MCPPort              int
	AuthMode             string
	AIProviderAPIKey     string
	AIMonthlyBudgetUSD   float64
	DataDir              string
	BlobstoreDir         string
	LogLevel             string
}

// setting is one environment key. byDefault marks the keys Load() requires
// when the caller names none. A key that is not required is still checked
// when it is set.
type setting struct {
	key       string
	byDefault bool
	read      func(v *validator, c *Config, key string)
}

// validator accumulates every validation failure instead of stopping at
// the first, per FR-003 and this WP's "report all missing keys at once".
type validator struct {
	getenv func(string) string
	need   map[string]bool
	errs   []string
}

// Keys returns every environment key Load reads, so a test can clear them all.
func Keys() []string {
	keys := make([]string, 0, len(settings))
	for _, s := range settings {
		keys = append(keys, s.key)
	}
	return keys
}

// Load reads and validates the configuration from the process environment.
// The caller names the settings its program requires (and may pass
// DatabaseSource); with no names it requires every setting that has no
// default, as before. On failure it reports every missing or invalid key at
// once, not just the first (a contributor fixing five keys one error at a
// time is five restarts).
func Load(required ...string) (*Config, error) {
	return load(os.Getenv, envFileExists, required...)
}

func envFileExists() bool {
	_, err := os.Stat(envFileName)
	return err == nil
}

// load is the tested seam behind Load: the environment lookup and the
// .env-exists check are both injected so config_test.go can exercise every
// validation path without touching the real environment or filesystem.
func load(getenv func(string) string, envExists func() bool, required ...string) (*Config, error) {
	need, sourceNeeded, err := requiredSet(required)
	if err != nil {
		return nil, err
	}
	v := &validator{getenv: getenv, need: need}
	cfg := &Config{}
	for _, s := range settings {
		s.read(v, cfg, s.key)
	}
	if sourceNeeded {
		v.checkDatabaseSource()
	}

	if len(v.errs) == 0 {
		return cfg, nil
	}
	showHint := !envExists() && strings.TrimSpace(getenv(lambdaEnvKey)) == ""
	return nil, buildError(v.errs, showHint)
}

// requiredSet turns the names a program passed into the set of keys it
// requires. No names means every byDefault key. A name that is not a known
// key is a programming error, so it fails loudly instead of being ignored.
func requiredSet(names []string) (need map[string]bool, sourceNeeded bool, err error) {
	need = map[string]bool{}
	if len(names) == 0 {
		for _, s := range settings {
			need[s.key] = s.byDefault
		}
		return need, false, nil
	}
	known := map[string]bool{}
	for _, s := range settings {
		known[s.key] = true
	}
	for _, n := range names {
		switch {
		case n == DatabaseSource:
			sourceNeeded = true
		case known[n]:
			need[n] = true
		default:
			return nil, false, fmt.Errorf("config: unknown setting %q passed to Load", n)
		}
	}
	return need, sourceNeeded, nil
}

// checkDatabaseSource requires exactly one of DATABASE_URL and
// DATABASE_URL_PARAMETER: neither means no database, both means an
// ambiguous choice that must not be settled silently.
func (v *validator) checkDatabaseSource() {
	hasURL := strings.TrimSpace(v.getenv(keyDatabaseURL)) != ""
	hasParam := strings.TrimSpace(v.getenv(keyDatabaseURLParam)) != ""
	switch {
	case hasURL && hasParam:
		v.errs = append(v.errs, keyDatabaseURL+" and "+keyDatabaseURLParam+" are both set; set exactly one")
	case !hasURL && !hasParam:
		v.errs = append(v.errs, "one of "+keyDatabaseURL+" or "+keyDatabaseURLParam+" is required but neither is set")
	}
}

// SetDatabaseURL stores a database address that was fetched at startup (from
// the parameter store) after the same check DATABASE_URL gets. The error
// never contains any part of the value.
func (c *Config) SetDatabaseURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("config: the fetched database address is empty")
	}
	if AmbiguousDatabaseAddress(raw) {
		return errors.New("config: " + keyDatabaseURLParam + ": the database address is ambiguous")
	}
	if !validURL(raw) {
		return errors.New("config: the fetched database address must be a valid URL with a scheme and host")
	}
	c.DatabaseURL = raw
	return nil
}

// buildError assembles the multi-key error. When .env itself is missing
// (the worktree case: it is git-ignored, so a fresh worktree never
// inherits it), that is almost always the real cause of every other
// failure, so it is named first and explicitly. The caller leaves the hint
// out on AWS, where there is no .env by design.
func buildError(errs []string, showHint bool) error {
	if showHint {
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
// (AGENTS.md "Security"; C-010): database addresses and the AI provider key
// are reported only as set or unset. Any future logging helper on Config
// must do the same.
func (c *Config) String() string {
	return fmt.Sprintf(
		"Config{DatabaseURL:%s DatabaseURLParameter:%s TestDatabaseURL:%s SMTPHost:%s SMTPPort:%d MailFrom:%s "+
			"SiteURL:%s APIURL:%s MCPURL:%s APIPort:%d MCPPort:%d AuthMode:%s "+
			"AIProviderAPIKey:%s AIMonthlyBudgetUSD:%g DataDir:%s BlobstoreDir:%s LogLevel:%s}",
		redactSecret(c.DatabaseURL), redactSecret(c.DatabaseURLParameter), redactSecret(c.TestDatabaseURL),
		c.SMTPHost, c.SMTPPort, c.MailFrom,
		c.SiteURL, c.APIURL, c.MCPURL, c.APIPort, c.MCPPort, c.AuthMode,
		redactSecret(c.AIProviderAPIKey), c.AIMonthlyBudgetUSD, c.DataDir, c.BlobstoreDir, c.LogLevel,
	)
}

func redactSecret(v string) string {
	if v == "" {
		return "(unset)"
	}
	return "(set)"
}

// value returns the trimmed value of key. When the program requires it and
// it is empty, that is recorded as an error.
func (v *validator) value(key string) string {
	val := strings.TrimSpace(v.getenv(key))
	if val == "" && v.need[key] {
		v.errs = append(v.errs, key+" is required but not set")
	}
	return val
}

func (v *validator) port(key string) int {
	raw := v.value(key)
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
	raw := v.value(key)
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
	raw := v.value(key)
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

func (v *validator) parameterName(key string) string {
	raw := v.value(key)
	if raw != "" && !validParameterRef(raw) {
		v.errs = append(v.errs, key+" must be a parameter store name or the ARN of an SSM parameter")
		return ""
	}
	return raw
}

func validParameterRef(raw string) bool {
	name := raw
	if m := ssmParameterARN.FindStringSubmatch(raw); m != nil {
		name = m[1]
	} else if !ssmParameterName.MatchString(raw) {
		return false
	}
	return len(name) <= maxParameterNameLen
}

// AmbiguousDatabaseAddress reports whether the part of a URL before its first
// "/" holds more than one "@". Go's URL parser and the Postgres driver split
// the user-info from the host at different ones, so they disagree on the
// host. A percent-encoded "%40" is not an "@" here and stays allowed.
func AmbiguousDatabaseAddress(raw string) bool {
	_, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return false
	}
	head, _, _ := strings.Cut(rest, "/")
	return strings.Count(head, "@") > 1
}

func validURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme != "" && u.Host != ""
}

func (v *validator) url(key string, isSensitive bool) string {
	raw := v.value(key)
	if raw == "" {
		return ""
	}
	if isSensitive && AmbiguousDatabaseAddress(raw) {
		v.errs = append(v.errs, key+": the database address is ambiguous")
		return ""
	}
	if !validURL(raw) {
		if isSensitive {
			v.errs = append(v.errs, fmt.Sprintf("%s must be a valid URL with a scheme and host", key))
		} else {
			v.errs = append(v.errs, fmt.Sprintf("%s must be a valid URL with a scheme and host, got %q", key, raw))
		}
		return ""
	}
	return raw
}
