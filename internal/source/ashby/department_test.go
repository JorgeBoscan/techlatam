package ashby_test

import (
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// TestAshby_DepartmentFromTheFixture: the posting's department (its team is
// not read); Ashby sends no language.
func TestAshby_DepartmentFromTheFixture(t *testing.T) {
	want := map[string]string{"job-2001": "Avionics", "job-2002": ""}
	for _, j := range mustListNormal(t) {
		if got := j.Facts.Department; got != want[j.ExternalID] {
			t.Errorf("posting %s Department = %q, want %q", j.ExternalID, got, want[j.ExternalID])
		}
		if j.Facts.Language != "" {
			t.Errorf("posting %s Language = %q, want empty", j.ExternalID, j.Facts.Language)
		}
	}
}

func TestAshby_Department(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "department", Fields: `"department": "Engineering"`, Want: source.Facts{Department: "Engineering"}},
		{Name: "the team is not a department", Fields: `"team": "Flight Software"`},
		{Name: "department beside team", Fields: `"department": "Engineering", "team": "Flight Software"`,
			Want: source.Facts{Department: "Engineering"}},
		{Name: "trimmed", Fields: `"department": "  Engineering"`, Want: source.Facts{Department: "Engineering"}},
		{Name: "an oversized department is capped", Fields: `"department": "` + strings.Repeat("d", 250) + `"`,
			Want: source.Facts{Department: strings.Repeat("d", source.MaxDepartmentChars)}},
		{Name: "null", Fields: `"department": null`},
		{Name: "wrongly typed", Fields: `"department": {"name": "Engineering"}`},
		{Name: "a department beside a place", Fields: `"location": "Lima", "department": "Engineering"`,
			Want: source.Facts{Locations: []string{"Lima"}, Department: "Engineering"}},
	})
}
