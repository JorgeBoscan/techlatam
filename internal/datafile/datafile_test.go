package datafile_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/datafile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const sampleDir = "../../data-sample"

// mutation describes one way to corrupt a committed sample so that
// Validate must detect it. Each case targets one of the eight files, so the
// tables below are non-vacuous over every file this mission owns.
type mutation struct {
	name string
	// apply mutates a fresh copy of the sample's decoded value in place and
	// returns a substring the resulting error must contain (e.g. the
	// removed field's name), or "" to only assert an error occurred.
	apply func(t *testing.T, v any) (wantSubstring string)
}

func newValidator(t *testing.T) *schema.Validator {
	t.Helper()
	v, err := schema.New()
	if err != nil {
		t.Fatalf("schema.New() = %v, want nil", err)
	}
	return v
}

// TestValidate_CommittedSamplesPass is the positive control: every committed
// sample under data-sample validates against its mapped schema, and no file
// is missing or unmapped. A validator that accepts everything would also
// pass this test, which is exactly why TestValidate_Mutations below exists.
func TestValidate_CommittedSamplesPass(t *testing.T) {
	v := newValidator(t)
	if err := datafile.Validate(os.DirFS(sampleDir), v); err != nil {
		t.Fatalf("Validate(%s) = %v, want nil", sampleDir, err)
	}
}

// TestSchemaByPath_MatchesArchitectureList pins SchemaByPath's keys to
// ARCHITECTURE §19's exact file list, so a sample added at an unexpected
// path (or a mapping entry that drifts from the real file layout) is caught
// rather than silently never exercised.
//
// "sources/limits.yaml" (v0-02-ingestion's WP02) is in SchemaByPath below
// but §19's list does not mention it yet; updating that doc is WP11's.
func TestSchemaByPath_MatchesArchitectureList(t *testing.T) {
	want := []string{
		"companies/seed.yaml",
		"parsing/rules.yaml",
		"parsing/red_flags.yaml",
		"geo/aliases.yaml",
		"geo/regions.yaml",
		"taxonomy/skill_aliases.yaml",
		"taxonomy/skill_relations.yaml",
		"scoring/weights.yaml",
		"sources/limits.yaml",
	}
	sort.Strings(want)

	got := make([]string, 0, len(datafile.SchemaByPath))
	for rel := range datafile.SchemaByPath {
		got = append(got, rel)
	}
	sort.Strings(got)

	if len(got) != len(want) {
		t.Fatalf("SchemaByPath has %d entries, want %d: got %v", len(got), len(want), got)
	}
	for i, rel := range want {
		if got[i] != rel {
			t.Errorf("SchemaByPath[%d] = %q, want %q", i, got[i], rel)
		}
	}

	for _, rel := range want {
		if _, err := os.Stat(filepath.Join(sampleDir, rel)); err != nil {
			t.Errorf("sample file %s does not exist: %v", rel, err)
		}
	}
}

// decodeYAML loads a committed sample into a generic value using the same
// yaml->json round trip Validate uses, so a mutation applied to the decoded
// value and re-marshaled to YAML exercises the identical code path.
func decodeYAML(t *testing.T, path string) any {
	t.Helper()
	// path is always built from sampleDir or t.TempDir() in this test file,
	// never from untrusted input.
	raw, err := os.ReadFile(path) //nolint:gosec // path is test-controlled, not user input
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var v any
	if err := yaml.Unmarshal(raw, &v); err != nil {
		t.Fatalf("parse yaml %s: %v", path, err)
	}
	return v
}

// writeYAML marshals v back to YAML at path, creating parent directories as
// needed.
func writeYAML(t *testing.T, path string, v any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir for %s: %v", path, err)
	}
	raw, err := yaml.Marshal(v)
	if err != nil {
		t.Fatalf("marshal yaml for %s: %v", path, err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// copySampleDir builds a fresh copy of every committed sample under dst, so
// a test that mutates one file never touches the committed fixtures and
// every other file in the directory stays valid.
func copySampleDir(t *testing.T, dst string) {
	t.Helper()
	err := filepath.WalkDir(sampleDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".yaml" {
			return err
		}
		rel, relErr := filepath.Rel(sampleDir, p)
		if relErr != nil {
			return relErr
		}
		writeYAML(t, filepath.Join(dst, rel), decodeYAML(t, p))
		return nil
	})
	if err != nil {
		t.Fatalf("copy %s: %v", sampleDir, err)
	}
}

// firstMapItem returns the first element of a decoded YAML list, failing
// the test if the value isn't a non-empty list of maps — every list-shaped
// sample in this mission is a list of at least one object.
func firstMapItem(t *testing.T, v any) map[string]any {
	t.Helper()
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		t.Fatalf("value is not a non-empty list: %#v", v)
	}
	item, ok := list[0].(map[string]any)
	if !ok {
		t.Fatalf("value[0] is not a map: %#v", list[0])
	}
	return item
}

// firstMapValue returns the first value of a decoded YAML mapping (by
// insertion order is not guaranteed, but yaml.v3 decodes into a regular Go
// map so any single key works for these tests), failing if v isn't a
// non-empty map.
func firstMapValue(t *testing.T, v any) (string, map[string]any) {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok || len(m) == 0 {
		t.Fatalf("value is not a non-empty map: %#v", v)
	}
	for k, val := range m {
		mv, ok := val.(map[string]any)
		if ok {
			return k, mv
		}
	}
	t.Fatalf("no map-valued entry found in %#v", v)
	return "", nil
}

// firstSourceItem drills into sources/limits.yaml's top-level map and
// returns the first element of its "sources" list, failing if the shape
// isn't what the schema requires.
func firstSourceItem(t *testing.T, v any) map[string]any {
	t.Helper()
	root, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("value is not a map: %#v", v)
	}
	return firstMapItem(t, root["sources"])
}

func TestValidate_Mutations_RequiredFieldRemoved(t *testing.T) {
	cases := map[string]mutation{
		"companies/seed.yaml": {
			name: "remove board from first company",
			apply: func(t *testing.T, v any) string {
				delete(firstMapItem(t, v), "board")
				return "board"
			},
		},
		"parsing/rules.yaml": {
			name: "remove pattern from first rule",
			apply: func(t *testing.T, v any) string {
				delete(firstMapItem(t, v), "pattern")
				return "pattern"
			},
		},
		"parsing/red_flags.yaml": {
			name: "remove reason from first red flag",
			apply: func(t *testing.T, v any) string {
				delete(firstMapItem(t, v), "reason")
				return "reason"
			},
		},
		"geo/regions.yaml": {
			name: "remove countries from first region",
			apply: func(t *testing.T, v any) string {
				delete(firstMapItem(t, v), "countries")
				return "countries"
			},
		},
		"taxonomy/skill_relations.yaml": {
			name: "remove weight from first relation",
			apply: func(t *testing.T, v any) string {
				delete(firstMapItem(t, v), "weight")
				return "weight"
			},
		},
		"sources/limits.yaml": {
			name: "remove host from first source",
			apply: func(t *testing.T, v any) string {
				delete(firstSourceItem(t, v), "host")
				return "host"
			},
		},
		// geo/aliases.yaml and taxonomy/skill_aliases.yaml are open
		// dictionaries (alias -> canonical string): the alias keys are
		// data, not named schema fields, so there is no fixed "required
		// field" to delete. Their schema instead requires minProperties: 1
		// (a non-empty map); emptying the map is the generalization of
		// "required content removed" that applies to a dictionary shape.
		"geo/aliases.yaml": {
			name: "empty the alias map",
			apply: func(t *testing.T, v any) string {
				m, ok := v.(map[string]any)
				if !ok {
					t.Fatalf("value is not a map: %#v", v)
				}
				for k := range m {
					delete(m, k)
				}
				return ""
			},
		},
		"taxonomy/skill_aliases.yaml": {
			name: "empty the alias map",
			apply: func(t *testing.T, v any) string {
				m, ok := v.(map[string]any)
				if !ok {
					t.Fatalf("value is not a map: %#v", v)
				}
				for k := range m {
					delete(m, k)
				}
				return ""
			},
		},
		// scoring/weights.yaml's role-family entries are also an open
		// dictionary (component -> weight); emptying one role family's
		// weights is the same generalization.
		"scoring/weights.yaml": {
			name: "empty the first role family's weights",
			apply: func(t *testing.T, v any) string {
				_, inner := firstMapValue(t, v)
				for k := range inner {
					delete(inner, k)
				}
				return ""
			},
		},
	}

	runMutationTable(t, cases)
}

func TestValidate_Mutations_WrongType(t *testing.T) {
	cases := map[string]mutation{
		"companies/seed.yaml": {
			name: "source is a number instead of a string",
			apply: func(t *testing.T, v any) string {
				firstMapItem(t, v)["source"] = 42
				return ""
			},
		},
		"parsing/rules.yaml": {
			name: "lang is not one of en/es/pt",
			apply: func(t *testing.T, v any) string {
				firstMapItem(t, v)["lang"] = "fr"
				return ""
			},
		},
		"parsing/red_flags.yaml": {
			name: "lang is a boolean instead of a string",
			apply: func(t *testing.T, v any) string {
				firstMapItem(t, v)["lang"] = true
				return ""
			},
		},
		"geo/aliases.yaml": {
			name: "alias value is a number instead of a string",
			apply: func(t *testing.T, v any) string {
				m, ok := v.(map[string]any)
				if !ok {
					t.Fatalf("value is not a map: %#v", v)
				}
				for k := range m {
					m[k] = 7
				}
				return ""
			},
		},
		"geo/regions.yaml": {
			name: "countries is a string instead of an array",
			apply: func(t *testing.T, v any) string {
				firstMapItem(t, v)["countries"] = "MX"
				return ""
			},
		},
		"taxonomy/skill_aliases.yaml": {
			name: "alias value is an object instead of a string",
			apply: func(t *testing.T, v any) string {
				m, ok := v.(map[string]any)
				if !ok {
					t.Fatalf("value is not a map: %#v", v)
				}
				for k := range m {
					m[k] = map[string]any{"nested": true}
				}
				return ""
			},
		},
		"taxonomy/skill_relations.yaml": {
			name: "weight is a string instead of a number",
			apply: func(t *testing.T, v any) string {
				firstMapItem(t, v)["weight"] = "high"
				return ""
			},
		},
		"scoring/weights.yaml": {
			name: "a weight is a string instead of a number",
			apply: func(t *testing.T, v any) string {
				_, inner := firstMapValue(t, v)
				for k := range inner {
					inner[k] = "lots"
				}
				return ""
			},
		},
		"sources/limits.yaml": {
			name: "kind is not one of ats/board",
			apply: func(t *testing.T, v any) string {
				firstSourceItem(t, v)["kind"] = "scraper"
				return ""
			},
		},
	}

	runMutationTable(t, cases)
}

// runMutationTable builds, for every (path, mutation) pair, a full fresh
// copy of the committed samples, applies the mutation to just that one
// file, and asserts Validate detects it — naming the mutated file and, when
// the mutation targets a named field, that field.
func runMutationTable(t *testing.T, cases map[string]mutation) {
	if len(cases) != len(datafile.SchemaByPath) {
		t.Fatalf("mutation table covers %d files, want %d (one per SchemaByPath entry)",
			len(cases), len(datafile.SchemaByPath))
	}

	for rel, mut := range cases {
		t.Run(rel+"/"+mut.name, func(t *testing.T) {
			dir := t.TempDir()
			copySampleDir(t, dir)

			target := filepath.Join(dir, rel)
			v := decodeYAML(t, target)
			wantSubstring := mut.apply(t, v)
			writeYAML(t, target, v)

			validator := newValidator(t)
			err := datafile.Validate(os.DirFS(dir), validator)
			if err == nil {
				t.Fatalf("Validate() = nil for mutated %s, want an error", rel)
			}
			if !strings.Contains(err.Error(), rel) {
				t.Errorf("error %q does not name the mutated file %s", err.Error(), rel)
			}
			if wantSubstring != "" && !strings.Contains(err.Error(), wantSubstring) {
				t.Errorf("error %q does not mention %q", err.Error(), wantSubstring)
			}
		})
	}
}

// TestValidate_UnmappedFileFails asserts a file present in DATA_DIR with no
// entry in SchemaByPath fails validation rather than being silently
// skipped — the exact gap an unmapped file would otherwise leave open.
func TestValidate_UnmappedFileFails(t *testing.T) {
	dir := t.TempDir()
	copySampleDir(t, dir)

	extra := filepath.Join(dir, "companies", "extra.yaml")
	if err := os.WriteFile(extra, []byte("foo: bar\n"), 0o600); err != nil {
		t.Fatalf("write extra file: %v", err)
	}

	v := newValidator(t)
	err := datafile.Validate(os.DirFS(dir), v)
	if err == nil {
		t.Fatal("Validate() = nil for a directory with an unmapped file, want an error")
	}
	if !strings.Contains(err.Error(), "companies/extra.yaml") {
		t.Errorf("error %q does not name the unmapped file", err.Error())
	}
}

// TestValidate_MissingFileFails asserts a file SchemaByPath expects but
// DATA_DIR doesn't have is reported, not silently skipped.
func TestValidate_MissingFileFails(t *testing.T) {
	dir := t.TempDir()
	copySampleDir(t, dir)

	missing := filepath.Join(dir, "scoring", "weights.yaml")
	if err := os.Remove(missing); err != nil {
		t.Fatalf("remove %s: %v", missing, err)
	}

	v := newValidator(t)
	err := datafile.Validate(os.DirFS(dir), v)
	if err == nil {
		t.Fatal("Validate() = nil for a directory missing an expected file, want an error")
	}
	if !strings.Contains(err.Error(), "scoring/weights.yaml") {
		t.Errorf("error %q does not name the missing file", err.Error())
	}
}

// TestValidate_YAMLToJSONRoundTrip is a small, direct check on the type
// conversion Validate relies on: yaml.v3 decodes integers as Go int, but
// internal/schema expects the conventions of encoding/json.Unmarshal (e.g.
// json.Number-free float64). If this ever regresses, every numeric field in
// every sample would silently fail type checks.
func TestValidate_YAMLToJSONRoundTrip(t *testing.T) {
	var decoded any
	if err := yaml.Unmarshal([]byte("n: 3\n"), &decoded); err != nil {
		t.Fatalf("yaml.Unmarshal: %v", err)
	}
	jsonBytes, err := json.Marshal(decoded)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var roundTripped any
	if err := json.Unmarshal(jsonBytes, &roundTripped); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	m, ok := roundTripped.(map[string]any)
	if !ok {
		t.Fatalf("round-tripped value is not a map: %#v", roundTripped)
	}
	if _, ok := m["n"].(float64); !ok {
		t.Fatalf("round-tripped n = %#v (%T), want float64", m["n"], m["n"])
	}
}

// TestValidate_WalkError asserts Validate surfaces a filesystem error (e.g.
// a missing DATA_DIR) instead of silently reporting success.
func TestValidate_WalkError(t *testing.T) {
	v := newValidator(t)
	err := datafile.Validate(os.DirFS(filepath.Join(t.TempDir(), "does-not-exist")), v)
	if err == nil {
		t.Fatal("Validate() = nil for a nonexistent directory, want an error")
	}
	if !errors.Is(err, os.ErrNotExist) && !strings.Contains(err.Error(), "walk") {
		t.Errorf("error %q is not a recognizable walk failure", err.Error())
	}
}
