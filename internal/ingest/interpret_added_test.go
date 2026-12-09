package ingest

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// sampleParsing loads the parser and the places from /data-sample, the way a real run does from its settings set.
func sampleParsing(t *testing.T) (Parsing, *schema.Validator) {
	t.Helper()

	fsys := os.DirFS("../../data-sample")

	p, err := parse.Load(fsys)
	if err != nil {
		t.Fatalf("parse.Load: %v", err)
	}

	g, err := geo.Load(fsys)
	if err != nil {
		t.Fatalf("geo.Load: %v", err)
	}

	v, err := schema.New()
	if err != nil {
		t.Fatalf("schema.New: %v", err)
	}

	return Parsing{Parser: p, Gazetteer: g, Evaluator: geo.Current()}, v
}

// The user's own fields are read by the same rules as a posting: the facts come out of the title, the place and the
// notes, and both documents fit their schemas.
func TestInterpretUserFields_ReadsTheFields(t *testing.T) {
	parsing, v := sampleParsing(t)

	features, eligibility := parsing.InterpretUserFields(
		v, "Senior Backend Engineer", "Remote - Chile", "USD 5000 - 6000 per month",
		"Fully remote team. Go, PostgreSQL and Kubernetes.",
	)

	var f parse.Features
	if err := json.Unmarshal(features, &f); err != nil {
		t.Fatalf("features are not JSON: %v", err)
	}

	if f.WorkMode.Value != "remote" {
		t.Errorf("work mode = %q, want remote (read from the place and the notes)", f.WorkMode.Value)
	}

	if f.Seniority.Value != "senior" {
		t.Errorf("seniority = %q, want senior (read from the title)", f.Seniority.Value)
	}

	var el geo.Eligibility
	if err := json.Unmarshal(eligibility, &el); err != nil || el.Status == "" {
		t.Fatalf("eligibility = %s (%v), want a decision", eligibility, err)
	}

	for name, doc := range map[string][]byte{"job_features.v1": features, "eligibility.v1": eligibility} {
		var payload any
		if err := json.Unmarshal(doc, &payload); err != nil || v.Validate(name, payload) != nil {
			t.Errorf("%s does not fit its schema: %s", name, doc)
		}
	}
}

// With no parser (a run with no rules) the job gets unknown facts, the same fallback as a posting, and the add
// still works.
func TestInterpretUserFields_FallsBackWithoutRules(t *testing.T) {
	_, v := sampleParsing(t)

	features, eligibility := Parsing{}.InterpretUserFields(v, "Engineer", "", "", "")

	var f parse.Features
	if err := json.Unmarshal(features, &f); err != nil || f.WorkMode.Value != unknownValue {
		t.Fatalf("features = %s (%v), want unknown facts", features, err)
	}

	var el geo.Eligibility
	if err := json.Unmarshal(eligibility, &el); err != nil || el.Status != geo.StatusUnknown {
		t.Fatalf("eligibility = %s (%v), want unknown", eligibility, err)
	}
}
