// Package ingest turns adapter output and curated data into the fields the
// store persists. This file (attribution.go, WP08 T044) owns one thing:
// building the source.v1 object every stored posting must carry
// (schemas/source.v1.json, C-007, C-009), from a source.RawJob and that
// source's configured limits.
//
// Two readings of this file's own obligations were wrong in an earlier
// version of this prompt, both caught during WP04's review:
//
//   - The publisher (source.v1's "name") is the SOURCE, never the
//     employer. schemas/source.v1.json documents "name" as "Publisher
//     name (e.g. 'Greenhouse', 'Himalayas')", and ARCHITECTURE §11's own
//     ATS example is literally `"name": "Greenhouse"`. The employer
//     travels separately, as jobs.company_id -- never duplicated into
//     this object (C-009: reuse source.v1, never redefine it).
//   - The credit ("attribution") can never be empty: the schema requires
//     it with minLength 1. An ATS posting owes disclosure too (PRD §8.2,
//     "always disclose the source ... for company job boards and job
//     boards alike"), worded "via <Publisher>" to match the schema's own
//     example form; a board posting's credit is whatever its terms
//     require, read from the job-site entry in the settings set, never a literal in code.
package ingest

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/source"
)

// sourceV1SchemaName is this object's entry in internal/schema's registry
// (schemas/source.v1.json, with the .json suffix and directory removed).
const sourceV1SchemaName = "source.v1"

// atsType is both the settings' "ats" kind and
// schemas/source.v1.json's "ats" type: the one vocabulary value the two
// happen to share, named once so it is not repeated as a bare literal.
const atsType = "ats"

// sourceTypeByKind maps the job-site entry's "kind" (ats|board;
// contracts/sources-limits.md) to schemas/source.v1.json's "type" enum
// (ats|job_board|user_added). The two vocabularies differ on purpose --
// "kind" decides task shape and link target, "type" is what a reader of
// the stored object sees -- so this is the one place that translates
// between them, rather than leaving every caller to remember the mapping.
var sourceTypeByKind = map[string]string{
	atsType: atsType,
	"board": "job_board",
}

// SourceV1 is the Go shape of schemas/source.v1.json. Field order here is
// also JSON key order on Marshal -- struct field order is fixed, unlike a
// map's -- which is what makes the marshalled bytes deterministic for
// identical input (T044 step 6): the fingerprint (upsert.go) and the
// repeat-run stability test (T050) both depend on that.
type SourceV1 struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	URL         string `json:"url"`
	Attribution string `json:"attribution"`
	RetrievedAt string `json:"retrieved_at"`
}

// BuildAttribution turns raw's own attribution facts plus lim (its
// source's configured limits) into the source.v1 object this posting must
// carry, validated against schemas/source.v1.json before it is returned --
// so an incomplete object is an error here, never a stored row (C-007).
//
// retrieved_at comes from raw.Attribution.RetrievedAt: the moment this
// posting's reply was actually received, set once per adapter List call --
// never time.Now() read inside this function, so identical input always
// builds an identical object (T044 step 4).
func BuildAttribution(v *schema.Validator, raw source.RawJob, lim source.SourceLimit) (SourceV1, error) {
	typ, ok := sourceTypeByKind[lim.Kind]
	if !ok {
		return SourceV1{}, fmt.Errorf("ingest: source %q has unrecognised kind %q", lim.Key, lim.Kind)
	}

	sv := SourceV1{
		Name:        raw.Attribution.Name,
		Type:        typ,
		URL:         raw.Attribution.URL,
		Attribution: credit(typ, raw.Attribution.Name, lim.Attribution),
		RetrievedAt: formatRetrievedAt(raw.Attribution.RetrievedAt),
	}

	if err := validateSourceV1(v, sv); err != nil {
		return SourceV1{}, err
	}
	return sv, nil
}

// credit decides the wording source.v1.attribution owes, by the
// publisher's kind: an ATS posting's credit is always "via <Publisher>"
// (T044 step 2; no ATS terms dictate different wording, but PRD §8.2 still
// requires disclosure); a job board's credit is whatever the settings set
// configures for it, never a literal in code (T044 step 3; AGENTS.md "no
// hardcoded behaviour").
func credit(sourceType, publisherName, boardCredit string) string {
	if sourceType == atsType {
		return "via " + publisherName
	}
	return boardCredit
}

// formatRetrievedAt renders t as the RFC 3339 string source.v1.retrieved_at
// requires (schemas/source.v1.json's "date-time" format).
func formatRetrievedAt(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

// validateSourceV1 round-trips sv through JSON (the same encoding
// schemas.Validate expects) and validates it against sourceV1SchemaName, so
// a result missing any required field, or violating one of its length or
// format rules, is an error naming the field -- never a value this
// package's caller could go on to store (T044 step 5).
func validateSourceV1(v *schema.Validator, sv SourceV1) error {
	raw, err := json.Marshal(sv)
	if err != nil {
		return fmt.Errorf("ingest: marshal source.v1 attribution: %w", err)
	}
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("ingest: decode source.v1 attribution: %w", err)
	}
	if err := v.Validate(sourceV1SchemaName, payload); err != nil {
		return fmt.Errorf("ingest: invalid source.v1 attribution: %w", err)
	}
	return nil
}
