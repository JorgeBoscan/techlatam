// Package schema loads and validates the project's JSON Schemas.
//
// Every schema is embedded (via the schemas package) and compiled once at
// New, so a schema that fails to compile is a build-time defect rather than
// a request-time one.
//
// Validation errors never include the offending value: they name the
// schema, the JSON pointer to the failing field and the rule that failed,
// never the content. Some schemas (cv_content.v1, contact.v1, profile.v1)
// may carry personal data in transit, and an error report containing that
// data is exactly what the charter forbids ("not in logs, traces, error
// reports or backups").
package schema

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"github.com/JorgeBoscan/techlatam/schemas"
)

// BaseURL is the $id prefix every file under schemas/ declares.
const BaseURL = "https://techlatam.dev/schemas/"

// Validator holds every compiled schema, keyed by name: its path under
// schemas/ with the .json suffix removed (e.g. "cv_content.v1" or
// "mcp/get_job.output").
type Validator struct {
	compiled map[string]*jsonschema.Schema
}

// FieldError describes one failed validation rule without ever echoing the
// value that failed it.
type FieldError struct {
	// Pointer is the JSON pointer to the failing field, e.g. "/roles/0/email".
	Pointer string
	// Rule is a human-readable description of the rule that failed, built
	// only from schema metadata (field names, keyword names, bounds) — never
	// from the instance value.
	Rule string
}

// ValidationError aggregates every FieldError found while validating one
// payload against one named schema.
type ValidationError struct {
	Schema string
	Fields []*FieldError
}

// New compiles every embedded schema, failing with the name of the first
// one that does not compile.
func New() (*Validator, error) {
	names, docs, err := loadDocs()
	if err != nil {
		return nil, err
	}

	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()

	for _, name := range names {
		if err := compiler.AddResource(BaseURL+name+".json", docs[name]); err != nil {
			return nil, fmt.Errorf("schema %s: add resource: %w", name, err)
		}
	}

	compiled := make(map[string]*jsonschema.Schema, len(names))
	for _, name := range names {
		sch, err := compiler.Compile(BaseURL + name + ".json")
		if err != nil {
			return nil, fmt.Errorf("schema %s: compile: %w", name, err)
		}
		compiled[name] = sch
	}

	return &Validator{compiled: compiled}, nil
}

// loadDocs reads and decodes every *.json file embedded in schemas.FS, keyed
// by its path relative to schemas/ with the .json suffix removed.
func loadDocs() (names []string, docs map[string]any, err error) {
	docs = make(map[string]any)
	walkErr := fs.WalkDir(schemas.FS, ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		raw, readErr := schemas.FS.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		var doc any
		if decodeErr := json.Unmarshal(raw, &doc); decodeErr != nil {
			return fmt.Errorf("%s: %w", path, decodeErr)
		}
		name := strings.TrimSuffix(path, ".json")
		docs[name] = doc
		names = append(names, name)
		return nil
	})
	if walkErr != nil {
		return nil, nil, walkErr
	}
	sort.Strings(names)
	return names, docs, nil
}

// Names returns every loaded schema's name, sorted.
func (v *Validator) Names() []string {
	names := make([]string, 0, len(v.compiled))
	for name := range v.compiled {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Validate validates an already-decoded JSON payload (the output of
// encoding/json.Unmarshal into `any`) against the named schema.
func (v *Validator) Validate(name string, payload any) error {
	sch, ok := v.compiled[name]
	if !ok {
		return fmt.Errorf("schema %s: not loaded", name)
	}
	if err := sch.Validate(payload); err != nil {
		var verr *jsonschema.ValidationError
		if !errors.As(err, &verr) {
			return err
		}
		return newValidationError(name, verr)
	}
	return nil
}

func (e *FieldError) Error() string {
	return fmt.Sprintf("%s: %s", e.Pointer, e.Rule)
}

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Error()
	}
	return fmt.Sprintf("schema %s: %s", e.Schema, strings.Join(parts, "; "))
}

func newValidationError(name string, verr *jsonschema.ValidationError) *ValidationError {
	var fields []*FieldError
	collectFields(verr, &fields)
	return &ValidationError{Schema: name, Fields: fields}
}

// collectFields walks the error tree produced by the validator. A node with
// no causes is a leaf — one real rule violation; a node with causes is a
// container (the library wraps $ref targets and multi-failure groups this
// way) and contributes nothing itself, so only its causes are collected.
func collectFields(verr *jsonschema.ValidationError, out *[]*FieldError) {
	if len(verr.Causes) == 0 {
		*out = append(*out, &FieldError{
			Pointer: toPointer(verr.InstanceLocation),
			Rule:    describeRule(verr.ErrorKind),
		})
		return
	}
	for _, cause := range verr.Causes {
		collectFields(cause, out)
	}
}

// toPointer renders an instance location as a JSON pointer (RFC 6901).
func toPointer(loc []string) string {
	if len(loc) == 0 {
		return "/"
	}
	var sb strings.Builder
	for _, tok := range loc {
		sb.WriteByte('/')
		sb.WriteString(strings.ReplaceAll(strings.ReplaceAll(tok, "~", "~0"), "/", "~1"))
	}
	return sb.String()
}

// describeRule turns a validator ErrorKind into an actionable message built
// only from schema-authored metadata (field names, keyword names, declared
// bounds) — never from the instance value under validation.
func describeRule(k jsonschema.ErrorKind) string {
	describers := []func(jsonschema.ErrorKind) (string, bool){
		describeRequired,
		describeAdditionalProperties,
		describeType,
		describeEnumConst,
		describeLength,
		describeItemCount,
		describeBounds,
		describePatternFormat,
	}
	for _, d := range describers {
		if msg, ok := d(k); ok {
			return msg
		}
	}
	return "failed rule: " + strings.Join(k.KeywordPath(), ".")
}

func describeRequired(k jsonschema.ErrorKind) (string, bool) {
	e, ok := k.(*kind.Required)
	if !ok {
		return "", false
	}
	return "missing required field(s): " + strings.Join(e.Missing, ", "), true
}

func describeAdditionalProperties(k jsonschema.ErrorKind) (string, bool) {
	e, ok := k.(*kind.AdditionalProperties)
	if !ok {
		return "", false
	}
	return "unexpected field(s) not allowed: " + strings.Join(e.Properties, ", "), true
}

func describeType(k jsonschema.ErrorKind) (string, bool) {
	e, ok := k.(*kind.Type)
	if !ok {
		return "", false
	}
	return "wrong type: want " + strings.Join(e.Want, " or "), true
}

func describeEnumConst(k jsonschema.ErrorKind) (string, bool) {
	switch k.(type) {
	case *kind.Enum:
		return "value is not one of the schema's allowed options", true
	case *kind.Const:
		return "value does not match the schema's required constant", true
	default:
		return "", false
	}
}

func describeLength(k jsonschema.ErrorKind) (string, bool) {
	switch e := k.(type) {
	case *kind.MinLength:
		return fmt.Sprintf("string too short: want at least %d character(s)", e.Want), true
	case *kind.MaxLength:
		return fmt.Sprintf("string too long: want at most %d character(s)", e.Want), true
	default:
		return "", false
	}
}

func describeItemCount(k jsonschema.ErrorKind) (string, bool) {
	switch e := k.(type) {
	case *kind.MinItems:
		return fmt.Sprintf("too few items: want at least %d", e.Want), true
	case *kind.MaxItems:
		return fmt.Sprintf("too many items: want at most %d", e.Want), true
	default:
		return "", false
	}
}

func describeBounds(k jsonschema.ErrorKind) (string, bool) {
	switch e := k.(type) {
	case *kind.Minimum:
		return fmt.Sprintf("value below the schema's minimum of %s", e.Want.RatString()), true
	case *kind.Maximum:
		return fmt.Sprintf("value above the schema's maximum of %s", e.Want.RatString()), true
	default:
		return "", false
	}
}

func describePatternFormat(k jsonschema.ErrorKind) (string, bool) {
	switch e := k.(type) {
	case *kind.Pattern:
		return fmt.Sprintf("value does not match the required pattern %s", e.Want), true
	case *kind.Format:
		return fmt.Sprintf("value is not a valid %s", e.Want), true
	default:
		return "", false
	}
}

// Encode encodes doc exactly as WriteJSON writes it (indented, a final newline), after validating it against
// the schema name. An invalid document is an error and no bytes are returned.
func (v *Validator) Encode(name string, doc any) ([]byte, error) {
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encoding: %w", err)
	}
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("decoding for validation: %w", err)
	}
	if err := v.Validate(name, payload); err != nil {
		return nil, fmt.Errorf("refusing to write an invalid file: %w", err)
	}
	return append(raw, '\n'), nil
}

// WriteJSON encodes doc, validates it against the schema name and only then writes it to path (0600). An invalid
// document is an error and nothing is written.
func (v *Validator) WriteJSON(path, name string, doc any) error {
	raw, err := v.Encode(name, doc)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}
