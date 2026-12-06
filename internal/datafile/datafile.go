// Package datafile validates the curated data files in a data folder against
// their JSON Schemas (ARCHITECTURE §19; contracts/data-files.md).
//
// The entry point is Validate, which takes the data folder as an fs.FS (the
// settings/ folder with sites, companies and global, plus geo/, parsing/,
// taxonomy/ and scoring/).
package datafile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// SchemaByPath maps each curated data file's path, relative to the data folder and
// using forward slashes, to the schema (by name in internal/schema) that
// validates it. The mapping is an explicit table rather than inferred from
// the filename or extension, so a file nobody validates is impossible —
// Validate also fails when a file in the data folder has no entry here.
var SchemaByPath = map[string]string{
	"parsing/rules.yaml":            "data/parsing/rules",
	"parsing/red_flags.yaml":        "data/parsing/red_flags",
	"geo/aliases.yaml":              "data/geo/aliases",
	"geo/regions.yaml":              "data/geo/regions",
	"taxonomy/skill_aliases.yaml":   "data/taxonomy/skill_aliases",
	"taxonomy/skill_relations.yaml": "data/taxonomy/skill_relations",
	"scoring/weights.yaml":          "data/scoring/weights",
}

// patternRules covers the settings files, which come in any number of files per folder, and files a data folder
// may not have yet: the skills vocabulary (taxonomy/skills.yaml, v0-17: the parser treats a missing one as no
// vocabulary), its labels and role families (v0-20), and the country-page list (geo/countries.yaml: without it no
// country page has numbers). SchemaByPath is looked up first, then these rules in order.
var patternRules = []patternRule{
	{"settings/global.yaml", "data/settings/global", 1},
	{"settings/sites/*.yaml", "data/settings/site", 1},
	{"settings/companies/*.yaml", "data/settings/company", 0},
	{"taxonomy/skills.yaml", "data/taxonomy/skills", 0},
	{"taxonomy/skill_labels.yaml", "data/taxonomy/skill_labels", 0},
	{"taxonomy/role_families.yaml", "data/taxonomy/role_families", 0},
	{"geo/countries.yaml", "data/geo/countries", 0}, // optional: without it no country page has numbers
}

// patternRule maps every file matching pattern (path.Match syntax, so a "*"
// never crosses a "/") to one schema, and says how many such files must exist.
type patternRule struct {
	pattern string
	schema  string
	min     int
}

// Ignored says whether rel, a slash-separated path in the data folder, is not a
// data file: it has a dot-prefixed segment at any depth (.git, .github, .claude,
// .editorconfig, ...), or it is not a .yaml file (README.md, AGENTS.md, LICENSE,
// notes). Only the path decides, so a caller can drop the file before reading
// it. Every other file is a data file: it needs a schema, and a .yaml file with
// none is an error. A .yml or upper-case .YAML file is not ignored either, so
// Validate fails it and asks for .yaml: a misnamed settings file must not
// vanish. Validate and the settings refresh's fetcher both use this one rule.
func Ignored(rel string) bool { return hasDotSegment(rel) || !yamlLike(rel) }

// yamlLike is true for any spelling of a YAML extension: .yaml, .yml, .YAML, ...
func yamlLike(rel string) bool {
	ext := strings.ToLower(path.Ext(rel))
	return ext == ".yaml" || ext == ".yml"
}

// hasDotSegment is true when any "/"-separated segment of rel starts with ".".
func hasDotSegment(rel string) bool {
	for _, seg := range strings.Split(rel, "/") {
		if strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
}

// schemaFor returns the schema for rel: its exact entry in SchemaByPath, or the
// first pattern rule it matches.
func schemaFor(rel string) (string, bool) {
	if name, ok := SchemaByPath[rel]; ok {
		return name, true
	}
	for _, r := range patternRules {
		if ok, _ := path.Match(r.pattern, rel); ok {
			return r.schema, true
		}
	}
	return "", false
}

// Validate walks fsys (the root of the data folder, a database snapshot or a
// GitHub checkout) and validates every file against SchemaByPath and the
// pattern rules using v. It reports every problem it finds rather than
// stopping at the first: a file with no schema mapping, a required file that
// is missing, and any schema validation failure, each named by the file's
// slash-separated path in fsys.
func Validate(fsys fs.FS, v *schema.Validator) error {
	found, errs, walkErr := walkDataDir(fsys, v)
	if walkErr != nil {
		return fmt.Errorf("walk: %w", walkErr)
	}
	errs = append(errs, missingFileErrors(found)...)

	if len(errs) == 0 {
		return nil
	}
	sort.Slice(errs, func(i, j int) bool { return errs[i].Error() < errs[j].Error() })
	return errors.Join(errs...)
}

// walkDataDir walks fsys once, returning every data file it found and one
// error per file that either has no schema mapping or fails validation.
func walkDataDir(fsys fs.FS, v *schema.Validator) (found []string, errs []error, walkErr error) {
	walkErr = fs.WalkDir(fsys, ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel != "." && hasDotSegment(rel) {
				return fs.SkipDir // a dot-folder: not read, not walked
			}
			return nil
		}
		if Ignored(rel) {
			return nil
		}
		if path.Ext(rel) != ".yaml" {
			errs = append(errs, fmt.Errorf("%s: use .yaml", rel))
			return nil
		}
		found = append(found, rel)
		if checkErr := checkDataFile(fsys, rel, v); checkErr != nil {
			errs = append(errs, checkErr)
		}
		return nil
	})
	return found, errs, walkErr
}

// checkDataFile validates one data file against its schema, or says it has none.
func checkDataFile(fsys fs.FS, rel string, v *schema.Validator) error {
	name, ok := schemaFor(rel)
	if !ok {
		return fmt.Errorf("%s: no schema mapped for this file (add it to datafile.SchemaByPath)", rel)
	}
	return validateFile(fsys, rel, name, v, true)
}

// missingFileErrors reports every SchemaByPath entry absent from found, and
// every pattern rule with fewer matching files than it requires.
func missingFileErrors(found []string) []error {
	have := make(map[string]int, len(found))
	for _, rel := range found {
		have[rel]++
	}
	var errs []error
	for rel := range SchemaByPath {
		if have[rel] == 0 {
			errs = append(errs, fmt.Errorf("%s: expected file not found", rel))
		}
	}
	for _, r := range patternRules {
		n := 0
		for _, rel := range found {
			if ok, _ := path.Match(r.pattern, rel); ok {
				n++
			}
		}
		if n < r.min {
			errs = append(errs, fmt.Errorf("%s: expected at least %d file(s), found %d", r.pattern, r.min, n))
		}
	}
	return errs
}

// ValidateFile validates the one YAML file rel in fsys against the named schema;
// rel is its slash-separated path in fsys, used in every message. YAML is
// round-tripped through encoding/json so the decoded value has the exact Go
// types internal/schema.Validate expects (the output of json.Unmarshal into
// any) rather than yaml.v3's own type conventions.
//
// The files in privateFiles, and every settings file, also get the checks in private.go, and their
// errors never show what the file contains. The region check (LATAM and
// worldwide present) is not one of them: only Validate runs it, because a
// loader must be able to read regions that lack one (FR-021).
func ValidateFile(fsys fs.FS, rel, name string, v *schema.Validator) error {
	return validateFile(fsys, rel, name, v, false)
}

// validateFile is ValidateFile, with the region check on when regionCheck is set.
func validateFile(fsys fs.FS, rel, name string, v *schema.Validator, regionCheck bool) error {
	raw, readErr := fs.ReadFile(fsys, rel)
	if readErr != nil {
		return fmt.Errorf("%s: read: %w", rel, readErr)
	}
	if isPrivate(rel) {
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
