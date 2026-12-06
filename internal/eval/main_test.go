package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// runIn runs the command with the given data folder and returns its exit code, the report file and what it said.
func runIn(t *testing.T, data string) (code int, report []byte, said string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "report.json")
	var stdout, stderr bytes.Buffer
	code = run([]string{"-data", data, "-out", out}, &stdout, &stderr)
	report, _ = os.ReadFile(out) //nolint:gosec // a file this test just asked for in its own temporary folder
	return code, report, stdout.String() + stderr.String()
}

func TestRun_WritesTheReport(t *testing.T) {
	code, raw, said := runIn(t, sampleData)
	if code != 0 {
		t.Fatalf("exit code %d: %s", code, said)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("the report is not JSON: %v", err)
	}
	evaluator, _ := m["evaluator"].(map[string]any)
	if m["jobs_are_invented"] != true || evaluator["name"] != "geo.Current()" || evaluator["version"] == "" {
		t.Errorf("the report does not say the jobs are invented and which evaluator answered: %v", evaluator)
	}
	speed, _ := m["speed"].(map[string]any)
	if speed["avg_ms_per_job"] == nil || speed["text_bytes"] == nil {
		t.Errorf("no speed in the report: %v", speed)
	}
	if strings.Contains(string(raw), "NaN") {
		t.Error("the report holds NaN")
	}
}

// The command's own entry point (what main calls for `make eval`) writes every number a reader looks for: all four
// features with accuracy and unknown_share, country_accuracy, and every region the sample data defines with precision
// and recall. A null is an answer (nothing to divide by); a missing key is not.
func TestRun_ReportHasEveryField(t *testing.T) {
	code, raw, said := runIn(t, sampleData)
	if code != 0 {
		t.Fatalf("exit code %d: %s", code, said)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("the report is not JSON: %v", err)
	}
	if _, ok := m["country_accuracy"]; !ok {
		t.Error("no country_accuracy")
	}
	features, _ := m["features"].(map[string]any)
	for _, name := range []string{"work_mode", "seniority", "salary", "red_flags"} {
		f, ok := features[name].(map[string]any)
		if !ok {
			t.Errorf("no feature %q", name)
			continue
		}
		for _, key := range []string{"accuracy", "unknown_share"} {
			if _, ok := f[key]; !ok {
				t.Errorf("feature %q has no %s", name, key)
			}
		}
	}
	wantRegions := expectedRegions(t)
	regions, _ := m["regions"].([]any)
	got := map[string]bool{}
	for _, r := range regions {
		region, _ := r.(map[string]any)
		name, _ := region["name"].(string)
		got[name] = true
		for _, key := range []string{"precision", "recall"} {
			if _, ok := region[key]; !ok {
				t.Errorf("region %q has no %s", name, key)
			}
		}
	}
	for name := range wantRegions {
		if !got[name] {
			t.Errorf("region %q is not in the report", name)
		}
	}
	for name := range got {
		if !wantRegions[name] {
			t.Errorf("region %q is in the report but neither labelled nor in the data", name)
		}
	}
}

// expectedRegions is every region the report must hold, whatever its in_data value: the regions the test-set labels
// name, and the regions in the sample data's regions.yaml.
func expectedRegions(t *testing.T) map[string]bool {
	t.Helper()
	want := map[string]bool{}
	for _, j := range testJobs(t) {
		for _, name := range j.Expect.Regions {
			want[name] = true
		}
	}
	path := filepath.Join(sampleData, "geo", "regions.yaml")
	raw, err := os.ReadFile(path) //nolint:gosec // the sample data, a fixed path
	if err != nil {
		t.Fatal(err)
	}
	var defined []struct {
		Name string `yaml:"name"`
	}
	if err := yaml.Unmarshal(raw, &defined); err != nil {
		t.Fatal(err)
	}
	for _, r := range defined {
		want[r.Name] = true
	}
	return want
}

// The report is counts and ratios: it never holds a title or a description.
func TestRun_ReportHoldsNoJobText(t *testing.T) {
	_, raw, _ := runIn(t, sampleData)
	if len(raw) == 0 {
		t.Fatal("no report")
	}
	for i, j := range testJobs(t) {
		for _, text := range []string{j.Title, j.Text} {
			if strings.Contains(string(raw), text) {
				t.Errorf("the report holds text from job %d", i+1)
			}
		}
	}
}

func TestRun_BadStartExitsWithTwoAndQuotesNoFile(t *testing.T) {
	const marker = "SECRET-PATTERN-MARKER"
	dir := copyData(t)
	edit(t, dir, "parsing/rules.yaml", "(?i)fully remote", "(?i)("+marker)

	code, _, said := runIn(t, dir)
	if code != 2 { // the number itself, not the constant: a scheduler reads it
		t.Errorf("exit code %d, want 2", code)
	}
	if strings.Contains(said, marker) {
		t.Error("the error quotes the data file")
	}
	if !strings.Contains(said, "rules.yaml") {
		t.Errorf("the error does not name the file: %q", said)
	}

	if code := run(nil, &bytes.Buffer{}, &bytes.Buffer{}); code != 2 {
		t.Errorf("missing -data: exit code %d, want 2", code)
	}
	if code := run([]string{"-nope"}, &bytes.Buffer{}, &bytes.Buffer{}); code != 2 {
		t.Errorf("unknown flag: exit code %d, want 2", code)
	}
}

// The test set: three languages, unknown and restricted jobs, several regions.
func TestTestSet_Coverage(t *testing.T) {
	jobs := testJobs(t)
	langs, regions := map[string]bool{}, map[string]bool{}
	var unknown, restricted bool
	for _, j := range jobs {
		langs[j.Lang] = true
		for _, r := range j.Expect.Regions {
			regions[r] = true
		}
		unknown = unknown || len(j.Expect.Countries)+len(j.Expect.Regions) == 0 && len(j.Expect.RedFlags) == 0
		restricted = restricted || len(j.Expect.RedFlags) > 0
	}
	if len(langs) != 3 || len(regions) < 3 || !unknown || !restricted {
		t.Errorf(
			"languages %v, regions %v, unknown %v, restricted %v",
			langs,
			slices.Sorted(maps.Keys(regions)),
			unknown,
			restricted,
		)
	}
}

// Without -out the report goes to .eval/latest.json, as `make eval` does.
func TestRun_DefaultOut(t *testing.T) {
	data, err := filepath.Abs(sampleData)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if code := run([]string{"-data", data}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("exit code %d, want 0", code)
	}
	if _, err := os.Stat(".eval/latest.json"); err != nil {
		t.Errorf("default report: %v", err)
	}
}
