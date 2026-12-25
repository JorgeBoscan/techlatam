// Package recording is the format of a recorded model run (the answers of `make eval-live -record`), its replay and
// the one-call-one-retry sequence the monthly AI run follows. The paid runner writes recordings through it and the
// quality eval (`make eval`) reads them through it, so it imports no HTTP client, no `openrouter` and no AWS code.
//
// A recording holds only the model's answers: the ids of the jobs sent, each attempt's JSON, usage, latency and error
// class. Never the request (prompt, profile), a key or a header (spec C-002).
package recording

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Fixed names inside a model's folder.
const (
	manifestFile = "manifest.json"
	// PoolRules is the F12 candidate list (the person's best 30 rules matches, best first); PoolLabelled is the
	// older comparison pool (every relevant job plus filler, in hashed order).
	PoolRules    = "rules"
	PoolLabelled = "labelled"
)

// Why a recording is not used. Load returns an Absent holding one of these.
const (
	ReasonNone        = "no recording"
	ReasonOtherModel  = "other model"
	ReasonOtherEffort = "other effort"
	ReasonOtherPool   = "other pool"
	ReasonIncomplete  = "incomplete"
)

// Usage is what one call cost. Field names are the ones the recordings have always used.
type Usage struct {
	InputTokens     int
	OutputTokens    int
	CostUSD         float64
	ReasoningTokens int
}

// Attempt is one model call as recorded: the raw answer, its cost and how long it took. Nothing here is personal: the
// fixtures are invented.
type Attempt struct {
	JSON      json.RawMessage `json:"json,omitempty"`
	Usage     Usage           `json:"usage"`
	LatencyMS float64         `json:"latency_ms"`
	Error     string          `json:"error,omitempty"`
}

// Run is one persona ranked once: the fixture job ids in the order they were sent, and every attempt made.
type Run struct {
	JobIDs   []string  `json:"job_ids"`
	Attempts []Attempt `json:"attempts"`
}

// Manifest describes one model's folder: who, when (UTC date), how it was run and on which pool.
type Manifest struct {
	Model    string `json:"model"`
	Recorded string `json:"recorded"`
	Effort   string `json:"effort"`
	Repeats  int    `json:"repeats"`
	Pool     string `json:"pool"`
	Fixtures string `json:"fixtures"`
}

// Absent says a recording cannot be used, and why. It is not a failure: the comparison is left out.
type Absent struct{ Reason string }

func (a Absent) Error() string { return "no usable recording: " + a.Reason }

// ModelDir is the folder of a model's recordings under a recording root: its id with the slash made safe.
func ModelDir(model string) string { return strings.ReplaceAll(model, "/", "__") }

// RunName is the file name (without .json) of a persona's n-th run (n counts from 1).
func RunName(persona string, n int) string {
	if n <= 1 {
		return persona
	}

	return fmt.Sprintf("%s#%d", persona, n)
}

// WriteManifest writes <root>/<model dir>/manifest.json.
func WriteManifest(root string, m Manifest) error {
	return write(filepath.Join(root, ModelDir(m.Model)), manifestFile, m)
}

// WriteRun writes <root>/<model dir>/<name>.json.
func WriteRun(root, model, name string, r Run) error {
	return write(filepath.Join(root, ModelDir(model)), name+".json", r)
}

func write(dir, name string, v any) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}

	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(dir, name), append(raw, '\n'), 0o600)
}

// ReadManifest reads a model's manifest; a folder without one is Absent (no recording).
func ReadManifest(root, model string) (Manifest, error) {
	var m Manifest
	if err := read(filepath.Join(root, ModelDir(model), manifestFile), &m); err != nil {
		return Manifest{}, err
	}

	return m, nil
}

// ReadRun reads one run file; a missing file is Absent (incomplete).
func ReadRun(root, model, name string) (Run, error) {
	var r Run
	if err := read(filepath.Join(root, ModelDir(model), name+".json"), &r); err != nil {
		var a Absent
		if errors.As(err, &a) {
			return Run{}, Absent{ReasonIncomplete}
		}

		return Run{}, err
	}

	return r, nil
}

func read(path string, into any) error {
	raw, err := os.ReadFile(path) //nolint:gosec // path is built from the operator's own flags, never a request value
	if errors.Is(err, os.ErrNotExist) {
		return Absent{ReasonNone}
	}

	if err != nil {
		return err
	}

	if err = json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("recording: %s: %w", filepath.Base(path), err)
	}

	return nil
}
