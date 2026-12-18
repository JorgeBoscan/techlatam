package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/geo"
)

// runRelease runs the command with -release and returns the full report and the release file.
func runRelease(t *testing.T) (full, release []byte) {
	t.Helper()
	dir := t.TempDir()
	out, rel := filepath.Join(dir, "full.json"), filepath.Join(dir, "evals", "9.9.9.json")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-data", sampleData, "-out", out, "-release", rel}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d: %s%s", code, stdout.String(), stderr.String())
	}
	full, _ = os.ReadFile(out)    //nolint:gosec // a file this test just asked for in its own temporary folder
	release, _ = os.ReadFile(rel) //nolint:gosec // a file this test just asked for in its own temporary folder
	return full, release
}

// The release file is what gets committed: no speed (wall-clock), the same encoding as the full report, and the
// same bytes on every run.
func TestRelease_HasNoSpeedAndNeverChanges(t *testing.T) {
	full, first := runRelease(t)
	_, second := runRelease(t)
	if !bytes.Equal(first, second) {
		t.Error("two runs wrote different release files")
	}
	if !strings.Contains(string(full), `"speed"`) {
		t.Error("the full report lost its speed")
	}
	if strings.Contains(string(first), `"speed"`) {
		t.Error("the release file holds the speed")
	}
	if !bytes.HasSuffix(first, []byte("}\n")) || !bytes.Contains(first, []byte("\n  \"note\"")) {
		t.Error("the release file is not two-space indented with a trailing newline")
	}
	var fullDoc, relDoc map[string]any
	if json.Unmarshal(full, &fullDoc) != nil || json.Unmarshal(first, &relDoc) != nil {
		t.Fatal("not JSON")
	}
	delete(fullDoc, "speed")
	a, _ := json.Marshal(fullDoc)
	b, _ := json.Marshal(relDoc)
	if !bytes.Equal(a, b) {
		t.Error("the release file differs from the full report in more than the speed")
	}
}

// Every region in the data has a precision and a recall, so a gate on them compares something.
func TestRelease_EveryRegionHasPrecisionAndRecall(t *testing.T) {
	rep := reportFor(t, sampleData, geo.Current())
	for _, r := range rep.Regions {
		if r.Precision == nil || r.Recall == nil {
			t.Errorf("region %s has no precision or recall: the test set must label and predict it", r.Name)
		}
	}
}
