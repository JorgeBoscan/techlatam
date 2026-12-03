package source

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// limitsCase is one rule under test: mutate corrupts a fresh baseFixture so
// LoadLimits must reject it, naming wantErrSubstring. The positive control
// -- the same base fixture, unmutated -- is asserted to load cleanly by
// every case's test body below, so a loader that rejects everything cannot
// pass (the non-negotiable rule for this work package's tests).
type limitsCase struct {
	name             string
	mutate           func(t *testing.T, fixture map[string]any)
	wantErrSubstring string
}

// baseFixture returns a fresh, schema-valid decoded sources/limits.yaml
// value every call, so a test mutating its result never affects another
// test (contracts/sources-limits.md's worked example).
func baseFixture() map[string]any {
	return map[string]any{
		"run": map[string]any{
			"global_concurrency":   20,
			"per_host_concurrency": 5,
			"request_timeout":      "30s",
			"task_timeout":         "2m",
			"max_attempts":         3,
			"excerpt_max_chars":    1200,
			"user_agent_contact":   "hola@techlatam.dev",
		},
		"sources": []any{
			map[string]any{
				"key":     "greenhouse",
				"kind":    "ats",
				"host":    "boards-api.greenhouse.io",
				"rate":    map[string]any{"requests": 10, "per": "1s"},
				"enabled": true,
			},
			map[string]any{
				"key":     "lever",
				"kind":    "ats",
				"host":    "api.lever.co",
				"rate":    map[string]any{"requests": 10, "per": "1s"},
				"enabled": true,
			},
			map[string]any{
				"key":     "ashby",
				"kind":    "ats",
				"host":    "api.ashbyhq.com",
				"rate":    map[string]any{"requests": 10, "per": "1s"},
				"enabled": true,
			},
			map[string]any{
				"key":         "getonbrd",
				"kind":        "board",
				"host":        "www.getonbrd.com",
				"rate":        map[string]any{"requests": 20, "per": "5s"},
				"attribution": "Get on Board",
				"enabled":     true,
			},
		},
	}
}

// sourceAt returns the map at sources[i] of a fixture built by baseFixture,
// failing the test if the shape is unexpected.
func sourceAt(t *testing.T, fixture map[string]any, i int) map[string]any {
	t.Helper()
	list, ok := fixture["sources"].([]any)
	if !ok || i >= len(list) {
		t.Fatalf("fixture has no sources[%d]: %#v", i, fixture["sources"])
	}
	item, ok := list[i].(map[string]any)
	if !ok {
		t.Fatalf("sources[%d] is not a map: %#v", i, list[i])
	}
	return item
}

// runSection returns the fixture's "run" map, failing if absent.
func runSection(t *testing.T, fixture map[string]any) map[string]any {
	t.Helper()
	run, ok := fixture["run"].(map[string]any)
	if !ok {
		t.Fatalf("fixture has no run map: %#v", fixture["run"])
	}
	return run
}

// rateOf returns a source's "rate" map, failing if absent.
func rateOf(t *testing.T, source map[string]any) map[string]any {
	t.Helper()
	rate, ok := source["rate"].(map[string]any)
	if !ok {
		t.Fatalf("source has no rate map: %#v", source["rate"])
	}
	return rate
}

// writeFixture marshals fixture to YAML and writes it as dir's
// sources/limits.yaml, the exact relative path LoadLimits reads.
func writeFixture(t *testing.T, dir string, fixture map[string]any) {
	t.Helper()
	raw, err := yaml.Marshal(fixture)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	full := filepath.Join(dir, "sources")
	if err := os.MkdirAll(full, 0o750); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(filepath.Join(full, "limits.yaml"), raw, 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
}

func TestLoadLimits_SchemaRules(t *testing.T) {
	cases := []limitsCase{
		{
			name: "misspelled key in run is rejected",
			mutate: func(t *testing.T, fixture map[string]any) {
				runSection(t, fixture)["global_concurrencyy"] = 20
			},
			wantErrSubstring: "global_concurrencyy",
		},
		{
			name: "misspelled key in a source is rejected",
			mutate: func(t *testing.T, fixture map[string]any) {
				sourceAt(t, fixture, 0)["hosts"] = "boards-api.greenhouse.io"
			},
			wantErrSubstring: "hosts",
		},
		{
			name: "a board source with no attribution is rejected",
			mutate: func(t *testing.T, fixture map[string]any) {
				delete(sourceAt(t, fixture, 3), "attribution")
			},
			wantErrSubstring: "attribution",
		},
		{
			name: "a host with a scheme and path is rejected",
			mutate: func(t *testing.T, fixture map[string]any) {
				sourceAt(t, fixture, 0)["host"] = "https://example.com/x"
			},
			wantErrSubstring: "host",
		},
		{
			name: "a fifth source key is rejected",
			mutate: func(t *testing.T, fixture map[string]any) {
				sourceAt(t, fixture, 0)["key"] = "indeed"
			},
			wantErrSubstring: "key",
		},
		{
			name: "max_attempts above 5 is rejected",
			mutate: func(t *testing.T, fixture map[string]any) {
				runSection(t, fixture)["max_attempts"] = 6
			},
			wantErrSubstring: "max_attempts",
		},
		{
			name: "excerpt_max_chars below 200 is rejected",
			mutate: func(t *testing.T, fixture map[string]any) {
				runSection(t, fixture)["excerpt_max_chars"] = 100
			},
			wantErrSubstring: "excerpt_max_chars",
		},
		{
			name: "rate.requests below 1 is rejected",
			mutate: func(t *testing.T, fixture map[string]any) {
				rateOf(t, sourceAt(t, fixture, 0))["requests"] = 0
			},
			wantErrSubstring: "requests",
		},
		{
			name: "a zero rate.per is rejected -- zero would mean unlimited",
			mutate: func(t *testing.T, fixture map[string]any) {
				rateOf(t, sourceAt(t, fixture, 0))["per"] = "0s"
			},
			wantErrSubstring: "rate/per",
		},
		{
			name: "a zero request_timeout is rejected -- zero would mean no timeout",
			mutate: func(t *testing.T, fixture map[string]any) {
				runSection(t, fixture)["request_timeout"] = "0s"
			},
			wantErrSubstring: "request_timeout",
		},
		{
			// The substring is the schema's slash-pointer form on purpose.
			// With only task_timeout zeroed, request_timeout stays at 30s,
			// so the pre-existing cross-field rule also fires -- and its
			// message uses the dot form ("run.task_timeout"). Matching the
			// dot form would let this case pass against a loose pattern,
			// which is exactly what review cycle 2 caught: it then pins the
			// cross-field rule rather than the pattern it exists for.
			name: "a zero task_timeout is rejected -- zero would expire every task instantly",
			mutate: func(t *testing.T, fixture map[string]any) {
				runSection(t, fixture)["task_timeout"] = "0ms"
			},
			wantErrSubstring: "/run/task_timeout",
		},
	}

	runLimitsCases(t, cases)
}

func TestLoadLimits_CrossFieldRules(t *testing.T) {
	cases := []limitsCase{
		{
			name: "a duplicate key is rejected",
			mutate: func(t *testing.T, fixture map[string]any) {
				sourceAt(t, fixture, 1)["key"] = "greenhouse"
			},
			wantErrSubstring: "duplicate",
		},
		{
			name: "per_host_concurrency above global_concurrency is rejected",
			mutate: func(t *testing.T, fixture map[string]any) {
				runSection(t, fixture)["per_host_concurrency"] = 25
			},
			wantErrSubstring: "per_host_concurrency",
		},
		{
			name: "request_timeout above task_timeout is rejected",
			mutate: func(t *testing.T, fixture map[string]any) {
				runSection(t, fixture)["request_timeout"] = "3m"
			},
			wantErrSubstring: "request_timeout",
		},
	}

	runLimitsCases(t, cases)
}

// runLimitsCases asserts, for every case, that the unmutated base fixture
// loads cleanly (the positive control) and the mutated fixture is rejected
// naming wantErrSubstring.
func runLimitsCases(t *testing.T, cases []limitsCase) {
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			controlDir := t.TempDir()
			writeFixture(t, controlDir, baseFixture())
			if _, err := LoadLimits(controlDir); err != nil {
				t.Fatalf("LoadLimits(control) = %v, want nil (positive control for %q)", err, tc.name)
			}

			brokenDir := t.TempDir()
			broken := baseFixture()
			tc.mutate(t, broken)
			writeFixture(t, brokenDir, broken)

			_, err := LoadLimits(brokenDir)
			if err == nil {
				t.Fatalf("LoadLimits(broken) = nil, want an error for %q", tc.name)
			}
			if !strings.Contains(err.Error(), tc.wantErrSubstring) {
				t.Errorf("error %q does not mention %q", err.Error(), tc.wantErrSubstring)
			}
		})
	}
}

// TestLoadLimits_ThreeProblemsReportedTogether proves the cross-field
// validator accumulates every problem instead of stopping at the first.
func TestLoadLimits_ThreeProblemsReportedTogether(t *testing.T) {
	fixture := baseFixture()
	sourceAt(t, fixture, 1)["key"] = "greenhouse"
	runSection(t, fixture)["per_host_concurrency"] = 25
	runSection(t, fixture)["request_timeout"] = "3m"

	dir := t.TempDir()
	writeFixture(t, dir, fixture)

	_, err := LoadLimits(dir)
	if err == nil {
		t.Fatal("LoadLimits() = nil, want an error reporting three problems")
	}
	for _, want := range []string{"duplicate", "per_host_concurrency", "request_timeout"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err.Error(), want)
		}
	}
}

func TestLoadLimits_MissingFileNamesPath(t *testing.T) {
	dir := t.TempDir()
	_, err := LoadLimits(dir)
	if err == nil {
		t.Fatal("LoadLimits() = nil for a directory with no limits file, want an error")
	}
	wantPath := filepath.Join(dir, "sources", "limits.yaml")
	if !strings.Contains(err.Error(), wantPath) {
		t.Errorf("error %q does not name the missing path %q", err.Error(), wantPath)
	}
}

func TestLoadLimits_EmptyFileIsAnError(t *testing.T) {
	dir := t.TempDir()
	full := filepath.Join(dir, "sources")
	if err := os.MkdirAll(full, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(full, "limits.yaml"), []byte(""), 0o600); err != nil {
		t.Fatalf("write empty file: %v", err)
	}

	_, err := LoadLimits(dir)
	if err == nil {
		t.Fatal("LoadLimits() = nil for an empty file, want an error")
	}
}

func TestLoadLimits_EmptySourcesListIsAnError(t *testing.T) {
	fixture := baseFixture()
	fixture["sources"] = []any{}

	dir := t.TempDir()
	writeFixture(t, dir, fixture)

	_, err := LoadLimits(dir)
	if err == nil {
		t.Fatal("LoadLimits() = nil for an empty sources list, want an error")
	}
}

func TestLoadLimits_DisabledSourceReportedAsDisabled(t *testing.T) {
	fixture := baseFixture()
	sourceAt(t, fixture, 2)["enabled"] = false

	dir := t.TempDir()
	writeFixture(t, dir, fixture)

	limits, err := LoadLimits(dir)
	if err != nil {
		t.Fatalf("LoadLimits() = %v, want nil", err)
	}

	got, found := limits.Lookup("ashby")
	if !found {
		t.Fatal(`Lookup("ashby") found = false, want true (disabled, not absent)`)
	}
	if got.Enabled {
		t.Error("got.Enabled = true, want false for a source with enabled: false")
	}
}

// TestLoadLimits_SourcesInFileOrder proves Sources() returns every
// configured source in the order sources/limits.yaml declares them
// (not a map's unspecified order), including a disabled one with
// Enabled: false still listed rather than omitted -- what WP03's SSRF
// allowlist and WP09's per-run records both need (review-cycle-1 item 2).
func TestLoadLimits_SourcesInFileOrder(t *testing.T) {
	fixture := baseFixture()
	sourceAt(t, fixture, 2)["enabled"] = false // ashby, third in file order

	dir := t.TempDir()
	writeFixture(t, dir, fixture)

	limits, err := LoadLimits(dir)
	if err != nil {
		t.Fatalf("LoadLimits() = %v, want nil", err)
	}

	got := limits.Sources()
	wantKeys := []string{"greenhouse", "lever", "ashby", "getonbrd"}
	if len(got) != len(wantKeys) {
		t.Fatalf("Sources() returned %d entries, want %d", len(got), len(wantKeys))
	}
	for i, wantKey := range wantKeys {
		if got[i].Key != wantKey {
			t.Errorf("Sources()[%d].Key = %q, want %q (file order)", i, got[i].Key, wantKey)
		}
	}
	if got[2].Enabled {
		t.Error("Sources()[2] (ashby).Enabled = true, want false -- a disabled source must still be listed")
	}

	// Mutating the returned slice must never reach the loaded data: Sources
	// returns a copy, so a second call is unaffected.
	got[0].Key = "mutated"
	again := limits.Sources()
	if again[0].Key != "greenhouse" {
		t.Errorf("Sources() second call = %q after mutating the first call's slice, want unaffected %q",
			again[0].Key, "greenhouse")
	}
}

// TestConvertRun_DurationParseFailureNamesField calls convertRun directly
// (this file is package source, so unexported functions are reachable
// without going through LoadLimits's schema gate) to prove its two
// parse-error branches are reachable and name the offending field --
// review-cycle-1 item 4's "keep and test them directly" option. The
// schema's pattern makes this path unreachable through LoadLimits itself
// (a malformed duration string never survives schema validation), so this
// is deliberately a lower-level test of convertRun's own contract.
func TestConvertRun_DurationParseFailureNamesField(t *testing.T) {
	r := rawRun{
		GlobalConcurrency:  20,
		PerHostConcurrency: 5,
		RequestTimeout:     "not-a-duration",
		TaskTimeout:        "2m",
		MaxAttempts:        3,
		ExcerptMaxChars:    1200,
		UserAgentContact:   "hola@techlatam.dev",
	}

	_, errs := convertRun(r)
	if len(errs) != 1 {
		t.Fatalf("convertRun() = %d errors, want 1: %v", len(errs), errs)
	}
	if !strings.Contains(errs[0], "request_timeout") {
		t.Errorf("error %q does not name request_timeout", errs[0])
	}
}

// TestConvertSources_DurationParseFailureNamesSource is the sibling of the
// test above: convertSources parses rate.per, and that branch is reachable
// and named for the same reason convertRun's is. Like its sibling, the
// schema's pattern makes the path unreachable through LoadLimits, so this
// exercises convertSources' own contract directly (review cycle 2's note).
func TestConvertSources_DurationParseFailureNamesSource(t *testing.T) {
	raw := []rawSource{{
		Key:     "greenhouse",
		Kind:    "ats",
		Host:    "boards-api.greenhouse.io",
		Rate:    rawRate{Requests: 10, Per: "not-a-duration"},
		Enabled: true,
	}}

	v := &limitsValidator{}
	_, _ = convertSources(raw, v)

	if len(v.errs) != 1 {
		t.Fatalf("convertSources() = %d errors, want 1: %v", len(v.errs), v.errs)
	}
	if !strings.Contains(v.errs[0], "greenhouse") || !strings.Contains(v.errs[0], "rate.per") {
		t.Errorf("error %q does not name both the source and rate.per", v.errs[0])
	}
}

func TestLoadLimits_LookupUnknownKeyNotFound(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir, baseFixture())

	limits, err := LoadLimits(dir)
	if err != nil {
		t.Fatalf("LoadLimits() = %v, want nil", err)
	}

	if _, found := limits.Lookup("indeed"); found {
		t.Error(`Lookup("indeed") found = true, want false for an unconfigured key`)
	}
}

// TestLoadLimits_SampleValuesByValue asserts the committed sample's loaded
// values explicitly -- never merely "no error" -- per this work package's
// non-negotiable test rule.
func TestLoadLimits_SampleValuesByValue(t *testing.T) {
	limits, err := LoadLimits("../../data-sample")
	if err != nil {
		t.Fatalf("LoadLimits(data-sample) = %v, want nil", err)
	}

	wantRun := RunLimits{
		GlobalConcurrency:  20,
		PerHostConcurrency: 5,
		RequestTimeout:     30 * time.Second,
		TaskTimeout:        2 * time.Minute,
		MaxAttempts:        3,
		ExcerptMaxChars:    1200,
		UserAgentContact:   "hola@techlatam.dev",
	}
	if limits.Run != wantRun {
		t.Errorf("Run = %+v, want %+v", limits.Run, wantRun)
	}

	got, found := limits.Lookup("getonbrd")
	if !found {
		t.Fatal(`Lookup("getonbrd") found = false, want true`)
	}
	wantGetOnBrd := SourceLimit{
		Key:         "getonbrd",
		Kind:        "board",
		Host:        "www.getonbrd.com",
		Rate:        Rate{Requests: 20, Per: 5 * time.Second},
		Attribution: "Get on Board",
		Enabled:     true,
	}
	if got != wantGetOnBrd {
		t.Errorf("Lookup(getonbrd) = %+v, want %+v", got, wantGetOnBrd)
	}
}
