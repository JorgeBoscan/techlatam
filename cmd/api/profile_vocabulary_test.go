package main

import (
	"net/http"
	"strings"
	"testing"
)

// The production wiring of the API (serviceOptions, newBase) gives the profile service the active settings set's
// vocabulary: a new seniority outside the taxonomy is a 422 naming the allowed levels (v1-46).
func TestProfileRoute_RefusesASeniorityOutsideTheActiveTaxonomy(t *testing.T) {
	w := newAddedJobsWorld(t)
	w.as(w.a)

	code, body := w.do(http.MethodPut, "/v1/me/profile", strings.Replace(addJobProfile, `"senior"`, `"wizard"`, 1))
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("a seniority outside the taxonomy = %d %v, want 422", code, body)
	}

	if msg, _ := body["error"].(map[string]any)["message"].(string); !strings.Contains(msg, "senior") {
		t.Errorf("message %q does not list the allowed levels", msg)
	}
}
