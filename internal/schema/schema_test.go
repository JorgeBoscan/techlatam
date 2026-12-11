package schema_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// architectureProfileExample is ARCHITECTURE.md §5's example transcribed
// verbatim. If this does not validate, the schema is wrong, not the example.
const architectureProfileExample = `{
  "schema": "profile.v1",
  "role_families": ["engineering"],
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

type storedCase struct {
	name string
	edit func(m map[string]any)
}

// TestNew_CompilesEverySchema asserts every schema under schemas/ compiles —
// a broken schema fails the suite here, not silently at runtime.
func TestNew_CompilesEverySchema(t *testing.T) {
	if _, err := schema.New(); err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}
}

// TestNew_ExactlyTheDeclaredToolPairs asserts the MCP surface is exactly the ten tool pairs declared so far
// (the five of v0 plus set_preferences, search_jobs, get_apply_kit, report_job and add_job, F18) and the one admin
// tool's input (list_unknown_terms, v1-02) — no more.
func TestNew_ExactlyTheDeclaredToolPairs(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}

	wantTools := []string{
		"set_profile", "set_preferences", "get_profile", "list_new_jobs", "search_jobs", "get_job",
		"update_job_status", "get_apply_kit", "report_job", "add_job",
	}

	names := v.Names()
	var mcpNames []string
	for _, n := range names {
		if strings.HasPrefix(n, "mcp/") {
			mcpNames = append(mcpNames, n)
		}
	}
	if len(mcpNames) != 21 {
		t.Fatalf("got %d mcp schemas (%v), want exactly 21 (10 tools x input/output, and list_unknown_terms.input)",
			len(mcpNames), mcpNames)
	}
	if !containsPrefix(mcpNames, "mcp/list_unknown_terms.input") {
		t.Error("missing the admin tool's input schema")
	}
	for _, tool := range wantTools {
		if !containsPrefix(mcpNames, "mcp/"+tool+".") {
			t.Errorf("missing schema pair for tool %q", tool)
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

// featuresJSON and eligibilityJSON build valid stored shapes; each case below
// edits one thing, so a rejection can only come from that edit.
func featuresJSON(t *testing.T, edit func(m map[string]any)) any {
	t.Helper()
	m := map[string]any{
		"work_mode": map[string]any{"value": "remote", "origin": "api"},
		"seniority": map[string]any{"value": "senior", "origin": "rule:ab12"},
		"salary": map[string]any{
			"min": 1000, "max": 2000, "currency": "USD", "period": "month", "basis": "gross", "origin": "api",
		},
		"red_flags": []any{map[string]any{"id": "ab12", "lang": "en"}},
	}
	if edit != nil {
		edit(m)
	}
	return roundTrip(t, m)
}

func eligibilityJSON(t *testing.T, edit func(m map[string]any)) any {
	t.Helper()
	m := map[string]any{
		"countries": []any{"BR", "MX"},
		"regions":   []any{"LATAM"},
		"work_mode": "remote",
		"status":    "eligible",
		"reasons":   []any{"region"},
	}
	if edit != nil {
		edit(m)
	}
	return roundTrip(t, m)
}

// roundTrip makes the payload look like json.Unmarshal output.
func roundTrip(t *testing.T, m map[string]any) any {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	return out
}

func sub(m map[string]any, key string) map[string]any {
	v, _ := m[key].(map[string]any)
	return v
}

func checkStored(
	t *testing.T,
	name string,
	build func(*testing.T, func(map[string]any)) any,
	valid, invalid []storedCase,
) {
	t.Helper()
	v, err := schema.New()
	if err != nil {
		t.Fatalf("New() = %v, want nil", err)
	}
	for _, tc := range valid {
		t.Run("valid/"+tc.name, func(t *testing.T) {
			if err := v.Validate(name, build(t, tc.edit)); err != nil {
				t.Fatalf("%s rejected a valid payload: %v", name, err)
			}
		})
	}
	for _, tc := range invalid {
		t.Run("invalid/"+tc.name, func(t *testing.T) {
			if err := v.Validate(name, build(t, tc.edit)); err == nil {
				t.Fatalf("%s accepted an invalid payload", name)
			}
		})
	}
}

func TestEligibilityV1(t *testing.T) {
	setStatus := func(status string, countries, regions []any) func(map[string]any) {
		return func(m map[string]any) { m["status"], m["countries"], m["regions"] = status, countries, regions }
	}
	valid := []storedCase{
		{"eligible", nil},
		{"eligible without regions", setStatus("eligible", []any{"BR"}, []any{})},
		{"restricted empty", setStatus("restricted", []any{}, []any{})},
		{"unknown empty", setStatus("unknown", []any{}, []any{})},
		{"every reason code", func(m map[string]any) {
			setStatus("restricted", []any{}, []any{})(m)
			m["reasons"] = []any{"place", "region", "unresolved_place", "no_place", "exclusion",
				"missing_region", "invalid_result", "red_flag:x_1"}
		}},
		// The data schemas allow 20,000 red flags and 1,000 regions, and a job can
		// match many of them, so these sizes must be accepted.
		{"101 regions", func(m map[string]any) { m["regions"] = numbered(101, "region") }},
		{"1,000 regions", func(m map[string]any) { m["regions"] = numbered(1000, "region") }},
		{"101 reasons", func(m map[string]any) { m["reasons"] = numbered(101, "red_flag:f") }},
		{"20,100 reasons", func(m map[string]any) { m["reasons"] = numbered(20100, "red_flag:f") }},
	}
	invalid := []storedCase{
		{"restricted with a country", setStatus("restricted", []any{"US"}, []any{})},
		{"unknown with a country", setStatus("unknown", []any{"US"}, []any{})},
		{"restricted with a region", setStatus("restricted", []any{}, []any{"LATAM"})},
		{"unknown with a region", setStatus("unknown", []any{}, []any{"LATAM"})},
		{"eligible with no country", setStatus("eligible", []any{}, []any{"LATAM"})},
		{"extra field", func(m map[string]any) { m["matched_text"] = "x" }},
		{"bad status", func(m map[string]any) { m["status"] = "maybe" }},
		{"bad work mode", func(m map[string]any) { m["work_mode"] = "remot" }},
		{"lowercase country", func(m map[string]any) { m["countries"] = []any{"br"} }},
		{"missing_region with suffix", func(m map[string]any) { m["reasons"] = []any{"missing_region:LATAM"} }},
		{"red_flag with empty id", func(m map[string]any) { m["reasons"] = []any{"red_flag:"} }},
		{"unknown reason", func(m map[string]any) { m["reasons"] = []any{"because"} }},
		{"1,001 regions", func(m map[string]any) { m["regions"] = numbered(1001, "region") }},
		{"20,101 reasons", func(m map[string]any) { m["reasons"] = numbered(20101, "red_flag:f") }},
		{"repeated country", func(m map[string]any) { m["countries"] = []any{"BR", "BR"} }},
		{"repeated region", func(m map[string]any) { m["regions"] = []any{"LATAM", "LATAM"} }},
	}
	checkStored(t, "eligibility.v1", eligibilityJSON, valid, invalid)
}

// numbered gives n distinct strings, each the prefix and its position.
func numbered(n int, prefix string) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = prefix + strconv.Itoa(i)
	}
	return out
}

func TestJobFeaturesV1(t *testing.T) {
	unknownFeatures := func(m map[string]any) {
		m["work_mode"] = map[string]any{"value": "unknown"}
		m["seniority"] = map[string]any{"value": "unknown"}
		m["salary"] = map[string]any{
			"min": nil, "max": nil, "currency": "unknown", "period": "unknown", "basis": "unknown",
		}
		m["red_flags"] = []any{}
	}
	valid := []storedCase{
		{"known", nil},
		{"all unknown, no origin", unknownFeatures},
		{
			"rule origin",
			func(m map[string]any) { m["work_mode"] = map[string]any{"value": "hybrid", "origin": "rule:ab-1"} },
		},
		{"only max known", func(m map[string]any) { sub(m, "salary")["min"] = nil }},
		{"only min known", func(m map[string]any) { sub(m, "salary")["max"] = nil }},
		// The data schemas allow 200 characters for a rule's output and 20,000 red flags.
		{"200 character seniority", func(m map[string]any) {
			sub(m, "seniority")["value"] = strings.Repeat("s", 200)
		}},
		{"150 character seniority", func(m map[string]any) {
			sub(m, "seniority")["value"] = strings.Repeat("s", 150)
		}},
		{"101 red flags", func(m map[string]any) { m["red_flags"] = flags(101) }},
		{"20,000 red flags", func(m map[string]any) { m["red_flags"] = flags(20000) }},
	}
	invalid := []storedCase{
		{"extra top field", func(m map[string]any) { m["extra"] = 1 }},
		{"extra work_mode field", func(m map[string]any) { sub(m, "work_mode")["extra"] = 1 }},
		{"extra seniority field", func(m map[string]any) { sub(m, "seniority")["extra"] = 1 }},
		{"extra salary field", func(m map[string]any) { sub(m, "salary")["extra"] = 1 }},
		{"matched text in a red flag", func(m map[string]any) {
			m["red_flags"] = []any{map[string]any{"id": "ab12", "lang": "en", "match": "must reside"}}
		}},
		{"bad work mode", func(m map[string]any) { sub(m, "work_mode")["value"] = "remot" }},
		{"bad origin", func(m map[string]any) { sub(m, "work_mode")["origin"] = "guess" }},
		{"lowercase currency", func(m map[string]any) { sub(m, "salary")["currency"] = "usd" }},
		{"bad period", func(m map[string]any) { sub(m, "salary")["period"] = "decade" }},
		{"bad basis", func(m map[string]any) { sub(m, "salary")["basis"] = "pretax" }},
		{"red flag without lang", func(m map[string]any) { m["red_flags"] = []any{map[string]any{"id": "ab12"}} }},
		{"red flag without id", func(m map[string]any) { m["red_flags"] = []any{map[string]any{"lang": "en"}} }},
		{"201 character seniority", func(m map[string]any) {
			sub(m, "seniority")["value"] = strings.Repeat("s", 201)
		}},
		{"20,001 red flags", func(m map[string]any) { m["red_flags"] = flags(20001) }},
		// data-model.md: origin is absent when the value is unknown.
		{"work_mode unknown with an origin", func(m map[string]any) {
			m["work_mode"] = map[string]any{"value": "unknown", "origin": "api"}
		}},
		{"seniority unknown with an origin", func(m map[string]any) {
			m["seniority"] = map[string]any{"value": "unknown", "origin": "api"}
		}},
		{"salary unknown with an origin", func(m map[string]any) {
			s := sub(m, "salary")
			s["min"], s["max"] = nil, nil
		}},
	}
	// Dropping one required field, or the origin of one known value.
	required := make([]storedCase, 0, 9)
	for _, key := range []string{"work_mode", "seniority", "salary", "red_flags"} {
		required = append(required, storedCase{"missing " + key, func(m map[string]any) { delete(m, key) }})
	}
	for _, key := range []string{"min", "max", "currency", "period", "basis"} {
		required = append(required, storedCase{"missing salary " + key, func(m map[string]any) {
			delete(sub(m, "salary"), key)
		}})
	}
	// A feature object with no value at all is not "unknown": value is required.
	noValue := []storedCase{
		{"work_mode without value", func(m map[string]any) { m["work_mode"] = map[string]any{} }},
		{"seniority without value", func(m map[string]any) { m["seniority"] = map[string]any{} }},
	}
	noOrigin := []storedCase{
		{"work_mode known without origin", func(m map[string]any) { delete(sub(m, "work_mode"), "origin") }},
		{"seniority known without origin", func(m map[string]any) { delete(sub(m, "seniority"), "origin") }},
		{"salary min known without origin", func(m map[string]any) {
			s := sub(m, "salary")
			s["max"] = nil
			delete(s, "origin")
		}},
		{"salary max known without origin", func(m map[string]any) {
			s := sub(m, "salary")
			s["min"] = nil
			delete(s, "origin")
		}},
	}
	invalid = slices.Concat(invalid, required, noValue, noOrigin)
	checkStored(t, "job_features.v1", featuresJSON, valid, invalid)
}

// flags gives n red flags with distinct ids.
func flags(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = map[string]any{"id": "f" + strconv.Itoa(i), "lang": "en"}
	}
	return out
}

func TestEligibilityV1_EachFieldRequired(t *testing.T) {
	for _, key := range []string{"countries", "regions", "work_mode", "status", "reasons"} {
		checkStored(t, "eligibility.v1", eligibilityJSON, nil, []storedCase{{"missing " + key, func(m map[string]any) {
			// An unknown status with empty lists passes the status rules,
			// so only the required list can refuse the payload.
			m["status"], m["countries"], m["regions"] = "unknown", []any{}, []any{}
			delete(m, key)
		}}})
	}
}
