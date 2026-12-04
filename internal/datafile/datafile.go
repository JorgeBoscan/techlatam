// Package datafile validates the curated data files under DATA_DIR against
// their JSON Schemas (ARCHITECTURE §19; contracts/data-files.md).
//
// The entry point is Validate, so WP10's local-foundations gate can invoke
// it via `go test` or `go run` without a dedicated cmd/ binary this mission
// has no other use for.
package datafile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// SchemaByPath maps each curated data file's path, relative to DATA_DIR and
// using forward slashes, to the schema (by name in internal/schema) that
// validates it. The mapping is an explicit table rather than inferred from
// the filename or extension, so a file nobody validates is impossible —
// Validate also fails when a file in DATA_DIR has no entry here.
var SchemaByPath = map[string]string{
	"companies/seed.yaml":           "data/companies/seed",
	"parsing/rules.yaml":            "data/parsing/rules",
	"parsing/red_flags.yaml":        "data/parsing/red_flags",
	"geo/aliases.yaml":              "data/geo/aliases",
	"geo/regions.yaml":              "data/geo/regions",
	"taxonomy/skill_aliases.yaml":   "data/taxonomy/skill_aliases",
	"taxonomy/skill_relations.yaml": "data/taxonomy/skill_relations",
	"scoring/weights.yaml":          "data/scoring/weights",
	"sources/limits.yaml":           "data/sources/limits",
}

// ignoredAtRoot lists files Validate skips rather than treating as an
// unmapped curated data file — documentation, not data.
var ignoredAtRoot = map[string]bool{
	"README.md": true,
}

// Validate walks dir (expected to be DATA_DIR) and validates every file
// against SchemaByPath using v. It reports every problem it finds rather
// than stopping at the first: a file with no schema mapping, a file missing
// from dir that SchemaByPath expects, and any schema validation failure —
// each named by the file's path relative to dir.
func Validate(dir string, v *schema.Validator) error {
	found, errs, walkErr := walkDataDir(dir, v)
	if walkErr != nil {
		return fmt.Errorf("walk %s: %w", dir, walkErr)
	}
	errs = append(errs, missingFileErrors(dir, found)...)

	if len(errs) == 0 {
		return nil
	}
	sort.Slice(errs, func(i, j int) bool { return errs[i].Error() < errs[j].Error() })
	return errors.Join(errs...)
}

// walkDataDir walks dir once, returning which of SchemaByPath's files it
// found and one error per file that either has no schema mapping or fails
// validation.
func walkDataDir(dir string, v *schema.Validator) (found map[string]bool, errs []error, walkErr error) {
	found = make(map[string]bool, len(SchemaByPath))

	walkErr = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if ignoredAtRoot[rel] {
			return nil
		}
		found[rel] = true

		if validateErr := validateMappedFile(path, rel, v); validateErr != nil {
			errs = append(errs, validateErr)
		}
		return nil
	})
	return found, errs, walkErr
}

// validateMappedFile reports a missing-schema error for rel, or validates
// it against its mapped schema.
func validateMappedFile(path, rel string, v *schema.Validator) error {
	name, ok := SchemaByPath[rel]
	if !ok {
		return fmt.Errorf("%s: no schema mapped for this file (add it to datafile.SchemaByPath)", rel)
	}
	return validateFile(path, rel, name, v, true)
}

// missingFileErrors reports every SchemaByPath entry absent from found.
func missingFileErrors(dir string, found map[string]bool) []error {
	var errs []error
	for rel := range SchemaByPath {
		if !found[rel] {
			errs = append(errs, fmt.Errorf("%s: expected file not found under %s", rel, dir))
		}
	}
	return errs
}

// ValidateFile validates the one YAML file at path against the named schema;
// rel is the file's path relative to DATA_DIR, used in every message. YAML is
// round-tripped through encoding/json so the decoded value has the exact Go
// types internal/schema.Validate expects (the output of json.Unmarshal into
// any) rather than yaml.v3's own type conventions.
//
// The files in privateFiles also get the checks in private.go, and their
// errors never show what the file contains. The region check (LATAM and
// worldwide present) is not one of them: only Validate runs it, because a
// loader must be able to read regions that lack one (FR-021).
func ValidateFile(path, rel, name string, v *schema.Validator) error {
	return validateFile(path, rel, name, v, false)
}

// validateFile is ValidateFile, with the region check on when regionCheck is set.
func validateFile(path, rel, name string, v *schema.Validator, regionCheck bool) error {
	// path comes from filepath.WalkDir(dir) over a caller-controlled DATA_DIR
	// (a local directory or CI checkout), never from untrusted user input.
	raw, readErr := os.ReadFile(path) //nolint:gosec // path is from WalkDir(dir), not user input
	if readErr != nil {
		return fmt.Errorf("%s: read: %w", rel, readErr)
	}
	if privateFiles[rel] {
		return validatePrivate(raw, rel, name, v, regionCheck)
	}

	var yamlValue any
	if unmarshalErr := yaml.Unmarshal(raw, &yamlValue); unmarshalErr != nil {
		return fmt.Errorf("%s: parse yaml: %w", rel, unmarshalErr)
	}

	payload, convErr := toPayload(yamlValue)
	if convErr != nil {
		return fmt.Errorf("%s: %w", rel, convErr)
	}
	if validateErr := v.Validate(name, payload); validateErr != nil {
		return fmt.Errorf("%s: %w", rel, validateErr)
	}
	return nil
}

// toPayload converts a decoded YAML value to what json.Unmarshal would give.
func toPayload(yamlValue any) (any, error) {
	jsonBytes, marshalErr := json.Marshal(yamlValue)
	if marshalErr != nil {
		return nil, fmt.Errorf("convert to json: %w", marshalErr)
	}
	var payload any
	if decodeErr := json.Unmarshal(jsonBytes, &payload); decodeErr != nil {
		return nil, fmt.Errorf("decode json: %w", decodeErr)
	}
	return payload, nil
}
