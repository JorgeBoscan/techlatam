package config

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

// fakeParameterARN uses the fake account 000000000000.
const fakeParameterARN = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"

// sharedFixture is the one pair every parity case below derives from
// (T012: "build both from the same fixture so they cannot drift apart").
const sharedFixtureExample = "FOO=placeholder\nBAR=placeholder\n"
const sharedFixtureEnvMatching = "FOO=real\nBAR=real\n"
const sharedFixtureEnvMissingBar = "FOO=real\n"                   // .env is missing BAR
const sharedFixtureEnvExtraBaz = "FOO=real\nBAR=real\nBAZ=real\n" // .env has an extra key, BAZ

// adminKey is a fake 32-byte key: 32 zero bytes in base64.
const adminKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

// fakeAdminTOTPKey is the one value the guard below lets through: the local-only admin second-factor key in
// .env.example (the base64 of 32 letters "a"), so a fresh checkout runs the API (v1-40). A real key still fails it.
const fakeAdminTOTPKey = "YWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWE="

const (
	fakePoolID   = "us-east-2_AbC123"
	fakeClientID = "exampleclientid"
)

var (
	apiSettings    = []string{"LOG_LEVEL", "API_PORT", DatabaseSource}
	ingestSettings = []string{"DATABASE_URL", "LOG_LEVEL"}
	mcpSettings    = []string{"MCP_PORT", "MCP_URL", "AUTH_MODE"}
	// authSettings is what the API names: AUTH_MODE plus the aws-only Cognito pair.
	authSettings = []string{"AUTH_MODE", "COGNITO_USER_POOL_ID", "COGNITO_APP_CLIENT_ID"}
)

// validEnv returns a complete, valid environment map that load() accepts.
// Every other test in this file starts from a copy of it and mutates one
// key, so a test failure is always traceable to the one thing it changed.
func validEnv() map[string]string {
	return map[string]string{ //nolint:gosec // fake fixture credentials for a test, never real (C-010)
		"DATABASE_URL":          "postgres://techlatam:techlatam@localhost:5432/techlatam",
		"TEST_DATABASE_URL":     "postgres://techlatam:techlatam@localhost:5432/techlatam_test",
		"SITE_URL":              "http://localhost:3000",
		"API_URL":               "http://localhost:8080",
		"MCP_URL":               "http://localhost:8080/mcp",
		"API_PORT":              "8080",
		"MCP_PORT":              "8080",
		"AUTH_MODE":             "dev",
		"AI_PROVIDER_API_KEY":   "",
		"AI_MONTHLY_BUDGET_USD": "3",
		"BLOBSTORE_DIR":         "./.local/blobstore",
		"LOG_LEVEL":             "info",
	}
}

func getenvFrom(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

func alwaysExists() bool { return true }
func neverExists() bool  { return false }

func TestLoad_ValidEnvironment(t *testing.T) {
	cfg, err := load(getenvFrom(validEnv()), alwaysExists)
	if err != nil {
		t.Fatalf("load() returned an error for a valid environment: %v", err)
	}
	if cfg.APIPort != 8080 {
		t.Errorf("APIPort = %d, want 8080", cfg.APIPort)
	}
	if cfg.AIMonthlyBudgetUSD != 3 {
		t.Errorf("AIMonthlyBudgetUSD = %g, want 3", cfg.AIMonthlyBudgetUSD)
	}
	if cfg.AIProviderAPIKey != "" {
		t.Errorf("AIProviderAPIKey = %q, want empty (optional)", cfg.AIProviderAPIKey)
	}
}

func TestLoad_ReportsEveryMissingKeyAtOnce(t *testing.T) {
	// An env missing several keys must name all of them in one error, not
	// just the first — a contributor fixing five keys one at a time is
	// five restarts.
	m := validEnv()
	delete(m, "MCP_PORT")
	delete(m, "BLOBSTORE_DIR")
	delete(m, "AUTH_MODE")

	_, err := load(getenvFrom(m), alwaysExists)
	if err == nil {
		t.Fatal("load() = nil error, want one naming the missing keys")
	}
	for _, key := range []string{"MCP_PORT", "BLOBSTORE_DIR", "AUTH_MODE"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error does not name missing key %s: %v", key, err)
		}
	}
}

func TestLoad_InvalidValues(t *testing.T) {
	cases := []struct {
		name    string
		key     string
		value   string
		wantErr string
	}{
		{"bad port", "MCP_PORT", "not-a-port", "MCP_PORT"},
		{"port out of range", "API_PORT", "99999", "API_PORT"},
		{"bad auth mode", "AUTH_MODE", "google", "AUTH_MODE"},
		{"bad log level", "LOG_LEVEL", "verbose", "LOG_LEVEL"},
		{"bad budget", "AI_MONTHLY_BUDGET_USD", "minus-one", "AI_MONTHLY_BUDGET_USD"},
		{"negative budget", "AI_MONTHLY_BUDGET_USD", "-1", "AI_MONTHLY_BUDGET_USD"},
		{"bad url", "SITE_URL", "not a url", "SITE_URL"},
		{"url without scheme", "API_URL", "localhost:8080", "API_URL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validEnv()
			m[tc.key] = tc.value
			_, err := load(getenvFrom(m), alwaysExists)
			if err == nil {
				t.Fatalf("load() = nil error for %s=%q, want an error naming %s", tc.key, tc.value, tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error %v does not name %s", err, tc.wantErr)
			}
		})
	}
}

// TestLoad_InvalidDSNNeverLeaksCredential is the leak-path test review
// cycle 1 found missing: TestLoad_InvalidValues only exercised keys that can
// never carry a credential. A malformed DATABASE_URL or TEST_DATABASE_URL
// must still name the key, but it must never echo the sentinel password
// (C-010; T008 names "the credential portion of a DSN" explicitly).
func TestLoad_InvalidDSNNeverLeaksCredential(t *testing.T) {
	const sentinelPassword = "SuperSecretSentinelPassw0rd" // fake sentinel, never a real credential (C-010)

	cases := []struct {
		name      string
		key       string
		value     string
		ambiguous bool
	}{
		// Missing scheme: url.Parse succeeds with an empty Host, so this is
		// the exact shape review cycle 1 reproduced against DATABASE_URL.
		{
			"database url without scheme",
			"DATABASE_URL",
			"techlatam:" + sentinelPassword + "@localhost:5432/techlatam",
			false,
		},
		{
			"test database url without scheme", "TEST_DATABASE_URL",
			"techlatam:" + sentinelPassword + "@localhost:5432/techlatam_test", false,
		},
		// Two "@" before the host: the URL parser and the driver would read different hosts.
		{
			"database url with a raw at sign in the password", "DATABASE_URL",
			"postgres://techlatam:" + sentinelPassword + "@Tail99@localhost:5432/techlatam", true,
		},
		{
			"test database url with a raw at sign in the password", "TEST_DATABASE_URL",
			"postgres://techlatam:" + sentinelPassword + "@Tail99@localhost:5432/techlatam_test", true,
		},
		// A space in the password makes url.Parse itself fail.
		{
			"database url with space in password",
			"DATABASE_URL",
			"postgres://techlatam:" + sentinelPassword + " x@localhost:5432/techlatam", false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validEnv()
			m[tc.key] = tc.value
			_, err := load(getenvFrom(m), alwaysExists)
			if err == nil {
				t.Fatalf("load() = nil error for %s=%q, want an error naming %s", tc.key, tc.value, tc.key)
			}
			if !strings.Contains(err.Error(), tc.key) {
				t.Errorf("error %v does not name %s", err, tc.key)
			}
			if tc.ambiguous && !strings.Contains(err.Error(), tc.key+": the database address is ambiguous") {
				t.Errorf("error %v does not call %s ambiguous", err, tc.key)
			}
			assertNoSecret(t, err, sentinelPassword)
		})
	}
}

// assertNoSecret fails when the text of err, or of any error it wraps,
// holds secret whole or any 6-character run of it.
func assertNoSecret(t *testing.T, err error, secret string) {
	t.Helper()
	const run = 6
	for ; err != nil; err = errors.Unwrap(err) {
		msg := err.Error()
		for i := 0; i+run <= len(secret); i++ {
			if strings.Contains(msg, secret[i:i+run]) {
				t.Errorf("error text holds part of the invented value: %v", err)
				return
			}
		}
	}
}

// TestLoad_ValidDSNPositiveControl pairs with the leak test above: a
// validator that silently swallowed every DSN (empty error message) would
// also pass a "no sentinel in the error" assertion, so this proves a valid
// DSN still produces no error at all.
func TestLoad_ValidDSNPositiveControl(t *testing.T) {
	_, err := load(getenvFrom(validEnv()), alwaysExists)
	if err != nil {
		t.Fatalf("load() = %v, want nil for a valid DATABASE_URL/TEST_DATABASE_URL", err)
	}
	// A percent-encoded at sign in the password is not ambiguous.
	m := validEnv()
	m["DATABASE_URL"] = "postgres://techlatam:pass%40word@localhost:5432/techlatam"
	m["TEST_DATABASE_URL"] = "postgres://techlatam:pass%40word@localhost:5432/techlatam_test"
	if _, err := load(getenvFrom(m), alwaysExists); err != nil {
		t.Fatalf("load() = %v, want nil for an address with %%40", err)
	}
}

// TestLoad_TestDatabaseURLIsOptional: the test database is a developer and
// CI concern (AGENTS.md "Worktrees"), not something a production process
// needs to start, so an otherwise-complete environment without
// TEST_DATABASE_URL must still load.
func TestLoad_TestDatabaseURLIsOptional(t *testing.T) {
	m := validEnv()
	delete(m, "TEST_DATABASE_URL")

	cfg, err := load(getenvFrom(m), alwaysExists)
	if err != nil {
		t.Fatalf("load() = %v, want nil: TEST_DATABASE_URL must be optional", err)
	}
	if cfg.TestDatabaseURL != "" {
		t.Errorf("TestDatabaseURL = %q, want empty when unset", cfg.TestDatabaseURL)
	}
}

func TestLoad_MissingDotEnvFileIsNamedExplicitly(t *testing.T) {
	m := validEnv()
	delete(m, "BLOBSTORE_DIR")

	_, err := load(getenvFrom(m), neverExists)
	if err == nil {
		t.Fatal("load() = nil error, want one naming the missing .env file")
	}
	if !strings.Contains(err.Error(), "cp .env.example .env") {
		t.Errorf("error does not tell the contributor how to fix a missing .env: %v", err)
	}
}

func TestLoad_MissingDotEnvFileIsSilentWhenEverythingIsSet(t *testing.T) {
	// A CI runner that exports every variable through another mechanism
	// (no .env file on disk) must not be told to copy one it does not need.
	_, err := load(getenvFrom(validEnv()), neverExists)
	if err != nil {
		t.Fatalf("load() = %v, want nil: a fully-set environment must not require .env to exist", err)
	}
}

// --- T012: environment-parity, both directions, from one shared fixture ---

// parseEnvKeys extracts the KEY in every "KEY=..." line, ignoring comments
// and blank lines — the same definition scripts/dev/env-parity.sh uses.
// This mirrors that script in Go rather than shelling out to it, so this
// test is a second, independent guard on the committed .env.example file
// (see the WP's test strategy: the two are complementary, not duplicates).
func parseEnvKeys(content string) []string {
	re := regexp.MustCompile(`(?m)^([A-Za-z_][A-Za-z0-9_]*)=`)
	matches := re.FindAllStringSubmatch(content, -1)
	keys := make([]string, 0, len(matches))
	for _, m := range matches {
		keys = append(keys, m[1])
	}
	sort.Strings(keys)
	return keys
}

// parityDiff reports every key present on one side and missing on the
// other, in both directions.
func parityDiff(exampleKeys, envKeys []string) []string {
	exampleSet := toSet(exampleKeys)
	envSet := toSet(envKeys)

	var diffs []string
	for _, k := range exampleKeys {
		if !envSet[k] {
			diffs = append(diffs, "missing from .env: "+k)
		}
	}
	for _, k := range envKeys {
		if !exampleSet[k] {
			diffs = append(diffs, "missing from .env.example: "+k)
		}
	}
	return diffs
}

func toSet(keys []string) map[string]bool {
	set := make(map[string]bool, len(keys))
	for _, k := range keys {
		set[k] = true
	}
	return set
}

func TestEnvParity_MatchingKeySets(t *testing.T) {
	diffs := parityDiff(parseEnvKeys(sharedFixtureExample), parseEnvKeys(sharedFixtureEnvMatching))
	if len(diffs) != 0 {
		t.Errorf("matching key sets must report no diff, got %v", diffs)
	}
}

func TestEnvParity_KeyMissingFromEnv(t *testing.T) {
	// Direction 1: a key .env.example declares that .env does not have.
	diffs := parityDiff(parseEnvKeys(sharedFixtureExample), parseEnvKeys(sharedFixtureEnvMissingBar))
	if !containsSubstring(diffs, "BAR") {
		t.Errorf("must name BAR as missing from .env, got %v", diffs)
	}
}

func TestEnvParity_KeyMissingFromExample(t *testing.T) {
	// Direction 2 (the positive control): a key .env has that
	// .env.example does not declare. A one-directional parity check
	// passes this case silently, which is exactly the FR-003 gap this
	// test exists to catch.
	diffs := parityDiff(parseEnvKeys(sharedFixtureExample), parseEnvKeys(sharedFixtureEnvExtraBaz))
	if !containsSubstring(diffs, "BAZ") {
		t.Errorf("must name BAZ as missing from .env.example, got %v", diffs)
	}
}

func containsSubstring(haystack []string, needle string) bool {
	for _, h := range haystack {
		if strings.Contains(h, needle) {
			return true
		}
	}
	return false
}

// TestEnvExample_ParsesAndHasOnlyFakeValues is the Go-side guard on the
// actual committed file (not a fixture): it must parse, and it must not
// contain anything that looks like a real credential (C-010).
func TestEnvExample_ParsesAndHasOnlyFakeValues(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Fatalf("locate repo root: %v", err)
	}
	//nolint:gosec // repo's own committed file, not user input
	content, err := os.ReadFile(filepath.Join(root, envExampleFileName))
	if err != nil {
		t.Fatalf("read %s: %v", envExampleFileName, err)
	}

	keys := parseEnvKeys(string(content))
	if len(keys) == 0 {
		t.Fatal("parsed zero keys from .env.example; parsing is broken")
	}

	suspiciousKey := regexp.MustCompile(`(?i)(^|_)(sk-[a-zA-Z0-9]{10,}|[A-Za-z0-9+/]{32,}={0,2})`)
	for _, line := range strings.Split(string(content), "\n") {
		if !strings.Contains(line, "=") || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		value := strings.TrimSpace(strings.SplitN(line, "=", 2)[1])
		if strings.HasPrefix(line, "ADMIN_TOTP_KEY=") && value == fakeAdminTOTPKey {
			continue
		}

		if suspiciousKey.MatchString(value) {
			t.Errorf("value %q in .env.example looks like a real credential, not a fake one", value)
		}
	}
}

// repoRoot walks up from the current test file's package directory to the
// directory containing go.mod, so this test works regardless of the
// working directory `go test` is invoked from.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}
		dir = parent
	}
}

// --- per-program settings ---

// only returns validEnv() reduced to the named keys, so a test can say
// exactly which settings a program is given.
func only(keys ...string) map[string]string {
	full := validEnv()
	m := map[string]string{}
	for _, k := range keys {
		m[k] = full[k]
	}
	return m
}

func TestLoad_ProgramNeedsOnlyItsOwnSettings(t *testing.T) {
	cases := map[string]struct {
		required []string
		given    map[string]string
	}{
		"api": {apiSettings, only("LOG_LEVEL", "API_PORT", "DATABASE_URL")},
		// MCP starts with no database source at all.
		"mcp":    {mcpSettings, only(mcpSettings...)},
		"ingest": {ingestSettings, only(ingestSettings...)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := load(getenvFrom(tc.given), alwaysExists, tc.required...); err != nil {
				t.Fatalf("load() = %v, want nil with only that program's settings", err)
			}
		})
	}
}

func TestLoad_DefaultLoadNeedsNoMailSettings(t *testing.T) {
	m := validEnv()
	for _, k := range []string{"SMTP_HOST", "SMTP_PORT", "MAIL_FROM"} {
		delete(m, k)
	}
	cfg, err := load(getenvFrom(m), alwaysExists)
	if err != nil {
		t.Fatalf("load() = %v, want nil: nothing sends mail", err)
	}
	if s := cfg.String(); strings.Contains(s, "SMTP") || strings.Contains(s, "MailFrom") {
		t.Errorf("Config.String() still mentions mail: %s", s)
	}
}

func TestLoad_EachProgramSettingIsRequired(t *testing.T) {
	cases := map[string]struct {
		required []string
		given    []string
	}{
		"api":    {apiSettings, []string{"LOG_LEVEL", "API_PORT", "DATABASE_URL"}},
		"ingest": {ingestSettings, ingestSettings},
	}
	for name, tc := range cases {
		for _, drop := range tc.given {
			t.Run(name+" without "+drop, func(t *testing.T) {
				m := only(tc.given...)
				delete(m, drop)
				_, err := load(getenvFrom(m), alwaysExists, tc.required...)
				if err == nil || !strings.Contains(err.Error(), drop) {
					t.Fatalf("load() = %v, want an error naming %s", err, drop)
				}
			})
		}
	}
}

func TestLoad_ReportsEveryMissingSettingOfTheProgram(t *testing.T) {
	_, err := load(getenvFrom(map[string]string{}), alwaysExists, ingestSettings...)
	if err == nil {
		t.Fatal("load() = nil error for an empty environment")
	}
	for _, k := range ingestSettings {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("error does not name %s: %v", k, err)
		}
	}
}

func TestLoad_ChecksASettingThatIsSetButNotRequired(t *testing.T) {
	for key, bad := range map[string]string{
		"MCP_PORT":               "not-a-port",
		"SITE_URL":               "not a url",
		"AUTH_MODE":              "google",
		"TEST_DATABASE_URL":      "no-scheme-or-host",
		"DATABASE_URL_PARAMETER": "has spaces",
		"AI_MONTHLY_BUDGET_USD":  "-1",
	} {
		t.Run(key, func(t *testing.T) {
			m := only(apiSettings[:2]...)
			m["DATABASE_URL"] = validEnv()["DATABASE_URL"]
			m[key] = bad
			_, err := load(getenvFrom(m), alwaysExists, apiSettings...)
			if err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("load() = %v, want an error naming %s", err, key)
			}
		})
	}
}

func TestLoad_OptionalSettingsStayOptionalForEveryProgram(t *testing.T) {
	m := only(ingestSettings...) // no TEST_DATABASE_URL, AI_PROVIDER_API_KEY or DATABASE_URL_PARAMETER.
	if _, err := load(getenvFrom(m), alwaysExists, ingestSettings...); err != nil {
		t.Fatalf("load() = %v, want nil", err)
	}
	if _, err := load(getenvFrom(validEnv()), alwaysExists); err != nil {
		t.Fatalf("load() with no names = %v, want nil: the old form still works", err)
	}
}

func TestLoad_NoNamesRequiresWhatItAlwaysDid(t *testing.T) {
	_, err := load(getenvFrom(map[string]string{}), alwaysExists)
	if err == nil {
		t.Fatal("load() = nil error for an empty environment")
	}
	defaults := []string{"DATABASE_URL", "API_PORT", "MCP_PORT", "AUTH_MODE", "LOG_LEVEL", "BLOBSTORE_DIR"}
	for _, k := range defaults {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("error does not name %s: %v", k, err)
		}
	}
	for _, k := range []string{"TEST_DATABASE_URL", "AI_PROVIDER_API_KEY", "DATABASE_URL_PARAMETER"} {
		if strings.Contains(err.Error(), k) {
			t.Errorf("error names the optional %s: %v", k, err)
		}
	}
}

func TestLoad_UnknownNameIsAnError(t *testing.T) {
	_, err := load(getenvFrom(validEnv()), alwaysExists, "LOG_LEVEL", "NOT_A_SETTING")
	if err == nil || !strings.Contains(err.Error(), "NOT_A_SETTING") {
		t.Fatalf("load() = %v, want an error naming NOT_A_SETTING", err)
	}
}

// --- database source ---

func TestLoad_DatabaseSourceNeedsExactlyOne(t *testing.T) {
	param := "/techlatam/dev/database-url"
	cases := map[string]struct {
		url, param string
		wantErr    string
	}{
		"url only":       {url: validEnv()["DATABASE_URL"]},
		"parameter only": {param: param},
		"neither":        {wantErr: "neither"},
		"both":           {url: validEnv()["DATABASE_URL"], param: param, wantErr: "both"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			m := only("LOG_LEVEL", "API_PORT")
			m["DATABASE_URL"], m["DATABASE_URL_PARAMETER"] = tc.url, tc.param
			cfg, err := load(getenvFrom(m), alwaysExists, apiSettings...)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("load() = %v, want nil", err)
				}
				if cfg.DatabaseURL != tc.url || cfg.DatabaseURLParameter != tc.param {
					t.Errorf("one source was changed or dropped: %s", cfg)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("load() = %v, want an error containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestLoad_NamingDatabaseURLMeansThatSettingOnly(t *testing.T) {
	m := only("LOG_LEVEL")
	m["DATABASE_URL_PARAMETER"] = "/techlatam/dev/database-url"
	_, err := load(getenvFrom(m), alwaysExists, ingestSettings...)
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL is required") {
		t.Fatalf("load() = %v, want ingest to refuse a parameter-only environment", err)
	}
}

func TestLoad_ProgramWithoutDatabaseSourceStartsWithNeither(t *testing.T) {
	m := only(mcpSettings...)
	if _, err := load(getenvFrom(m), alwaysExists, mcpSettings...); err != nil {
		t.Fatalf("load() = %v, want nil for MCP with neither database setting", err)
	}
}

func TestSetDatabaseURL(t *testing.T) {
	const marker = "MARKERUSER:MARKERPASS@markerhost.invalid:5432/MARKERDB?password=MARKERQUERY"
	cfg := &Config{}
	if err := cfg.SetDatabaseURL(" postgres://" + marker + "\n"); err != nil {
		t.Fatalf("SetDatabaseURL() = %v for a valid address", err)
	}
	if err := (&Config{}).SetDatabaseURL(
		"postgres://MARKERUSER:pass%40word@markerhost.invalid:5432/MARKERDB",
	); err != nil {
		t.Fatalf("SetDatabaseURL() = %v for an address with %%40", err)
	}
	if cfg.DatabaseURL != "postgres://"+marker {
		t.Errorf("the address was not stored (trimmed)")
	}
	//nolint:gosec // fake marker credentials for a test, never real (C-010)
	for name, bad := range map[string]string{
		"empty":          "",
		"blank":          " \n",
		"no scheme":      marker,
		"no host":        "postgres:///MARKERDB?password=MARKERQUERY",
		"unparseable":    "postgres://MARKERUSER:MARKERPASS@mark erhost.invalid:xx/MARKERDB?password=MARKERQUERY",
		"space in query": "postgres://MARKERUSER:MARKERPASS x@",
		"two at signs":   "postgres://MARKERUSER:MARKERPASS@MARKERQUERY@markerhost.invalid:5432/MARKERDB",
	} {
		t.Run(name, func(t *testing.T) {
			c := &Config{}
			err := c.SetDatabaseURL(bad)
			if err == nil {
				t.Fatalf("SetDatabaseURL(%q) = nil, want an error", name)
			}
			if c.DatabaseURL != "" {
				t.Error("a rejected address was stored")
			}
			for _, part := range []string{"MARKERUSER", "MARKERPASS", "markerhost", "MARKERDB", "MARKERQUERY"} {
				if strings.Contains(err.Error(), part) {
					t.Errorf("error contains %q: %v", part, err)
				}
			}
			if (bad == "" || strings.TrimSpace(bad) == "") && !strings.Contains(err.Error(), "empty") {
				t.Errorf("an empty address should be called empty: %v", err)
			}
			if name == "two at signs" &&
				!strings.Contains(err.Error(), "DATABASE_URL_PARAMETER: the database address is ambiguous") {
				t.Errorf("the ambiguous address should name the setting: %v", err)
			}
		})
	}
}

func TestConfig_StringShowsDatabaseAddressesOnlyAsSetOrUnset(t *testing.T) {
	cfg, err := load(getenvFrom(validEnv()), alwaysExists)
	if err != nil {
		t.Fatalf("load(): %v", err)
	}
	cfg.AIProviderAPIKey = "sk-should-never-appear"
	if err := cfg.SetDatabaseURL(
		"postgres://MARKERUSER:MARKERPASS@markerhost.invalid:5432/MARKERDB?password=MARKERQUERY",
	); err != nil {
		t.Fatal(err)
	}
	cfg.TestDatabaseURL = "postgres://TESTUSER:TESTPASS@testhost.invalid:5432/TESTDB"

	s := cfg.String()
	for _, part := range []string{
		"MARKERUSER", "MARKERPASS", "markerhost", "MARKERDB", "MARKERQUERY",
		"TESTUSER", "TESTPASS", "testhost", "TESTDB", "techlatam:techlatam", "sk-should-never-appear",
	} {
		if strings.Contains(s, part) {
			t.Errorf("String() contains %q: %s", part, s)
		}
	}
	for _, want := range []string{"DatabaseURL:(set)", "TestDatabaseURL:(set)", "DatabaseURLParameter:(unset)"} {
		if !strings.Contains(s, want) {
			t.Errorf("String() lacks %q: %s", want, s)
		}
	}
}

// Invalid addresses must not echo any part of themselves, whatever key they
// came in on.
func TestLoad_InvalidDatabaseURLNamesNoPartOfTheAddress(t *testing.T) {
	m := only("LOG_LEVEL", "API_PORT")
	m["DATABASE_URL"] = "MARKERUSER:MARKERPASS@markerhost.invalid:5432/MARKERDB?password=MARKERQUERY"
	_, err := load(getenvFrom(m), alwaysExists, apiSettings...)
	if err == nil {
		t.Fatal("load() = nil error for a malformed address")
	}
	for _, part := range []string{"MARKERUSER", "MARKERPASS", "markerhost", "MARKERDB", "MARKERQUERY"} {
		if strings.Contains(err.Error(), part) {
			t.Errorf("error contains %q: %v", part, err)
		}
	}
}

// --- the .env hint ---

func TestLoad_EnvHintOnlyOffAWS(t *testing.T) {
	const hint = "cp .env.example .env"
	cases := map[string]struct {
		lambda   string
		wantHint bool
	}{
		"on a developer machine": {"", true},
		"on AWS Lambda":          {"techlatam-dev-api", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			m := only("API_PORT")
			m["AWS_LAMBDA_FUNCTION_NAME"] = tc.lambda
			_, err := load(getenvFrom(m), neverExists, apiSettings...)
			if err == nil {
				t.Fatal("load() = nil error, want missing settings")
			}
			if got := strings.Contains(err.Error(), hint); got != tc.wantHint {
				t.Fatalf("hint shown = %v, want %v: %v", got, tc.wantHint, err)
			}
		})
	}
}

// --- .env.example ---

// A complete local .env (the keys of .env.example) must start every program.
func TestEnvExample_StartsEveryProgram(t *testing.T) {
	content := readEnvExample(t)
	m := map[string]string{}
	for _, line := range strings.Split(content, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			m[k] = v
		}
	}
	for name, required := range map[string][]string{
		"api": apiSettings, "mcp": mcpSettings, "ingest": ingestSettings, "all settings": nil,
	} {
		if _, err := load(getenvFrom(m), alwaysExists, required...); err != nil {
			t.Errorf("%s: load() with the .env.example values = %v", name, err)
		}
	}
}

// DATABASE_URL_PARAMETER and NEXT_PUBLIC_MCP_URL are documented as comments:
// as real keys they would be forced into every .env, and a .env that sets
// DATABASE_URL_PARAMETER next to DATABASE_URL breaks the API.
func TestEnvExample_DocumentsAwsOnlySettingsAsComments(t *testing.T) {
	content := readEnvExample(t)
	keys := toSet(parseEnvKeys(content))
	for _, k := range []string{"DATABASE_URL_PARAMETER", "NEXT_PUBLIC_MCP_URL"} {
		if keys[k] {
			t.Errorf("%s is a real key in .env.example; it must stay a comment", k)
		}
		if !strings.Contains(content, "# "+k+"=") {
			t.Errorf("%s is not documented as a comment in .env.example", k)
		}
	}
}

func readEnvExample(t *testing.T) string {
	t.Helper()
	root, err := repoRoot()
	if err != nil {
		t.Fatalf("locate repo root: %v", err)
	}
	//nolint:gosec // repo's own committed file, not user input
	b, err := os.ReadFile(filepath.Join(root, envExampleFileName))
	if err != nil {
		t.Fatalf("read %s: %v", envExampleFileName, err)
	}
	return string(b)
}

// --- DATABASE_URL_PARAMETER: a parameter name or a full parameter ARN ---

func TestLoad_DatabaseURLParameterAcceptsANameOrAnARNUnchanged(t *testing.T) {
	for name, param := range map[string]string{
		"name with a slash":      "/techlatam/dev/database-url",
		"name without a slash":   "techlatam-dev-database_url",
		"parameter ARN":          fakeParameterARN,
		"ARN in the China part":  "arn:aws-cn:ssm:cn-north-1:000000000000:parameter/techlatam/dev/database_url",
		"ARN in the GovCloud":    "arn:aws-us-gov:ssm:us-gov-west-1:000000000000:parameter/techlatam/dev/database_url",
		"ARN of a top-level key": "arn:aws:ssm:us-east-2:000000000000:parameter/database_url",
	} {
		t.Run(name, func(t *testing.T) {
			m := only("LOG_LEVEL", "API_PORT")
			m["DATABASE_URL_PARAMETER"] = param
			cfg, err := load(getenvFrom(m), alwaysExists, apiSettings...)
			if err != nil {
				t.Fatalf("load() = %v, want nil", err)
			}
			if cfg.DatabaseURLParameter != param {
				t.Errorf("DatabaseURLParameter = %q, want it unchanged", cfg.DatabaseURLParameter)
			}
		})
	}
}

func TestLoad_DatabaseURLParameterRefusesAnythingElseWithoutEchoingIt(t *testing.T) {
	//nolint:gosec // fake marker credentials for a test, never real (C-010)
	for name, bad := range map[string]string{
		"database address": "postgres://MARKERUSER:MARKERPASS@markerhost.invalid:5432/MARKERDB" +
			"?password=MARKERQUERY",
		"database address no scheme":    "MARKERUSER:MARKERPASS@markerhost.invalid/MARKERDB",
		"text with spaces":              "MARKERTEXT with spaces",
		"another service's ARN":         "arn:aws:s3:::MARKERBUCKET/techlatam/dev/database_url",
		"other service, same ARN shape": "arn:aws:lambda:us-east-2:000000000000:parameter/MARKERPARAM",
		"not an aws ARN":                "arn:other:ssm:us-east-2:000000000000:parameter/MARKERPARAM",
		"secrets manager ARN":           "arn:aws:secretsmanager:us-east-2:000000000000:secret:MARKERSECRET",
		"ssm ARN of a document":         "arn:aws:ssm:us-east-2:000000000000:document/MARKERDOC",
		"ARN with a short account":      "arn:aws:ssm:us-east-2:0000:parameter/MARKERPARAM",
		"ARN with no parameter":         "arn:aws:ssm:us-east-2:000000000000:parameter/",
		"ARN with a space":              "arn:aws:ssm:us-east-2:000000000000:parameter/MARKER PARAM",
		"ARN with a query":              "arn:aws:ssm:us-east-2:000000000000:parameter/MARKERPARAM?x=1",
		"colon in a plain name":         "MARKER:name",
		"too long a name":               "/" + strings.Repeat("MARKERLONG", 110),
	} {
		t.Run(name, func(t *testing.T) {
			m := only("LOG_LEVEL", "API_PORT")
			m["DATABASE_URL_PARAMETER"] = bad
			_, err := load(getenvFrom(m), alwaysExists, apiSettings...)
			if err == nil || !strings.Contains(err.Error(), "DATABASE_URL_PARAMETER") {
				t.Fatalf("load() = %v, want an error naming DATABASE_URL_PARAMETER", err)
			}
			for _, part := range []string{"MARKER", "markerhost", "postgres://"} {
				if strings.Contains(err.Error(), part) {
					t.Errorf("error contains %q: %.200v", part, err)
				}
			}
		})
	}
}

// --- settings repository (v0-09) ---

func TestLoad_SettingsDefaults(t *testing.T) {
	cfg, err := load(getenvFrom(validEnv()), alwaysExists)
	if err != nil {
		t.Fatalf("load() = %v, want nil with no SETTINGS_* set", err)
	}
	if cfg.SettingsRef != "main" {
		t.Errorf("SettingsRef = %q, want main", cfg.SettingsRef)
	}
	if cfg.SettingsRepo != "" || cfg.SettingsTokenParam != "" || cfg.SettingsToken != "" {
		t.Errorf("optional settings are not empty: %s", cfg)
	}
}

func TestLoad_SettingsValid(t *testing.T) {
	m := validEnv()
	m["SETTINGS_REPO"], m["SETTINGS_REF"] = "example-org/example-data", "release/v1.2"
	m["SETTINGS_TOKEN_PARAM"] = "/techlatam/dev/settings-token"
	cfg, err := load(getenvFrom(m), alwaysExists)
	if err != nil {
		t.Fatalf("load() = %v, want nil", err)
	}
	if cfg.SettingsRepo != "example-org/example-data" || cfg.SettingsRef != "release/v1.2" ||
		cfg.SettingsTokenParam != "/techlatam/dev/settings-token" {
		t.Errorf("settings were changed or dropped: %s", cfg)
	}
}

func TestLoad_FXSourceURLMustBeHTTPSWithAHost(t *testing.T) {
	const ecb = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"

	for value, ok := range map[string]bool{
		"": true, ecb: true, "http://x": false, "ftp://x": false, "https://": false, "not a url": false,
	} {
		t.Run(value, func(t *testing.T) {
			m := validEnv()
			m["FX_SOURCE_URL"] = value

			cfg, err := load(getenvFrom(m), alwaysExists)
			if ok {
				if err != nil || cfg.FXSourceURL != value {
					t.Fatalf("load() = %v, FXSourceURL %q; want nil and the value", err, cfg.FXSourceURL)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), "FX_SOURCE_URL") {
				t.Fatalf("load() = %v, want an error naming FX_SOURCE_URL", err)
			}
		})
	}
}

func TestLoad_SettingsInvalidNamesTheKeyNotTheValue(t *testing.T) {
	const marker = "MARKER VALUE"
	for key, bad := range map[string]string{
		"SETTINGS_REPO":        "no-slash-" + marker,
		"SETTINGS_REF":         "bad ref " + marker,
		"SETTINGS_TOKEN_PARAM": "has spaces " + marker,
	} {
		t.Run(key, func(t *testing.T) {
			m := validEnv()
			m[key] = bad
			_, err := load(getenvFrom(m), alwaysExists)
			if err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("load() = %v, want an error naming %s", err, key)
			}
			if strings.Contains(err.Error(), "MARKER") {
				t.Errorf("error quotes the value: %v", err)
			}
		})
	}
}

func TestLoad_SettingsRepoPattern(t *testing.T) {
	for repo, ok := range map[string]bool{
		"a/b": true, "Org-1/repo_name.v2": true, "": true,
		"a": false, "a/b/c": false, "/b": false, "a/": false, "a b/c": false, "https://x/y": false,
	} {
		m := validEnv()
		m["SETTINGS_REPO"] = repo
		_, err := load(getenvFrom(m), alwaysExists)
		if (err == nil) != ok {
			t.Errorf("SETTINGS_REPO=%q: err = %v, want ok=%v", repo, err, ok)
		}
	}
}

// The parameter wins over the local token: with both set, the token is dropped,
// so a value left in a developer's .env can never override the stored one.
func TestLoad_SettingsTokenParamWinsOverToken(t *testing.T) {
	m := validEnv()
	m["SETTINGS_TOKEN"], m["SETTINGS_TOKEN_PARAM"] = "fake-local-token", "/techlatam/dev/settings-token"
	cfg, err := load(getenvFrom(m), alwaysExists)
	if err != nil {
		t.Fatalf("load() = %v, want nil", err)
	}
	if cfg.SettingsToken != "" || cfg.SettingsTokenParam == "" {
		t.Errorf(
			"SettingsToken = %q, SettingsTokenParam = %q, want the parameter only",
			cfg.SettingsToken,
			cfg.SettingsTokenParam,
		)
	}
	m["SETTINGS_TOKEN_PARAM"] = ""
	cfg, _ = load(getenvFrom(m), alwaysExists)
	if cfg.SettingsToken != "fake-local-token" {
		t.Errorf("SettingsToken = %q, want the local token when there is no parameter", cfg.SettingsToken)
	}
}

func TestConfigString_NeverPrintsTheSettingsToken(t *testing.T) {
	m := validEnv()
	m["SETTINGS_TOKEN"] = "fake-local-token-MARKER"
	m["SETTINGS_REPO"] = "example-org/example-data"
	cfg, err := load(getenvFrom(m), alwaysExists)
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{cfg.String(), fmt.Sprintf("%v %+v", cfg, cfg)} {
		if strings.Contains(out, "MARKER") {
			t.Errorf("config prints the settings token: %s", out)
		}
	}
}

// --- Cognito settings and AUTH_MODE rules ---

func authEnv(mode string, extra map[string]string) map[string]string {
	m := map[string]string{"AUTH_MODE": mode}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestLoad_AWSModeDerivesTheRegionFromThePoolID(t *testing.T) {
	env := authEnv("aws", map[string]string{"COGNITO_USER_POOL_ID": fakePoolID, "COGNITO_APP_CLIENT_ID": fakeClientID})
	cfg, err := load(getenvFrom(env), alwaysExists, authSettings...)
	if err != nil {
		t.Fatalf("load() = %v, want nil with both Cognito settings", err)
	}
	if got := cfg.CognitoRegion(); got != "us-east-2" {
		t.Errorf("CognitoRegion() = %q, want us-east-2", got)
	}
	if cfg.CognitoUserPoolID != fakePoolID || cfg.CognitoAppClientID != fakeClientID {
		t.Error("the Cognito settings were not stored")
	}
	if got := (&Config{}).CognitoRegion(); got != "" {
		t.Errorf("CognitoRegion() = %q with no pool id, want empty", got)
	}
}

func TestLoad_AWSModeRequiresEachCognitoSettingAndNamesIt(t *testing.T) {
	full := map[string]string{"COGNITO_USER_POOL_ID": fakePoolID, "COGNITO_APP_CLIENT_ID": fakeClientID}
	for _, missing := range []string{"COGNITO_USER_POOL_ID", "COGNITO_APP_CLIENT_ID"} {
		env := authEnv("aws", full)
		delete(env, missing)
		_, err := load(getenvFrom(env), alwaysExists, authSettings...)
		if err == nil || !strings.Contains(err.Error(), missing) {
			t.Errorf("load() = %v without %s under aws, want an error naming it", err, missing)
		}
	}
	// Both missing: one combined error names both.
	_, err := load(getenvFrom(authEnv("aws", nil)), alwaysExists, authSettings...)
	if err == nil || !strings.Contains(err.Error(), "COGNITO_USER_POOL_ID") ||
		!strings.Contains(err.Error(), "COGNITO_APP_CLIENT_ID") {
		t.Errorf("load() = %v, want one error naming both missing settings", err)
	}
}

func TestLoad_DevModeNeedsNoCognitoSettings(t *testing.T) {
	if _, err := load(getenvFrom(authEnv("dev", nil)), alwaysExists, authSettings...); err != nil {
		t.Fatalf("load() = %v, want nil under dev without Cognito settings", err)
	}
}

// A program that does not name the Cognito settings (the ingest job, say) is not made to supply them.
func TestLoad_AWSModeOnlyRequiresTheCognitoSettingsAProgramNames(t *testing.T) {
	if _, err := load(getenvFrom(authEnv("aws", nil)), alwaysExists, "AUTH_MODE"); err != nil {
		t.Fatalf("load() = %v, want nil: the program did not name the Cognito settings", err)
	}
}

func TestLoad_DevModeIsRefusedOnLambda(t *testing.T) {
	env := authEnv("dev", map[string]string{"AWS_LAMBDA_FUNCTION_NAME": "techlatam-api"})
	for name, names := range map[string][]string{"api list": authSettings, "no names": nil} {
		_, err := load(getenvFrom(env), alwaysExists, names...)
		if err == nil || !strings.Contains(err.Error(), "AUTH_MODE=dev is not allowed on AWS") {
			t.Errorf("%s: load() = %v, want the dev-on-AWS refusal", name, err)
		}
	}
	// Positive controls: aws on Lambda, and dev off Lambda, both start.
	ok := authEnv("aws", map[string]string{
		"AWS_LAMBDA_FUNCTION_NAME": "techlatam-api",
		"COGNITO_USER_POOL_ID":     fakePoolID, "COGNITO_APP_CLIENT_ID": fakeClientID,
	})
	if _, err := load(getenvFrom(ok), alwaysExists, authSettings...); err != nil {
		t.Errorf("load() = %v for aws on Lambda, want nil", err)
	}
}

func TestLoad_BadCognitoValuesAreRefusedWithoutEchoingThem(t *testing.T) {
	cases := []struct{ key, value string }{
		{"COGNITO_USER_POOL_ID", "us-east-2"},                        // no pool part
		{"COGNITO_USER_POOL_ID", "us-east_AbC123"},                   // bad region
		{"COGNITO_USER_POOL_ID", "US-EAST-2_AbC123"},                 // uppercase region
		{"COGNITO_USER_POOL_ID", "us-east-2_"},                       // empty pool part
		{"COGNITO_USER_POOL_ID", "us-east-2_ab/../evil.test"},        // path characters
		{"COGNITO_USER_POOL_ID", "us-east-2.evil.test/x_AbC123"},     // host injection
		{"COGNITO_USER_POOL_ID", "us-east-2_AbC123\nus-east-1_Evil"}, // two values
		{"COGNITO_APP_CLIENT_ID", "Example"},                         // uppercase
		{"COGNITO_APP_CLIENT_ID", "client_id"},                       // underscore
		{"COGNITO_APP_CLIENT_ID", strings.Repeat("a", 129)},          // too long
	}
	for _, tc := range cases {
		env := authEnv(
			"aws",
			map[string]string{"COGNITO_USER_POOL_ID": fakePoolID, "COGNITO_APP_CLIENT_ID": fakeClientID},
		)
		env[tc.key] = tc.value
		_, err := load(getenvFrom(env), alwaysExists, authSettings...)
		if err == nil || !strings.Contains(err.Error(), tc.key) {
			t.Errorf("load() = %v for %s=%q, want an error naming the key", err, tc.key, tc.value)
			continue
		}
		if strings.Contains(err.Error(), strings.TrimSpace(tc.value)) {
			t.Errorf("the error for %s repeats the value: %v", tc.key, err)
		}
	}
	// A bad value is checked even when the program did not name the key, and under dev.
	env := authEnv("dev", map[string]string{"COGNITO_USER_POOL_ID": "nope"})
	if _, err := load(getenvFrom(env), alwaysExists, "AUTH_MODE"); err == nil {
		t.Error("load() = nil for a bad pool id under dev, want an error")
	}
}

// The pool id and client id are not secret, so String() may show them.
func TestConfigString_ListsTheCognitoSettings(t *testing.T) {
	cfg := &Config{CognitoUserPoolID: fakePoolID, CognitoAppClientID: fakeClientID}
	if s := cfg.String(); !strings.Contains(s, fakePoolID) {
		t.Errorf("String() = %s, want the (non-secret) pool id", s)
	}
}

func TestLoad_ProfileLimitsAreOptionalUnlessNamed(t *testing.T) {
	if _, err := load(getenvFrom(validEnv()), alwaysExists); err != nil {
		t.Fatalf("load() without the profile limits = %v, want nil", err)
	}

	_, err := load(
		getenvFrom(only("LOG_LEVEL")),
		alwaysExists,
		"PROFILE_CV_COOLDOWN_DAYS",
		"PROFILE_CORRECTION_WINDOW_HOURS",
	)
	if err == nil || !strings.Contains(err.Error(), "PROFILE_CV_COOLDOWN_DAYS") ||
		!strings.Contains(err.Error(), "PROFILE_CORRECTION_WINDOW_HOURS") {
		t.Fatalf("load() = %v, want an error naming both profile limits", err)
	}
}

func TestLoad_ProfileLimits(t *testing.T) {
	cases := []struct {
		name, key, value string
		want             int
		wantErr          bool
	}{
		{"cooldown 30", "PROFILE_CV_COOLDOWN_DAYS", "30", 30, false},
		{"cooldown minimum", "PROFILE_CV_COOLDOWN_DAYS", "1", 1, false},
		{"cooldown maximum", "PROFILE_CV_COOLDOWN_DAYS", "365", 365, false},
		{"cooldown zero", "PROFILE_CV_COOLDOWN_DAYS", "0", 0, true},
		{"cooldown too long", "PROFILE_CV_COOLDOWN_DAYS", "366", 0, true},
		{"cooldown not a number", "PROFILE_CV_COOLDOWN_DAYS", "soon", 0, true},
		{"window 24", "PROFILE_CORRECTION_WINDOW_HOURS", "24", 24, false},
		{"window zero means none", "PROFILE_CORRECTION_WINDOW_HOURS", "0", 0, false},
		{"window maximum", "PROFILE_CORRECTION_WINDOW_HOURS", "168", 168, false},
		{"window negative", "PROFILE_CORRECTION_WINDOW_HOURS", "-1", 0, true},
		{"window too long", "PROFILE_CORRECTION_WINDOW_HOURS", "169", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validEnv()
			m[tc.key] = tc.value
			cfg, err := load(getenvFrom(m), alwaysExists)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), tc.key) {
					t.Fatalf("load() = %v, want an error naming %s", err, tc.key)
				}
				return
			}
			if err != nil {
				t.Fatalf("load() = %v", err)
			}
			got := cfg.ProfileCVCooldownDays
			if tc.key == "PROFILE_CORRECTION_WINDOW_HOURS" {
				got = cfg.ProfileCorrectionWindowHours
			}
			if got != tc.want {
				t.Errorf("%s = %d, want %d", tc.key, got, tc.want)
			}
		})
	}
}

func TestLoad_IDTokenTTL(t *testing.T) {
	cases := []struct {
		name, value string
		want        int
		wantErr     bool
	}{
		{"unset gives 60", "", 60, false},
		{"minimum", "5", 5, false},
		{"explicit", "120", 120, false},
		{"below minimum", "4", 0, true},
		{"zero", "0", 0, true},
		{"not a number", "soon", 0, true},
		{"above a day", "1441", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validEnv()
			if tc.value != "" {
				m["ID_TOKEN_TTL_MINUTES"] = tc.value
			}
			cfg, err := load(getenvFrom(m), alwaysExists)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "ID_TOKEN_TTL_MINUTES") {
					t.Fatalf("load() = %v, want an error naming ID_TOKEN_TTL_MINUTES", err)
				}
				return
			}
			if err != nil || cfg.IDTokenTTLMinutes != tc.want {
				t.Fatalf("load() = %v, %v; want ttl %d", cfg, err, tc.want)
			}
		})
	}
}

// The 3 years a consent receipt is kept is configuration (v1-26 FR-006): 1095 days unless set.
func TestLoad_ConsentReceiptRetentionDays(t *testing.T) {
	cases := []struct {
		name, value string
		want        int
		wantErr     bool
	}{
		{"unset gives 3 years", "", 1095, false},
		{"explicit", "730", 730, false},
		{"one day", "1", 1, false},
		{"zero", "0", 0, true},
		{"negative", "-5", 0, true},
		{"not a number", "forever", 0, true},
		{"above ten years", "3651", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validEnv()
			if tc.value != "" {
				m["CONSENT_RECEIPT_RETENTION_DAYS"] = tc.value
			}
			cfg, err := load(getenvFrom(m), alwaysExists)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "CONSENT_RECEIPT_RETENTION_DAYS") {
					t.Fatalf("load() = %v, want an error naming CONSENT_RECEIPT_RETENTION_DAYS", err)
				}
				return
			}
			if err != nil || cfg.ConsentReceiptRetentionDays != tc.want {
				t.Fatalf("load() = %v, %v; want %d days", cfg, err, tc.want)
			}
		})
	}
}

// --- admin email suggestions (v0-25) ---

func TestLoad_AdminSuggestLimitsDefaultAndAreBounded(t *testing.T) {
	cases := []struct {
		name, key, value    string
		wantLimit, wantRate int
		wantErr             bool
	}{
		{"unset gives 10 and 30", "", "", 10, 30, false},
		{"limit explicit", "ADMIN_SUGGEST_LIMIT", "25", 25, 30, false},
		{"limit zero", "ADMIN_SUGGEST_LIMIT", "0", 0, 0, true},
		{"limit above 50", "ADMIN_SUGGEST_LIMIT", "51", 0, 0, true},
		{"limit not a number", "ADMIN_SUGGEST_LIMIT", "many", 0, 0, true},
		{"rate explicit", "ADMIN_SUGGEST_PER_MINUTE", "60", 10, 60, false},
		{"rate zero", "ADMIN_SUGGEST_PER_MINUTE", "0", 0, 0, true},
		{"rate above 600", "ADMIN_SUGGEST_PER_MINUTE", "601", 0, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validEnv()
			if tc.key != "" {
				m[tc.key] = tc.value
			}
			cfg, err := load(getenvFrom(m), alwaysExists)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), tc.key) {
					t.Fatalf("load() = %v, want an error naming %s", err, tc.key)
				}
				return
			}
			if err != nil || cfg.AdminSuggestLimit != tc.wantLimit || cfg.AdminSuggestPerMinute != tc.wantRate {
				t.Fatalf("load() = %+v, %v; want limit %d, rate %d", cfg, err, tc.wantLimit, tc.wantRate)
			}
		})
	}
}

// --- Tracing switch (v1-34) ---

func TestLoad_TracingEnabled(t *testing.T) {
	for raw, want := range map[string]bool{"": false, "false": false, "true": true} {
		m := validEnv()
		if raw != "" {
			m["TRACING_ENABLED"] = raw
		}

		cfg, err := load(getenvFrom(m), alwaysExists)
		if err != nil || cfg.TracingEnabled != want {
			t.Errorf("TRACING_ENABLED=%q: got %+v, %v; want %v", raw, cfg, err, want)
		}
	}

	m := validEnv()
	m["TRACING_ENABLED"] = "yes"

	if _, err := load(getenvFrom(m), alwaysExists); err == nil || !strings.Contains(err.Error(), "TRACING_ENABLED") {
		t.Errorf("TRACING_ENABLED=yes: load() = %v, want an error naming the key", err)
	}
}

// --- OAuth for MCP clients (v0-23) ---

func TestLoad_OAuthDefaultsAndValidation(t *testing.T) {
	cfg, err := load(getenvFrom(validEnv()), alwaysExists)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.OAuthAccessTTL != time.Hour || cfg.OAuthRefreshTTL != 720*time.Hour || cfg.OAuthCodeTTL != time.Minute ||
		cfg.OAuthRequestTTL != 10*time.Minute || cfg.OAuthUnusedClientTTL != 24*time.Hour ||
		cfg.OAuthRegistrationsPerHour != 100 {
		t.Errorf("defaults = %v %v %v %v %v %d", cfg.OAuthAccessTTL, cfg.OAuthRefreshTTL, cfg.OAuthCodeTTL,
			cfg.OAuthRequestTTL, cfg.OAuthUnusedClientTTL, cfg.OAuthRegistrationsPerHour)
	}

	m := validEnv()
	m["OAUTH_ACCESS_TTL"], m["OAUTH_REGISTRATIONS_PER_HOUR"] = "90m", "7"

	cfg, err = load(getenvFrom(m), alwaysExists)
	if err != nil || cfg.OAuthAccessTTL != 90*time.Minute || cfg.OAuthRegistrationsPerHour != 7 {
		t.Errorf("explicit values: %v, %v", cfg, err)
	}

	for key, bad := range map[string][]string{
		"OAUTH_ACCESS_TTL":             {"0", "-1h", "soon", "0s"},
		"OAUTH_REFRESH_TTL":            {"-5m"},
		"OAUTH_CODE_TTL":               {"later"},
		"OAUTH_REQUEST_TTL":            {"0s"},
		"OAUTH_UNUSED_CLIENT_TTL":      {"-1s"},
		"OAUTH_REGISTRATIONS_PER_HOUR": {"0", "-3", "many", "100001"},
	} {
		for _, v := range bad {
			m = validEnv()
			m[key] = v

			if _, err = load(getenvFrom(m), alwaysExists); err == nil || !strings.Contains(err.Error(), key) {
				t.Errorf("%s=%q: load() = %v, want an error naming the key", key, v, err)
			}
		}
	}
}

// --- Added-job limits (v0-24) ---

func TestLoad_AddedJobsLimits(t *testing.T) {
	cases := []struct {
		key, value         string
		wantDaily, wantAll int
		wantErr            bool
	}{
		{"", "", 10, 200, false},
		{"ADDED_JOBS_DAILY_LIMIT", "1", 1, 200, false},
		{"ADDED_JOBS_DAILY_LIMIT", "1000", 1000, 200, false},
		{"ADDED_JOBS_DAILY_LIMIT", "0", 0, 0, true},
		{"ADDED_JOBS_DAILY_LIMIT", "1001", 0, 0, true},
		{"ADDED_JOBS_DAILY_LIMIT", "many", 0, 0, true},
		{"ADDED_JOBS_TOTAL_LIMIT", "1", 10, 1, false},
		{"ADDED_JOBS_TOTAL_LIMIT", "100000", 10, 100000, false},
		{"ADDED_JOBS_TOTAL_LIMIT", "0", 0, 0, true},
		{"ADDED_JOBS_TOTAL_LIMIT", "100001", 0, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			m := validEnv()
			if tc.key != "" {
				m[tc.key] = tc.value
			}
			cfg, err := load(getenvFrom(m), alwaysExists)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), tc.key) {
					t.Fatalf("load() = %v, want an error naming %s", err, tc.key)
				}
				return
			}
			if err != nil || cfg.AddedJobsDailyLimit != tc.wantDaily || cfg.AddedJobsTotalLimit != tc.wantAll {
				t.Fatalf("load() = %+v, %v; want daily %d, total %d", cfg, err, tc.wantDaily, tc.wantAll)
			}
		})
	}
}

// --- Rate limits (v1-38) ---

func TestLoad_RateLimits(t *testing.T) {
	cases := []struct {
		key, value string
		want       [3]int // API calls a minute, MCP calls an hour, MCP jobs a day
		wantErr    bool
	}{
		{"", "", [3]int{120, 60, 500}, false},
		{"API_CALLS_PER_MINUTE", "5", [3]int{5, 60, 500}, false},
		{"MCP_CALLS_PER_HOUR", "1000", [3]int{120, 1000, 500}, false},
		{"MCP_JOBS_PER_DAY", "1", [3]int{120, 60, 1}, false},
		{"API_CALLS_PER_MINUTE", "0", [3]int{}, true},
		{"MCP_CALLS_PER_HOUR", "-1", [3]int{}, true},
		{"MCP_JOBS_PER_DAY", "0", [3]int{}, true},
		{"MCP_JOBS_PER_DAY", "many", [3]int{}, true},
	}
	for _, tc := range cases {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			m := validEnv()
			if tc.key != "" {
				m[tc.key] = tc.value
			}
			cfg, err := load(getenvFrom(m), alwaysExists)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), tc.key) {
					t.Fatalf("load() = %v, want an error naming %s", err, tc.key)
				}
				return
			}
			got := [3]int{cfg.APICallsPerMinute, cfg.MCPCallsPerHour, cfg.MCPJobsPerDay}
			if err != nil || got != tc.want {
				t.Fatalf("load() = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

// The per-user MCP caps default to the per-token values (the configured ones, not the built-in 60 and 500).
func TestLoad_PerUserMCPLimitsDefaultToThePerTokenValues(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want [2]int // calls an hour and jobs a day, per user
		err  string
	}{
		{nil, [2]int{60, 500}, ""},
		{map[string]string{"MCP_CALLS_PER_HOUR": "10", "MCP_JOBS_PER_DAY": "20"}, [2]int{10, 20}, ""},
		{map[string]string{"MCP_CALLS_PER_HOUR_PER_USER": "7", "MCP_JOBS_PER_DAY_PER_USER": "9"}, [2]int{7, 9}, ""},
		{map[string]string{"MCP_CALLS_PER_HOUR": "10", "MCP_JOBS_PER_DAY_PER_USER": "9"}, [2]int{10, 9}, ""},
		{map[string]string{"MCP_CALLS_PER_HOUR_PER_USER": "0"}, [2]int{}, "MCP_CALLS_PER_HOUR_PER_USER"},
		{map[string]string{"MCP_JOBS_PER_DAY_PER_USER": "many"}, [2]int{}, "MCP_JOBS_PER_DAY_PER_USER"},
	}
	for _, tc := range cases {
		m := validEnv()
		for k, v := range tc.env {
			m[k] = v
		}
		cfg, err := load(getenvFrom(m), alwaysExists)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("load() = %v, want an error naming %s", err, tc.err)
			}
			continue
		}
		got := [2]int{cfg.MCPCallsPerHourPerUser, cfg.MCPJobsPerDayPerUser}
		if err != nil || got != tc.want {
			t.Fatalf("env %v: load() = %v, %v; want %v", tc.env, got, err, tc.want)
		}
	}
}

// --- The monthly AI run (v0-42) ---

func TestLoad_AISecretsComeFromOnePlaceAndNeedTheSubjectKey(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{"nothing set is fine: AI is off", nil, ""},
		{"local values", map[string]string{"AI_PROVIDER_API_KEY": "k", "AI_SUBJECT_KEY_SECRET": "s"}, ""},
		{"AWS parameter names", map[string]string{
			"AI_PROVIDER_API_KEY_PARAMETER": "/t/key", "AI_SUBJECT_KEY_SECRET_PARAMETER": "/t/subject"}, ""},
		{
			"AWS parameter ARNs, and an empty key parameter means no AI key",
			map[string]string{ //nolint:gosec // fake parameter ARNs, not credentials
				"AI_PROVIDER_API_KEY_PARAMETER":   "",
				"AI_SUBJECT_KEY_SECRET_PARAMETER": "arn:aws:ssm:us-east-2:000000000000:parameter/t/ai_subject",
			},
			"",
		},
		{"a key with no subject secret", map[string]string{"AI_PROVIDER_API_KEY": "k"}, "AI_SUBJECT_KEY_SECRET"},
		{"a key parameter with no subject secret", map[string]string{"AI_PROVIDER_API_KEY_PARAMETER": "/t/key"},
			"AI_SUBJECT_KEY_SECRET"},
		{
			"key and its parameter",
			map[string]string{"AI_PROVIDER_API_KEY": "k", "AI_PROVIDER_API_KEY_PARAMETER": "/t/key",
				"AI_SUBJECT_KEY_SECRET": "s"},
			"AI_PROVIDER_API_KEY and AI_PROVIDER_API_KEY_PARAMETER",
		},
		{"subject secret and its parameter", map[string]string{"AI_SUBJECT_KEY_SECRET": "s",
			"AI_SUBJECT_KEY_SECRET_PARAMETER": "/t/s"}, "AI_SUBJECT_KEY_SECRET and AI_SUBJECT_KEY_SECRET_PARAMETER"},
		{"a parameter name with a space", map[string]string{"AI_PROVIDER_API_KEY_PARAMETER": "a b",
			"AI_SUBJECT_KEY_SECRET": "s"}, "AI_PROVIDER_API_KEY_PARAMETER"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validEnv()
			delete(m, "AI_PROVIDER_API_KEY")
			maps.Copy(m, tc.env)

			cfg, err := load(getenvFrom(m), alwaysExists)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("load() = %v", err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("load() = %v, %v; want an error containing %q", cfg, err, tc.wantErr)
			}
		})
	}
}

func TestLoad_AIRunDefaultsAndBounds(t *testing.T) {
	cfg, err := load(getenvFrom(validEnv()), alwaysExists)
	if err != nil || cfg.AICallTimeout != 12*time.Second || cfg.AIRankTimeout != 45*time.Second ||
		cfg.AIRunsPerMonth != 1 || cfg.AIRankFunctionName != "" {
		t.Fatalf("defaults = %+v, %v", cfg, err)
	}

	m := validEnv()
	m["AI_RUNS_PER_MONTH"] = "3"
	m["AI_CALL_TIMEOUT_SECONDS"] = "20"
	m["AI_RANK_TIMEOUT_SECONDS"] = "60"
	m["AIRANK_FUNCTION_NAME"] = "techlatam-dev-airank"

	if cfg, err = load(getenvFrom(m), alwaysExists); err != nil || cfg.AIRunsPerMonth != 3 ||
		cfg.AICallTimeout != 20*time.Second || cfg.AIRankTimeout != time.Minute ||
		cfg.AIRankFunctionName != "techlatam-dev-airank" {
		t.Fatalf("set = %+v, %v", cfg, err)
	}

	for key, bad := range map[string]string{"AI_RUNS_PER_MONTH": "0", "AI_CALL_TIMEOUT_SECONDS": "101",
		"AI_RANK_TIMEOUT_SECONDS": "x", "AIRANK_FUNCTION_NAME": "bad name"} {
		m = validEnv()
		m[key] = bad

		if _, err = load(getenvFrom(m), alwaysExists); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s=%q: load() = %v, want an error naming the key", key, bad, err)
		}
	}
}

// TAILORINGS_PER_MONTH (F22) defaults to 3 and must be 1..100.
func TestLoad_TailoringsPerMonth(t *testing.T) {
	cfg, err := load(getenvFrom(validEnv()), alwaysExists)
	if err != nil || cfg.TailoringsPerMonth != 3 {
		t.Fatalf("default = %d, %v; want 3", cfg.TailoringsPerMonth, err)
	}

	m := validEnv()
	m["TAILORINGS_PER_MONTH"] = "5"

	if cfg, err = load(getenvFrom(m), alwaysExists); err != nil || cfg.TailoringsPerMonth != 5 {
		t.Fatalf("set = %d, %v; want 5", cfg.TailoringsPerMonth, err)
	}

	for _, bad := range []string{"0", "101", "x"} {
		m["TAILORINGS_PER_MONTH"] = bad

		if _, err = load(
			getenvFrom(m),
			alwaysExists,
		); err == nil ||
			!strings.Contains(err.Error(), "TAILORINGS_PER_MONTH") {
			t.Errorf("TAILORINGS_PER_MONTH=%q: load() = %v, want an error naming the key", bad, err)
		}
	}
}

// INGEST_FUNCTION_NAME is optional (empty runs a re-run in the API process) and must look like a function name.
func TestLoad_IngestFunctionName(t *testing.T) {
	cfg, err := load(getenvFrom(validEnv()), alwaysExists)
	if err != nil || cfg.IngestFunctionName != "" {
		t.Fatalf("default = %q, %v; want empty", cfg.IngestFunctionName, err)
	}

	m := validEnv()
	m["INGEST_FUNCTION_NAME"] = "techlatam-dev-ingest"

	if cfg, err = load(getenvFrom(m), alwaysExists); err != nil || cfg.IngestFunctionName != "techlatam-dev-ingest" {
		t.Fatalf("set = %q, %v", cfg.IngestFunctionName, err)
	}

	m["INGEST_FUNCTION_NAME"] = "bad name"
	if _, err = load(
		getenvFrom(m),
		alwaysExists,
	); err == nil ||
		!strings.Contains(err.Error(), "INGEST_FUNCTION_NAME") {
		t.Errorf("a bad function name: load() = %v, want an error naming the key", err)
	}
}

// SITE_SUMMARY_SCHEDULE is optional (empty: the Usage page shows no summary time); one that is no schedule expression
// is ignored with a warning and never stops the API.
func TestLoad_SiteSummarySchedule(t *testing.T) {
	cfg, err := load(getenvFrom(validEnv()), alwaysExists)
	if err != nil || cfg.SiteSummarySchedule != "" {
		t.Fatalf("default = %q, %v; want empty", cfg.SiteSummarySchedule, err)
	}

	m := validEnv()
	m["SITE_SUMMARY_SCHEDULE"] = "cron(30 3 * * ? *)"

	if cfg, err = load(getenvFrom(m), alwaysExists); err != nil || cfg.SiteSummarySchedule != "cron(30 3 * * ? *)" {
		t.Fatalf("set = %q, %v", cfg.SiteSummarySchedule, err)
	}

	// A value that is no schedule expression does not stop the API: no time, a warning, and the value is never logged.
	var logged bytes.Buffer

	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	m["SITE_SUMMARY_SCHEDULE"] = "cron(30 3 * * ? *); drop table"
	if cfg, err = load(getenvFrom(m), alwaysExists); err != nil || cfg.SiteSummarySchedule != "" {
		t.Fatalf("a bad schedule: load() = %q, %v; want an empty schedule and no error", cfg.SiteSummarySchedule, err)
	}

	if out := logged.String(); !strings.Contains(out, "level=WARN") ||
		!strings.Contains(out, "SITE_SUMMARY_SCHEDULE") ||
		strings.Contains(out, "drop table") {
		t.Errorf("log = %q, want a warning naming the key and not the value", out)
	}
}

func TestConfigString_NeverPrintsTheAISecrets(t *testing.T) {
	cfg := &Config{AIProviderAPIKey: "fake-key-value", //nolint:gosec // fake values, not credentials
		AISubjectKeySecret:        "fake-subject-value",
		AIProviderAPIKeyParameter: "/t/key"}

	out := cfg.String()
	for _, secret := range []string{"fake-key-value", "fake-subject-value"} {
		if strings.Contains(out, secret) {
			t.Errorf("String() prints a secret: %s", out)
		}
	}
}

// --- The admin second factor (admin-totp, 1.4.0) ---

func TestLoad_AdminTOTPKeyComesFromExactlyOnePlaceWhenTheProgramNeedsIt(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string
		need    bool
		wantErr string
	}{
		{"a program that does not name it needs nothing", nil, false, ""},
		{"local key", map[string]string{"ADMIN_TOTP_KEY": adminKey}, true, ""},
		{"AWS parameter name", map[string]string{"ADMIN_TOTP_KEY_PARAMETER": "/t/admin_totp_key"}, true, ""},
		{"AWS parameter ARN", map[string]string{
			"ADMIN_TOTP_KEY_PARAMETER": "arn:aws:ssm:us-east-2:000000000000:parameter/t/admin_totp_key"}, true, ""},
		{"neither", nil, true, "ADMIN_TOTP_KEY or ADMIN_TOTP_KEY_PARAMETER is required"},
		{"both", map[string]string{"ADMIN_TOTP_KEY": adminKey, "ADMIN_TOTP_KEY_PARAMETER": "/t/k"}, true,
			"ADMIN_TOTP_KEY and ADMIN_TOTP_KEY_PARAMETER are both set"},
		{"not base64", map[string]string{"ADMIN_TOTP_KEY": "not base64 !!"}, true, "ADMIN_TOTP_KEY must be"},
		{"too short", map[string]string{"ADMIN_TOTP_KEY": "AAAA"}, true, "ADMIN_TOTP_KEY must be"},
		{"too long", map[string]string{"ADMIN_TOTP_KEY": adminKey + adminKey}, true, "ADMIN_TOTP_KEY must be"},
		{"a bad key is refused even when the program does not need one", map[string]string{"ADMIN_TOTP_KEY": "AAAA"},
			false, "ADMIN_TOTP_KEY must be"},
		{"a parameter name with a space", map[string]string{"ADMIN_TOTP_KEY_PARAMETER": "a b"}, true,
			"ADMIN_TOTP_KEY_PARAMETER"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validEnv()
			maps.Copy(m, tc.env)

			var required []string
			if tc.need {
				required = []string{AdminTOTPKeySource}
			}

			cfg, err := load(getenvFrom(m), alwaysExists, required...)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("load() = %v", err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("load() = %v, %v; want an error containing %q", cfg, err, tc.wantErr)
			}

			if strings.Contains(err.Error(), tc.env["ADMIN_TOTP_KEY"]) && tc.env["ADMIN_TOTP_KEY"] != "" {
				t.Errorf("the error repeats the key: %v", err)
			}
		})
	}
}

func TestParseAdminTOTPKey(t *testing.T) {
	key, err := ParseAdminTOTPKey(" " + adminKey + "\n")
	if err != nil || len(key) != 32 {
		t.Fatalf("ParseAdminTOTPKey = %d bytes, %v", len(key), err)
	}

	for _, bad := range []string{"", "AAAA", "!!!", adminKey + adminKey} {
		if _, err := ParseAdminTOTPKey(bad); err == nil {
			t.Errorf("ParseAdminTOTPKey(%q) accepted it", bad)
		} else if bad != "" && strings.Contains(err.Error(), bad) {
			t.Errorf("the error repeats the value: %v", err)
		}
	}
}

func TestConfigString_NeverPrintsTheAdminTOTPKey(t *testing.T) {
	cfg := &Config{AdminTOTPKey: adminKey, AdminTOTPKeyParameter: "/t/secret-name"}
	if out := cfg.String(); strings.Contains(out, adminKey) || strings.Contains(out, "secret-name") {
		t.Errorf("String() prints the key or its parameter: %s", out)
	}
}

// --- AWS spend (v0-21) ---

func TestLoad_IngestTimeoutIsSecondsWithinLambdasCeiling(t *testing.T) {
	m := validEnv()
	if cfg, err := load(getenvFrom(m), alwaysExists); err != nil || cfg.IngestTimeout != 0 {
		t.Fatalf("unset: load() = %v, %v; want no timeout and no error", cfg.IngestTimeout, err)
	}

	// Named as required by the API but not set (a deploy older than the Terraform change): it still loads, with 0.
	if cfg, err := load(getenvFrom(m), alwaysExists, "INGEST_TIMEOUT_SECONDS"); err != nil || cfg.IngestTimeout != 0 {
		t.Fatalf("required but unset: load() = %v, %v; want no timeout and no error", cfg.IngestTimeout, err)
	}

	m["INGEST_TIMEOUT_SECONDS"] = "900"
	if cfg, err := load(getenvFrom(m), alwaysExists); err != nil || cfg.IngestTimeout != 15*time.Minute {
		t.Fatalf("900: load() = %v, %v; want 15m", cfg.IngestTimeout, err)
	}

	for _, bad := range []string{"0", "-5", "901", "abc"} {
		m["INGEST_TIMEOUT_SECONDS"] = bad
		if _, err := load(
			getenvFrom(m),
			alwaysExists,
		); err == nil ||
			!strings.Contains(err.Error(), "INGEST_TIMEOUT_SECONDS") {
			t.Errorf("INGEST_TIMEOUT_SECONDS=%q: load() = %v, want an error naming the key", bad, err)
		}
	}
}

func TestLoad_CostLimitsArePositiveNumbersWhenRequired(t *testing.T) {
	required := []string{"COST_CEILING_USD", "COST_ALERT_USD"}
	m := validEnv()
	m["COST_CEILING_USD"], m["COST_ALERT_USD"] = "10", "5.5"
	cfg, err := load(getenvFrom(m), alwaysExists, required...)
	if err != nil || cfg.CostCeilingUSD != 10 || cfg.CostAlertUSD != 5.5 {
		t.Fatalf("load() = %+v, %v; want ceiling 10, alert 5.5", cfg, err)
	}
	for _, bad := range []string{"", "0", "-1", "abc", "Inf", "NaN"} {
		m["COST_CEILING_USD"] = bad
		_, err := load(getenvFrom(m), alwaysExists, required...)
		if err == nil || !strings.Contains(err.Error(), "COST_CEILING_USD") {
			t.Errorf("COST_CEILING_USD=%q: load() = %v, want an error naming the key", bad, err)
		}
	}
}

func TestLoad_BudgetPairIsAllOrNothing(t *testing.T) {
	const name, account = "tl-prod-budget-10-abc", "123456789012"
	for _, tc := range []struct {
		budget, account string
		ok              bool
	}{{"", "", true}, {name, account, true}, {name, "", false}, {"", account, false}, {name, "12345", false}} {
		m := validEnv()
		m["AWS_BUDGET_NAME"], m["AWS_ACCOUNT_ID"] = tc.budget, tc.account
		cfg, err := load(getenvFrom(m), alwaysExists)
		if (err == nil) != tc.ok {
			t.Errorf("budget %q account %q: err = %v, want ok=%v", tc.budget, tc.account, err, tc.ok)
		}
		if err != nil && (strings.Contains(err.Error(), account) || strings.Contains(err.Error(), name)) {
			t.Errorf("the error repeats a value: %v", err)
		}
		if err == nil && (cfg.AWSBudgetName != tc.budget || cfg.AWSAccountID != tc.account) {
			t.Errorf("the pair was not loaded: %q, %q", cfg.AWSBudgetName, cfg.AWSAccountID)
		}
	}
}

// v1-65: the monthly trace cap defaults to, and can never exceed, 40,000; 0 switches roots off.
func TestLoad_TraceMonthlyCap(t *testing.T) {
	for raw, want := range map[string]int{"": 40000, "0": 0, "123": 123, "40000": 40000} {
		m := validEnv()
		if raw != "" {
			m["TRACE_MONTHLY_CAP"] = raw
		}

		cfg, err := load(getenvFrom(m), alwaysExists)
		if err != nil || cfg.TraceMonthlyCap != want {
			t.Errorf("TRACE_MONTHLY_CAP=%q: got %d, %v; want %d", raw, cfg.TraceMonthlyCap, err, want)
		}
	}

	for _, raw := range []string{"40001", "-1", "many"} {
		m := validEnv()
		m["TRACE_MONTHLY_CAP"] = raw

		if _, err := load(
			getenvFrom(m),
			alwaysExists,
		); err == nil ||
			!strings.Contains(err.Error(), "TRACE_MONTHLY_CAP") {
			t.Errorf("TRACE_MONTHLY_CAP=%s: load() = %v, want an error naming the key", raw, err)
		}
	}
}
