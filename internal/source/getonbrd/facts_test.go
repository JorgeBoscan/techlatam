package getonbrd_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/getonbrd"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// Expanded tags, as the live reply shapes them (invented jobs, real shapes).
var (
	chile    = tag("chile", "country", "Chile")
	colombia = tag("colombia", "country", "Colombia")
	peru     = tag("peru", "country", "Perú")
	central  = tag("central_america", "region", "Centroamérica")
	south    = tag("south_america", "region", "Sudamérica")
)

// posting is one invented posting whose attributes are plain members plus
// fields; its link is its own page, named by slug.
func posting(slug, fields string) string {
	attrs := `"title": "Platform Engineer", "company": {"data": {"id": 1001, "type": "company"}},
		"description": "<p>Invented.</p>", "published_at": 1796069238`
	if fields != "" {
		attrs += "," + fields
	}
	return `{"id": "platform-engineer-` + slug + `", "type": "job", "attributes": {` + attrs + `},
		"links": {"public_url": "https://www.getonbrd.com/jobs/invented-` + slug + `"}}`
}

// listPostings serves one reply of the postings and lists page target of it.
func listPostings(t *testing.T, target string, postings ...string) ([]source.RawJob, []source.Rejection, []string) {
	t.Helper()
	body := `{"data": [` + strings.Join(postings, ",") + `],
		"meta": {"page": 1, "per_page": 50, "total_pages": 1}, "links": {}}`
	client, reqs, cleanup := sourcetest.NewClientForBody(t, "getonbrd", []byte(body))
	defer cleanup()

	adapter := getonbrd.New(client, "Get on Board")
	adapter.PrimeCompanyName(testCompanyID, testCompanyName)
	jobs, rejections, err := adapter.List(t.Context(), target)
	if err != nil {
		t.Fatalf("List() error = %v, want nil", err)
	}
	return jobs, rejections, reqs.URIs()
}

// listWithFields serves one posting whose attributes are plain members plus
// fields, and returns the one job it produces.
func listWithFields(t *testing.T, fields string) source.RawJob {
	t.Helper()
	jobs, rejections, _ := listPostings(t, "1", posting("9001", fields))
	if len(rejections) != 0 || len(jobs) != 1 {
		t.Fatalf("List() = %d jobs, %d rejections; want 1 job, none", len(jobs), len(rejections))
	}
	return jobs[0]
}

func TestGetOnBrd_Places(t *testing.T) {
	many := strings.TrimSuffix(strings.Repeat(`"x",`, source.MaxLocations+1), ",")
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "countries are names, as sent, with no code", Fields: `"countries": ["Chile", "Colombia"]`,
			Want: source.Facts{Locations: []string{"Chile", "Colombia"}}},
		{Name: "Remote is a work mode, not a place", Fields: `"countries": ["Remote"]`},
		{Name: "remote in any case is not a place", Fields: `"countries": [" REMOTE ", "Chile"]`,
			Want: source.Facts{Locations: []string{"Chile"}}},
		{Name: "a name that merely contains Remote is a place", Fields: `"countries": ["Remote - Chile"]`,
			Want: source.Facts{Locations: []string{"Remote - Chile"}}},
		{Name: "missing", Fields: `"remote": true`},
		{Name: "null", Fields: `"countries": null`},
		{
			Name:   "null item is skipped",
			Fields: `"countries": [null, "Peru"]`,
			Want:   source.Facts{Locations: []string{"Peru"}},
		},
		{Name: "wrongly typed", Fields: `"countries": "Chile"`},
		{Name: "item wrongly typed", Fields: `"countries": ["Chile", 56]`},
		{Name: "too many", Fields: `"countries": [` + many + `]`},
		{
			Name:   "one past the length limit",
			Fields: `"countries": ["` + strings.Repeat("p", source.MaxLocationChars+1) + `"]`,
		},
	})
}

// tag is one expanded location tag, as the live reply shapes it.
func tag(id, typ, name string) string {
	return `{"id": "` + id + `", "type": "` + typ + `", "attributes": {"name": "` + name + `"}}`
}

func tenants(items ...string) string {
	return `"location_tenants": {"data": [` + strings.Join(items, ",") + `]}`
}

func regions(items ...string) string {
	return `"location_regions": {"data": [` + strings.Join(items, ",") + `]}`
}

// TestGetOnBrd_CountryTags: tenants then regions, after the countries, as sent.
func TestGetOnBrd_CountryTags(t *testing.T) {
	remote := `"countries": ["Remote"], `
	lots := make([]string, source.MaxLocations+1)
	for i := range lots {
		lots[i] = tag("x", "country", "x")
	}
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "Remote (Chile)", Fields: remote + `"remote_modality": "remote_local", ` + tenants(chile),
			Want: source.Facts{Locations: []string{"Chile"}, WorkMode: "remote_local"}},
		{Name: "several countries", Fields: remote + tenants(chile, colombia, peru),
			Want: source.Facts{Locations: []string{"Chile", "Colombia", "Perú"}}},
		{Name: "a country plus a region, tenants before regions whatever the order sent",
			Fields: remote + regions(central) + `, ` + tenants(chile),
			Want:   source.Facts{Locations: []string{"Chile", "Centroamérica"}}},
		{Name: "a region alone", Fields: remote + regions(south),
			Want: source.Facts{Locations: []string{"Sudamérica"}}},
		{Name: "two regions", Fields: remote + regions(south, central),
			Want: source.Facts{Locations: []string{"Sudamérica", "Centroamérica"}}},
		{Name: "a hybrid job with no tags", Fields: `"countries": ["Chile"], "remote_modality": "no_remote"`,
			Want: source.Facts{Locations: []string{"Chile"}, WorkMode: "no_remote"}},
		{Name: "fully remote with no tags has no place", Fields: remote + `"remote_modality": "fully_remote"`,
			Want: source.Facts{WorkMode: "fully_remote"}},
		{Name: "fully remote with empty tags has no place",
			Fields: remote + `"remote_modality": "fully_remote", ` + tenants() + `, ` + regions(),
			Want:   source.Facts{WorkMode: "fully_remote"}},
		{Name: "duplicates stay", Fields: `"countries": ["Chile"], ` + tenants(chile),
			Want: source.Facts{Locations: []string{"Chile", "Chile"}}},
		{Name: "no countries sent, tags alone", Fields: tenants(chile),
			Want: source.Facts{Locations: []string{"Chile"}}},
		{Name: "tenants not sent, regions sent", Fields: `"location_tenants": null, ` + regions(south),
			Want: source.Facts{Locations: []string{"Sudamérica"}}},
		{
			Name:   "a null location_tenants and location_regions",
			Fields: remote + `"location_tenants": null, "location_regions": null`,
			Want:   source.Facts{},
		},
		{
			Name:   "no data member is not sent",
			Fields: remote + `"location_tenants": {}, "location_regions": {"data": null}`,
			Want:   source.Facts{},
		},
		{Name: "a null item is skipped", Fields: remote + `"location_tenants": {"data": [null, ` + chile + `, null]}`,
			Want: source.Facts{Locations: []string{"Chile"}}},
		{
			Name:   "exactly the item limit",
			Fields: tenants(lots[:source.MaxLocations]...),
			Want: source.Facts{
				Locations: strings.Split(strings.TrimSuffix(strings.Repeat("x,", source.MaxLocations), ","), ","),
			},
		},
		{Name: "past the item limit through tags", Fields: tenants(lots...)},
		{
			Name: "countries and tags together past the limit",
			Fields: `"countries": [` + strings.TrimSuffix(
				strings.Repeat(`"x",`, source.MaxLocations),
				",",
			) + `], ` + tenants(
				chile,
			),
		},
		{Name: "tenants and regions together past the limit",
			Fields: tenants(lots[:30]...) + `, ` + regions(lots[:21]...)},
		{Name: "a name at the length limit",
			Fields: tenants(tag("a", "country", strings.Repeat("p", source.MaxLocationChars))),
			Want:   source.Facts{Locations: []string{strings.Repeat("p", source.MaxLocationChars)}}},
		{Name: "a name past the length limit empties both lists",
			Fields: remote + tenants(chile, tag("a", "country", strings.Repeat("p", source.MaxLocationChars+1)))},
	})
}

// TestGetOnBrd_CountryTagsThatStopArriving: a tag without a usable name is
// never a place, never loses the job, and takes every other place with it.
func TestGetOnBrd_CountryTagsThatStopArriving(t *testing.T) {
	remote := `"countries": ["Remote"], `
	bad := func(name, tags string) sourcetest.FactCase {
		return sourcetest.FactCase{Name: name, Fields: remote + tags}
	}
	one := func(item string) string { return `"location_tenants": {"data": [` + item + `]}` }
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		bad(
			"ids only",
			one(
				`{"id": "chile", "type": "country"}`,
			)+`, `+`"location_regions": {"data": [{"id": "south_america", "type": "region"}]}`,
		),
		bad("ids only in regions", `"location_regions": {"data": [{"id": "south_america", "type": "region"}]}`),
		bad("attributes missing", one(`{"id": "chile", "type": "country"}`)),
		bad("attributes null", one(`{"id": "chile", "attributes": null}`)),
		bad("attributes empty", one(`{"id": "chile", "attributes": {}}`)),
		bad("attributes a string", one(`{"id": "chile", "attributes": "Chile"}`)),
		bad("attributes a list", one(`{"id": "chile", "attributes": ["Chile"]}`)),
		bad("name null", one(`{"id": "chile", "attributes": {"name": null}}`)),
		bad("name empty", one(`{"id": "chile", "attributes": {"name": ""}}`)),
		bad("name blank", one(`{"id": "chile", "attributes": {"name": "  \t "}}`)),
		bad("name a number", one(`{"id": "chile", "attributes": {"name": 56}}`)),
		bad("name a list", one(`{"id": "chile", "attributes": {"name": ["Chile"]}}`)),
		bad("name an object", one(`{"id": "chile", "attributes": {"name": {"es": "Chile"}}}`)),
		bad("item a string", one(`"chile"`)),
		bad("item a number", one(`56`)),
		bad("item a list", one(`["chile"]`)),
		bad("data a string", `"location_tenants": {"data": "chile"}`),
		bad("data an object", `"location_tenants": {"data": {}}`),
		bad("data a number", `"location_tenants": {"data": 1}`),
		bad("tenants a string", `"location_tenants": "chile"`),
		bad("tenants a list", `"location_tenants": []`),
		bad("tenants a number", `"location_tenants": 1`),
		bad("tenants true", `"location_tenants": true`),
		bad("regions a string", `"location_regions": "south_america"`),
		bad("regions a list", `"location_regions": []`),
		bad("regions data a string", `"location_regions": {"data": "x"}`),
		bad("Chile, then a tag with no name", tenants(chile, `{"id": "peru", "type": "country"}`)),
		bad("Chile, then a tag with a blank name", tenants(chile, tag("peru", "country", " "))),
		bad("good tenants, nameless region", tenants(chile)+`, `+regions(`{"id": "south_america"}`)),
		bad("nameless tenant, good region", `"location_tenants": {"data": [{"id": "chile"}]}, `+regions(south)),
		{
			Name:   "a listed country beside a nameless tag",
			Fields: `"countries": ["Chile", "Peru"], ` + one(`{"id": "x"}`),
		},
		{
			Name:   "a nameless tag beside good ones and no countries",
			Fields: tenants(chile) + `, ` + regions(`{"id": "r"}`, south),
		},
	})
}

// TestGetOnBrd_RequestsTheTags: the search asks for the three expanded tag lists as
// its last parameter, in the one request, whatever the reply holds.
func TestGetOnBrd_RequestsTheTags(t *testing.T) {
	const want = "/api/v0/search/jobs?query=&page=1&per_page=50" +
		"&expand=%5B%22location_tenants%22%2C%22location_regions%22%2C%22location_cities%22%5D"
	for name, postings := range map[string][]string{
		"no jobs":           nil,
		"jobs without tags": {posting("1", `"countries": ["Chile"]`), posting("2", "")},
		"jobs with tags": {
			posting("1", tenants(chile)),
			posting("2", regions(south)),
			posting("3", tenants(chile)+", "+regions(south)),
		},
		"tags and no tags": {posting("1", tenants(chile)), posting("2", "")},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, uris := listPostings(t, "1", postings...)
			if len(uris) != 1 || uris[0] != want {
				t.Errorf("requests = %q, want exactly [%q]", uris, want)
			}
		})
	}
}

// TestGetOnBrd_AsksForTheTargetPage: the page asked for is the one named, not
// always page 1.
func TestGetOnBrd_AsksForTheTargetPage(t *testing.T) {
	_, _, uris := listPostings(t, "7", posting("1", tenants(chile)))
	const want = "/api/v0/search/jobs?query=&page=7&per_page=50" +
		"&expand=%5B%22location_tenants%22%2C%22location_regions%22%2C%22location_cities%22%5D"
	if len(uris) != 1 || uris[0] != want {
		t.Errorf("requests = %q, want exactly [%q]", uris, want)
	}
}

// TestGetOnBrd_TaggedJobIsOtherwiseExact: the tags change the places and
// nothing else; link, title, source object and key are exactly as sent.
func TestGetOnBrd_TaggedJobIsOtherwiseExact(t *testing.T) {
	got := listWithFields(t, tenants(chile)+", "+regions(south))
	const link = "https://www.getonbrd.com/jobs/invented-9001"
	want := source.RawJob{
		SourceKey:      "getonbrd",
		ExternalID:     "platform-engineer-9001",
		URL:            link,
		Title:          "Platform Engineer",
		RawDescription: "<p>Invented.</p>",
		PostedAt:       time.Unix(1796069238, 0).UTC(),
		EmployerName:   testCompanyName,
		EmployerID:     "1001",
		Attribution: source.Attribution{
			Name: "Get on Board", Type: "job_board", URL: link, Credit: "Get on Board",
		},
		Facts: source.Facts{Locations: []string{"Chile", "Sudamérica"}},
	}
	got.Attribution.RetrievedAt = time.Time{}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("job =\n %+v\nwant\n %+v", got, want)
	}
}

func TestGetOnBrd_WorkMode(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "remote_local is sent as is, not mapped", Fields: `"remote_modality": "remote_local", "remote": true`,
			Want: source.Facts{WorkMode: "remote_local"}},
		{Name: "an unseen value is data", Fields: `"remote_modality": "fully_remote"`,
			Want: source.Facts{WorkMode: "fully_remote"}},
		{Name: "remote alone is ignored", Fields: `"remote": true`},
		{Name: "null", Fields: `"remote_modality": null`},
		{Name: "wrongly typed", Fields: `"remote_modality": 3`},
		{Name: "past the limit", Fields: `"remote_modality": "` + strings.Repeat("w", source.MaxWorkModeChars+1) + `"`},
	})
}

func TestGetOnBrd_Salary(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{
			Name:   "both bounds as sent, no currency or interval made up",
			Fields: `"min_salary": 2500, "max_salary": 4000.5`,
			Want:   source.Facts{Salary: &source.Salary{Min: sourcetest.F(2500), Max: sourcetest.F(4000.5)}},
		},
		{Name: "min alone, max missing is nil, not 0", Fields: `"min_salary": 2500`,
			Want: source.Facts{Salary: &source.Salary{Min: sourcetest.F(2500)}}},
		{Name: "max alone, min null is nil, not 0", Fields: `"min_salary": null, "max_salary": 4000`,
			Want: source.Facts{Salary: &source.Salary{Max: sourcetest.F(4000)}}},
		{Name: "max null is nil, not 0", Fields: `"min_salary": 5, "max_salary": null`,
			Want: source.Facts{Salary: &source.Salary{Min: sourcetest.F(5)}}},
		{Name: "a sent 0 is 0", Fields: `"min_salary": 0, "max_salary": 10`,
			Want: source.Facts{Salary: &source.Salary{Min: sourcetest.F(0), Max: sourcetest.F(10)}}},
		{Name: "both null", Fields: `"min_salary": null, "max_salary": null`},
		{Name: "bad min leaves only min empty", Fields: `"min_salary": "2500", "max_salary": 4000`,
			Want: source.Facts{Salary: &source.Salary{Max: sourcetest.F(4000)}}},
		{Name: "bad max leaves only max empty", Fields: `"min_salary": 2500, "max_salary": [4000]`,
			Want: source.Facts{Salary: &source.Salary{Min: sourcetest.F(2500)}}},
		{Name: "both bad", Fields: `"min_salary": true, "max_salary": {}`},
	})
}

func TestGetOnBrd_ExtraText(t *testing.T) {
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "projects, functions, benefits, desirable, in that order",
			Fields: `"desirable": "<p>d</p>", "benefits": "<p>b</p>", "functions": "<p>f</p>", "projects": "<p>p</p>"`,
			Want:   source.Facts{ExtraText: []string{"<p>p</p>", "<p>f</p>", "<p>b</p>", "<p>d</p>"}}},
		{Name: "projects alone", Fields: `"projects": "<p>p</p>"`, Want: source.Facts{ExtraText: []string{"<p>p</p>"}}},
		{
			Name:   "functions alone",
			Fields: `"functions": "<p>f</p>"`,
			Want:   source.Facts{ExtraText: []string{"<p>f</p>"}},
		},
		{Name: "benefits alone", Fields: `"benefits": "<p>b</p>"`, Want: source.Facts{ExtraText: []string{"<p>b</p>"}}},
		{
			Name:   "desirable alone",
			Fields: `"desirable": "<p>d</p>"`,
			Want:   source.Facts{ExtraText: []string{"<p>d</p>"}},
		},
		{Name: "all null", Fields: `"projects": null, "functions": null, "benefits": null, "desirable": null`},
		{Name: "wrongly typed pieces lose only themselves",
			Fields: `"projects": 1, "functions": ["f"], "benefits": "<p>b</p>", "desirable": {"a": 1}`,
			Want:   source.Facts{ExtraText: []string{"<p>b</p>"}}},
	})
}

// TestGetOnBrd_ExtraTextNeverTouchesTheDescription: the extra pieces ride in
// Facts and RawDescription stays as sent.
func TestGetOnBrd_ExtraTextNeverTouchesTheDescription(t *testing.T) {
	job := listWithFields(t, `"projects": "<p>p</p>", "benefits": "<p>b</p>"`)
	if job.RawDescription != "<p>Invented.</p>" {
		t.Errorf("RawDescription = %q, want it untouched by extra text", job.RawDescription)
	}
}

func TestGetOnBrd_EveryFactBadAtOnce(t *testing.T) {
	job := listWithFields(t, `"countries": 1, "remote_modality": 2, "min_salary": "3", "max_salary": "4",
		"projects": 5, "functions": 6, "benefits": 7, "desirable": 8`)
	f := job.Facts
	if f.Salary != nil || len(f.Locations) != 0 || f.WorkMode != "" || len(f.ExtraText) != 0 {
		t.Errorf("Facts = %+v, want all empty", f)
	}
}

// TestGetOnBrd_OneBadTagLeavesTheOtherJobsAlone: in one reply the job with a
// bad tag is unknown, every other job keeps its own places, and the order of
// the jobs stays the order sent.
func TestGetOnBrd_OneBadTagLeavesTheOtherJobsAlone(t *testing.T) {
	nameless := `{"id": "peru", "type": "country"}`
	jobs, rejections, uris := listPostings(t, "1",
		posting("1", `"countries": ["Remote"], `+tenants(nameless)),
		posting("2", `"countries": ["Remote"], `+tenants(chile)),
		posting("3", regions(south)+`, "location_tenants": {"data": [{"attributes": {"name": 5}}]}`),
		posting("4", `"countries": ["Remote"], `+tenants(colombia)+`, `+regions(central)),
		posting("5", `"countries": ["Chile"]`),
		posting("6", tenants(chile, nameless)),
		posting("7", ""),
		posting("8", regions(south)),
	)
	if len(rejections) != 0 || len(uris) != 1 {
		t.Fatalf("rejections = %v, requests = %q; want none and one request", rejections, uris)
	}
	want := []struct {
		id        string
		locations []string
	}{
		{"platform-engineer-1", nil},
		{"platform-engineer-2", []string{"Chile"}},
		{"platform-engineer-3", nil},
		{"platform-engineer-4", []string{"Colombia", "Centroamérica"}},
		{"platform-engineer-5", []string{"Chile"}},
		{"platform-engineer-6", nil},
		{"platform-engineer-7", nil},
		{"platform-engineer-8", []string{"Sudamérica"}},
	}
	if len(jobs) != len(want) {
		t.Fatalf("got %d jobs, want %d", len(jobs), len(want))
	}
	for i, w := range want {
		if jobs[i].ExternalID != w.id || !reflect.DeepEqual(jobs[i].Facts.Locations, w.locations) ||
			len(jobs[i].Facts.CountryCodes) != 0 {
			t.Errorf("job %d = %s %q %q, want %s %q", i, jobs[i].ExternalID, jobs[i].Facts.Locations,
				jobs[i].Facts.CountryCodes, w.id, w.locations)
		}
	}
}

// TestGetOnBrd_TagNamesAreSentAsTheyAre: names are passed on untouched; bytes
// that are not UTF-8, deep nesting and a mix of good and bad tags never panic,
// lose the job or fail the run.
func TestGetOnBrd_TagNamesAreSentAsTheyAre(t *testing.T) {
	deep := strings.Repeat("[", 500) + strings.Repeat("]", 500)
	deepObj := strings.Repeat(`{"a":`, 500) + "1" + strings.Repeat("}", 500)
	remote := `"countries": ["Remote"], `
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "spaces around a name stay", Fields: tenants(tag("a", "country", "  Chile ")),
			Want: source.Facts{Locations: []string{"  Chile "}}},
		{Name: "a tab inside a name stays", Fields: tenants(tag("a", "country", `Costa\tRica`)),
			Want: source.Facts{Locations: []string{"Costa\tRica"}}},
		{Name: "a name that is not valid UTF-8", Fields: remote + tenants(tag("a", "country", "Ch\xffile"), chile),
			Want: source.Facts{Locations: []string{"Ch�ile", "Chile"}}},
		{Name: "a name that is only invalid UTF-8", Fields: remote + tenants(tag("a", "country", "\xff\xfe")),
			Want: source.Facts{Locations: []string{"��"}}},
		{Name: "a name nested deep", Fields: remote + tenants(chile, `{"attributes": {"name": `+deep+`}}`)},
		{Name: "attributes nested deep", Fields: remote + tenants(`{"attributes": `+deep+`}`)},
		{Name: "a name an object nested deep", Fields: remote + tenants(`{"attributes": {"name": `+deepObj+`}}`)},
		{Name: "an item nested deep", Fields: remote + `"location_tenants": {"data": [` + deep + `]}`},
		{Name: "a list nested deep", Fields: remote + `"location_regions": ` + deep},
		{Name: "an unread member nested deep", Fields: remote + tenants(
			`{"id": "chile", "meta": `+deep+`, "attributes": {"name": "Chile"}}`),
			Want: source.Facts{Locations: []string{"Chile"}}},
		{Name: "good, bad, good", Fields: remote + tenants(chile, `{"attributes": {"name": null}}`, peru)},
		{Name: "bad, good", Fields: tenants(`{"attributes": {"name": 5}}`, chile)},
		{Name: "good regions, bad tenants", Fields: tenants(`{"attributes": {"name": " "}}`) + `, ` + regions(south)},
		{
			Name:   "regions an object with no data, nested deep, is not sent",
			Fields: tenants(chile) + `, "location_regions": ` + deepObj,
			Want:   source.Facts{Locations: []string{"Chile"}},
		},
	})
}
