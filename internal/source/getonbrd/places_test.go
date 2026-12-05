package getonbrd_test

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

func city(name, country string) string {
	return `{"id": "1", "type": "tenant_city", "attributes": {"name": "` + name + `", "country": "` + country + `"}}`
}

func cities(items ...string) string {
	return `"location_cities": {"data": [` + strings.Join(items, ",") + `]}`
}

// TestGetOnBrd_PlacesFromRealJobs runs the real place fields of testdata/gob_places.json
// (see testdata/README.md) through the adapter. Each job's expected Facts are
// written here by hand from the fixture: countries other than "Remote", then
// location_tenants, location_regions and location_cities names, in that order;
// remote_modality as the work mode; no country code, since the reply sends none.
func TestGetOnBrd_PlacesFromRealJobs(t *testing.T) {
	data, err := os.ReadFile("testdata/gob_places.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Data []struct {
			ID         string          `json:"id"`
			Attributes json.RawMessage `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	want := map[string]source.Facts{
		"gob-01": {WorkMode: "fully_remote"},
		"gob-02": {WorkMode: "fully_remote"},
		"gob-03": {WorkMode: "fully_remote"},
		"gob-04": {WorkMode: "fully_remote"},
		"gob-05": {WorkMode: "remote_local", Locations: []string{"Chile"}},
		"gob-06": {WorkMode: "remote_local", Locations: []string{"Chile", "Colombia", "Argentina", "Perú"}},
		"gob-07": {WorkMode: "remote_local", Locations: []string{"México"}},
		"gob-08": {WorkMode: "remote_local", Locations: []string{"Chile"}},
		"gob-09": {WorkMode: "remote_local", Locations: []string{
			"Argentina", "Ecuador", "Perú", "Chile", "México", "Colombia", "Centroamérica"}},
		"gob-10": {WorkMode: "remote_local", Locations: []string{
			"Argentina", "Perú", "Ecuador", "Chile", "México", "Colombia", "Centroamérica"}},
		"gob-11": {WorkMode: "remote_local", Locations: []string{
			"Cuba", "Dominican Republic", "Puerto Rico", "México", "Centroamérica", "Sudamérica"}},
		"gob-12": {WorkMode: "remote_local", Locations: []string{"México", "Centroamérica", "Sudamérica"}},
		"gob-13": {WorkMode: "hybrid", Locations: []string{"Chile", "Santiago"}},
		"gob-14": {WorkMode: "hybrid", Locations: []string{"Chile", "Santiago"}},
		"gob-15": {WorkMode: "hybrid", Locations: []string{"Colombia", "Bogotá"}},
		"gob-16": {WorkMode: "hybrid", Locations: []string{"Argentina", "Buenos Aires"}},
		"gob-17": {WorkMode: "hybrid", Locations: []string{"Chile", "Santiago", "Valparaíso", "Rancagua"}},
		"gob-18": {WorkMode: "no_remote", Locations: []string{"Chile", "Colombia", "Bogotá", "Santiago"}},
		"gob-19": {WorkMode: "hybrid", Locations: []string{"Chile", "Uruguay", "Santiago", "Montevideo"}},
		"gob-20": {WorkMode: "remote_local", Locations: []string{
			"Colombia", "Perú", "Chile", "Ecuador", "Bolivia", "Paraguay", "Argentina"}},
		"gob-21": {WorkMode: "remote_local", Locations: []string{
			"Perú",
			"Argentina",
			"Panama",
			"Costa Rica",
			"Uruguay",
			"Ecuador",
			"México",
			"Chile",
			"Colombia",
			"Brasil",
		}},
		"gob-22": {WorkMode: "remote_local", Locations: []string{
			"Chile", "Argentina", "Colombia", "Ecuador", "México", "Centroamérica"}},
		"gob-23": {WorkMode: "remote_local", Locations: []string{
			"Argentina", "Perú", "Chile", "México", "Uruguay", "Colombia", "Paraguay"}},
		// The one hand-written job: a string remote_zone is a place name.
		"gob-24": {WorkMode: "fully_remote", Locations: []string{"LATAM"}},
	}
	if len(fixture.Data) != len(want) {
		t.Fatalf("fixture has %d jobs, the table has %d", len(fixture.Data), len(want))
	}
	postings := make([]string, len(fixture.Data))
	for i, j := range fixture.Data {
		fields := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(string(j.Attributes)), "{"), "}")
		postings[i] = posting(j.ID, fields)
	}
	jobs, rejections, _ := listPostings(t, "1", postings...)
	if len(rejections) != 0 || len(jobs) != len(want) {
		t.Fatalf("List() = %d jobs, %d rejections; want %d, none", len(jobs), len(rejections), len(want))
	}
	for i, j := range fixture.Data {
		if got := jobs[i].Facts; !reflect.DeepEqual(got, want[j.ID]) {
			t.Errorf("%s: Facts = %+v, want %+v", j.ID, got, want[j.ID])
		}
	}
}

func TestGetOnBrd_Cities(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "a city is a place, its country is not added", Fields: cities(city("Bogotá", "Colombia")),
			Want: source.Facts{Locations: []string{"Bogotá"}}},
		{Name: "after countries, tenants and regions", Fields: cities(city("Bogotá", "Colombia")) + `, ` +
			regions(south) + `, ` + tenants(chile) + `, "countries": ["Peru"]`,
			Want: source.Facts{Locations: []string{"Peru", "Chile", "Sudamérica", "Bogotá"}}},
		{Name: "several cities in order", Fields: cities(city("Santiago", "Chile"), city("Lima", "Perú")),
			Want: source.Facts{Locations: []string{"Santiago", "Lima"}}},
		{Name: "empty", Fields: `"countries": ["Chile"], ` + cities(),
			Want: source.Facts{Locations: []string{"Chile"}}},
		{Name: "null", Fields: `"countries": ["Chile"], "location_cities": null`,
			Want: source.Facts{Locations: []string{"Chile"}}},
		{Name: "a null item is skipped", Fields: `"location_cities": {"data": [null, ` + city("Lima", "Perú") + `]}`,
			Want: source.Facts{Locations: []string{"Lima"}}},
		{Name: "a city with no name makes the job unknown", Fields: `"countries": ["Chile"], ` +
			cities(`{"id": "1", "attributes": {"country": "Chile"}}`)},
		{Name: "cities wrongly typed", Fields: `"countries": ["Chile"], "location_cities": "Santiago"`},
	})
}

func TestGetOnBrd_RemoteZone(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "a string is a place name", Fields: `"remote_zone": "LATAM"`,
			Want: source.Facts{Locations: []string{"LATAM"}}},
		{Name: "after every other place", Fields: `"remote_zone": "LATAM", ` + cities(city("Lima", "Perú")) +
			`, ` + regions(south) + `, ` + tenants(chile) + `, "countries": ["Remote", "Peru"]`,
			Want: source.Facts{Locations: []string{"Peru", "Chile", "Sudamérica", "Lima", "LATAM"}}},
		{
			Name:   "a bare work-mode word is not a place",
			Fields: `"remote_zone": "Remote", "remote_modality": "fully_remote"`,
			Want:   source.Facts{WorkMode: "fully_remote"},
		},
		{Name: "null", Fields: `"remote_zone": null`},
		{Name: "an empty string", Fields: `"remote_zone": ""`},
		{Name: "a blank string", Fields: `"remote_zone": "  "`},
		{
			Name:   "an object is ignored, other places stay",
			Fields: `"remote_zone": {"name": "LATAM"}, "countries": ["Chile"]`,
			Want:   source.Facts{Locations: []string{"Chile"}},
		},
		{Name: "a list is ignored, other places stay", Fields: `"remote_zone": ["LATAM"], "countries": ["Chile"]`,
			Want: source.Facts{Locations: []string{"Chile"}}},
		{Name: "a number is ignored, other places stay", Fields: `"remote_zone": 7, "countries": ["Chile"]`,
			Want: source.Facts{Locations: []string{"Chile"}}},
		{Name: "a boolean is ignored, other places stay", Fields: `"remote_zone": true, "countries": ["Chile"]`,
			Want: source.Facts{Locations: []string{"Chile"}}},
		{Name: "past the length limit empties both lists",
			Fields: `"countries": ["Chile"], "remote_zone": "` + strings.Repeat("z", source.MaxLocationChars+1) + `"`},
	})
}

// TestGetOnBrd_LanguageAndCategory: lang is the language only when it is a
// two-letter code; category_name is the department (the area the board files
// the job under).
func TestGetOnBrd_LanguageAndCategory(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "es", Fields: `"lang": "es"`, Want: source.Facts{Language: "es"}},
		{Name: "en", Fields: `"lang": "en"`, Want: source.Facts{Language: "en"}},
		{Name: "upper case is lowered", Fields: `"lang": "EN"`, Want: source.Facts{Language: "en"}},
		{Name: "lang_not_specified is unknown", Fields: `"lang": "lang_not_specified"`},
		{Name: "a regional tag is unknown", Fields: `"lang": "EN-us"`},
		{Name: "a name is unknown", Fields: `"lang": "english"`},
		{Name: "null", Fields: `"lang": null`},
		{Name: "wrongly typed", Fields: `"lang": 4`},
		{Name: "category_name is the department", Fields: `"category_name": "Programming"`,
			Want: source.Facts{Department: "Programming"}},
		{Name: "trimmed", Fields: `"category_name": " Sales "`, Want: source.Facts{Department: "Sales"}},
		{Name: "an oversized category is capped", Fields: `"category_name": "` + strings.Repeat("c", 250) + `"`,
			Want: source.Facts{Department: strings.Repeat("c", source.MaxDepartmentChars)}},
		{Name: "category null", Fields: `"category_name": null`},
		{Name: "category wrongly typed", Fields: `"category_name": ["Sales"]`},
		{Name: "both, beside a place", Fields: `"lang": "es", "category_name": "Sales", "countries": ["Chile"]`,
			Want: source.Facts{Language: "es", Department: "Sales", Locations: []string{"Chile"}}},
	})
}

// TestGetOnBrd_LanguageAndCategoryFromTheFixture: normal.json's first posting
// states es and Programming, its second states lang_not_specified and Sales.
func TestGetOnBrd_LanguageAndCategoryFromTheFixture(t *testing.T) {
	want := map[string][2]string{
		"logistics-coordinator-meridian-remote": {"es", "Programming"},
		"fleet-analyst-meridian-remote":         {"", "Sales"},
	}
	for _, j := range mustListNormal(t) {
		if got := [2]string{j.Facts.Language, j.Facts.Department}; got != want[j.ExternalID] {
			t.Errorf("%s: language and department = %q, want %q", j.ExternalID, got, want[j.ExternalID])
		}
	}
}
