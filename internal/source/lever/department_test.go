package lever_test

import (
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// TestLever_DepartmentFromTheFixture: categories.department when sent, else
// categories.team; Lever sends no language.
func TestLever_DepartmentFromTheFixture(t *testing.T) {
	want := map[string]string{"a1": "Infrastructure", "a2": "Revenue"}
	for _, j := range mustListNormal(t) {
		if got := j.Facts.Department; got != want[j.ExternalID] {
			t.Errorf("posting %s Department = %q, want %q", j.ExternalID, got, want[j.ExternalID])
		}
		if j.Facts.Language != "" {
			t.Errorf("posting %s Language = %q, want empty", j.ExternalID, j.Facts.Language)
		}
	}
}

func TestLever_Department(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{
			Name:   "department",
			Fields: `"categories": {"department": "Revenue"}`,
			Want:   source.Facts{Department: "Revenue"},
		},
		{Name: "team alone", Fields: `"categories": {"team": "Sales"}`, Want: source.Facts{Department: "Sales"}},
		{Name: "department wins over team", Fields: `"categories": {"team": "Sales", "department": "Revenue"}`,
			Want: source.Facts{Department: "Revenue"}},
		{
			Name:   "a null department falls back to the team",
			Fields: `"categories": {"department": null, "team": "Sales"}`,
			Want:   source.Facts{Department: "Sales"},
		},
		{
			Name:   "an empty department falls back to the team",
			Fields: `"categories": {"department": "", "team": "Sales"}`,
			Want:   source.Facts{Department: "Sales"},
		},
		{Name: "a wrongly typed department falls back to the team",
			Fields: `"categories": {"department": 3, "team": "Sales"}`, Want: source.Facts{Department: "Sales"}},
		{
			Name:   "trimmed",
			Fields: `"categories": {"department": " Revenue "}`,
			Want:   source.Facts{Department: "Revenue"},
		},
		{Name: "an oversized department is capped",
			Fields: `"categories": {"department": "` + strings.Repeat("d", 250) + `"}`,
			Want:   source.Facts{Department: strings.Repeat("d", source.MaxDepartmentChars)}},
		{Name: "neither", Fields: `"categories": {"commitment": "Full-time"}`,
			Want: source.Facts{EmploymentType: "Full-time"}},
		{Name: "both wrongly typed", Fields: `"categories": {"department": 1, "team": ["x"]}`},
		{Name: "categories wrongly typed", Fields: `"categories": "Sales"`},
		{Name: "a department beside a place", Fields: `"categories": {"location": "Lima", "department": "Revenue"}`,
			Want: source.Facts{Locations: []string{"Lima"}, Department: "Revenue"}},
	})
}
