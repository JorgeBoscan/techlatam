package profile

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// The one list is the x-required-profile keyword of the set_profile schema; the Go side reads it from the
// embedded copy. Read the file on disk too, so a stale embed cannot hide a drift.
func TestRequiredPointers_EqualTheSchemaKeyword(t *testing.T) {
	raw, err := os.ReadFile("../../schemas/mcp/set_profile.input.json")
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}

	var doc struct {
		Required []string `json:"x-required-profile"`
	}
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(doc.Required) == 0 || !slices.Equal(doc.Required, RequiredPointers) {
		t.Errorf("RequiredPointers = %v, schema keyword = %v", RequiredPointers, doc.Required)
	}
}

// A document holding exactly the required set is complete; taking away any one reports that one only.
func TestMissing_PerPointer(t *testing.T) {
	var full Document
	if err := json.Unmarshal(completeBody("Go"), &full); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if got := Missing(full); len(got) != 0 {
		t.Fatalf("Missing(complete) = %v, want none", got)
	}

	cleared := map[string]func(*Document){
		"/location/country": func(d *Document) { d.Location = &Location{City: "Santiago"} },
		"/work_modes":       func(d *Document) { d.WorkModes = []string{} },
		"/target_titles":    func(d *Document) { d.TargetTitles = nil },
		"/skills":           func(d *Document) { d.Skills = nil },
		"/languages":        func(d *Document) { d.Languages = nil },
	}

	for _, p := range RequiredPointers {
		clear, ok := cleared[p]
		if !ok {
			t.Fatalf("no case for the required pointer %s: add one", p)
		}

		d := full
		clear(&d)

		if got := Missing(d); !slices.Equal(got, []string{p}) {
			t.Errorf("without %s: Missing = %v", p, got)
		}
	}

	if got := Missing(Document{}); !slices.Equal(got, RequiredPointers) {
		t.Errorf("Missing(empty) = %v, want every pointer in declared order", got)
	}

	if !Complete(mustJSON(full.CV), mustJSON(full.Prefs)) || Complete([]byte(`{}`), []byte(`{}`)) {
		t.Errorf("Complete disagrees with Missing")
	}
}
