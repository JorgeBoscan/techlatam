package greenhouse_test

import (
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// TestGreenhouse_DepartmentFromTheFixture: departments[0].name of a posting in
// the recorded reply; a posting without departments has none, and Greenhouse
// sends no language.
func TestGreenhouse_DepartmentFromTheFixture(t *testing.T) {
	want := map[string]string{"1001": "Platform Engineering", "1002": ""}
	for _, j := range mustListNormal(t) {
		if got := j.Facts.Department; got != want[j.ExternalID] {
			t.Errorf("posting %s Department = %q, want %q", j.ExternalID, got, want[j.ExternalID])
		}
		if j.Facts.Language != "" {
			t.Errorf("posting %s Language = %q, want empty", j.ExternalID, j.Facts.Language)
		}
	}
}

func TestGreenhouse_Department(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "the first department", Fields: `"departments": [{"id": 1, "name": "Sales"}, {"id": 2, "name": "Ops"}]`,
			Want: source.Facts{Department: "Sales"}},
		{Name: "trimmed", Fields: `"departments": [{"name": "  Sales "}]`, Want: source.Facts{Department: "Sales"}},
		{Name: "an oversized name is capped", Fields: `"departments": [{"name": "` + strings.Repeat("d", 250) + `"}]`,
			Want: source.Facts{Department: strings.Repeat("d", source.MaxDepartmentChars)}},
		{Name: "no departments", Fields: `"departments": []`},
		{Name: "departments null", Fields: `"departments": null`},
		{Name: "departments wrongly typed", Fields: `"departments": "Sales"`},
		{Name: "first item wrongly typed", Fields: `"departments": ["Sales"]`},
		{Name: "first name wrongly typed", Fields: `"departments": [{"name": 7}, {"name": "Ops"}]`},
		{Name: "first name null", Fields: `"departments": [{"name": null}, {"name": "Ops"}]`},
		{Name: "a department beside a place", Fields: `"location": {"name": "Chile"}, "departments": [{"name": "Ops"}]`,
			Want: source.Facts{Locations: []string{"Chile"}, Department: "Ops"}},
		{Name: "a bad place never loses the department", Fields: `"location": 4, "departments": [{"name": "Ops"}]`,
			Want: source.Facts{Department: "Ops"}},
	})
}
