package lever_test

import (
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/lever"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// listWithFields serves one posting made of plain members plus fields, and
// returns the one job it produces.
func listWithFields(t *testing.T, fields string) source.RawJob {
	t.Helper()
	members := `"id": "z1", "text": "Platform Engineer",
		"hostedUrl": "https://jobs.lever.co/invented-atlas/z1",
		"createdAt": 1735700000000, "description": "<div>Invented.</div>"`
	if fields != "" {
		members += "," + fields
	}
	client, _, cleanup := sourcetest.NewClientForBody(t, "lever", []byte(`[{`+members+`}]`))
	defer cleanup()

	jobs, rejections, err := lever.New(client).List(t.Context(), "invented-atlas")
	if err != nil || len(rejections) != 0 || len(jobs) != 1 {
		t.Fatalf("List() = %d jobs, %d rejections, %v; want 1 job, none, nil", len(jobs), len(rejections), err)
	}
	return jobs[0]
}

func TestLever_Places(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{
			Name: "location, all locations and country, kept apart and as sent",
			Fields: `"country": "BR", "categories": {"location": "Sao Paulo",
				"allLocations": ["Sao Paulo", "Remote - Chile"]}`,
			Want: source.Facts{
				Locations:    []string{"Sao Paulo", "Sao Paulo", "Remote - Chile"},
				CountryCodes: []string{"BR"}},
		},
		{Name: "only the country code", Fields: `"country": "MX"`,
			Want: source.Facts{CountryCodes: []string{"MX"}}},
		{Name: "only categories.location", Fields: `"categories": {"location": "Lima"}`,
			Want: source.Facts{Locations: []string{"Lima"}}},
		{Name: "only categories.allLocations", Fields: `"categories": {"allLocations": ["Lima"]}`,
			Want: source.Facts{Locations: []string{"Lima"}}},
		{Name: "everything null", Fields: `"country": null, "categories": {"location": null, "allLocations": null}`},
		{Name: "categories null", Fields: `"categories": null`},
		{Name: "null list item is skipped", Fields: `"categories": {"allLocations": [null, "Lima"]}`,
			Want: source.Facts{Locations: []string{"Lima"}}},
		{Name: "country wrongly typed empties both", Fields: `"country": 55, "categories": {"location": "Lima"}`},
		{Name: "location wrongly typed empties both", Fields: `"country": "PE", "categories": {"location": ["Lima"]}`},
		{
			Name:   "allLocations wrongly typed empties both",
			Fields: `"country": "PE", "categories": {"allLocations": "Lima"}`,
		},
		{Name: "allLocations item wrongly typed empties both",
			Fields: `"country": "PE", "categories": {"allLocations": ["Lima", 3]}`},
		{Name: "categories wrongly typed empties both", Fields: `"country": "PE", "categories": "Lima"`},
		{
			Name: "country past the limit empties both",
			Fields: `"country": "` + strings.Repeat(
				"c",
				source.MaxCountryCodeChars+1,
			) + `", "categories": {"location": "Lima"}`,
		},
	})
}

func TestLever_WorkMode(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "sent as is", Fields: `"workplaceType": "unspecified"`, Want: source.Facts{WorkMode: "unspecified"}},
		{
			Name:   "an unseen value is data",
			Fields: `"workplaceType": "hybrid-ish"`,
			Want:   source.Facts{WorkMode: "hybrid-ish"},
		},
		{Name: "null", Fields: `"workplaceType": null`},
		{Name: "wrongly typed", Fields: `"workplaceType": {"a": 1}`},
		{Name: "past the limit", Fields: `"workplaceType": "` + strings.Repeat("w", source.MaxWorkModeChars+1) + `"`},
	})
}

func TestLever_Salary(t *testing.T) {
	full := &source.Salary{
		Min: sourcetest.F(90000), Max: sourcetest.F(120000.5), Currency: "USD", Interval: "per-year-salary"}
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "sent as is",
			Fields: `"salaryRange": {"min": 90000, "max": 120000.5, "currency": "USD", "interval": "per-year-salary"}`,
			Want:   source.Facts{Salary: full}},
		{Name: "missing", Fields: `"applyUrl": "https://jobs.lever.co/invented-atlas/z1/apply"`},
		{Name: "null", Fields: `"salaryRange": null`},
		{Name: "wrongly typed", Fields: `"salaryRange": "80k"`},
		{
			Name:   "min missing is nil, not 0",
			Fields: `"salaryRange": {"max": 100, "currency": "USD", "interval": "per-month-salary"}`,
			Want: source.Facts{
				Salary: &source.Salary{Max: sourcetest.F(100), Currency: "USD", Interval: "per-month-salary"},
			},
		},
		{Name: "max null is nil, not 0", Fields: `"salaryRange": {"min": 100, "max": null}`,
			Want: source.Facts{Salary: &source.Salary{Min: sourcetest.F(100)}}},
		{
			Name:   "min, currency and interval null",
			Fields: `"salaryRange": {"min": null, "max": 5, "currency": null, "interval": null}`,
			Want:   source.Facts{Salary: &source.Salary{Max: sourcetest.F(5)}},
		},
		{
			Name:   "max null keeps the rest",
			Fields: `"salaryRange": {"min": 1, "max": null, "currency": "USD", "interval": "x"}`,
			Want:   source.Facts{Salary: &source.Salary{Min: sourcetest.F(1), Currency: "USD", Interval: "x"}},
		},
		{
			Name:   "bad min leaves only min empty",
			Fields: `"salaryRange": {"min": "90000", "max": 5, "currency": "USD", "interval": "x"}`,
			Want:   source.Facts{Salary: &source.Salary{Max: sourcetest.F(5), Currency: "USD", Interval: "x"}},
		},
		{
			Name:   "bad max leaves only max empty",
			Fields: `"salaryRange": {"min": 4, "max": [], "currency": "USD", "interval": "x"}`,
			Want:   source.Facts{Salary: &source.Salary{Min: sourcetest.F(4), Currency: "USD", Interval: "x"}},
		},
		{
			Name:   "bad currency leaves only currency empty",
			Fields: `"salaryRange": {"min": 4, "max": 5, "currency": 1, "interval": "x"}`,
			Want:   source.Facts{Salary: &source.Salary{Min: sourcetest.F(4), Max: sourcetest.F(5), Interval: "x"}},
		},
		{
			Name:   "bad interval leaves only interval empty",
			Fields: `"salaryRange": {"min": 4, "max": 5, "currency": "USD", "interval": true}`,
			Want:   source.Facts{Salary: &source.Salary{Min: sourcetest.F(4), Max: sourcetest.F(5), Currency: "USD"}},
		},
		{
			Name:   "currency past the limit",
			Fields: `"salaryRange": {"min": 4, "currency": "` + strings.Repeat("c", source.MaxCurrencyChars+1) + `"}`,
			Want:   source.Facts{Salary: &source.Salary{Min: sourcetest.F(4)}},
		},
		{
			Name:   "interval past the limit",
			Fields: `"salaryRange": {"min": 4, "interval": "` + strings.Repeat("i", source.MaxIntervalChars+1) + `"}`,
			Want:   source.Facts{Salary: &source.Salary{Min: sourcetest.F(4)}},
		},
	})
}

func TestLever_ExtraText(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{
			Name: "list text and content, in order",
			Fields: `"lists": [{"text": "Requirements", "content": "<li>Go</li>"},
				{"text": "Benefits", "content": "<li>Tea</li>"}]`,
			Want: source.Facts{ExtraText: []string{"Requirements", "<li>Go</li>", "Benefits", "<li>Tea</li>"}},
		},
		{Name: "null text or content loses only itself",
			Fields: `"lists": [{"text": null, "content": "<li>c</li>"}, {"text": "t", "content": null}]`,
			Want:   source.Facts{ExtraText: []string{"<li>c</li>", "t"}}},
		{Name: "list text alone", Fields: `"lists": [{"text": "Only a heading"}]`,
			Want: source.Facts{ExtraText: []string{"Only a heading"}}},
		{Name: "list content alone", Fields: `"lists": [{"content": "<li>Only content</li>"}]`,
			Want: source.Facts{ExtraText: []string{"<li>Only content</li>"}}},
		{Name: "additional alone", Fields: `"additional": "<p>More</p>"`,
			Want: source.Facts{ExtraText: []string{"<p>More</p>"}}},
		{Name: "additionalPlain alone", Fields: `"additionalPlain": "More"`,
			Want: source.Facts{ExtraText: []string{"More"}}},
		{Name: "additional wins over additionalPlain", Fields: `"additional": "<p>More</p>", "additionalPlain": "More"`,
			Want: source.Facts{ExtraText: []string{"<p>More</p>"}}},
		{Name: "all nulls", Fields: `"lists": null, "additional": null, "additionalPlain": null`},
		{Name: "lists wrongly typed", Fields: `"lists": "Requirements", "additionalPlain": "More"`,
			Want: source.Facts{ExtraText: []string{"More"}}},
		{
			Name: "bad pieces lose only themselves",
			Fields: `"lists": [null, 5, {"text": 1, "content": "<li>kept</li>"}], "additional": 9,
				"additionalPlain": "plain"`,
			Want: source.Facts{ExtraText: []string{"<li>kept</li>", "plain"}},
		},
		{Name: "many pieces, no limit on their number",
			Fields: `"lists": [` + strings.TrimSuffix(strings.Repeat(`{"text": "t"},`, 300), ",") + `]`,
			Want:   source.Facts{ExtraText: strings.Split(strings.TrimSuffix(strings.Repeat("t,", 300), ","), ",")}},
	})
}

// TestLever_ExtraTextNeverTouchesTheDescription is the other half of the
// extra-text rule: the pieces ride in Facts, and RawDescription stays as sent.
func TestLever_ExtraTextNeverTouchesTheDescription(t *testing.T) {
	job := listWithFields(t, `"lists": [{"text": "Heading", "content": "<li>x</li>"}], "additional": "<p>y</p>"`)
	if job.RawDescription != "<div>Invented.</div>" {
		t.Errorf("RawDescription = %q, want it untouched by extra text", job.RawDescription)
	}
}

// TestLever_EveryFactBadAtOnce keeps the job when all facts are unreadable.
func TestLever_EveryFactBadAtOnce(t *testing.T) {
	job := listWithFields(t, `"country": 1, "categories": 2, "workplaceType": 3, "salaryRange": 4, "lists": 5,
		"additional": 6, "additionalPlain": 7`)
	if job.Facts.Salary != nil || len(job.Facts.Locations) != 0 || job.Facts.WorkMode != "" ||
		len(job.Facts.ExtraText) != 0 {
		t.Errorf("Facts = %+v, want all empty", job.Facts)
	}
}

func TestLever_EmploymentTypeFromTheFixture(t *testing.T) {
	for _, j := range mustListNormal(t) {
		if got := j.Facts.EmploymentType; got != "Full-time" {
			t.Errorf("posting %s EmploymentType = %q, want categories.commitment", j.ExternalID, got)
		}
	}
}

func TestLever_EmploymentType(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "trimmed", Fields: `"categories": {"commitment": " Part-time "}`,
			Want: source.Facts{EmploymentType: "Part-time"}},
		{Name: "wrongly typed", Fields: `"categories": {"commitment": 3}`, Want: source.Facts{}},
		{Name: "null", Fields: `"categories": {"commitment": null}`, Want: source.Facts{}},
	})
}
