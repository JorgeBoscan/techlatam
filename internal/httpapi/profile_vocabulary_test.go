package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Vocabulary tier (FULL): the website refuses a new role family or seniority outside the taxonomy, naming the field
// and the allowed values, and stores nothing (v1-46).
func TestProfileWrites_RefuseANewValueOutsideTheTaxonomy(t *testing.T) {
	for _, tc := range []struct{ name, method, path, body, field, allowed string }{
		{"profile seniority", http.MethodPut, "/v1/me/profile",
			strings.Replace(cvPut, `"seniority":"senior"`, `"seniority":"wizard"`, 1),
			"/seniority", "junior, mid, senior"},
		{"profile role family", http.MethodPut, "/v1/me/profile",
			strings.Replace(cvPut, `"engineering"`, `"astronaut"`, 1), "/role_families/0", "engineering, data"},
		{"preferences seniority", http.MethodPut, "/v1/me/preferences", `{"seniority":"wizard"}`,
			"/seniority", "junior, mid, senior"},
		{"preferences role family", http.MethodPut, "/v1/me/preferences", `{"target_role_families":["astronaut"]}`,
			"/target_role_families/0", "engineering, data"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAPI(t, 24*time.Hour)

			e := errBody(t, f.mustSend(http.StatusUnprocessableEntity, tc.method, tc.path, tc.body)).Error
			if e.Code != "invalid_profile" || e.Fields == nil || strings.Join(*e.Fields, "|") != tc.field {
				t.Fatalf("error = %+v, want invalid_profile naming %s", e, tc.field)
			}

			if !strings.Contains(e.Message, tc.allowed) {
				t.Errorf("message %q does not list %q", e.Message, tc.allowed)
			}

			f.mustSend(http.StatusNotFound, http.MethodGet, "/v1/me/profile", "")
		})
	}
}

// A value the profile already stores goes back unchanged, and a list with one new unknown element is refused for that
// element only (FULL).
func TestProfileWrites_AStoredValueIsAcceptedBack(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", completeCVPut)

	if _, err := f.pool.Exec(context.Background(),
		`UPDATE profiles SET cv_json = jsonb_set(jsonb_set(cv_json, '{seniority}', '"principal wizard"'),
			'{role_families}', '["engineering","astronaut"]')`); err != nil {
		t.Fatal(err)
	}

	back := `{"seniority":"principal wizard","target_role_families":["engineering","astronaut"]}`
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/preferences", back)

	rec := f.mustSend(http.StatusOK, http.MethodGet, "/v1/me/profile", "")
	if !strings.Contains(rec.Body.String(), `"principal wizard"`) || !strings.Contains(rec.Body.String(), "astronaut") {
		t.Errorf("stored values changed: %s", rec.Body)
	}

	rec = f.mustSend(http.StatusUnprocessableEntity, http.MethodPut, "/v1/me/preferences",
		`{"target_role_families":["engineering","astronaut","pilot"]}`)
	if e := errBody(t, rec).Error; e.Fields == nil || strings.Join(*e.Fields, "|") != "/target_role_families/2" {
		t.Errorf("fields = %v, want only the new element /target_role_families/2", e.Fields)
	}
}

// A stored role family that differs from its canonical form only in case and surrounding spaces (an old write) still
// goes back as its canonical value (the stored list is compared canonicalized); a new unknown element is refused.
func TestProfileWrites_ALegacyStoredRoleFamilyIsAcceptedBack(t *testing.T) {
	f := newAPI(t, 24*time.Hour)
	f.mustSend(http.StatusOK, http.MethodPut, "/v1/me/profile", completeCVPut)

	if _, err := f.pool.Exec(
		context.Background(),
		`UPDATE profiles SET cv_json = jsonb_set(cv_json, '{role_families}', '["engineering","  Astronaut "]')`,
	); err != nil {
		t.Fatal(err)
	}

	f.mustSend(
		http.StatusOK,
		http.MethodPut,
		"/v1/me/preferences",
		`{"target_role_families":["engineering","astronaut"]}`,
	)

	rec := f.mustSend(http.StatusUnprocessableEntity, http.MethodPut, "/v1/me/preferences",
		`{"target_role_families":["engineering","astronaut","pilot"]}`)
	if e := errBody(t, rec).Error; e.Fields == nil || strings.Join(*e.Fields, "|") != "/target_role_families/2" {
		t.Errorf("fields = %v, want only the new element /target_role_families/2", e.Fields)
	}
}
