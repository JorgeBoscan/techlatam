// Package config loads and validates the application's environment-variable
// configuration (AGENTS.md "Secrets": real values live only in the
// git-ignored .env; see docs/ARCHITECTURE.md §3, "Secrets"). It is the one
// place that reads the environment for this purpose, so a missing or
// malformed value fails fast at startup, naming every problem at once,
// rather than surfacing deep inside a request.
package config

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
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

// AdminTOTPKeySource is not an environment variable either. Passed to Load, it means "this program needs the admin
// second-factor key, from exactly one of ADMIN_TOTP_KEY (local, base64 of 32 bytes) or ADMIN_TOTP_KEY_PARAMETER (AWS:
// the SSM parameter that holds it)". Only the API names it: the MCP server needs the factor's existence, not the key.
const AdminTOTPKeySource = "ADMIN_TOTP_KEY_SOURCE"

const (
	keyDatabaseURL      = "DATABASE_URL"
	keyDatabaseURLParam = "DATABASE_URL_PARAMETER"
	keyCognitoPoolID    = "COGNITO_USER_POOL_ID"
	keyCognitoClientID  = "COGNITO_APP_CLIENT_ID"
	sensitive           = true
	notSensitive        = false

	keyProfileCVCooldownDays        = "PROFILE_CV_COOLDOWN_DAYS"
	keyProfileCorrectionWindowHours = "PROFILE_CORRECTION_WINDOW_HOURS"
	maxCooldownDays                 = 365
	maxWindowHours                  = 168

	// The monthly AI run (v0-42). The provider key and the subject-key secret each come from the environment (local)
	// or from the SSM parameter whose name the *_PARAMETER setting holds (AWS), never both.
	keyAIProviderKey      = "AI_PROVIDER_API_KEY"
	keyAIProviderKeyParam = "AI_PROVIDER_API_KEY_PARAMETER"
	keyAISubjectKey       = "AI_SUBJECT_KEY_SECRET"
	keyAISubjectKeyParam  = "AI_SUBJECT_KEY_SECRET_PARAMETER"
	keyAdminTOTPKey       = "ADMIN_TOTP_KEY"
	keyAdminTOTPKeyParam  = "ADMIN_TOTP_KEY_PARAMETER"
	adminTOTPKeyBytes     = 32
	keyAICallTimeout      = "AI_CALL_TIMEOUT_SECONDS"
	keyAIRankTimeout      = "AI_RANK_TIMEOUT_SECONDS"
	keyAIRunsPerMonth     = "AI_RUNS_PER_MONTH"
	keyAIRankFunction     = "AIRANK_FUNCTION_NAME"
	keyTailoringsPerMonth = "TAILORINGS_PER_MONTH"
	keyIngestFunction     = "INGEST_FUNCTION_NAME"
	keySiteSummary        = "SITE_SUMMARY_SCHEDULE"
	defaultAICallTimeout  = 12
	defaultAIRankTimeout  = 45
	maxAITimeoutSeconds   = 100
	defaultAIRunsPerMonth = 1
	maxAIRunsPerMonth     = 100
	defaultTailorings     = 3
	maxTailoringsPerMonth = 100

	keyAddedJobsDailyLimit = "ADDED_JOBS_DAILY_LIMIT"
	keyAddedJobsTotalLimit = "ADDED_JOBS_TOTAL_LIMIT"
	maxAddedJobsDaily      = 1000
	maxAddedJobsTotal      = 100000

	defaultAddedJobsDailyLimit = 10
	defaultAddedJobsTotalLimit = 200

	keyAPICallsPerMinute = "API_CALLS_PER_MINUTE"
	keyMCPCallsPerHour   = "MCP_CALLS_PER_HOUR"
	keyMCPJobsPerDay     = "MCP_JOBS_PER_DAY"

	keyMCPCallsPerHourPerUser = "MCP_CALLS_PER_HOUR_PER_USER"
	keyMCPJobsPerDayPerUser   = "MCP_JOBS_PER_DAY_PER_USER"
	maxRateLimit              = 1000000

	defaultAPICallsPerMinute = 120
	defaultMCPCallsPerHour   = 60
	defaultMCPJobsPerDay     = 500

	keyIDTokenTTLMinutes    = "ID_TOKEN_TTL_MINUTES" //nolint:gosec // an environment variable name, not a credential
	keyCostCeilingUSD       = "COST_CEILING_USD"
	keyCostAlertUSD         = "COST_ALERT_USD"
	keyIngestTimeoutSeconds = "INGEST_TIMEOUT_SECONDS"
	keyAPITimeoutSeconds    = "API_TIMEOUT_SECONDS"
	maxIngestTimeoutSeconds = 900 // Lambda's own ceiling, the one infra's ingest_timeout is validated against
	// The api function's timeout (Terraform api_timeout). Its default is that variable's default, for local runs; the
	// most is the one infra validates against, strictly under API Gateway's ~30 s; under the least, the CV read
	// (httpapi.CVTimeouts) has too little time to answer.
	defaultAPITimeoutSeconds = 29
	minAPITimeoutSeconds     = 10
	maxAPITimeoutSeconds     = 29
	// The public countries figures (v1-64): how long the API keeps the built document in memory, and the max-age it
	// tells the edge cache to keep it.
	keyCountriesMemorySeconds  = "COUNTRIES_MEMORY_SECONDS"
	keyCountriesCacheSeconds   = "COUNTRIES_CACHE_SECONDS"
	defaultCountriesMemorySecs = 300
	maxCountriesMemorySeconds  = 3600
	defaultCountriesCacheSecs  = 21600
	maxCountriesCacheSeconds   = 604800
	// The public coverage figures (v1-67): the same two settings, under their own names, with the same limits.
	keyCoverageMemorySeconds = "COVERAGE_MEMORY_SECONDS"
	keyCoverageCacheSeconds  = "COVERAGE_CACHE_SECONDS"
	keyAWSBudgetName         = "AWS_BUDGET_NAME"
	keyAWSAccountID          = "AWS_ACCOUNT_ID"
	defaultIDTokenTTLMinutes = 60
	minIDTokenTTLMinutes     = 5
	maxIDTokenTTLMinutes     = 1440 // Cognito allows ID tokens up to one day

	// How long a consent receipt is kept after its account is deleted or reset (v1-26): 3 years, at most 10.
	keyConsentReceiptRetentionDays     = "CONSENT_RECEIPT_RETENTION_DAYS"
	defaultConsentReceiptRetentionDays = 1095
	maxConsentReceiptRetentionDays     = 3650

	// Admin email suggestions (v0-25): results per request and requests per admin per minute.
	keyAdminSuggestLimit     = "ADMIN_SUGGEST_LIMIT"
	keyAdminSuggestPerMinute = "ADMIN_SUGGEST_PER_MINUTE"
	defaultSuggestLimit      = 10
	maxSuggestLimit          = 50
	defaultSuggestPerMinute  = 30
	maxSuggestPerMinute      = 600
	// OAuth for MCP clients (v0-23). Every key is optional; the defaults are the ones research R6 decided.
	keyOAuthAccessTTL     = "OAUTH_ACCESS_TTL"
	keyOAuthRefreshTTL    = "OAUTH_REFRESH_TTL"
	keyOAuthCodeTTL       = "OAUTH_CODE_TTL"
	keyOAuthRequestTTL    = "OAUTH_REQUEST_TTL"
	keyOAuthUnusedClient  = "OAUTH_UNUSED_CLIENT_TTL"
	keyOAuthRegistrations = "OAUTH_REGISTRATIONS_PER_HOUR"
	defaultOAuthRegsPerHr = 100
	maxOAuthRegsPerHour   = 100000
)

// DATABASE_URL_PARAMETER is a parameter store name (letters, digits and _ . / -,
// at most 1011 characters) or the full ARN of an SSM parameter, which
// GetParameter accepts in its Name field. Either is passed on unchanged.
const maxParameterNameLen = 1011

// maxTraceMonthlyCap is both the default and the ceiling of TRACE_MONTHLY_CAP: two environments at this cap stay
// inside X-Ray's free 100,000 recorded traces a month (infra/COSTS.md).
const maxTraceMonthlyCap = 40000

// defaultSettingsRef is SETTINGS_REF when it is unset.
const defaultSettingsRef = "main"

var (
	ssmParameterName = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
	ssmParameterARN  = regexp.MustCompile(
		`^arn:aws(?:-[a-z]+)*:ssm:[a-z0-9-]+:[0-9]{12}:parameter/([A-Za-z0-9_.-][A-Za-z0-9_./-]*)$`)
)

// awsBudgetName is what AWS Budgets allows in a name (no colon or backslash); awsAccountID is twelve digits. Both are
// formats, not secrets, but an error never repeats the value.
var (
	awsBudgetName = regexp.MustCompile(`^[^:\\\s][^:\\]{0,99}$`)
	awsAccountID  = regexp.MustCompile(`^[0-9]{12}$`)
)

// settingsRepo is owner/name on GitHub; settingsRefName is a branch, tag or commit name.
var (
	settingsRepo    = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	settingsRefName = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
)

// Cognito settings. The pool id carries the region ("us-east-2_AbC123"), so there is no region setting: Lambda
// reserves AWS_REGION and Terraform cannot set it. Both are formats, not secrets, but an error never repeats the
// value, because this text ends up in the URL the API fetches signing keys from.
// lambdaFunctionName is a Lambda function name (or a qualified one); a format, not a secret.
var lambdaFunctionName = regexp.MustCompile(`^[A-Za-z0-9_:.-]{1,200}$`)

// scheduleExpression is an EventBridge schedule expression, cron(...) or rate(...): letters, digits and the cron
// punctuation; a format, not a secret.
var scheduleExpression = regexp.MustCompile(`^[A-Za-z0-9 (),*?/#L-]{1,100}$`)

var (
	cognitoPoolIDPattern   = regexp.MustCompile(`^[a-z]{2}-[a-z]+-\d_[A-Za-z0-9]+$`)
	cognitoClientIDPattern = regexp.MustCompile(`^[a-z0-9]{1,128}$`)
)

// awsOnlySettings are optional under AUTH_MODE=dev and required under aws, for a program that names them in Load.
var awsOnlySettings = []string{keyCognitoPoolID, keyCognitoClientID}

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
	{"SITE_URL", true, func(v *validator, c *Config, k string) { c.SiteURL = v.url(k, notSensitive) }},
	{"API_URL", true, func(v *validator, c *Config, k string) { c.APIURL = v.url(k, notSensitive) }},
	{"MCP_URL", true, func(v *validator, c *Config, k string) { c.MCPURL = v.url(k, notSensitive) }},
	// Optional: empty means "no exchange-rate refresh" (exception 9, AGENTS.md); a value must be https.
	{"FX_SOURCE_URL", false, func(v *validator, c *Config, k string) { c.FXSourceURL = v.httpsURL(k) }},
	{"API_PORT", true, func(v *validator, c *Config, k string) { c.APIPort = v.port(k) }},
	{"MCP_PORT", true, func(v *validator, c *Config, k string) { c.MCPPort = v.port(k) }},
	{"AUTH_MODE", true, func(v *validator, c *Config, k string) { c.AuthMode = v.enum(k, validAuthModes) }},
	{
		keyCognitoPoolID,
		false,
		func(v *validator, c *Config, k string) { c.CognitoUserPoolID = v.pattern(k, cognitoPoolIDPattern) },
	},
	{
		keyCognitoClientID,
		false,
		func(v *validator, c *Config, k string) { c.CognitoAppClientID = v.pattern(k, cognitoClientIDPattern) },
	},
	// The admin second factor's secret-sealing key (admin-totp, 1.4.0): exactly one of the two when the program names
	// AdminTOTPKeySource. A key that is set is always checked.
	{
		keyAdminTOTPKey,
		false,
		func(v *validator, c *Config, k string) { c.AdminTOTPKey = v.adminTOTPKey(k) },
	},
	{
		keyAdminTOTPKeyParam,
		false,
		func(v *validator, c *Config, k string) { c.AdminTOTPKeyParameter = v.parameterName(k) },
	},
	// Optional: empty means "unavailable", never invalid.
	{
		keyAIProviderKey,
		false,
		func(v *validator, c *Config, k string) { c.AIProviderAPIKey = strings.TrimSpace(v.getenv(k)) },
	},
	{
		keyAIProviderKeyParam,
		false,
		func(v *validator, c *Config, k string) { c.AIProviderAPIKeyParameter = v.parameterName(k) },
	},
	{
		keyAISubjectKey,
		false,
		func(v *validator, c *Config, k string) { c.AISubjectKeySecret = strings.TrimSpace(v.getenv(k)) },
	},
	{
		keyAISubjectKeyParam,
		false,
		func(v *validator, c *Config, k string) { c.AISubjectKeySecretParameter = v.parameterName(k) },
	},
	{
		keyAICallTimeout,
		false,
		func(v *validator, c *Config, k string) {
			c.AICallTimeout = time.Duration(
				v.intRangeDefault(k, 1, maxAITimeoutSeconds, defaultAICallTimeout),
			) * time.Second
		},
	},
	{
		keyAIRankTimeout,
		false,
		func(v *validator, c *Config, k string) {
			c.AIRankTimeout = time.Duration(
				v.intRangeDefault(k, 1, maxAITimeoutSeconds, defaultAIRankTimeout),
			) * time.Second
		},
	},
	{
		keyAIRunsPerMonth,
		false,
		func(v *validator, c *Config, k string) {
			c.AIRunsPerMonth = v.intRangeDefault(k, 1, maxAIRunsPerMonth, defaultAIRunsPerMonth)
		},
	},
	{
		keyTailoringsPerMonth,
		false,
		func(v *validator, c *Config, k string) {
			c.TailoringsPerMonth = v.intRangeDefault(k, 1, maxTailoringsPerMonth, defaultTailorings)
		},
	},
	{
		keyAIRankFunction,
		false,
		func(v *validator, c *Config, k string) { c.AIRankFunctionName = v.pattern(k, lambdaFunctionName) },
	},
	// The daily site-summary job's schedule expression, so the Usage page can say when it runs (v1-47). Terraform sets
	// it from the variable that schedules that job; empty means unknown and the page shows no time.
	{
		keySiteSummary,
		false,
		func(v *validator, c *Config, k string) {
			// Cosmetic: a value that is no schedule expression gives no time on the page and a warning, and never stops
			// the API from starting.
			raw := v.value(k)
			if scheduleExpression.MatchString(raw) {
				c.SiteSummarySchedule = raw
			} else if raw != "" {
				slog.Warn(k + " is not a schedule expression: the Usage page shows no summary time")
			}
		},
	},
	// The ingest Lambda the API invokes for an admin's one-source re-run (AGENTS.md exception 7); empty runs the re-run
	// in the API process (local).
	{
		keyIngestFunction,
		false,
		func(v *validator, c *Config, k string) { c.IngestFunctionName = v.pattern(k, lambdaFunctionName) },
	},
	{
		"AI_MONTHLY_BUDGET_USD",
		true,
		func(v *validator, c *Config, k string) { c.AIMonthlyBudgetUSD = v.nonNegativeFloat(k) },
	},
	// AWS spend (v0-21): the ceiling and alert amounts the overview shows beside this month's AWS total, and the one
	// budget it is read from (AGENTS.md exception 4). The budget pair is optional, but both or neither.
	{keyCostCeilingUSD, false, func(v *validator, c *Config, k string) { c.CostCeilingUSD = v.positiveFloat(k) }},
	// The ingest function's own time limit, so the overview can call a row that began longer ago and never finished
	// "interrupted" (v0-40). Terraform sets it from the variable that sets that function's timeout.
	{keyIngestTimeoutSeconds, false, func(v *validator, c *Config, k string) {
		c.IngestTimeout = time.Duration(v.intRangeDefault(k, 1, maxIngestTimeoutSeconds, 0)) * time.Second
	}},
	// The api function's own timeout, which the CV route's write deadline and the CV read's budget derive from (v1-06).
	{keyAPITimeoutSeconds, false, func(v *validator, c *Config, k string) {
		c.APITimeout = time.Duration(
			v.intRangeDefault(k, minAPITimeoutSeconds, maxAPITimeoutSeconds, defaultAPITimeoutSeconds),
		) * time.Second
	}},
	{keyCountriesMemorySeconds, false, func(v *validator, c *Config, k string) {
		c.CountriesMemory = time.Duration(
			v.intRangeDefault(k, 1, maxCountriesMemorySeconds, defaultCountriesMemorySecs),
		) * time.Second
	}},
	{keyCountriesCacheSeconds, false, func(v *validator, c *Config, k string) {
		c.CountriesCacheSeconds = v.intRangeDefault(k, 1, maxCountriesCacheSeconds, defaultCountriesCacheSecs)
	}},
	{keyCoverageMemorySeconds, false, func(v *validator, c *Config, k string) {
		c.CoverageMemory = time.Duration(
			v.intRangeDefault(k, 1, maxCountriesMemorySeconds, defaultCountriesMemorySecs),
		) * time.Second
	}},
	{keyCoverageCacheSeconds, false, func(v *validator, c *Config, k string) {
		c.CoverageCacheSeconds = v.intRangeDefault(k, 1, maxCountriesCacheSeconds, defaultCountriesCacheSecs)
	}},
	{keyCostAlertUSD, false, func(v *validator, c *Config, k string) { c.CostAlertUSD = v.positiveFloat(k) }},
	{
		keyAWSBudgetName,
		false,
		func(v *validator, c *Config, k string) { c.AWSBudgetName = v.pattern(k, awsBudgetName) },
	},
	{keyAWSAccountID, false, func(v *validator, c *Config, k string) { c.AWSAccountID = v.pattern(k, awsAccountID) }},
	// The settings repository (v0-09). None is required: collection reads the active set from the database; these
	// only tell the admin refresh where to fetch a new one. Their values are never printed or put in an error.
	{"SETTINGS_REPO", false, func(v *validator, c *Config, k string) { c.SettingsRepo = v.pattern(k, settingsRepo) }},
	{"SETTINGS_REF", false, func(v *validator, c *Config, k string) { c.SettingsRef = v.settingsRef(k) }},
	{
		"SETTINGS_TOKEN_PARAM",
		false,
		func(v *validator, c *Config, k string) { c.SettingsTokenParam = v.parameterName(k) },
	},
	// Local use only. The parameter wins: with both set, the token is dropped (it must come after the parameter).
	{"SETTINGS_TOKEN", false, func(v *validator, c *Config, k string) {
		c.SettingsToken = strings.TrimSpace(v.getenv(k))
		if c.SettingsTokenParam != "" {
			c.SettingsToken = ""
		}
	}},
	{"BLOBSTORE_DIR", true, func(v *validator, c *Config, k string) { c.BlobstoreDir = v.value(k) }},
	{"LOG_LEVEL", true, func(v *validator, c *Config, k string) { c.LogLevel = v.enum(k, validLogLevels) }},
	// Tracing (v1-34): off unless "true"; the exporter also needs the Lambda's X-Ray daemon address.
	{"TRACING_ENABLED", false, func(v *validator, c *Config, k string) {
		c.TracingEnabled = v.enum(k, []string{"true", "false"}) == "true"
	}},
	// The hard monthly cap on trace roots (v1-65): 0 means none; above maxTraceMonthlyCap is a configuration error.
	{"TRACE_MONTHLY_CAP", false, func(v *validator, c *Config, k string) {
		c.TraceMonthlyCap = v.intRangeDefault(k, 0, maxTraceMonthlyCap, maxTraceMonthlyCap)
	}},
	// Profile limits (ARCHITECTURE §5). Not required by default: only the API names them.
	{
		keyProfileCVCooldownDays,
		false,
		func(v *validator, c *Config, k string) { c.ProfileCVCooldownDays = v.intRange(k, 1, maxCooldownDays) },
	},
	{
		keyProfileCorrectionWindowHours,
		false,
		func(v *validator, c *Config, k string) {
			c.ProfileCorrectionWindowHours = v.intRange(k, 0, maxWindowHours)
		},
	},
	// How long a sign-in (ID) token stays valid; a deleted account's subject is remembered this long (v0-19).
	{
		keyIDTokenTTLMinutes,
		false,
		func(v *validator, c *Config, k string) {
			c.IDTokenTTLMinutes = v.intRangeDefault(
				k,
				minIDTokenTTLMinutes,
				maxIDTokenTTLMinutes,
				defaultIDTokenTTLMinutes,
			)
		},
	},
	// How long a consent receipt is kept; the ingest run purges the older ones (v1-26).
	{
		keyConsentReceiptRetentionDays,
		false,
		func(v *validator, c *Config, k string) {
			c.ConsentReceiptRetentionDays = v.intRangeDefault(
				k,
				1,
				maxConsentReceiptRetentionDays,
				defaultConsentReceiptRetentionDays,
			)
		},
	},
	// Admin email suggestions (v0-25): how many results one request returns, and how many requests an admin may make a
	// minute.
	{
		keyAdminSuggestLimit,
		false,
		func(v *validator, c *Config, k string) {
			c.AdminSuggestLimit = v.intRangeDefault(k, 1, maxSuggestLimit, defaultSuggestLimit)
		},
	},
	{
		keyAdminSuggestPerMinute,
		false,
		func(v *validator, c *Config, k string) {
			c.AdminSuggestPerMinute = v.intRangeDefault(k, 1, maxSuggestPerMinute, defaultSuggestPerMinute)
		},
	},
	oauthDuration(keyOAuthAccessTTL, time.Hour, func(c *Config, d time.Duration) { c.OAuthAccessTTL = d }),
	oauthDuration(keyOAuthRefreshTTL, 720*time.Hour, func(c *Config, d time.Duration) { c.OAuthRefreshTTL = d }),
	oauthDuration(keyOAuthCodeTTL, time.Minute, func(c *Config, d time.Duration) { c.OAuthCodeTTL = d }),
	oauthDuration(keyOAuthRequestTTL, 10*time.Minute, func(c *Config, d time.Duration) { c.OAuthRequestTTL = d }),
	oauthDuration(keyOAuthUnusedClient, 24*time.Hour, func(c *Config, d time.Duration) { c.OAuthUnusedClientTTL = d }),
	{
		keyOAuthRegistrations,
		false,
		func(v *validator, c *Config, k string) {
			c.OAuthRegistrationsPerHour = v.intRangeDefault(k, 1, maxOAuthRegsPerHour, defaultOAuthRegsPerHr)
		},
	},
	// Added-job limits per user (F18); admins have none (internal/limits).
	{
		keyAddedJobsDailyLimit,
		false,
		func(v *validator, c *Config, k string) {
			c.AddedJobsDailyLimit = v.intRangeDefault(k, 1, maxAddedJobsDaily, defaultAddedJobsDailyLimit)
		},
	},
	{
		keyAddedJobsTotalLimit,
		false,
		func(v *validator, c *Config, k string) {
			c.AddedJobsTotalLimit = v.intRangeDefault(k, 1, maxAddedJobsTotal, defaultAddedJobsTotalLimit)
		},
	},
	// Rate limits (v1-38); admins have none (internal/limits).
	{
		keyAPICallsPerMinute,
		false,
		func(v *validator, c *Config, k string) {
			c.APICallsPerMinute = v.intRangeDefault(k, 1, maxRateLimit, defaultAPICallsPerMinute)
		},
	},
	{
		keyMCPCallsPerHour,
		false,
		func(v *validator, c *Config, k string) {
			c.MCPCallsPerHour = v.intRangeDefault(k, 1, maxRateLimit, defaultMCPCallsPerHour)
		},
	},
	{
		keyMCPJobsPerDay,
		false,
		func(v *validator, c *Config, k string) {
			c.MCPJobsPerDay = v.intRangeDefault(k, 1, maxRateLimit, defaultMCPJobsPerDay)
		},
	},
	{ // after the two per-token limits: unset, a user's cap is the per-token value
		keyMCPCallsPerHourPerUser,
		false,
		func(v *validator, c *Config, k string) {
			c.MCPCallsPerHourPerUser = v.intRangeDefault(k, 1, maxRateLimit, c.MCPCallsPerHour)
		},
	},
	{
		keyMCPJobsPerDayPerUser,
		false,
		func(v *validator, c *Config, k string) {
			c.MCPJobsPerDayPerUser = v.intRangeDefault(k, 1, maxRateLimit, c.MCPJobsPerDay)
		},
	},
}

// Config holds every setting the application reads from the environment.
// A setting a program did not require may be empty: AIProviderAPIKey (empty
// means the AI features, F12 and F22, are unavailable rather than broken),
// TestDatabaseURL (a developer and CI concern) and DatabaseURLParameter.
type Config struct {
	DatabaseURL          string
	DatabaseURLParameter string
	TestDatabaseURL      string
	SiteURL              string
	APIURL               string
	MCPURL               string
	FXSourceURL          string // the one ECB daily reference file; empty = no refresh
	APIPort              int
	MCPPort              int
	AuthMode             string
	CognitoUserPoolID    string
	CognitoAppClientID   string
	AIProviderAPIKey     string
	AIMonthlyBudgetUSD   float64
	BlobstoreDir         string
	LogLevel             string
	TracingEnabled       bool
	TraceMonthlyCap      int // roots a month for this environment; at most maxTraceMonthlyCap

	// ProfileCVCooldownDays is how long a CV-part change blocks the next one; ProfileCorrectionWindowHours is the
	// time after a change in which it can still be corrected. Zero when the program did not require them.
	ProfileCVCooldownDays        int
	ProfileCorrectionWindowHours int
	// IDTokenTTLMinutes is the sign-in token lifetime (ID_TOKEN_TTL_MINUTES, default 60). Never zero after Load
	// unless the value was invalid.
	IDTokenTTLMinutes int
	// ConsentReceiptRetentionDays is how long a consent receipt is kept (CONSENT_RECEIPT_RETENTION_DAYS, default 1095).
	ConsentReceiptRetentionDays int
	// AdminSuggestLimit is the most emails one suggestion request returns (ADMIN_SUGGEST_LIMIT, default 10);
	// AdminSuggestPerMinute is the most requests an admin may make a minute (ADMIN_SUGGEST_PER_MINUTE, default 30).
	AdminSuggestLimit, AdminSuggestPerMinute int
	// OAuth lifetimes and the registration cap (OAUTH_*): access token, refresh token (idle), authorization code,
	// consent request, unused client, and registrations an hour. Never zero after Load unless a value was invalid.
	OAuthAccessTTL, OAuthRefreshTTL, OAuthCodeTTL, OAuthRequestTTL, OAuthUnusedClientTTL time.Duration
	OAuthRegistrationsPerHour                                                            int
	// AddedJobsDailyLimit and AddedJobsTotalLimit cap how many jobs one user adds (ADDED_JOBS_DAILY_LIMIT, default
	// 10; ADDED_JOBS_TOTAL_LIMIT, default 200). Admins are exempt through internal/limits.
	AddedJobsDailyLimit, AddedJobsTotalLimit int
	// APICallsPerMinute is how many website API calls one signed-in user may make in a clock minute
	// (API_CALLS_PER_MINUTE, default 120). MCPCallsPerHour is how many tool calls one MCP token may make in a clock
	// hour (MCP_CALLS_PER_HOUR, default 60). MCPJobsPerDay is how many jobs one MCP token's answers may return in a
	// UTC day (MCP_JOBS_PER_DAY, default 500). All UTC, all at least 1; admins are exempt through internal/limits.
	APICallsPerMinute, MCPCallsPerHour, MCPJobsPerDay int
	// MCPCallsPerHourPerUser and MCPJobsPerDayPerUser are the same two limits for one user, summed over all of that
	// user's tokens and OAuth connections (MCP_CALLS_PER_HOUR_PER_USER, MCP_JOBS_PER_DAY_PER_USER); each defaults to
	// its per-token value. A call must pass both its token's limit and its user's.
	MCPCallsPerHourPerUser, MCPJobsPerDayPerUser int
	// CostCeilingUSD and CostAlertUSD are the AWS spend limits (COST_CEILING_USD, COST_ALERT_USD); zero when the
	// program did not require them. AWSBudgetName and AWSAccountID name the one budget this month's spend is read
	// from; both are set or both are empty (Load enforces it).
	CostCeilingUSD, CostAlertUSD float64
	// IngestTimeout is the ingest run's own time limit (INGEST_TIMEOUT_SECONDS); zero when unset.
	IngestTimeout time.Duration
	// SiteSummarySchedule is the site-summary job's schedule expression (SITE_SUMMARY_SCHEDULE); empty when unset.
	SiteSummarySchedule string
	// IngestFunctionName is the ingest Lambda the API invokes to re-run one source (INGEST_FUNCTION_NAME); empty runs
	// the re-run in the API process (local).
	IngestFunctionName string
	// APITimeout is the api function's timeout (API_TIMEOUT_SECONDS, Terraform api_timeout); 29 s when unset.
	APITimeout time.Duration
	// CountriesMemory is how long the API keeps the public countries document it built (COUNTRIES_MEMORY_SECONDS, 300);
	// CountriesCacheSeconds is the max-age it sends with it (COUNTRIES_CACHE_SECONDS, 21600).
	CountriesMemory       time.Duration
	CountriesCacheSeconds int
	// CoverageMemory and CoverageCacheSeconds are the same two for the public coverage document
	// (COVERAGE_MEMORY_SECONDS, COVERAGE_CACHE_SECONDS; 300 and 21600).
	CoverageMemory              time.Duration
	CoverageCacheSeconds        int
	AWSBudgetName, AWSAccountID string
	// The monthly AI run (v0-42). AIProviderAPIKeyParameter and AISubjectKeySecretParameter are SSM parameter names
	// (AWS); AIProviderAPIKey and AISubjectKeySecret are the values for local runs. Exactly one of each pair, and the
	// subject-key secret is required whenever the provider key is set. AICallTimeout bounds one CV-reading call,
	// AIRankTimeout one ranking call. AIRunsPerMonth is an ordinary user's allowance (admins have none).
	// AIRankFunctionName is the airank Lambda the API invokes; empty runs the ranking in the API process (local).
	AIProviderAPIKeyParameter, AISubjectKeySecret, AISubjectKeySecretParameter string
	AICallTimeout, AIRankTimeout                                               time.Duration
	AIRunsPerMonth                                                             int
	// TailoringsPerMonth is an ordinary user's CV tailoring allowance (F22; admins have none).
	TailoringsPerMonth int
	AIRankFunctionName string
	// The admin second factor's key (admin-totp): AdminTOTPKey is the base64 text for local runs, AdminTOTPKeyParameter
	// the SSM parameter that holds it in AWS. Exactly one when the program named AdminTOTPKeySource. Never printed.
	AdminTOTPKey, AdminTOTPKeyParameter string
	// The settings repository the admin refresh reads (v0-09). SettingsRef defaults to main.
	SettingsRepo       string
	SettingsRef        string
	SettingsTokenParam string
	SettingsToken      string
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
	getenv  func(string) string
	need    map[string]bool
	awsOnly []string // aws-only settings the program named
	errs    []string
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
	v := &validator{getenv: getenv, need: need, awsOnly: namedAWSOnly(required)}
	cfg := &Config{}
	for _, s := range settings {
		s.read(v, cfg, s.key)
	}
	if sourceNeeded {
		v.checkDatabaseSource()
	}
	v.checkAuthMode(cfg.AuthMode)
	v.checkBudgetPair()
	v.checkAISecrets()

	if slices.Contains(required, AdminTOTPKeySource) {
		v.checkAdminTOTPKey()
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
		case n == AdminTOTPKeySource:
			// Handled by load: it is a rule over two settings, not a setting.
		case slices.Contains(awsOnlySettings, n):
			// Naming it says the program reads it; checkAuthMode decides whether it must be set.
		case known[n]:
			need[n] = true
		default:
			return nil, false, fmt.Errorf("config: unknown setting %q passed to Load", n)
		}
	}
	return need, sourceNeeded, nil
}

// namedAWSOnly returns the aws-only settings the program named.
func namedAWSOnly(names []string) []string {
	var named []string
	for _, k := range awsOnlySettings {
		if slices.Contains(names, k) {
			named = append(named, k)
		}
	}
	return named
}

// checkAuthMode holds the rules that join AUTH_MODE to other settings. Under aws, each aws-only setting the
// program named must be set. Dev login accepts fixed bearer words, so it must never run on Lambda. No error
// here repeats a value.
func (v *validator) checkAuthMode(mode string) {
	switch mode {
	case AuthModeDev:
		if strings.TrimSpace(v.getenv(lambdaEnvKey)) != "" {
			v.errs = append(v.errs, "AUTH_MODE=dev is not allowed on AWS")
		}
	case AuthModeAWS:
		for _, k := range v.awsOnly {
			if strings.TrimSpace(v.getenv(k)) == "" {
				v.errs = append(v.errs, k+" is required when AUTH_MODE=aws but not set")
			}
		}
	}
}

// checkBudgetPair makes the AWS budget pair all or nothing: a name without an account (or the reverse) can never
// work, so it is a startup error rather than a silent "unavailable". No error repeats a value.
func (v *validator) checkBudgetPair() {
	nameSet := strings.TrimSpace(v.getenv(keyAWSBudgetName)) != ""
	accountSet := strings.TrimSpace(v.getenv(keyAWSAccountID)) != ""
	if nameSet != accountSet {
		v.errs = append(v.errs, keyAWSBudgetName+" and "+keyAWSAccountID+" must be set together")
	}
}

// checkAISecrets makes each AI secret come from exactly one place (the value or its parameter name, like the database
// address), and requires the subject-key secret whenever the provider key is configured: without it the monthly
// allowance could not be counted per person. No error repeats a value.
func (v *validator) checkAISecrets() {
	set := func(k string) bool { return strings.TrimSpace(v.getenv(k)) != "" }

	pairs := [][2]string{{keyAIProviderKey, keyAIProviderKeyParam}, {keyAISubjectKey, keyAISubjectKeyParam}}
	for _, pair := range pairs {
		if set(pair[0]) && set(pair[1]) {
			v.errs = append(v.errs, pair[0]+" and "+pair[1]+" are both set; set at most one")
		}
	}

	if (set(keyAIProviderKey) || set(keyAIProviderKeyParam)) && !set(keyAISubjectKey) && !set(keyAISubjectKeyParam) {
		v.errs = append(
			v.errs,
			keyAISubjectKey+" or "+keyAISubjectKeyParam+" is required when the AI provider key is set",
		)
	}
}

// checkAdminTOTPKey makes the second-factor key come from exactly one place. No error repeats a value.
func (v *validator) checkAdminTOTPKey() {
	hasKey := strings.TrimSpace(v.getenv(keyAdminTOTPKey)) != ""
	hasParam := strings.TrimSpace(v.getenv(keyAdminTOTPKeyParam)) != ""

	switch {
	case hasKey && hasParam:
		v.errs = append(v.errs, keyAdminTOTPKey+" and "+keyAdminTOTPKeyParam+" are both set; set exactly one")
	case !hasKey && !hasParam:
		v.errs = append(v.errs, keyAdminTOTPKey+" or "+keyAdminTOTPKeyParam+
			" is required (admin sign-in needs a second-factor key; make one with: openssl rand -base64 32)")
	}
}

// ParseAdminTOTPKey decodes the second-factor key (base64 of exactly 32 bytes), from the environment or from the
// parameter store. The error never contains the value.
func ParseAdminTOTPKey(raw string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil || len(key) != adminTOTPKeyBytes {
		return nil, errors.New("the admin second-factor key must be the base64 of 32 bytes (openssl rand -base64 32)")
	}

	return key, nil
}

// adminTOTPKey returns the local key text if it parses; a bad one is an error that names the key only.
func (v *validator) adminTOTPKey(key string) string {
	raw := strings.TrimSpace(v.getenv(key))
	if raw == "" {
		return ""
	}

	if _, err := ParseAdminTOTPKey(raw); err != nil {
		v.errs = append(v.errs, key+" must be the base64 of 32 bytes (openssl rand -base64 32)")

		return ""
	}

	return raw
}

// CognitoRegion is the AWS region of the user pool: the part of the pool id before "_". Empty when no pool id is set.
func (c *Config) CognitoRegion() string {
	region, _, _ := strings.Cut(c.CognitoUserPoolID, "_")
	return region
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

// ResolveDatabaseURL fetches the database address with read when
// DATABASE_URL_PARAMETER names one, and stores it (SetDatabaseURL). Errors
// name the parameter, never the address. Shared by cmd/api, cmd/mcp and
// cmd/ingest.
func (c *Config) ResolveDatabaseURL(ctx context.Context, read func(context.Context, string) (string, error)) error {
	if c.DatabaseURLParameter == "" {
		return nil
	}
	value, err := read(ctx, c.DatabaseURLParameter)
	if err == nil {
		err = c.SetDatabaseURL(value)
	}
	if err != nil {
		return fmt.Errorf("database address: parameter %s: %w", c.DatabaseURLParameter, err)
	}
	return nil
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
		"Config{DatabaseURL:%s DatabaseURLParameter:%s TestDatabaseURL:%s "+
			"SiteURL:%s APIURL:%s MCPURL:%s APIPort:%d MCPPort:%d AuthMode:%s "+
			"CognitoUserPoolID:%s CognitoAppClientID:%s "+
			"AIProviderAPIKey:%s AIProviderAPIKeyParameter:%s AISubjectKeySecret:%s AIMonthlyBudgetUSD:%g "+
			"AdminTOTPKey:%s AdminTOTPKeyParameter:%s "+
			"BlobstoreDir:%s LogLevel:%s "+
			"SettingsRepo:%s SettingsRef:%s SettingsTokenParameter:%s SettingsToken:%s}",
		redactSecret(c.DatabaseURL), redactSecret(c.DatabaseURLParameter), redactSecret(c.TestDatabaseURL),
		c.SiteURL, c.APIURL, c.MCPURL, c.APIPort, c.MCPPort, c.AuthMode,
		c.CognitoUserPoolID, c.CognitoAppClientID,
		redactSecret(c.AIProviderAPIKey), redactSecret(c.AIProviderAPIKeyParameter), redactSecret(c.AISubjectKeySecret),
		c.AIMonthlyBudgetUSD, redactSecret(c.AdminTOTPKey), redactSecret(c.AdminTOTPKeyParameter),
		c.BlobstoreDir, c.LogLevel,
		c.SettingsRepo, c.SettingsRef, redactSecret(c.SettingsTokenParam), redactSecret(c.SettingsToken),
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

// pattern returns the value if it matches re. A mismatch names the key only, never the value.
func (v *validator) pattern(key string, re *regexp.Regexp) string {
	raw := v.value(key)
	if raw == "" {
		return ""
	}
	if !re.MatchString(raw) {
		v.errs = append(v.errs, key+" has an invalid format")
		return ""
	}
	return raw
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

// intRange returns the integer value of key, which must lie in [lo, hi].
func (v *validator) intRange(key string, lo, hi int) int {
	raw := v.value(key)
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < lo || n > hi {
		v.errs = append(v.errs, fmt.Sprintf("%s must be a whole number between %d and %d, got %q", key, lo, hi, raw))
		return 0
	}
	return n
}

// intRangeDefault is intRange, but an unset key gives def.
func (v *validator) intRangeDefault(key string, lo, hi, def int) int {
	if strings.TrimSpace(v.getenv(key)) == "" {
		return def
	}
	return v.intRange(key, lo, hi)
}

// oauthDuration is an optional Go duration setting (such as 90m or 720h) that must be positive.
func oauthDuration(key string, def time.Duration, set func(*Config, time.Duration)) setting {
	return setting{key, false, func(v *validator, c *Config, k string) { set(c, v.durationDefault(k, def)) }}
}

// durationDefault reads a positive Go duration (90m, 720h), or def when the key is unset.
func (v *validator) durationDefault(key string, def time.Duration) time.Duration {
	raw := strings.TrimSpace(v.getenv(key))
	if raw == "" {
		return def
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		v.errs = append(v.errs, fmt.Sprintf("%s must be a positive duration such as 90m or 720h, got %q", key, raw))
		return def
	}
	return d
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

func (v *validator) positiveFloat(key string) float64 {
	raw := v.value(key)
	if raw == "" {
		return 0
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || f <= 0 || math.IsNaN(f) || math.IsInf(f, 0) {
		v.errs = append(v.errs, key+" must be a positive number")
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

// settingsRef is SETTINGS_REF, "main" when unset.
func (v *validator) settingsRef(key string) string {
	if ref := v.pattern(key, settingsRefName); ref != "" {
		return ref
	}
	return defaultSettingsRef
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

// httpsURL is url for an address that must use https. Checking the text makes no request.
func (v *validator) httpsURL(key string) string {
	raw := v.url(key, notSensitive)
	if raw == "" {
		return ""
	}

	if u, err := url.Parse(raw); err != nil || u.Scheme != "https" {
		v.errs = append(v.errs, key+" must be an https URL")

		return ""
	}

	return raw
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
