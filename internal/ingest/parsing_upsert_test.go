// Tests of WP06 at the level of one job: what Upsert stores when a parser is
// configured, and when it writes again. The run-level tests (regions, damaged
// runs, the daily clock) are in parsing_run_test.go.
//
// Every test pairs its absence checks with a positive control on the same
// job, and each one was made to fail with the wrong change its Definition of
// Done row names (see the WP06 report).
package ingest_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/source"
)

const (
	upsertJobURL = "https://boards.greenhouse.io/acme/jobs/1"

	// A phrase the sample red flags match.
	redFlagText = "must reside in the United States"

	// parsingFiller is longer than the excerpt cap (1,200 characters), so
	// whatever follows it is outside the stored excerpt.
	parsingFillerWords = 60
)

// uWorld is one Upsert test's world: a fresh database and the limits and
// company every call needs.
type uWorld struct {
	t       *testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	v       *schema.Validator
	lim     source.Limits
	company pgtype.UUID
}

func newUWorld(t *testing.T) *uWorld {
	t.Helper()
	ctx := context.Background()
	q, pool := upsertFreshSchema(ctx, t)
	_, lim := runFixtureSet(t, parsingCompaniesYAML, parsingLimitsYAML)
	return &uWorld{t: t, ctx: ctx, pool: pool, v: upsertValidator(t), lim: lim, company: upsertSeedCompany(ctx, t, q)}
}

// upsert stores raw with p and fails the test on an error.
func (w *uWorld) upsert(raw source.RawJob, p ingest.Parsing, opts ...ingest.UpsertOption) ingest.Result {
	w.t.Helper()
	res, err := ingest.Upsert(w.ctx, w.pool, w.v, w.company, raw, w.lim, p, opts...)
	if err != nil {
		w.t.Fatalf("Upsert(%s): %v", raw.URL, err)
	}
	return res
}

func (w *uWorld) row(url string) parsingRow {
	w.t.Helper()
	return readParsingRow(w.ctx, w.t, w.pool, url)
}

// parsingFiller is text longer than the excerpt cap.
func parsingFiller() string {
	return strings.Repeat("Filler text for the excerpt. ", parsingFillerWords)
}

func amount(v float64) *float64 { return &v }

// factsJob is a job that has every kind of fact, and a description whose tail
// lies past the stored excerpt.
func factsJob(url string) source.RawJob {
	raw := upsertGreenhouseJob(url, "Backend Engineer")
	raw.RawDescription = "<p>" + parsingFiller() + " TAIL ONE</p>"
	raw.Facts = source.Facts{
		Locations:    []string{"Remote, Chile"},
		CountryCodes: []string{"CL"},
		WorkMode:     "remote",
		Salary:       &source.Salary{Min: amount(100), Max: amount(200), Currency: "USD", Interval: "1 YEAR"},
		ExtraText:    []string{"Benefits: snacks"},
	}
	return raw
}

func hasKey(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

func decodeEligibility(t *testing.T, r parsingRow) geo.Eligibility {
	t.Helper()
	var el geo.Eligibility
	if err := json.Unmarshal(r.Eligibility, &el); err != nil {
		t.Fatalf("decode eligibility: %v", err)
	}
	return el
}

// sourceCopy returns raw as the same posting seen by another ATS source.
func sourceCopy(raw source.RawJob, key string) source.RawJob {
	raw.SourceKey = key
	return raw
}

func TestParsedUpsert_FeaturesAndSourceStoredTogetherAndFitTheirSchemas(t *testing.T) {
	w := newUWorld(t)
	p := parsingSample(t)

	plain := upsertGreenhouseJob(upsertJobURL, "Senior Backend Engineer")
	plain.PostedAt = time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	flagged := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/2", "Engineer")
	flagged.RawDescription = "<p>Note: " + redFlagText + ".</p>"
	w.upsert(plain, p)
	w.upsert(flagged, p)

	for _, url := range []string{plain.URL, flagged.URL} {
		r := w.row(url)
		checkStoredShape(t, r)
		if !r.Version.Valid || len(r.Version.String) != 64 {
			t.Errorf("%s: rules_version = %+v, want a 64-character hash", url, r.Version)
		}
		if !r.PostedAt.Valid && url == plain.URL {
			t.Error("posted_at is null, want the source's date")
		}
	}
	rp := w.row(plain.URL)
	feats := decodeMap(t, rp.Features)
	if flags, ok := feats["red_flags"].([]any); !ok || len(flags) != 0 {
		t.Errorf("red_flags = %#v, want an empty list (not null)", feats["red_flags"])
	}
	if salary, _ := feats["salary"].(map[string]any); salary == nil || !hasKey(salary, "min") ||
		!hasKey(salary, "max") {
		t.Error("salary lacks its min or max key, want every key present")
	}
	if st := decodeEligibility(t, rp); st.Status != geo.StatusUnknown {
		t.Errorf("plain job status = %q, want unknown (zero evaluator)", st.Status)
	}
	rf := w.row(flagged.URL)
	if el := decodeEligibility(t, rf); el.Status != geo.StatusRestricted || len(el.Countries) != 0 ||
		len(el.Reasons) != 1 || !strings.HasPrefix(el.Reasons[0], "red_flag:") {
		t.Errorf("flagged job eligibility = %+v, want restricted with one red_flag reason and no countries", el)
	}
	if src := decodeMap(t, rf.Sources); src["name"] != "Greenhouse" || src["url"] != flagged.URL {
		t.Errorf("sources_json = %s, want the source object", rf.Sources)
	}
}

func TestParsedUpsert_ABrokenWriteLeavesNeitherTheJobNorItsFeatures(t *testing.T) {
	w := newUWorld(t)
	p := parsingSample(t)
	raw := upsertGreenhouseJob(upsertJobURL, "Backend Engineer")

	db := &faultDB{pool: w.pool, fail: failSQL("INTO job_features")}
	if _, err := ingest.Upsert(w.ctx, db, w.v, w.company, raw, w.lim, p); err == nil {
		t.Fatal("Upsert succeeded although the features write was forced to fail")
	}
	if n := upsertCountJobRows(w.ctx, t, w.pool, raw.URL); n != 0 {
		t.Errorf("%d job row(s) left behind a failed features write, want 0 (one transaction)", n)
	}
	// Control: the same job stores when nothing fails.
	w.upsert(raw, p)
	if n := upsertCountJobRows(w.ctx, t, w.pool, raw.URL); n != 1 {
		t.Errorf("control: %d job row(s), want 1", n)
	}
}

func TestParsedUpsert_EveryInputChangeIsSeen(t *testing.T) {
	cases := map[string]func(*source.RawJob){
		"locations":       func(r *source.RawJob) { r.Facts.Locations = []string{"Remote, Peru"} },
		"country codes":   func(r *source.RawJob) { r.Facts.CountryCodes = []string{"PE"} },
		"work mode":       func(r *source.RawJob) { r.Facts.WorkMode = "hybrid" },
		"salary":          func(r *source.RawJob) { r.Facts.Salary.Max = amount(300) },
		"salary minimum":  func(r *source.RawJob) { r.Facts.Salary.Min = amount(150) },
		"salary currency": func(r *source.RawJob) { r.Facts.Salary.Currency = "EUR" },
		"salary interval": func(r *source.RawJob) { r.Facts.Salary.Interval = "1 MONTH" },
		"extra text":      func(r *source.RawJob) { r.Facts.ExtraText = []string{"Benefits: tea"} },
		"text past the excerpt": func(r *source.RawJob) {
			r.RawDescription = "<p>" + parsingFiller() + " TAIL TWO</p>"
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			w := newUWorld(t)
			p := parsingSample(t)
			base := factsJob(upsertJobURL)
			if res := w.upsert(base, p); res.Outcome != ingest.OutcomeStored {
				t.Fatalf("first outcome = %q, want stored", res.Outcome)
			}
			if res := w.upsert(base, p); res.Outcome != ingest.OutcomeUnchanged {
				t.Fatalf("control: an identical job gave %q, want unchanged", res.Outcome)
			}
			changed := factsJob(upsertJobURL)
			change(&changed)
			if res := w.upsert(changed, p); res.Outcome != ingest.OutcomeUpdated {
				t.Errorf("a changed %s gave %q, want updated", name, res.Outcome)
			}
		})
	}
}

func TestParsedUpsert_ARepeatWritesNothingAndRetrievedAtIsNotInput(t *testing.T) {
	w := newUWorld(t)
	p := parsingSample(t)
	raw := factsJob(upsertJobURL)
	w.upsert(raw, p)
	before := w.row(raw.URL)

	again := raw
	again.Attribution.RetrievedAt = raw.Attribution.RetrievedAt.Add(time.Hour) // a new run's own clock
	res := w.upsert(again, p)
	after := w.row(raw.URL)
	if res.Outcome != ingest.OutcomeUnchanged {
		t.Errorf("a repeat with a new retrieved_at gave %q, want unchanged", res.Outcome)
	}
	if after.FeaturesXmin != before.FeaturesXmin {
		t.Error("the features row was written again by a repeat run (its xmin changed)")
	}
	if !after.ParsedAt.Equal(before.ParsedAt) || string(after.Sources) != string(before.Sources) {
		t.Error("a repeat run changed parsed_at or sources_json")
	}
	if after.ContentHash != before.ContentHash {
		t.Error("a repeat run changed the content hash")
	}
}

func TestParsedUpsert_ASecondSourceNeverWritesFeatures(t *testing.T) {
	w := newUWorld(t)
	p := parsingSample(t)
	first := factsJob(upsertJobURL)
	w.upsert(first, p)
	before := w.row(first.URL)

	// Changed fingerprint: the second source's reply is stored as a change,
	// but not its features.
	changed := sourceCopy(first, "lever")
	changed.Title = "Backend Engineer (again)"
	changed.Facts.Locations = []string{"Remote, Peru"}
	if res := w.upsert(changed, p); res.Outcome != ingest.OutcomeUpdated {
		t.Fatalf("second source outcome = %q, want updated (control)", res.Outcome)
	}
	after := w.row(first.URL)
	if after.FeaturesXmin != before.FeaturesXmin || string(after.Sources) != string(before.Sources) {
		t.Error("a second source wrote the features row")
	}
}

func TestParsedUpsert_ASecondSourceIsKeptOutWhenOnlyTheVersionChanged(t *testing.T) {
	w := newUWorld(t)
	dir := parsingData(t, nil)
	first := factsJob(upsertJobURL)
	w.upsert(first, parsingFrom(t, dir, geo.Evaluator{}))
	before := w.row(first.URL)

	// The same posting, same fingerprint, from the other ATS, under new rules.
	newRules := parsingFrom(t, dir, everyoneEligible("rules/2"))
	same := sourceCopy(first, "lever")
	same.Attribution = first.Attribution
	if res := w.upsert(same, newRules); res.Outcome != ingest.OutcomeUnchanged {
		t.Fatalf("outcome = %q, want unchanged", res.Outcome)
	}
	if after := w.row(first.URL); after.FeaturesXmin != before.FeaturesXmin || after.Version != before.Version {
		t.Error("a second source rewrote the features row because the rule set version changed")
	}
	// Control: the first source does re-parse under the same new rules.
	w.upsert(first, newRules)
	if after := w.row(first.URL); after.FeaturesXmin == before.FeaturesXmin {
		t.Error("control: the first source did not re-parse under new rules")
	}
}

func TestParsedUpsert_NoFullTextIsStoredOrLogged(t *testing.T) {
	const (
		tailMarker   = "DESCRIPTION_TAIL_MARKER_41"
		extraMarker  = "EXTRA_TEXT_MARKER_52"
		phraseMarker = "zq7 marker phrase"
	)
	w := newUWorld(t)
	dir := parsingData(t, map[string]string{
		"parsing/red_flags.yaml": "- phrase: \"(?i)" + phraseMarker + "\"\n  lang: en\n  reason: invented\n",
	})
	p := parsingFrom(t, dir, geo.Evaluator{})
	raw := upsertGreenhouseJob(upsertJobURL, "Backend Engineer")
	raw.RawDescription = "<p>" + parsingFiller() + " " + tailMarker + " " + phraseMarker + "</p>"
	raw.Facts.ExtraText = []string{extraMarker}

	logs := withCapturedLogs(t, func() { w.upsert(raw, p) })

	r := w.row(raw.URL)
	if el := decodeEligibility(t, r); el.Status != geo.StatusRestricted {
		t.Fatalf("control: the phrase past the excerpt gave %q, want restricted", el.Status)
	}
	if !strings.HasPrefix(r.Summary, "Filler text") {
		t.Errorf("control: summary = %.40q, want the start of the excerpt", r.Summary)
	}
	for _, marker := range []string{tailMarker, extraMarker, phraseMarker} {
		boundaryScanAllColumnsForMarker(w.ctx, t, w.pool, marker)
		if strings.Contains(logs, marker) {
			t.Errorf("a log line contains %q", marker)
		}
	}
}

func TestParsedUpsert_PiecesStaySeparate(t *testing.T) {
	w := newUWorld(t)
	p := parsingSample(t)

	// An unclosed script tag in the description must not swallow the next
	// piece, where the red flag is.
	open := upsertGreenhouseJob(upsertJobURL, "Engineer")
	open.RawDescription = "<p>Intro</p><script>var x = 1;"
	open.Facts.ExtraText = []string{"Note: " + redFlagText}
	w.upsert(open, p)
	if el := decodeEligibility(t, w.row(open.URL)); el.Status != geo.StatusRestricted {
		t.Errorf("a red flag after an unclosed script tag gave %q, want restricted (pieces cleaned apart)", el.Status)
	}

	// A phrase split across two pieces is not a phrase.
	split := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/2", "Engineer")
	split.RawDescription = "<p>Candidates must reside in the</p>"
	split.Facts.ExtraText = []string{"United States"}
	w.upsert(split, p)
	if el := decodeEligibility(t, w.row(split.URL)); el.Status == geo.StatusRestricted {
		t.Error("a phrase split across two pieces matched: the pieces were joined without a line break")
	}
}

func TestParsedUpsert_ARedFlagOnlyInExtraTextIsStored(t *testing.T) {
	w := newUWorld(t)
	p := parsingSample(t)
	raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
	raw.RawDescription = "<p>A normal description.</p>"
	raw.Facts.ExtraText = []string{"<li>Requirements: " + redFlagText + "</li>"}
	w.upsert(raw, p)

	r := w.row(raw.URL)
	if el := decodeEligibility(t, r); el.Status != geo.StatusRestricted {
		t.Errorf("status = %q, want restricted: the flag is only in the extra text", el.Status)
	}
	if flags, _ := decodeMap(t, r.Features)["red_flags"].([]any); len(flags) != 1 {
		t.Errorf("red_flags = %v, want one", flags)
	}
}

func TestParsedUpsert_TheRuleSetVersionCoversParserGazetteerAndEvaluator(t *testing.T) {
	baseDir := parsingData(t, nil)
	cases := map[string]ingest.Parsing{
		"gazetteer": parsingFrom(t, parsingData(t, map[string]string{
			"geo/aliases.yaml": "Atlantis: Chile\n",
		}), geo.Evaluator{}),
		"parser": parsingFrom(t, parsingData(t, map[string]string{
			"parsing/red_flags.yaml": "- phrase: \"(?i)invented extra phrase\"\n  lang: en\n  reason: invented\n",
		}), geo.Evaluator{}),
		"evaluator": parsingFrom(t, baseDir, everyoneEligible("rules/1")),
	}
	for name, changed := range cases {
		t.Run(name, func(t *testing.T) {
			w := newUWorld(t)
			raw := factsJob(upsertJobURL)
			w.upsert(raw, parsingFrom(t, baseDir, geo.Evaluator{}))
			before := w.row(raw.URL)

			res := w.upsert(raw, changed)
			after := w.row(raw.URL)
			if res.Outcome != ingest.OutcomeUnchanged {
				t.Errorf("outcome = %q, want unchanged (the job did not change)", res.Outcome)
			}
			if after.FeaturesXmin == before.FeaturesXmin || after.Version == before.Version {
				t.Errorf("a changed %s did not re-parse the unchanged job", name)
			}
			if after.ContentHash != before.ContentHash || after.Title != before.Title {
				t.Error("a version-only write changed the job row")
			}
		})
	}
}

func TestParsedUpsert_AnEvaluatorSwapReEvaluatesUnchangedJobs(t *testing.T) {
	w := newUWorld(t)
	dir := parsingData(t, nil)
	raw := factsJob(upsertJobURL)
	w.upsert(raw, parsingFrom(t, dir, geo.Evaluator{}))
	if el := decodeEligibility(t, w.row(raw.URL)); el.Status != geo.StatusUnknown {
		t.Fatalf("control: status = %q before the swap, want unknown", el.Status)
	}
	w.upsert(raw, parsingFrom(t, dir, everyoneEligible("rules/1")))
	if el := decodeEligibility(t, w.row(raw.URL)); el.Status != geo.StatusEligible ||
		strings.Join(el.Countries, ",") != "CL,US" {
		t.Errorf("after the swap: %+v, want eligible in CL and US", el)
	}
}

func TestParsedUpsert_ZeroEvaluatorIsSafe(t *testing.T) {
	w := newUWorld(t)
	p := parsingSample(t)
	flagged := upsertGreenhouseJob(upsertJobURL, "Engineer")
	flagged.RawDescription = "<p>" + redFlagText + "</p>"
	plain := factsJob("https://boards.greenhouse.io/acme/jobs/2")
	w.upsert(flagged, p)
	w.upsert(plain, p)
	if el := decodeEligibility(t, w.row(flagged.URL)); el.Status != geo.StatusRestricted {
		t.Errorf("red-flagged job with no rules: %q, want restricted", el.Status)
	}
	if el := decodeEligibility(t, w.row(plain.URL)); el.Status != geo.StatusUnknown || len(el.Countries) != 0 {
		t.Errorf("job with no rules: %+v, want unknown with no countries", el)
	}
}

func TestParsedUpsert_EveryJobGoesThroughDecide(t *testing.T) {
	w := newUWorld(t)
	dir := parsingData(t, nil)
	flagged := upsertGreenhouseJob(upsertJobURL, "Engineer")
	flagged.RawDescription = "<p>" + redFlagText + "</p>"

	check := func(when string) {
		t.Helper()
		el := decodeEligibility(t, w.row(flagged.URL))
		if el.Status != geo.StatusRestricted || len(el.Countries) != 0 || len(el.Regions) != 0 {
			t.Errorf(
				"%s: %+v, want restricted with no countries (an everyone-eligible evaluator must not win)",
				when,
				el,
			)
		}
	}
	w.upsert(flagged, parsingFrom(t, dir, everyoneEligible("rules/1")))
	check("first run")
	w.upsert(flagged, parsingFrom(t, dir, everyoneEligible("rules/2"))) // re-parse after a rule change
	check("re-parse after a rule change")
	// Control: the same evaluator does list countries for a job with no flag.
	plain := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/2", "Engineer")
	w.upsert(plain, parsingFrom(t, dir, everyoneEligible("rules/1")))
	if el := decodeEligibility(t, w.row(plain.URL)); el.Status != geo.StatusEligible {
		t.Errorf("control: unflagged job = %q, want eligible", el.Status)
	}
}

func TestParsedUpsert_ParsedAtIsCurrent(t *testing.T) {
	w := newUWorld(t)
	dir := parsingData(t, nil)
	raw := factsJob(upsertJobURL)
	w.upsert(raw, parsingFrom(t, dir, geo.Evaluator{}))
	if _, err := w.pool.Exec(w.ctx, "UPDATE job_features SET parsed_at = '2020-01-01T00:00:00Z'"); err != nil {
		t.Fatalf("age parsed_at: %v", err)
	}
	w.upsert(raw, parsingFrom(t, dir, everyoneEligible("rules/1")))
	if age := time.Since(w.row(raw.URL).ParsedAt); age > time.Minute {
		t.Errorf("parsed_at is %v old after a re-parse, want current", age)
	}
}

func TestParsedUpsert_AParserWithoutAGazetteerIsAnError(t *testing.T) {
	w := newUWorld(t)
	p := parsingSample(t)
	p.Gazetteer = nil
	_, err := ingest.Upsert(w.ctx, w.pool, w.v, w.company, factsJob(upsertJobURL), w.lim, p)
	if err == nil {
		t.Fatal("Upsert accepted a parser with no gazetteer")
	}
}

// placesEvaluator reports every location as an unresolved place.
func placesEvaluator() geo.Evaluator {
	return evaluatorFunc("places/1", func(in geo.Input) geo.Result {
		return geo.Result{
			Eligibility: geo.Eligibility{Status: geo.StatusUnknown, Reasons: []string{"unresolved_place"}},
			Unresolved:  in.Locations,
		}
	})
}

func TestParsedUpsert_UnresolvedPlacesAreCountedOncePerWrite(t *testing.T) {
	w := newUWorld(t)
	p := parsingFrom(t, parsingData(t, nil), placesEvaluator())
	long := strings.Repeat("x", 200)
	raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
	raw.Facts.Locations = []string{
		"Atlantis", "Atlantis", "At\x00lantis", "Narnia", // one place three times, and another
		long + strings.Repeat("a", 100), long + strings.Repeat("b", 100), // equal after the cut to 200
	}
	w.upsert(raw, p)
	want := map[string]int{"Atlantis": 1, "Narnia": 1, long: 1}
	got := unknownTermCounts(w.ctx, t, w.pool)
	if len(got) != len(want) {
		t.Errorf("counted %d places, want %d: %v", len(got), len(want), keysOf(got))
	}
	for term, n := range want {
		if got[term] != n {
			t.Errorf("place %.20q counted %d, want %d", term, got[term], n)
		}
	}
	for term := range got {
		if len([]rune(term)) > 200 {
			t.Errorf("a place of %d characters was stored, want at most 200", len([]rune(term)))
		}
	}

	w.upsert(raw, p) // an unchanged run counts nothing
	if again := unknownTermCounts(w.ctx, t, w.pool); again["Atlantis"] != 1 || again["Narnia"] != 1 {
		t.Errorf("an unchanged run changed the counts: %v", again)
	}
}

func keysOf(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, fmt.Sprintf("%.20s", k))
	}
	return out
}

func TestParsedUpsert_ARestrictedJobCountsNoPlaces(t *testing.T) {
	w := newUWorld(t)
	p := parsingFrom(t, parsingData(t, nil), placesEvaluator())
	flagged := upsertGreenhouseJob(upsertJobURL, "Engineer")
	flagged.RawDescription = "<p>" + redFlagText + "</p>"
	flagged.Facts.Locations = []string{"Mordor"}
	plain := upsertGreenhouseJob("https://boards.greenhouse.io/acme/jobs/2", "Engineer")
	plain.Facts.Locations = []string{"Narnia"}
	w.upsert(flagged, p)
	w.upsert(plain, p)
	got := unknownTermCounts(w.ctx, t, w.pool)
	if got["Narnia"] != 1 {
		t.Errorf("control: Narnia counted %d, want 1", got["Narnia"])
	}
	if _, ok := got["Mordor"]; ok {
		t.Error("a restricted job's place was counted")
	}
}

// TestParsedUpsert_PlacesCountedInParallelNeverDeadlock: two jobs write the
// same many places at once, one with them in the opposite order. A NUL in the
// place names makes the order of the raw strings differ from the order of
// the cleaned ones, which is what a missing sort would show.
func TestParsedUpsert_PlacesCountedInParallelNeverDeadlock(t *testing.T) {
	const places, rounds = 80, 25
	w := newUWorld(t)
	forward := make([]string, places)
	backward := make([]string, places)
	for i := range places {
		name := fmt.Sprintf("Place %03d", i)
		forward[i] = name
		backward[i] = strings.Repeat("\x00", i+1) + name // more NULs sort first, so this reads in reverse once cleaned
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2*rounds)
	for side, list := range [][]string{forward, backward} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := parsingFrom(t, parsingData(t, nil), placesEvaluator())
			for round := range rounds {
				raw := upsertGreenhouseJob(
					fmt.Sprintf("https://boards.greenhouse.io/acme/jobs/%d-%d", side, round),
					"E",
				)
				raw.Facts.Locations = list
				if _, err := ingest.Upsert(w.ctx, w.pool, w.v, w.company, raw, w.lim, p); err != nil {
					errs <- err
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("a parallel write failed: %v", err)
	}
	if got := unknownTermCounts(w.ctx, t, w.pool); got["Place 000"] != 2*rounds {
		t.Errorf("Place 000 counted %d, want %d", got["Place 000"], 2*rounds)
	}
}

func unknownJob(t *testing.T, r parsingRow) {
	t.Helper()
	feats := decodeMap(t, r.Features)
	if wm, _ := feats["work_mode"].(map[string]any); wm["value"] != "unknown" {
		t.Errorf("work_mode = %v, want unknown", wm)
	}
	if el := decodeEligibility(t, r); el.Status != geo.StatusUnknown || len(el.Countries) != 0 {
		t.Errorf("eligibility = %+v, want unknown with no countries", el)
	}
	if r.Version.Valid {
		t.Errorf("rules_version = %q, want null so the next run retries", r.Version.String)
	}
}

func TestParsedUpsert_ACrashOrABadResultStoresTheJobWithUnknownFeatures(t *testing.T) {
	const marker = "PANIC_MARKER_93"
	real := parsingSample(t)
	panicking := ingest.Parsing{
		Gazetteer: real.Gazetteer,
		Parser:    fakeParser{version: "p", parse: func(parse.Input) parse.Features { panic(marker) }},
	}
	evalPanic := ingest.Parsing{
		Parser: real.Parser, Gazetteer: real.Gazetteer,
		Evaluator: evaluatorFunc("e", func(geo.Input) geo.Result { panic(marker) }),
	}
	nilFlags := ingest.Parsing{
		Gazetteer: real.Gazetteer,
		Parser: fakeParser{version: "p", parse: func(parse.Input) parse.Features {
			f := real.Parser.Parse(parse.Input{Title: "x"})
			f.RedFlags = nil // marshals as null: breaks the schema
			return f
		}},
	}
	cases := map[string]ingest.Parsing{"parser panic": panicking, "evaluator panic": evalPanic, "bad result": nilFlags}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			w := newUWorld(t)
			raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
			var res ingest.Result
			logs := withCapturedLogs(t, func() { res = w.upsert(raw, p) })
			if !res.Crashed {
				t.Error("Result.Crashed = false, want true")
			}
			r := w.row(raw.URL)
			unknownJob(t, r)
			checkStoredShape(t, r)
			if !strings.Contains(string(r.Sources), `"retrieved_at"`) {
				t.Error("the source object is missing")
			}
			boundaryScanAllColumnsForMarker(w.ctx, t, w.pool, marker)
			if strings.Contains(logs, marker) {
				t.Error("the panic value reached a log")
			}
			// The next run retries it with working rules.
			w.upsert(raw, real)
			if after := w.row(raw.URL); !after.Version.Valid || after.FeaturesXmin == r.FeaturesXmin {
				t.Error("the next run did not retry the job")
			}
		})
	}
}

func TestParsedUpsert_ARedFlagSurvivesACrashOrABadResult(t *testing.T) {
	real := parsingSample(t)
	flag := parse.RedFlag{ID: "abc", Lang: "en"}
	invalid := ingest.Parsing{
		Gazetteer: real.Gazetteer,
		Parser: fakeParser{version: "p", parse: func(parse.Input) parse.Features {
			f := real.Parser.Parse(parse.Input{Title: "x"})
			f.Seniority = parse.Field{Value: ""} // an empty value breaks the schema
			f.RedFlags = []parse.RedFlag{flag}
			return f
		}},
	}
	evalPanic := ingest.Parsing{
		Parser: real.Parser, Gazetteer: real.Gazetteer,
		Evaluator: evaluatorFunc("e", func(geo.Input) geo.Result { panic("boom") }),
	}
	t.Run("invalid parse result", func(t *testing.T) {
		w := newUWorld(t)
		raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
		if res := w.upsert(raw, invalid); !res.Crashed {
			t.Error("Result.Crashed = false, want true")
		}
		r := w.row(raw.URL)
		el := decodeEligibility(t, r)
		if el.Status != geo.StatusRestricted || len(el.Countries) != 0 || len(el.Reasons) != 1 ||
			el.Reasons[0] != "red_flag:abc" {
			t.Errorf("eligibility = %+v, want restricted for red_flag:abc with empty lists", el)
		}
		if r.Version.Valid {
			t.Error("a bad result stored a version")
		}
		checkStoredShape(t, r)
	})
	t.Run("evaluator panic on a flagged job", func(t *testing.T) {
		w := newUWorld(t)
		raw := upsertGreenhouseJob(upsertJobURL, "Engineer")
		raw.RawDescription = "<p>" + redFlagText + "</p>"
		w.upsert(raw, evalPanic)
		if el := decodeEligibility(t, w.row(raw.URL)); el.Status != geo.StatusRestricted {
			t.Errorf("status = %q, want restricted", el.Status)
		}
	})
}

func TestParsedUpsert_AnNULAnywhereDoesNotLoseTheJob(t *testing.T) {
	w := newUWorld(t)
	p := parsingFrom(t, parsingData(t, nil), placesEvaluator())
	raw := upsertGreenhouseJob(upsertJobURL, "Back\x00end Engineer")
	raw.ExternalID = "ext\x001"
	raw.RawDescription = "<p>Great\x00 job</p>"
	raw.Attribution.Name = "Green\x00house"
	raw.Facts.Locations = []string{"Atlan\x00tis"}
	raw.Facts.ExtraText = []string{"Extra\x00 text"}
	w.upsert(raw, p)
	r := w.row(raw.URL)
	if r.Title != "Backend Engineer" || strings.ContainsRune(r.Summary, 0) {
		t.Errorf("title = %q, summary = %q, want NUL characters removed", r.Title, r.Summary)
	}
	if got := unknownTermCounts(w.ctx, t, w.pool); got["Atlantis"] != 1 {
		t.Errorf("places = %v, want Atlantis counted once", got)
	}
}
