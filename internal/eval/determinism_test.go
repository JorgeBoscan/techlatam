package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/geo"
)

// manyJobs are two jobs with lists: the first carries a red flag in each language, so Parse returns three and the
// restriction gives three reasons; the second gets an answer from severalPlaces. A list in a changing order changes
// the bytes.
func manyJobs() []job {
	return []job{
		{
			Lang: "en", Title: "Senior Engineer", Locations: []string{"anywhere"},
			Text: "Must reside in the United States. Debes residir en Estados Unidos. Deve residir nos Estados Unidos.",
			Expect: expectation{
				WorkMode: unknownValue, Seniority: "senior", RedFlags: []string{"en", "es", "pt"},
			},
		},
		{
			Lang: "en", Title: "Engineer", Locations: []string{"many places"},
			Expect: expectation{WorkMode: unknownValue, Seniority: unknownValue, Countries: latam},
		},
	}
}

// severalPlaces lists five countries, two regions and three reasons for one place, each list out of order, and
// knows nothing about any other place.
func severalPlaces() geo.Evaluator {
	return geo.Evaluator{Version: "several/1", Evaluate: func(_ *geo.Gazetteer, in geo.Input) geo.Result {
		if len(in.Locations) == 0 || in.Locations[0] != "many places" {
			return geo.Result{Eligibility: geo.Eligibility{Status: geo.StatusUnknown}}
		}
		return geo.Result{Eligibility: geo.Eligibility{
			Status:    geo.StatusEligible,
			Countries: []string{"MX", "CO", "CL", "BR", "AR"},
			Regions:   []string{"worldwide", "LATAM"},
			Reasons:   []string{"region", "place", "exclusion"},
		}}
	}}
}

// NFR-004: the same input gives the same bytes, 100 times: what is stored for each job, and the whole report. The
// jobs include one with several red flags and one with several countries, regions and reasons, so that a list in a
// changing order shows.
func TestSameInputSameJSON(t *testing.T) {
	p, g := load(t, sampleData)
	jobs := append(testJobs(t), manyJobs()...)
	ev := severalPlaces()
	stored := func(j job) []byte {
		o := evaluateJob(p, g, ev, j)
		raw, err := json.Marshal([]any{o.features, o.result.Eligibility})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	report := func() []byte {
		raw, err := json.Marshal(buildReport(jobs, p, g, ev, "test"))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	first := make([][]byte, len(jobs))
	for i, j := range jobs {
		first[i] = stored(j)
	}
	firstReport := report()
	for run := range 100 {
		for i, j := range jobs {
			if !bytes.Equal(first[i], stored(j)) {
				t.Fatalf("job %d gave different JSON on run %d", i+1, run+1)
			}
		}
		if !bytes.Equal(firstReport, report()) {
			t.Fatalf("the report differed on run %d", run+1)
		}
	}
}

// Control: the two jobs really do have several entries in each list, or the test above proves nothing.
func TestSameInputSameJSON_JobsHaveSeveralEntries(t *testing.T) {
	p, g := load(t, sampleData)
	jobs := manyJobs()
	if n := len(evaluateJob(p, g, severalPlaces(), jobs[0]).features.RedFlags); n != 3 {
		t.Errorf("%d red flags, want 3", n)
	}
	res := evaluateJob(p, g, severalPlaces(), jobs[1]).result
	if len(res.Countries) != 5 || len(res.Regions) != 2 || len(res.Reasons) != 3 {
		t.Errorf("countries %v, regions %v, reasons %v", res.Countries, res.Regions, res.Reasons)
	}
}
