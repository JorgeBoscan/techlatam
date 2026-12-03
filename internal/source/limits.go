package source

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// schemaName is this file's entry in internal/schema's registry, matching
// internal/datafile.SchemaByPath's "sources/limits.yaml" mapping.
const schemaName = "data/sources/limits"

// limitsRelPath is sources/limits.yaml's path relative to DATA_DIR
// (contracts/sources-limits.md); LoadLimits reads no other environment
// key.
const limitsRelPath = "sources/limits.yaml"

// Rate is a requests-per-interval rate limit.
type Rate struct {
	Requests int
	Per      time.Duration
}

// RunLimits are the run-wide bounds every source task respects
// (contracts/sources-limits.md).
type RunLimits struct {
	GlobalConcurrency  int
	PerHostConcurrency int
	RequestTimeout     time.Duration
	TaskTimeout        time.Duration
	MaxAttempts        int
	ExcerptMaxChars    int
	UserAgentContact   string
}

// SourceLimit is one configured source's limits. Attribution is empty for
// an ats source; a board source always has one (PRD §8.3).
type SourceLimit struct {
	Key         string
	Kind        string
	Host        string
	Rate        Rate
	Attribution string
	Enabled     bool
}

// Limits is the read-only result of loading sources/limits.yaml: the
// run-wide bounds plus one SourceLimit per configured source, in the
// order the file declares them. Nothing mutates it after LoadLimits
// returns -- there is no setter, Sources returns a copy, and every field
// is a value type, so a caller cannot reach back into the loaded data and
// change it mid-run.
//
// File order is kept (rather than ranging a map) because two downstream
// work packages derive a non-hardcoded list from it: WP03's SSRF
// allowlist (every enabled source's host) and WP09's per-run records
// (one row per enabled source, written before any task runs). Both would
// otherwise need to hardcode the four source keys, against AGENTS.md's
// "no hardcoded lists" rule and duplicating C-001 out of the data file.
type Limits struct {
	Run     RunLimits
	sources []SourceLimit
	index   map[string]int
}

// rawLimits mirrors sources/limits.yaml's exact shape, decoded before
// durations are parsed and cross-field rules are checked.
type rawLimits struct {
	Run     rawRun      `yaml:"run"`
	Sources []rawSource `yaml:"sources"`
}

type rawRun struct {
	GlobalConcurrency  int    `yaml:"global_concurrency"`
	PerHostConcurrency int    `yaml:"per_host_concurrency"`
	RequestTimeout     string `yaml:"request_timeout"`
	TaskTimeout        string `yaml:"task_timeout"`
	MaxAttempts        int    `yaml:"max_attempts"`
	ExcerptMaxChars    int    `yaml:"excerpt_max_chars"`
	UserAgentContact   string `yaml:"user_agent_contact"`
}

type rawSource struct {
	Key         string  `yaml:"key"`
	Kind        string  `yaml:"kind"`
	Host        string  `yaml:"host"`
	Rate        rawRate `yaml:"rate"`
	Attribution string  `yaml:"attribution"`
	Enabled     bool    `yaml:"enabled"`
}

type rawRate struct {
	Requests int    `yaml:"requests"`
	Per      string `yaml:"per"`
}

// limitsValidator accumulates every problem buildLimits finds instead of
// stopping at the first, mirroring internal/config's validator.
type limitsValidator struct {
	errs []string
}

// Lookup returns the configured limit for key and whether that key is
// configured at all. A disabled source is still found, with its
// SourceLimit.Enabled set to false -- never silently promoted to enabled
// and never reported as absent (contracts/sources-limits.md "Loader
// obligations").
func (l Limits) Lookup(key string) (SourceLimit, bool) {
	i, ok := l.index[key]
	if !ok {
		return SourceLimit{}, false
	}
	return l.sources[i], true
}

// Sources returns every configured source's limit, in the order
// sources/limits.yaml declares them -- including a disabled one, with its
// Enabled field set to false, so a caller can still account for it (e.g.
// WP09's "every enabled source has a row, including one that never
// answered" needs to see every source to filter, not just the enabled
// ones). The slice is a copy: mutating it never reaches the loaded data.
func (l Limits) Sources() []SourceLimit {
	out := make([]SourceLimit, len(l.sources))
	copy(out, l.sources)
	return out
}

// LoadLimits reads <dir>/sources/limits.yaml, validates it against
// schemas/data/sources/limits.json, applies the cross-field rules the
// schema cannot express, and returns the typed, read-only limits every
// source task respects. A missing or empty file is an error naming the
// path -- never an empty Limits a caller could mistake for "no limits"
// (contracts/sources-limits.md).
func LoadLimits(dir string) (Limits, error) {
	path := filepath.Join(dir, limitsRelPath)
	raw, err := readLimitsFile(path)
	if err != nil {
		return Limits{}, err
	}

	if err := validateLimitsSchema(path, raw); err != nil {
		return Limits{}, err
	}

	var decoded rawLimits
	if err := yaml.Unmarshal(raw, &decoded); err != nil {
		return Limits{}, fmt.Errorf("source limits %s: parse yaml: %w", path, err)
	}

	return buildLimits(path, decoded)
}

// readLimitsFile reads path, failing with a message naming it when it is
// missing or empty rather than returning zero bytes that would decode into
// an empty, falsely "successful" Limits.
func readLimitsFile(path string) ([]byte, error) {
	// path is built from a caller-controlled DATA_DIR (a local directory or
	// CI checkout), never from untrusted user input.
	raw, err := os.ReadFile(path) //nolint:gosec // path is built from DATA_DIR, not user input
	if err != nil {
		return nil, fmt.Errorf("source limits %s: %w", path, err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, fmt.Errorf("source limits %s: file is empty", path)
	}
	return raw, nil
}

// validateLimitsSchema round-trips raw's YAML through JSON (yaml.v3 decodes
// integers as Go int, but internal/schema expects encoding/json.Unmarshal's
// conventions -- the same conversion internal/datafile.Validate performs)
// and validates the result against schemaName.
func validateLimitsSchema(path string, raw []byte) error {
	var yamlValue any
	if unmarshalErr := yaml.Unmarshal(raw, &yamlValue); unmarshalErr != nil {
		return fmt.Errorf("source limits %s: parse yaml: %w", path, unmarshalErr)
	}
	jsonBytes, marshalErr := json.Marshal(yamlValue)
	if marshalErr != nil {
		return fmt.Errorf("source limits %s: convert to json: %w", path, marshalErr)
	}
	var payload any
	if decodeErr := json.Unmarshal(jsonBytes, &payload); decodeErr != nil {
		return fmt.Errorf("source limits %s: decode json: %w", path, decodeErr)
	}

	v, newErr := schema.New()
	if newErr != nil {
		return fmt.Errorf("source limits %s: load schemas: %w", path, newErr)
	}
	if validateErr := v.Validate(schemaName, payload); validateErr != nil {
		return fmt.Errorf("source limits %s: %w", path, validateErr)
	}
	return nil
}

// buildLimits converts decoded into typed Limits, applying every
// cross-field rule the schema cannot express (internal/config's
// accumulating-validator pattern) and reporting every problem found, not
// just the first.
func buildLimits(path string, decoded rawLimits) (Limits, error) {
	v := &limitsValidator{}

	run, runErrs := convertRun(decoded.Run)
	v.errs = append(v.errs, runErrs...)

	sources, index := convertSources(decoded.Sources, v)

	checkConcurrency(run, v)
	checkTimeouts(run, v)

	if len(v.errs) > 0 {
		return Limits{}, fmt.Errorf("source limits %s: %s", path, strings.Join(v.errs, "; "))
	}
	return Limits{Run: run, sources: sources, index: index}, nil
}

func (v *limitsValidator) add(format string, args ...any) {
	v.errs = append(v.errs, fmt.Sprintf(format, args...))
}

// convertRun parses r's duration strings, returning every parse failure
// found rather than stopping at the first.
func convertRun(r rawRun) (RunLimits, []string) {
	var errs []string

	reqTimeout, err := time.ParseDuration(r.RequestTimeout)
	if err != nil {
		errs = append(errs, fmt.Sprintf("run.request_timeout: %v", err))
	}
	taskTimeout, err := time.ParseDuration(r.TaskTimeout)
	if err != nil {
		errs = append(errs, fmt.Sprintf("run.task_timeout: %v", err))
	}

	return RunLimits{
		GlobalConcurrency:  r.GlobalConcurrency,
		PerHostConcurrency: r.PerHostConcurrency,
		RequestTimeout:     reqTimeout,
		TaskTimeout:        taskTimeout,
		MaxAttempts:        r.MaxAttempts,
		ExcerptMaxChars:    r.ExcerptMaxChars,
		UserAgentContact:   r.UserAgentContact,
	}, errs
}

// convertSources converts each raw source in file order, rejecting a
// duplicate key. A host that is not a bare hostname is the schema
// pattern's job alone (its own belt-and-braces home -- see the removed
// isBareHostname in this file's history): the schema is strictly the
// stricter of the two checks a Go-side re-check could offer, so a second
// check here would only ever be weaker, never additional protection.
func convertSources(raw []rawSource, v *limitsValidator) ([]SourceLimit, map[string]int) {
	sources := make([]SourceLimit, 0, len(raw))
	index := make(map[string]int, len(raw))
	for _, rs := range raw {
		if _, exists := index[rs.Key]; exists {
			v.add("sources: duplicate key %q", rs.Key)
			continue
		}

		per, err := time.ParseDuration(rs.Rate.Per)
		if err != nil {
			v.add("sources[%s].rate.per: %v", rs.Key, err)
		}

		index[rs.Key] = len(sources)
		sources = append(sources, SourceLimit{
			Key:         rs.Key,
			Kind:        rs.Kind,
			Host:        rs.Host,
			Rate:        Rate{Requests: rs.Rate.Requests, Per: per},
			Attribution: rs.Attribution,
			Enabled:     rs.Enabled,
		})
	}
	return sources, index
}

// checkConcurrency rejects a per-host cap above the global one, which
// would be meaningless and signals a mistake.
func checkConcurrency(run RunLimits, v *limitsValidator) {
	if run.PerHostConcurrency > run.GlobalConcurrency {
		v.add("run.per_host_concurrency (%d) must not exceed run.global_concurrency (%d)",
			run.PerHostConcurrency, run.GlobalConcurrency)
	}
}

// checkTimeouts rejects a request timeout that could outlive its task.
func checkTimeouts(run RunLimits, v *limitsValidator) {
	if run.RequestTimeout > run.TaskTimeout {
		v.add("run.request_timeout (%s) must not exceed run.task_timeout (%s)",
			run.RequestTimeout, run.TaskTimeout)
	}
}
