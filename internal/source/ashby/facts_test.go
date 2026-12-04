package ashby_test

import (
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/ashby"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// listWithFields serves one posting made of plain members plus fields, and
// returns the one job it produces.
func listWithFields(t *testing.T, fields string) source.RawJob {
	t.Helper()
	members := `"id": "job-9001", "title": "Platform Engineer",
		"jobUrl": "https://jobs.ashbyhq.com/invented-zenith/job-9001",
		"descriptionHtml": "<p>Invented.</p>", "publishedAt": "2026-09-15T08:30:00-04:00"`
	if fields != "" {
		members += "," + fields
	}
	client, _, cleanup := sourcetest.NewClientForBody(t, "ashby", []byte(`{"jobs":[{`+members+`}]}`))
	defer cleanup()

	jobs, rejections, err := ashby.New(client).List(t.Context(), "invented-zenith")
	if err != nil || len(rejections) != 0 || len(jobs) != 1 {
		t.Fatalf("List() = %d jobs, %d rejections, %v; want 1 job, none, nil", len(jobs), len(rejections), err)
	}
	return jobs[0]
}

func TestAshby_Places(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "all places are names, in order, and no code is made up",
			Fields: `"location": "Remote - Colombia",
				"secondaryLocations": [{"location": "Chile"}, {"location": "Peru"}],
				"address": {"postalAddress": {"addressCountry": "European Union"}}`,
			Want: source.Facts{Locations: []string{"Remote - Colombia", "Chile", "Peru", "European Union"}}},
		{Name: "location alone", Fields: `"location": "Lima"`, Want: source.Facts{Locations: []string{"Lima"}}},
		{Name: "secondary locations alone", Fields: `"secondaryLocations": [{"location": "Chile"}]`,
			Want: source.Facts{Locations: []string{"Chile"}}},
		{Name: "address country alone", Fields: `"address": {"postalAddress": {"addressCountry": "Brazil"}}`,
			Want: source.Facts{Locations: []string{"Brazil"}}},
		{Name: "addressCountry null",
			Fields: `"location": "Lima", "address": {"postalAddress": {"addressCountry": null}}`,
			Want:   source.Facts{Locations: []string{"Lima"}}},
		{Name: "isRemote is ignored", Fields: `"isRemote": true`},
		{Name: "all null", Fields: `"location": null, "secondaryLocations": null, "address": null`},
		{
			Name:   "null parts on the way",
			Fields: `"address": {"postalAddress": null}, "secondaryLocations": [null, {"location": null}]`,
		},
		{
			Name:   "location wrongly typed",
			Fields: `"location": 4, "address": {"postalAddress": {"addressCountry": "Brazil"}}`,
		},
		{Name: "secondaryLocations wrongly typed", Fields: `"location": "Lima", "secondaryLocations": "Chile"`},
		{Name: "secondary item wrongly typed", Fields: `"location": "Lima", "secondaryLocations": ["Chile"]`},
		{
			Name:   "secondary location wrongly typed",
			Fields: `"location": "Lima", "secondaryLocations": [{"location": 1}]`,
		},
		{Name: "address wrongly typed", Fields: `"location": "Lima", "address": "Peru"`},
		{Name: "postalAddress wrongly typed", Fields: `"location": "Lima", "address": {"postalAddress": 5}`},
		{
			Name:   "addressCountry wrongly typed",
			Fields: `"location": "Lima", "address": {"postalAddress": {"addressCountry": ["Peru"]}}`,
		},
		{
			Name: "a location past the limit empties all",
			Fields: `"location": "Lima", "secondaryLocations": [{"location": "` + strings.Repeat(
				"p",
				source.MaxLocationChars+1,
			) + `"}]`,
		},
	})
}

func TestAshby_WorkMode(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "workplaceType as sent", Fields: `"workplaceType": "Remote", "isRemote": false`,
			Want: source.Facts{WorkMode: "Remote"}},
		{Name: "an unseen value is data", Fields: `"workplaceType": "OnSite"`, Want: source.Facts{WorkMode: "OnSite"}},
		{Name: "null", Fields: `"workplaceType": null`},
		{Name: "wrongly typed", Fields: `"workplaceType": false`},
		{Name: "past the limit", Fields: `"workplaceType": "` + strings.Repeat("w", source.MaxWorkModeChars+1) + `"`},
	})
}

func comp(parts ...string) string {
	return `"compensation": {"summaryComponents": [` + strings.Join(parts, ",") + `]}`
}

func salaryPart(typ, min, max, currency, interval string) string {
	return `{"compensationType": "` + typ + `", "minValue": ` + min + `, "maxValue": ` + max +
		`, "currencyCode": ` + currency + `, "interval": ` + interval + `}`
}

func TestAshby_Salary(t *testing.T) {
	year := `"1 YEAR"`
	usd := `"USD"`
	pay := &source.Salary{Min: sourcetest.F(60000), Max: sourcetest.F(80000), Currency: "USD", Interval: "1 YEAR"}
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "salary as sent", Fields: comp(salaryPart("Salary", "60000", "80000", usd, year)),
			Want: source.Facts{Salary: pay}},
		{
			Name: "the Salary part is used, not the first part",
			Fields: comp(
				salaryPart("Bonus", "1", "2", `"EUR"`, `"1 MONTH"`),
				salaryPart("EquityPercentage", "5", "9", `null`, `null`),
				salaryPart("Salary", "60000", "80000", usd, year),
			),
			Want: source.Facts{Salary: pay},
		},
		{
			Name:   "only non-salary parts",
			Fields: comp(salaryPart("Bonus", "1", "2", `"EUR"`, `"1 MONTH"`)),
			Want:   source.Facts{},
		},
		{
			Name: "two equal salaries are one",
			Fields: comp(
				salaryPart("Salary", "60000", "80000", usd, year),
				salaryPart("Salary", "60000", "80000", usd, year),
			),
			Want: source.Facts{Salary: pay},
		},
		{
			Name: "two different salaries send none, whichever is wider or first",
			Fields: comp(
				salaryPart("Salary", "60000", "80000", usd, year),
				salaryPart("Salary", "50000", "90000", usd, year),
			),
		},
		{
			Name: "two salaries differing only in currency send none",
			Fields: comp(
				salaryPart("Salary", "60000", "80000", usd, year),
				salaryPart("Salary", "60000", "80000", `"EUR"`, year),
			),
		},
		{
			Name: "a non-salary part does not make salaries differ",
			Fields: comp(
				salaryPart("Salary", "60000", "80000", usd, year),
				salaryPart("Commission", "1", "2", `"EUR"`, year),
			),
			Want: source.Facts{Salary: pay},
		},
		{Name: "min null is nil, not 0", Fields: comp(salaryPart("Salary", "null", "80000", usd, year)),
			Want: source.Facts{Salary: &source.Salary{Max: sourcetest.F(80000), Currency: "USD", Interval: "1 YEAR"}}},
		{Name: "max, currency and interval null", Fields: comp(salaryPart("Salary", "5", "null", `null`, `null`)),
			Want: source.Facts{Salary: &source.Salary{Min: sourcetest.F(5)}}},
		{Name: "max missing is nil, not 0",
			Fields: comp(`{"compensationType": "Salary", "minValue": 7, "currencyCode": "USD"}`),
			Want:   source.Facts{Salary: &source.Salary{Min: sourcetest.F(7), Currency: "USD"}}},
		{Name: "bad min leaves only min empty", Fields: comp(salaryPart("Salary", `"60k"`, "80000", usd, year)),
			Want: source.Facts{Salary: &source.Salary{Max: sourcetest.F(80000), Currency: "USD", Interval: "1 YEAR"}}},
		{Name: "bad max leaves only max empty", Fields: comp(salaryPart("Salary", "60000", `{}`, usd, year)),
			Want: source.Facts{Salary: &source.Salary{Min: sourcetest.F(60000), Currency: "USD", Interval: "1 YEAR"}}},
		{
			Name:   "bad currency leaves only currency empty",
			Fields: comp(salaryPart("Salary", "60000", "80000", `5`, year)),
			Want: source.Facts{
				Salary: &source.Salary{Min: sourcetest.F(60000), Max: sourcetest.F(80000), Interval: "1 YEAR"},
			},
		},
		{
			Name:   "bad interval leaves only interval empty",
			Fields: comp(salaryPart("Salary", "60000", "80000", usd, `[]`)),
			Want: source.Facts{
				Salary: &source.Salary{Min: sourcetest.F(60000), Max: sourcetest.F(80000), Currency: "USD"},
			},
		},
		{
			Name:   "currency past the limit",
			Fields: comp(salaryPart("Salary", "1", "2", `"`+strings.Repeat("c", source.MaxCurrencyChars+1)+`"`, year)),
			Want: source.Facts{
				Salary: &source.Salary{Min: sourcetest.F(1), Max: sourcetest.F(2), Interval: "1 YEAR"},
			},
		},
		{Name: "interval past the limit",
			Fields: comp(salaryPart("Salary", "1", "2", usd, `"`+strings.Repeat("i", source.MaxIntervalChars+1)+`"`)),
			Want:   source.Facts{Salary: &source.Salary{Min: sourcetest.F(1), Max: sourcetest.F(2), Currency: "USD"}}},
		{Name: "bad parts are skipped, the good salary stays",
			Fields: comp(`null`, `7`, `{"compensationType": 4}`, salaryPart("Salary", "60000", "80000", usd, year)),
			Want:   source.Facts{Salary: pay}},
		{
			Name: "compensationType null leaves the part out",
			Fields: comp(
				`{"compensationType": null, "minValue": 1}`,
				salaryPart("Salary", "60000", "80000", usd, year),
			),
			Want: source.Facts{Salary: pay},
		},
		{
			Name: "an unreadable Salary part and a different good one send none",
			Fields: comp(
				salaryPart("Salary", `"90000"`, `"100000"`, `null`, `null`),
				salaryPart("Salary", "50000", "60000", usd, year),
			),
		},
		{
			Name: "a good Salary part and a later unreadable one send none",
			Fields: comp(
				salaryPart("Salary", "50000", "60000", usd, year),
				salaryPart("Salary", `"90000"`, `"100000"`, `null`, `null`),
			),
		},
		{
			Name:   "a lone unreadable Salary part sends none",
			Fields: comp(salaryPart("Salary", `"90000"`, `"100000"`, `null`, `null`)),
		},
		{
			Name: "a Salary part with all four values null is skipped",
			Fields: comp(
				salaryPart("Salary", "null", "null", `null`, `null`),
				salaryPart("Salary", "50000", "60000", usd, year),
			),
			Want: source.Facts{Salary: &source.Salary{
				Min: sourcetest.F(50000), Max: sourcetest.F(60000), Currency: "USD", Interval: "1 YEAR"}},
		},
		{
			Name: "a Salary part with all four values missing is skipped",
			Fields: comp(
				`{"compensationType": "Salary"}`,
				salaryPart("Salary", "50000", "60000", usd, year),
			),
			Want: source.Facts{Salary: &source.Salary{
				Min: sourcetest.F(50000), Max: sourcetest.F(60000), Currency: "USD", Interval: "1 YEAR"}},
		},
		{Name: "compensation null", Fields: `"compensation": null`},
		{Name: "compensation wrongly typed", Fields: `"compensation": "80k"`},
		{Name: "summaryComponents wrongly typed", Fields: `"compensation": {"summaryComponents": "x"}`},
		{Name: "summaryComponents null", Fields: `"compensation": {"summaryComponents": null}`},
	})
}
