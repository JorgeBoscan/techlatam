package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Vocabulary tier (FULL): set_profile and set_preferences refuse a new role family or seniority outside the taxonomy,
// naming the field and the allowed values, and store nothing (v1-46).
func TestProfileTools_RefuseANewValueOutsideTheTaxonomy(t *testing.T) {
	r := newRig(t, time.Hour)
	_, token := r.user()
	s := r.as(token)

	var withWizard map[string]any
	_ = json.Unmarshal([]byte(strings.Replace(defaultProfile, `"senior"`, `"wizard"`, 1)), &withWizard)

	var withAstronaut map[string]any
	_ = json.Unmarshal([]byte(strings.Replace(defaultProfile, `"engineering"`, `"astronaut"`, 1)), &withAstronaut)

	for _, tc := range []struct {
		name, tool string
		args       map[string]any
		field, all string
	}{
		{"set_profile seniority", ToolSetProfile, withWizard, "/seniority", "junior, mid, senior"},
		{"set_profile role family", ToolSetProfile, withAstronaut, "/role_families/0", "engineering, data"},
		{"set_preferences seniority", ToolSetPreferences, map[string]any{"seniority": "wizard"},
			"/seniority", "junior, mid, senior"},
		{"set_preferences role family", ToolSetPreferences,
			map[string]any{"target_role_families": []string{"astronaut"}},
			"/target_role_families/0", "engineering, data"},
	} {
		res := callTool(t, s, tc.tool, tc.args)
		got := strings.Join(texts(res), " ")

		if !res.IsError || !strings.Contains(got, tc.field) || !strings.Contains(got, tc.all) {
			t.Errorf("%s = error %v %q, want an error naming %s and %q", tc.name, res.IsError, got, tc.field, tc.all)
		}
	}

	var rows int
	if err := r.pool.QueryRow(t.Context(), "SELECT count(*) FROM profiles").Scan(&rows); err != nil || rows != 0 {
		t.Errorf("a refused write stored %d profile(s) (%v)", rows, err)
	}
}
