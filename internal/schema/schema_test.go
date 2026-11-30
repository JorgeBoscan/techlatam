package schema_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// architectureProfileExample is ARCHITECTURE.md §5's example transcribed
// verbatim. If this does not validate, the schema is wrong, not the example.
const architectureProfileExample = `{
  "schema": "profile.v1",
  "role_families": ["software_engineering"],
  "target_titles": ["Senior Backend Engineer", "Tech Lead"],
  "seniority": "senior",
  "years_experience": 8,
  "skills": [
    {"name": "Python", "years": 6, "level": "expert"},
    {"name": "PostgreSQL", "years": 5, "level": "advanced"}
  ],
  "leadership": {"people_managed": 3, "years": 2},
  "domains": ["e-commerce"],
  "languages": [{"code": "en", "level": "B2"}, {"code": "es", "level": "native"}],
  "location": {"country": "CO", "city": "Bogotá"},
  "work_modes": ["remote"],
  "employment_types": ["employee", "contractor"],
  "min_salary": {"amount": 6000, "currency": "USD", "period": "month", "basis": "gross"},
  "exclude_keywords": ["PHP"]
}`

// TestNew_CompilesEverySchema asserts every schema under schemas/ compiles —
// a broken schema fails the suite here, not silently at runtime.
func TestNew_CompilesEverySchema(t *testing.T) {
	if _, err := schema.New(); err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}
}

// TestNew_ExactlyFiveToolPairs asserts the v0 MCP surface is exactly the
// five tool pairs contracts/mcp-tools.md declares — no sixth.
func TestNew_ExactlyFiveToolPairs(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}

	wantTools := []string{"set_profile", "get_profile", "list_new_jobs", "get_job", "update_job_status"}
	laterTools := []string{"search_jobs", "set_preferences", "get_apply_kit", "report_job", "add_job"}

	names := v.Names()
	var mcpNames []string
	for _, n := range names {
		if strings.HasPrefix(n, "mcp/") {
			mcpNames = append(mcpNames, n)
		}
	}
	if len(mcpNames) != 10 {
		t.Fatalf("got %d mcp schemas (%v), want exactly 10 (5 tools x input/output)", len(mcpNames), mcpNames)
	}
	for _, tool := range wantTools {
		if !containsPrefix(mcpNames, "mcp/"+tool+".") {
			t.Errorf("missing schema pair for tool %q", tool)
		}
	}
	for _, tool := range laterTools {
		if containsPrefix(mcpNames, "mcp/"+tool+".") {
			t.Errorf("tool %q is marked Later in PRD §12.1 and must not be declared (C-003)", tool)
		}
	}
}

func containsPrefix(names []string, prefix string) bool {
	for _, n := range names {
		if strings.HasPrefix(n, prefix) {
			return true
		}
	}
	return false
}

func TestProfileV1_AcceptsArchitectureExampleVerbatim(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}

	var payload any
	if err := json.Unmarshal([]byte(architectureProfileExample), &payload); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}

	if err := v.Validate("profile.v1", payload); err != nil {
		t.Fatalf("profile.v1 rejected the documented example: %v", err)
	}
}

// cvContentBase is a minimal, valid cv_content.v1 payload shared by every
// test below, so the personal-field rejection cases and their acceptance
// controls cannot drift apart.
func cvContentBase() map[string]any {
	return map[string]any{
		"schema":  "cv_content.v1",
		"summary": "Backend engineer focused on payments.",
		"roles": []any{
			map[string]any{
				"title":           "Senior Backend Engineer",
				"company":         "Acme",
				"industry":        "fintech",
				"company_size":    "201-1000",
				"start_year":      2021,
				"duration_months": 40,
				"bullets":         []any{"Designed REST APIs in Go."},
			},
		},
	}
}

func TestCVContentV1_RejectsPersonalFieldAtRoot(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}

	valid := cvContentBase()
	if err := v.Validate("cv_content.v1", valid); err != nil {
		t.Fatalf("acceptance control: valid cv_content.v1 rejected: %v", err)
	}

	withEmail := cvContentBase()
	withEmail["email"] = "someone@example.com"
	if err := v.Validate("cv_content.v1", withEmail); err == nil {
		t.Fatal("cv_content.v1 accepted an email field added at the root, want rejection")
	}
}

func TestCVContentV1_RejectsPersonalFieldInsideRoleItem(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}

	valid := cvContentBase()
	if err := v.Validate("cv_content.v1", valid); err != nil {
		t.Fatalf("acceptance control: valid cv_content.v1 rejected: %v", err)
	}

	withEmail := cvContentBase()
	roles, ok := withEmail["roles"].([]any)
	if !ok {
		t.Fatalf("fixture's roles is not []any: %#v", withEmail["roles"])
	}
	role, ok := roles[0].(map[string]any)
	if !ok {
		t.Fatalf("fixture's roles[0] is not map[string]any: %#v", roles[0])
	}
	role["email"] = "someone@example.com"
	if err := v.Validate("cv_content.v1", withEmail); err == nil {
		t.Fatal("cv_content.v1 accepted an email field added inside roles[0], want rejection — " +
			"a root-only additionalProperties would miss this")
	}
}

// TestValidationError_NeverEchoesValue is the assertion the charter demands:
// the three personal-data schemas must fail with a message naming the rule
// and the pointer, never the secret value that triggered it.
func TestValidationError_NeverEchoesValue(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}

	const secret = "super-secret-cv-text-f3a9c21"

	cases := []struct {
		name    string
		schema  string
		payload map[string]any
	}{
		{
			name:   "cv_content.v1 additional property",
			schema: "cv_content.v1",
			payload: map[string]any{
				"schema": "cv_content.v1",
				"email":  secret,
			},
		},
		{
			name:    "contact.v1 bad format",
			schema:  "contact.v1",
			payload: map[string]any{"email": secret},
		},
		{
			name: "profile.v1 bad pattern",
			payload: map[string]any{
				"schema":   "profile.v1",
				"location": map[string]any{"country": secret},
			},
			schema: "profile.v1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := v.Validate(tc.schema, tc.payload)
			if err == nil {
				t.Fatal("want a validation error, got nil")
			}
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("validation error echoed the offending value: %v", err)
			}
		})
	}
}
