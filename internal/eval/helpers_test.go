package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

const sampleData = "../../data-sample"

// copyData copies the sample data to a temporary folder a test may change.
func copyData(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(sampleData)); err != nil {
		t.Fatal(err)
	}
	return dir
}

// edit replaces text in one data file, and fails when the text is not there exactly once, so a change in the
// sample data cannot turn a test into one that edits nothing.
func edit(t *testing.T, dir, rel, old, replacement string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	raw, err := os.ReadFile(path) //nolint:gosec // a temporary copy of the sample data
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), old) != 1 {
		t.Fatalf("%s: the text to change is not there exactly once", rel)
	}
	edited := []byte(strings.Replace(string(raw), old, replacement, 1))
	//nolint:gosec // a temporary copy of the sample data
	if err := os.WriteFile(path, edited, 0o600); err != nil {
		t.Fatal(err)
	}
}

func load(t *testing.T, dir string) (*parse.Parser, *geo.Gazetteer) {
	t.Helper()
	p, err := parse.Load(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	g, err := geo.Load(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	return p, g
}

func testJobs(t *testing.T) []job {
	t.Helper()
	jobs, err := loadJobs()
	if err != nil {
		t.Fatal(err)
	}
	return jobs
}

// reportFor reads the embedded test set with the data in dir and the given evaluator.
func reportFor(t *testing.T, dir string, ev geo.Evaluator) Report {
	t.Helper()
	p, g := load(t, dir)
	return buildReport(testJobs(t), p, g, ev, "test")
}

// smallReport scores a few jobs of a test's own, with the sample data and the given evaluator.
func smallReport(t *testing.T, jobs []job, ev geo.Evaluator) Report {
	t.Helper()
	p, g := load(t, sampleData)
	return buildReport(jobs, p, g, ev, "test")
}

// lookup is an evaluator that answers from a table: the countries for the first location of a job, or unknown.
// Tests pass it in explicitly, so they hold whatever evaluator geo registers; lookup(nil) answers unknown for every
// job.
func lookup(table map[string][]string) geo.Evaluator {
	return geo.Evaluator{Version: "lookup/1", Evaluate: func(_ *geo.Gazetteer, in geo.Input) geo.Result {
		if len(in.Locations) == 0 || len(table[in.Locations[0]]) == 0 {
			return geo.Result{Eligibility: geo.Eligibility{Status: geo.StatusUnknown}}
		}
		return geo.Result{Eligibility: geo.Eligibility{Status: geo.StatusEligible, Countries: table[in.Locations[0]]}}
	}}
}

// plain is a job with no evidence at all, labelled with the given regions and countries.
func plain(location string, countries, regions []string) job {
	return job{Lang: "en", Title: "x", Locations: []string{location}, Expect: expectation{
		WorkMode: unknownValue, Seniority: unknownValue, Countries: countries, Regions: regions,
	}}
}

// asMap encodes v as JSON and decodes it into a map, as a reader of the file would see it.
func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
