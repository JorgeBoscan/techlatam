// More tests of WP06 at the level of one job: what is handed to the parser and
// to the decision, what is counted and how, and what a version-only write
// does. Every job text here is invented.
package ingest_test

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/source"
)

func TestParsedUpsert_PlacesReachTheCountSortedAndOnceEach(t *testing.T) {
	w := newUWorld(t)
	var mu sync.Mutex
	var counted [][]string
	db := &faultDB{pool: w.pool, fail: func(sql string, args []any) error {
		if strings.Contains(sql, "INTO unknown_terms") {
			mu.Lock()
			defer mu.Unlock()
			places, _ := args[0].([]string)
			counted = append(counted, slices.Clone(places))
		}
		return nil
	}}
	raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
	// Out of order, one twice (the second time only once its NUL is gone), one that is empty once cleaned, and
	// one that sorts first only with its NULs.
	raw.Facts.Locations = []string{"Zeta", "Alpha", "Ze\x00ta", "\x00", "\x00\x00Beta", "Mid"}
	p := parsingFrom(t, parsingData(t, nil), placesEvaluator())
	if _, err := ingest.Upsert(w.ctx, db, w.v, w.company, raw, w.lim, p); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	want := []string{"Alpha", "Beta", "Mid", "Zeta"}
	if len(counted) != 1 || !slices.Equal(counted[0], want) {
		t.Errorf("places handed to the count = %q, want once, as %q (sorted, each once)", counted, want)
	}
}

func TestParsedUpsert_PlacesAreCutByCharacter(t *testing.T) {
	w := newUWorld(t)
	raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
	long := strings.Repeat("日", 201) // three bytes each: a cut by byte falls inside a character
	raw.Facts.Locations = []string{long}
	w.upsert(raw, parsingFrom(t, parsingData(t, nil), placesEvaluator()))
	want := strings.Repeat("日", 200)
	if got := unknownTermCounts(w.ctx, t, w.pool); len(got) != 1 || got[want] != 1 {
		t.Errorf("places = %v, want the first 200 characters, whole, counted once", keysOf(got))
	}
}

func TestParsedUpsert_FactsReachTheParserAndTheDecision(t *testing.T) {
	w := newUWorld(t)
	real := parsingSample(t)
	var gotParse parse.Input
	var gotGeo geo.Input
	p := ingest.Parsing{
		Gazetteer: real.Gazetteer,
		Parser: fakeParser{version: "p", parse: func(in parse.Input) parse.Features {
			gotParse = in
			return real.Parser.Parse(in)
		}},
		Evaluator: evaluatorFunc("e", func(in geo.Input) geo.Result {
			gotGeo = in
			return geo.Result{Eligibility: geo.Eligibility{Status: geo.StatusUnknown}}
		}),
	}
	w.upsert(factsJob(upsertJobURL), p)

	if gotParse.WorkMode != "remote" {
		t.Errorf("work mode given to Parse = %q, want the source's: remote", gotParse.WorkMode)
	}
	if s := gotParse.Salary; s == nil || s.Currency != "USD" || s.Interval != "1 YEAR" {
		t.Errorf("salary given to Parse = %+v, want the source's", s)
	}
	if !slices.Equal(gotGeo.CountryCodes, []string{"CL"}) {
		t.Errorf("country codes given to Decide = %q, want [CL]", gotGeo.CountryCodes)
	}
	if !slices.Equal(gotGeo.Locations, []string{"Remote, Chile"}) {
		t.Errorf("locations given to Decide = %q, want the source's", gotGeo.Locations)
	}
	if gotGeo.WorkMode != "remote" {
		t.Errorf("work mode given to Decide = %q, want the parsed one: remote", gotGeo.WorkMode)
	}
}

func TestParsedUpsert_AVersionOnlyWriteMarksTheJobSeen(t *testing.T) {
	w := newUWorld(t)
	dir := parsingData(t, nil)
	raw := factsJob(upsertJobURL)
	w.upsert(raw, parsingFrom(t, dir, geo.Evaluator{}))

	// The job was missed in an earlier run and is hidden; the source lists it again, under new rules.
	if _, err := w.pool.Exec(w.ctx,
		"UPDATE jobs SET missed_runs = 1, last_seen_at = '2020-01-01T00:00:00Z' WHERE url = $1", raw.URL); err != nil {
		t.Fatalf("age the job: %v", err)
	}
	if res := w.upsert(raw, parsingFrom(t, dir, everyoneEligible("rules/1"))); res.Outcome != ingest.OutcomeUnchanged {
		t.Fatalf("outcome = %q, want unchanged", res.Outcome)
	}
	r := w.row(raw.URL)
	var seen time.Time
	if err := w.pool.QueryRow(w.ctx, "SELECT last_seen_at FROM jobs WHERE url = $1", raw.URL).Scan(&seen); err != nil {
		t.Fatalf("read last_seen_at: %v", err)
	}
	if r.MissedRuns != 0 || time.Since(seen) > time.Minute {
		t.Errorf("after a version-only write: missed_runs = %d, last seen %v ago, want 0 and now", r.MissedRuns,
			time.Since(seen))
	}
}

func TestParsedUpsert_PlacesAreCountedInTheJobsTransaction(t *testing.T) {
	p := parsingFrom(t, parsingData(t, nil), placesEvaluator())
	newJob := func() source.RawJob {
		raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
		raw.Facts.Locations = []string{"Atlantis"}
		return raw
	}

	t.Run("a count that fails takes the job with it", func(t *testing.T) {
		w := newUWorld(t)
		db := &faultDB{pool: w.pool, fail: failSQL("INTO unknown_terms")}
		if _, err := ingest.Upsert(w.ctx, db, w.v, w.company, newJob(), w.lim, p); err == nil {
			t.Fatal("Upsert succeeded although the count was forced to fail")
		}
		if n := upsertCountJobRows(w.ctx, t, w.pool, upsertJobURL); n != 0 {
			t.Errorf("%d job row(s) stored although their places could not be counted, want 0", n)
		}
	})
	t.Run("a commit that fails takes the count with it", func(t *testing.T) {
		w := newUWorld(t)
		db := &faultDB{pool: w.pool, commitErr: func() error { return errors.New("forced commit failure") }}
		if _, err := ingest.Upsert(w.ctx, db, w.v, w.company, newJob(), w.lim, p); err == nil {
			t.Fatal("Upsert succeeded although the commit was forced to fail")
		}
		if got := unknownTermCounts(w.ctx, t, w.pool); len(got) != 0 {
			t.Errorf("places %v were counted although the job was not stored, want none", keysOf(got))
		}
		// Control: the same job stores and counts when nothing fails.
		w.upsert(newJob(), p)
		if got := unknownTermCounts(w.ctx, t, w.pool); got["Atlantis"] != 1 {
			t.Errorf("control: places = %v, want Atlantis counted once", keysOf(got))
		}
	})
}

func TestParsedUpsert_ANULInThePublisherNameOrCreditDoesNotLoseTheJob(t *testing.T) {
	w := newUWorld(t)
	raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
	raw.Attribution.Name = "Green\x00house"
	raw.Attribution.Credit = "via\x00 Green\x00house"
	w.upsert(raw, parsingSample(t))
	src := decodeMap(t, w.row(raw.URL).Sources)
	if src["name"] != "Greenhouse" || src["attribution"] != "via Greenhouse" {
		t.Errorf("source object = %v, want the name and the credit without NUL characters", src)
	}
}
