// Tests for attribution.go (WP08 T044, T049).
//
// TestSourceV1_EveryRequiredFieldRefusesWhenMissing is the schema-level
// completeness matrix v0-01's FR-009 assertion is built on
// (internal/schema/source_contract_test.go), extended here to the object
// this package actually builds. The remaining tests exercise
// BuildAttribution and the full Upsert path together, against real
// collected postings, which v0-01's generic schema test never saw.
package ingest_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/source"
)

// attributionRequiredFields mirrors schemas/source.v1.json's own
// "required" array (T044 step 5: assert all five fields).
var attributionRequiredFields = []string{"name", "type", "url", "attribution", "retrieved_at"}

// attributionValidator compiles the project's schemas once per test.
func attributionValidator(t *testing.T) *schema.Validator {
	t.Helper()
	v, err := schema.New()
	if err != nil {
		t.Fatalf("schema.New: %v", err)
	}
	return v
}

func attributionCloneMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, val := range m {
		out[k] = val
	}
	return out
}

// TestSourceV1_EveryRequiredFieldRefusesWhenMissing is T049 steps 1-2: for
// each of source.v1's five required fields, a fixture with that one field
// removed is refused; the same, complete fixture is a positive control
// that succeeds, so a validator that rejected everything could not pass
// the removal cases by accident.
func TestSourceV1_EveryRequiredFieldRefusesWhenMissing(t *testing.T) {
	v := attributionValidator(t)
	complete := map[string]any{
		"name":         "Greenhouse",
		"type":         "ats",
		"url":          "https://boards.greenhouse.io/acme/jobs/123",
		"attribution":  "via Greenhouse",
		"retrieved_at": "2026-11-28T12:00:00Z",
	}

	if err := v.Validate("source.v1", attributionCloneMap(complete)); err != nil {
		t.Fatalf("the complete source.v1 object was refused: %v", err)
	}

	for _, field := range attributionRequiredFields {
		t.Run(field, func(t *testing.T) {
			mutated := attributionCloneMap(complete)
			delete(mutated, field)
			if err := v.Validate("source.v1", mutated); err == nil {
				t.Errorf("source.v1 missing %q was accepted; schemas/source.v1.json requires it", field)
			}
		})
	}
}

// TestBuildAttribution_ATSCreditsThePublisherViaWording is T044 step 2:
// the publisher is the source itself, never the employer, and the credit
// is "via <Publisher>" even though no ATS terms dictate wording (PRD §8.2).
func TestBuildAttribution_ATSCreditsThePublisherViaWording(t *testing.T) {
	v := attributionValidator(t)
	retrievedAt := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	raw := source.RawJob{
		SourceKey: "greenhouse",
		URL:       "https://boards.greenhouse.io/acme/jobs/123",
		Attribution: source.Attribution{
			Name:        "Greenhouse",
			URL:         "https://boards.greenhouse.io/acme/jobs/123",
			RetrievedAt: retrievedAt,
		},
	}
	lim := source.SourceLimit{Key: "greenhouse", Kind: "ats"}

	sv, err := ingest.BuildAttribution(v, raw, lim)
	if err != nil {
		t.Fatalf("BuildAttribution: %v", err)
	}
	if sv.Name != "Greenhouse" {
		t.Errorf("Name = %q, want the publisher %q, never the employer (C-009)", sv.Name, "Greenhouse")
	}
	if sv.Type != "ats" {
		t.Errorf("Type = %q, want %q", sv.Type, "ats")
	}
	if sv.URL != raw.Attribution.URL {
		t.Errorf("URL = %q, want %q", sv.URL, raw.Attribution.URL)
	}
	if sv.Attribution != "via Greenhouse" {
		t.Errorf("Attribution = %q, want %q (an ATS posting still owes disclosure, PRD §8.2)",
			sv.Attribution, "via Greenhouse")
	}
	if sv.RetrievedAt != retrievedAt.Format(time.RFC3339) {
		t.Errorf("RetrievedAt = %q, want %q", sv.RetrievedAt, retrievedAt.Format(time.RFC3339))
	}
}

// TestBuildAttribution_BoardCreditsFromConfiguration is T044 step 3: a
// board's credit wording comes from sources/limits.yaml, never a literal.
// The control changes that configuration and asserts the output follows,
// so this cannot pass by coincidence if the wording were hardcoded.
func TestBuildAttribution_BoardCreditsFromConfiguration(t *testing.T) {
	v := attributionValidator(t)
	raw := source.RawJob{
		SourceKey: "getonbrd",
		URL:       "https://www.getonbrd.com/jobs/acme-backend",
		Attribution: source.Attribution{
			Name:        "Get on Board",
			URL:         "https://www.getonbrd.com/jobs/acme-backend",
			RetrievedAt: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC),
		},
	}
	lim := source.SourceLimit{Key: "getonbrd", Kind: "board", Attribution: "Get on Board"}

	sv, err := ingest.BuildAttribution(v, raw, lim)
	if err != nil {
		t.Fatalf("BuildAttribution: %v", err)
	}
	if sv.Attribution != "Get on Board" {
		t.Errorf("Attribution = %q, want the configured wording %q", sv.Attribution, "Get on Board")
	}
	if strings.HasPrefix(sv.Attribution, "via ") {
		t.Errorf("Attribution = %q claims an ATS-style credit a board posting does not owe", sv.Attribution)
	}

	lim.Attribution = "Credit required by Some Other Board"
	sv2, err := ingest.BuildAttribution(v, raw, lim)
	if err != nil {
		t.Fatalf("BuildAttribution (reconfigured): %v", err)
	}
	if sv2.Attribution != lim.Attribution {
		t.Errorf("Attribution = %q after reconfiguring, want %q: the wording did not come from configuration",
			sv2.Attribution, lim.Attribution)
	}
}

// TestBuildAttribution_UnrecognisedKindIsAnError guards sourceTypeByKind's
// own completeness: a kind this package does not know how to translate
// must be an error, never a half-built object.
func TestBuildAttribution_UnrecognisedKindIsAnError(t *testing.T) {
	v := attributionValidator(t)
	raw := source.RawJob{
		SourceKey: "x",
		URL:       "https://example.test/1",
		Attribution: source.Attribution{
			Name: "X", URL: "https://example.test/1", RetrievedAt: time.Now().UTC(),
		},
	}
	lim := source.SourceLimit{Key: "x", Kind: "carrier-pigeon"}
	if _, err := ingest.BuildAttribution(v, raw, lim); err == nil {
		t.Error("an unrecognised source kind was accepted; BuildAttribution must refuse it")
	}
}

// TestBuildAttribution_MissingPublisherNameIsRefused is T044 step 5: an
// object missing a required field is an error here, never a stored row.
func TestBuildAttribution_MissingPublisherNameIsRefused(t *testing.T) {
	v := attributionValidator(t)
	raw := source.RawJob{
		SourceKey: "greenhouse",
		URL:       "https://boards.greenhouse.io/acme/jobs/123",
		Attribution: source.Attribution{
			Name:        "", // missing publisher name
			URL:         "https://boards.greenhouse.io/acme/jobs/123",
			RetrievedAt: time.Now().UTC(),
		},
	}
	lim := source.SourceLimit{Key: "greenhouse", Kind: "ats"}
	if _, err := ingest.BuildAttribution(v, raw, lim); err == nil {
		t.Error("an attribution object with an empty publisher name was accepted")
	}
}

// TestBuildAttribution_DeterministicMarshal is T044 step 6: identical
// input must marshal to identical bytes, since the fingerprint and T050's
// stability test both depend on it.
func TestBuildAttribution_DeterministicMarshal(t *testing.T) {
	v := attributionValidator(t)
	raw := source.RawJob{
		SourceKey: "greenhouse",
		URL:       "https://boards.greenhouse.io/acme/jobs/123",
		Attribution: source.Attribution{
			Name:        "Greenhouse",
			URL:         "https://boards.greenhouse.io/acme/jobs/123",
			RetrievedAt: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC),
		},
	}
	lim := source.SourceLimit{Key: "greenhouse", Kind: "ats"}

	sv1, err := ingest.BuildAttribution(v, raw, lim)
	if err != nil {
		t.Fatalf("BuildAttribution (1st): %v", err)
	}
	sv2, err := ingest.BuildAttribution(v, raw, lim)
	if err != nil {
		t.Fatalf("BuildAttribution (2nd): %v", err)
	}
	b1, _ := json.Marshal(sv1)
	b2, _ := json.Marshal(sv2)
	if string(b1) != string(b2) {
		t.Errorf("identical input marshalled to different bytes: %s vs %s", b1, b2)
	}
}

// TestUpsert_AttributionEndToEnd is T049 step 3, proven through real
// storage: a board posting's stored attribution carries the board's
// credit wording; an ATS posting's does not claim a board credit it does
// not owe; and an invalid attribution object never reaches storage at all
// (C-007), with a positive control proving the SAME db stores a valid
// posting once the invalid field is fixed.
func TestUpsert_AttributionEndToEnd(t *testing.T) {
	ctx := context.Background()
	q, pool := upsertFreshSchema(ctx, t)
	v := attributionValidator(t)
	lim := upsertLoadLimits(t)

	atsCompany := upsertSeedCompany(ctx, t, q)
	atsJob := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/attribution", "Backend Engineer")
	if _, err := ingest.Upsert(ctx, pool, v, atsCompany, atsJob, lim, ingest.Parsing{}); err != nil {
		t.Fatalf("Upsert (ats): %v", err)
	}
	atsSources := upsertReadSourcesJSON(ctx, t, pool, atsJob.URL)
	for _, field := range attributionRequiredFields {
		if _, ok := atsSources[field]; !ok {
			t.Errorf("ATS posting's stored sources_json is missing %q", field)
		}
	}
	if atsSources["attribution"] != "via Greenhouse" {
		t.Errorf("ATS posting's stored attribution = %v, want %q", atsSources["attribution"], "via Greenhouse")
	}

	boardCompany, err := ingest.RecordBoardEmployer(ctx, q, "getonbrd", "Acme")
	if err != nil {
		t.Fatalf("RecordBoardEmployer: %v", err)
	}
	boardJob := source.RawJob{
		SourceKey:      "getonbrd",
		ExternalID:     "gob-1",
		URL:            "https://www.getonbrd.com/jobs/acme-backend",
		Title:          "Backend Engineer",
		RawDescription: "Build and operate services.",
		EmployerName:   "Acme",
		Attribution: source.Attribution{
			Name:        "Get on Board",
			URL:         "https://www.getonbrd.com/jobs/acme-backend",
			RetrievedAt: time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC),
		},
	}
	if _, upsertErr := ingest.Upsert(ctx, pool, v, boardCompany.ID, boardJob, lim, ingest.Parsing{}); upsertErr != nil {
		t.Fatalf("Upsert (board): %v", upsertErr)
	}
	boardSources := upsertReadSourcesJSON(ctx, t, pool, boardJob.URL)
	// Assert all five fields on the board fixture, the same way the ATS
	// case above does -- not just Attribution. "type" is the one field with
	// a board-specific code path (sourceTypeByKind), and it was asserted
	// nowhere: mutating "board": "job_board" to "board": "user_added" (F18's
	// reserved value for a private added job) left this suite green.
	if boardSources["name"] != "Get on Board" {
		t.Errorf("board posting's stored name = %v, want %q", boardSources["name"], "Get on Board")
	}
	if boardSources["type"] != "job_board" {
		t.Errorf("board posting's stored type = %v, want %q (never %q, which is F18's reserved value "+
			"for a private added job)", boardSources["type"], "job_board", "user_added")
	}
	if boardSources["url"] != boardJob.URL {
		t.Errorf("board posting's stored url = %v, want %q", boardSources["url"], boardJob.URL)
	}
	if boardSources["attribution"] != "Get on Board" {
		t.Errorf("board posting's stored attribution = %v, want the configured wording %q",
			boardSources["attribution"], "Get on Board")
	}
	if credit, ok := boardSources["attribution"].(string); ok && strings.HasPrefix(credit, "via ") {
		t.Errorf("board posting's stored attribution %q claims an ATS-style credit it does not owe", credit)
	}
	if boardSources["retrieved_at"] != boardJob.Attribution.RetrievedAt.Format(time.RFC3339) {
		t.Errorf("board posting's stored retrieved_at = %v, want %q",
			boardSources["retrieved_at"], boardJob.Attribution.RetrievedAt.Format(time.RFC3339))
	}

	invalid := atsJob
	invalid.URL = "https://boards.greenhouse.io/acme/jobs/invalid"
	invalid.Attribution.Name = "" // missing required publisher name
	invalid.Attribution.URL = invalid.URL
	result, err := ingest.Upsert(ctx, pool, v, atsCompany, invalid, lim, ingest.Parsing{})
	if err != nil {
		t.Fatalf("Upsert (invalid) returned a hard error instead of a rejection: %v", err)
	}
	if result.Outcome != ingest.OutcomeRejected {
		t.Fatalf("invalid-attribution posting outcome = %q, want %q", result.Outcome, ingest.OutcomeRejected)
	}
	if upsertCountJobRows(ctx, t, pool, invalid.URL) != 0 {
		t.Error("a posting with an invalid attribution object was stored anyway (C-007)")
	}

	fixed := invalid
	fixed.Attribution.Name = "Greenhouse"
	if _, err := ingest.Upsert(ctx, pool, v, atsCompany, fixed, lim, ingest.Parsing{}); err != nil {
		t.Fatalf("Upsert (fixed control): %v", err)
	}
	if upsertCountJobRows(ctx, t, pool, fixed.URL) != 1 {
		t.Error("control: a posting with a valid attribution object was not stored once the field was fixed")
	}
}
