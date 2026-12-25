package recording

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

func validator(t *testing.T) *schema.Validator {
	t.Helper()
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func answer(ids ...uuid.UUID) json.RawMessage {
	type item struct {
		JobID      string  `json:"job_id"`
		Reason     string  `json:"reason"`
		Confidence float64 `json:"confidence"`
	}
	items := make([]item, 0, len(ids))
	for _, id := range ids {
		items = append(items, item{JobID: id.String(), Reason: "r", Confidence: 0.5})
	}
	raw, _ := json.Marshal(map[string]any{"items": items})
	return raw
}

// script is a model that gives these attempts in order, and counts its calls.
func script(atts []Attempt, errs []error) (call func() (Attempt, error), calls *int) {
	n := 0
	return func() (Attempt, error) {
		i := n
		n++
		return atts[i], errs[i]
	}, &n
}

// The service retries only an answer that is not a valid ranking: a provider error or timeout is not retried.
func TestSequence_AProviderErrorEndsTheRunWithoutARetry(t *testing.T) {
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	call, calls := script(
		[]Attempt{{}, {JSON: answer(ids...)}},
		[]error{errors.New("openrouter: the call timed out"), nil},
	)
	out := Sequence(call, validator(t), ids)
	if *calls != 1 || !out.Failed() || len(out.Attempts) != 1 ||
		out.Attempts[0].Error != "openrouter: the call timed out" {
		t.Errorf("%d calls, failed %v, attempts %+v", *calls, out.Failed(), out.Attempts)
	}
}

func TestSequence_AnInvalidAnswerIsRetriedOnce(t *testing.T) {
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	invalid := Attempt{JSON: json.RawMessage(`{"items":[]}`)}
	call, calls := script([]Attempt{invalid, {JSON: answer(ids[1], ids[0])}}, []error{nil, nil})
	out := Sequence(call, validator(t), ids)
	if *calls != 2 || out.Failed() || out.FirstValid || out.Attempts[0].Error != ErrInvalidOutput ||
		out.Attempts[1].Error != "" {
		t.Errorf(
			"%d calls, failed %v, first valid %v, attempts %+v",
			*calls,
			out.Failed(),
			out.FirstValid,
			out.Attempts,
		)
	}
	call, calls = script([]Attempt{invalid, invalid, {JSON: answer(ids...)}}, []error{nil, nil, nil})
	if out = Sequence(call, validator(t), ids); *calls != 2 || !out.Failed() || len(out.Attempts) != 2 {
		t.Errorf("two invalid answers: %d calls, failed %v", *calls, out.Failed())
	}
}

// A replay of a recorded run gives the same outcome as the run had.
func TestReplay_RecordedAttemptsReplayInOrder(t *testing.T) {
	ids := []uuid.UUID{uuid.New()}
	atts := []Attempt{
		{JSON: json.RawMessage(`{"items":[]}`), Error: ErrInvalidOutput},
		{JSON: answer(ids...)},
	}
	if out := Sequence(NewReplay(atts).Next, validator(t), ids); out.Failed() || out.FirstValid {
		t.Errorf("replay of an invalid-then-valid run: failed %v, first valid %v", out.Failed(), out.FirstValid)
	}
	timeout := []Attempt{{Error: "openrouter: the call timed out"}, {JSON: answer(ids...)}}
	if out := Sequence(NewReplay(timeout).Next, validator(t), ids); !out.Failed() || len(out.Attempts) != 1 {
		t.Errorf("replay of a provider error: failed %v, %d attempts", out.Failed(), len(out.Attempts))
	}
	if out := Sequence(NewReplay(nil).Next, validator(t), ids); !out.Failed() {
		t.Error("a replay with no answers did not fail")
	}
}

func seed(t *testing.T, root string, m Manifest, personas []string, repeats int) {
	t.Helper()
	if err := WriteManifest(root, m); err != nil {
		t.Fatal(err)
	}
	for _, p := range personas {
		for n := 1; n <= repeats; n++ {
			run := Run{JobIDs: []string{"a", "b"}, Attempts: []Attempt{{JSON: json.RawMessage(`{}`)}}}
			if err := WriteRun(root, m.Model, RunName(p, n), run); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func manifest() Manifest {
	return Manifest{
		Model:    "a/b",
		Recorded: "2026-12-24",
		Effort:   "none",
		Repeats:  3,
		Pool:     PoolRules,
		Fixtures: "frozen",
	}
}

func TestLoad_ACompleteRecordingLoads(t *testing.T) {
	root := t.TempDir()
	seed(t, root, manifest(), []string{"p1", "p2"}, 3)
	got, err := Load(root, "a/b", "none", []string{"p1", "p2"}, 0)
	if err != nil || len(got.Runs["p1"]) != 3 || len(got.Runs["p2"]) != 3 || got.Manifest.Recorded != "2026-12-24" {
		t.Fatalf("Load = %+v, %v", got, err)
	}
	if _, err = os.Stat(filepath.Join(root, "a__b", "p1#3.json")); err != nil {
		t.Errorf("a third repeat is not <persona>#3.json: %v", err)
	}
}

// Every persona x repeat file must be there: a recording with a file missing is not averaged over what is left.
func TestLoad_AnIncompleteRecordingIsAbsent(t *testing.T) {
	root := t.TempDir()
	seed(t, root, manifest(), []string{"p1", "p2"}, 3)
	if err := os.Remove(filepath.Join(root, "a__b", "p2#2.json")); err != nil {
		t.Fatal(err)
	}
	_, err := Load(root, "a/b", "none", []string{"p1", "p2"}, 0)
	if AbsentReason(err) != ReasonIncomplete {
		t.Errorf("err = %v, want absent (incomplete)", err)
	}
	// Repeats of one persona must hold the same job ids.
	root = t.TempDir()
	seed(t, root, manifest(), []string{"p1"}, 3)
	other := Run{JobIDs: []string{"b", "a"}, Attempts: []Attempt{{}}}
	if err = WriteRun(root, "a/b", "p1#2", other); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(root, "a/b", "none", []string{"p1"}, 0); AbsentReason(err) != ReasonIncomplete {
		t.Errorf("repeats with different job ids: err = %v", err)
	}
}

func TestLoad_AbsentReasons(t *testing.T) {
	root := t.TempDir()
	seed(t, root, manifest(), []string{"p1"}, 3)
	labelled := manifest()
	labelled.Pool = PoolLabelled
	labelledRoot := t.TempDir()
	seed(t, labelledRoot, labelled, []string{"p1"}, 3)
	for _, c := range []struct {
		name, root, model, effort, reason string
	}{
		{"no folder", t.TempDir(), "a/b", "none", ReasonNone},
		{"another model", root, "a/c", "none", ReasonNone}, // its folder is another folder
		{"other effort", root, "a/b", "high", ReasonOtherEffort},
		{"other pool", labelledRoot, "a/b", "none", ReasonOtherPool},
	} {
		_, err := Load(c.root, c.model, c.effort, []string{"p1"}, 0)
		if got := AbsentReason(err); got != c.reason {
			t.Errorf("%s: reason %q, want %q (%v)", c.name, got, c.reason, err)
		}
	}
	// A manifest naming another model than its folder is "other model".
	m := manifest()
	m.Model = "a/other"
	raw, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(root, "a__b", "manifest.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root, "a/b", "none", []string{"p1"}, 0); AbsentReason(err) != ReasonOtherModel {
		t.Errorf("err = %v, want other model", err)
	}
}

func TestLoad_ADamagedFileIsAnErrorNotAbsence(t *testing.T) {
	root := t.TempDir()
	seed(t, root, manifest(), []string{"p1"}, 1)
	if err := os.WriteFile(filepath.Join(root, "a__b", "manifest.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(root, "a/b", "none", []string{"p1"}, 0)
	if err == nil || AbsentReason(err) != "" {
		t.Errorf("err = %v, want a real error", err)
	}
}
