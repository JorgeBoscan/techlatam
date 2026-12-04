package greenhouse_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/source/greenhouse"
	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// listWithFields serves one posting made of plain members plus fields, and
// returns the one job it produces.
func listWithFields(t *testing.T, fields string) source.RawJob {
	t.Helper()
	members := `"id": 9001, "title": "Platform Engineer",
		"absolute_url": "https://job-boards.greenhouse.io/invented-nebula/jobs/9001",
		"content": "<p>Invented.</p>", "first_published": "2026-09-15T08:30:00-04:00"`
	if fields != "" {
		members += "," + fields
	}
	client, _, cleanup := sourcetest.NewClientForBody(t, "greenhouse", []byte(`{"jobs":[{`+members+`}]}`))
	defer cleanup()

	jobs, rejections, err := greenhouse.New(client).List(t.Context(), "invented-nebula")
	if err != nil || len(rejections) != 0 || len(jobs) != 1 {
		t.Fatalf("List() = %d jobs, %d rejections, %v; want 1 job, none, nil", len(jobs), len(rejections), err)
	}
	return jobs[0]
}

func TestGreenhouse_Facts(t *testing.T) {
	const places = "Remote, Canada; Remote, United States"
	sourcetest.RunFactCases(t, listWithFields, []sourcetest.FactCase{
		{Name: "location.name is sent as is",
			Fields: `"location": {"name": "` + places + `"}`,
			Want:   source.Facts{Locations: []string{places}}},
		{Name: "location missing is not sent", Fields: `"updated_at": "2026-11-20T10:00:00-05:00"`},
		{Name: "location null", Fields: `"location": null`},
		{Name: "location.name null", Fields: `"location": {"name": null}`},
		{Name: "location.name wrongly typed", Fields: `"location": {"name": 7}`},
		{Name: "location wrongly typed", Fields: `"location": "Remote"`},
		{Name: "location.name past the limit",
			Fields: `"location": {"name": "` + strings.Repeat("p", source.MaxLocationChars+1) + `"}`},
	})
}

// listWithDate serves one posting like listWithFields' plain one, but with
// first_published stated as dateMember (a JSON value) and a location.
func listWithDate(t *testing.T, dateMember string) source.RawJob {
	t.Helper()
	body := `{"jobs":[{"id": 9001, "title": "Platform Engineer",
		"absolute_url": "https://job-boards.greenhouse.io/invented-nebula/jobs/9001",
		"content": "<p>Invented.</p>", "first_published": ` + dateMember + `,
		"location": {"name": "Lima"}}]}`
	client, _, cleanup := sourcetest.NewClientForBody(t, "greenhouse", []byte(body))
	defer cleanup()
	jobs, rejections, err := greenhouse.New(client).List(t.Context(), "invented-nebula")
	if err != nil || len(rejections) != 0 || len(jobs) != 1 {
		t.Fatalf("List() = %d jobs, %d rejections, %v; want 1 job, none, nil", len(jobs), len(rejections), err)
	}
	return jobs[0]
}

// TestGreenhouse_FirstPublishedWronglyTyped: a first_published that is not a
// string loses only the date. The job and the reply stay, and the other
// fields are as they would be with a date.
func TestGreenhouse_FirstPublishedWronglyTyped(t *testing.T) {
	plain := listWithDate(t, `"2026-09-15T08:30:00-04:00"`)
	if plain.PostedAt.IsZero() {
		t.Fatal("plain posting has no date")
	}
	for name, value := range map[string]string{
		"null": `null`, "number": `1700000000`, "object": `{"a": 1}`, "list": `["2026-09-15T08:30:00-04:00"]`,
		"true": `true`, "false": `false`, "unparseable text": `"yesterday"`,
	} {
		t.Run(name, func(t *testing.T) {
			got := listWithDate(t, value)
			if !got.PostedAt.IsZero() {
				t.Errorf("PostedAt = %s, want zero (no date sent)", got.PostedAt)
			}
			got.PostedAt, got.Attribution.RetrievedAt = plain.PostedAt, plain.Attribution.RetrievedAt
			if !reflect.DeepEqual(got, plain) {
				t.Errorf("job changed beyond the date:\n got %+v\nwant %+v", got, plain)
			}
		})
	}
}
