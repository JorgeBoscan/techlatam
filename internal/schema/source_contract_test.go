package schema_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// fixturePath is the one shared job fixture every case below derives from
// (T024: negatives must come from one fixture, never a hand-written second
// one, or the positive control stops controlling anything).
const fixturePath = "../../testdata/source/job-complete.json"

// jobSchemas lists every MCP tool output schema that contains a job object.
// A guardrail that holds for one and not the other is not a guardrail
// (contracts/mcp-tools.md invariant 1).
var jobSchemas = []struct {
	name      string
	wrapArray bool
}{
	{name: "mcp/get_job.output", wrapArray: false},
	{name: "mcp/list_new_jobs.output", wrapArray: true},
}

var requiredSourceFields = []string{"name", "type", "url", "attribution", "retrieved_at"}

func loadFixture(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var job map[string]any
	if err := json.Unmarshal(raw, &job); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	return job
}

// cloneJob deep-copies a job via a JSON round trip, so mutating the clone
// never affects the shared fixture or a sibling subtest.
func cloneJob(t *testing.T, job map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(job)
	if err != nil {
		t.Fatalf("marshal clone: %v", err)
	}
	var clone map[string]any
	if err := json.Unmarshal(raw, &clone); err != nil {
		t.Fatalf("unmarshal clone: %v", err)
	}
	return clone
}

func validateJob(v *schema.Validator, schemaName string, wrapArray bool, job map[string]any) error {
	if wrapArray {
		return v.Validate(schemaName, []any{job})
	}
	return v.Validate(schemaName, job)
}

// mustMap asserts that v decoded as a JSON object, failing the test (rather
// than panicking) if the shared fixture's shape ever changes underneath it.
func mustMap(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("fixture value is not an object: %#v", v)
	}
	return m
}

func TestSourceContract_PositiveControl(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}
	fixture := loadFixture(t)

	for _, js := range jobSchemas {
		t.Run(js.name, func(t *testing.T) {
			job := cloneJob(t, fixture)
			if err := validateJob(v, js.name, js.wrapArray, job); err != nil {
				t.Fatalf("unmodified fixture rejected by %s: %v", js.name, err)
			}
		})
	}
}

func TestSourceContract_MissingRequiredField(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}
	fixture := loadFixture(t)

	for _, js := range jobSchemas {
		for _, field := range requiredSourceFields {
			t.Run(js.name+"/missing_"+field, func(t *testing.T) {
				job := cloneJob(t, fixture)
				source := mustMap(t, job["source"])
				delete(source, field)
				if err := validateJob(v, js.name, js.wrapArray, job); err == nil {
					t.Fatalf("%s accepted a job missing source.%s, want rejection", js.name, field)
				}
			})
		}
	}
}

func TestSourceContract_TypeOutsideEnum(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}
	fixture := loadFixture(t)

	for _, js := range jobSchemas {
		t.Run(js.name, func(t *testing.T) {
			job := cloneJob(t, fixture)
			source := mustMap(t, job["source"])
			source["type"] = "scraped"
			if err := validateJob(v, js.name, js.wrapArray, job); err == nil {
				t.Fatalf("%s accepted source.type outside {ats,job_board,user_added}", js.name)
			}
		})
	}
}

func TestSourceContract_UnknownPropertyInSource(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}
	fixture := loadFixture(t)

	for _, js := range jobSchemas {
		t.Run(js.name, func(t *testing.T) {
			job := cloneJob(t, fixture)
			source := mustMap(t, job["source"])
			source["board"] = "extra"
			if err := validateJob(v, js.name, js.wrapArray, job); err == nil {
				t.Fatalf("%s accepted an unknown property inside source, want additionalProperties rejection", js.name)
			}
		})
	}
}

func TestSourceContract_AnalysisDataInsideSource(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}
	fixture := loadFixture(t)

	for _, js := range jobSchemas {
		t.Run(js.name, func(t *testing.T) {
			job := cloneJob(t, fixture)
			source := mustMap(t, job["source"])
			analysis := mustMap(t, job["analysis"])
			source["score"] = analysis["score"]
			source["why"] = analysis["why"]
			if err := validateJob(v, js.name, js.wrapArray, job); err == nil {
				t.Fatalf("%s accepted analysis fields merged into source, want rejection — "+
					"analysis must stay a sibling schema, never nested inside source", js.name)
			}
		})
	}
}
