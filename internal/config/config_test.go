package config

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// sharedFixture is the one pair every parity case below derives from
// (T012: "build both from the same fixture so they cannot drift apart").
const sharedFixtureExample = "FOO=placeholder\nBAR=placeholder\n"
const sharedFixtureEnvMatching = "FOO=real\nBAR=real\n"
const sharedFixtureEnvMissingBar = "FOO=real\n"                   // .env is missing BAR
const sharedFixtureEnvExtraBaz = "FOO=real\nBAR=real\nBAZ=real\n" // .env has an extra key, BAZ

// validEnv returns a complete, valid environment map that load() accepts.
// Every other test in this file starts from a copy of it and mutates one
// key, so a test failure is always traceable to the one thing it changed.
func validEnv() map[string]string {
	return map[string]string{ //nolint:gosec // fake fixture credentials for a test, never real (C-010)
		"DATABASE_URL":          "postgres://techlatam:techlatam@localhost:5432/techlatam",
		"TEST_DATABASE_URL":     "postgres://techlatam:techlatam@localhost:5432/techlatam_test",
		"SMTP_HOST":             "localhost",
		"SMTP_PORT":             "1025",
		"MAIL_FROM":             "hola@techlatam.dev",
		"SITE_URL":              "http://localhost:3000",
		"API_URL":               "http://localhost:8080",
		"MCP_URL":               "http://localhost:8080/mcp",
		"API_PORT":              "8080",
		"MCP_PORT":              "8080",
		"AUTH_MODE":             "dev",
		"AI_PROVIDER_API_KEY":   "",
		"AI_MONTHLY_BUDGET_USD": "3",
		"DATA_DIR":              "./data-sample",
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
	delete(m, "SMTP_HOST")
	delete(m, "DATA_DIR")
	delete(m, "AUTH_MODE")

	_, err := load(getenvFrom(m), alwaysExists)
	if err == nil {
		t.Fatal("load() = nil error, want one naming the missing keys")
	}
	for _, key := range []string{"SMTP_HOST", "DATA_DIR", "AUTH_MODE"} {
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
		{"bad port", "SMTP_PORT", "not-a-port", "SMTP_PORT"},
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
		name  string
		key   string
		value string
	}{
		// Missing scheme: url.Parse succeeds with an empty Host, so this is
		// the exact shape review cycle 1 reproduced against DATABASE_URL.
		{"database url without scheme", "DATABASE_URL", "techlatam:" + sentinelPassword + "@localhost:5432/techlatam"},
		{
			"test database url without scheme", "TEST_DATABASE_URL",
			"techlatam:" + sentinelPassword + "@localhost:5432/techlatam_test",
		},
		// A space in the password makes url.Parse itself fail.
		{
			"database url with space in password",
			"DATABASE_URL",
			"postgres://techlatam:" + sentinelPassword + " x@localhost:5432/techlatam",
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
			if strings.Contains(err.Error(), sentinelPassword) {
				t.Errorf("error leaked the sentinel password: %v", err)
			}
		})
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
	delete(m, "DATA_DIR")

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

func TestConfig_StringRedactsSecrets(t *testing.T) {
	cfg, err := load(getenvFrom(validEnv()), alwaysExists)
	if err != nil {
		t.Fatalf("load(): %v", err)
	}
	cfg.AIProviderAPIKey = "sk-should-never-appear"

	s := cfg.String()
	if strings.Contains(s, "techlatam:techlatam") {
		t.Errorf("String() leaked the database credential: %s", s)
	}
	if strings.Contains(s, "sk-should-never-appear") {
		t.Errorf("String() leaked the AI provider key: %s", s)
	}
}

func TestRedactDSN(t *testing.T) {
	got := RedactDSN("postgres://techlatam:secret-password@localhost:5432/techlatam?sslmode=disable")
	if strings.Contains(got, "secret-password") {
		t.Errorf("RedactDSN leaked the password: %s", got)
	}
	if strings.Contains(got, "techlatam:") {
		t.Errorf("RedactDSN leaked the username: %s", got)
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
