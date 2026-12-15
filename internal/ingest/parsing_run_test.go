// Tests of WP06 at the level of a whole daily run: regions, new rules on the
// next day, jobs that crash or cannot be stored, and what such a run reports
// and logs. Every one runs RunIngestion over a local fixture server; a source
// that finished today is skipped, so a second run of a test is a new day.
package ingest_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	greenhouseAcme = "greenhouse/acme"

	regionsWithDuplicates = `
- name: LATAM
  countries: [MX, CO]
- name: LATAM
  countries: [AR, BR, CL]
- name: worldwide
  countries: [US, MX, CO, AR, BR, CL]
- name: Nordics
  countries: [SE, NO]
`
	regionsLatamOnly = "- name: LATAM\n  countries: [MX, CO, AR, BR, CL]\n"
)

// panicOn is real parsing whose parser panics, with marker, on a job whose
// title starts with "Boom". Its version differs from the real one, so every job is
// parsed again.
func panicOn(real ingest.Parsing, marker string) ingest.Parsing {
	inner := real.Parser
	real.Parser = fakeParser{version: "panics-on-boom", parse: func(in parse.Input) parse.Features {
		if strings.HasPrefix(in.Title, "Boom") {
			panic(marker)
		}
		return inner.Parse(in)
	}}
	return real
}

func TestParsedRun_NewRulesReachUnchangedJobsOnTheNextDay(t *testing.T) {
	e := newParsingEnv(t)
	e.serve(greenhouseAcme, ghBody(t, ghJob(1, "Engineer", "<p>You must reside in Narnia.</p>", nil)))
	url := ghURL(1)

	before := parsingFrom(t, parsingData(t, nil), geo.Evaluator{})
	if _, err := e.run(before); err != nil {
		t.Fatalf("first run: %v", err)
	}
	first := e.row(url)
	if el := decodeEligibility(t, first); el.Status != geo.StatusUnknown {
		t.Fatalf("control: before the rule edit the job is %q, want unknown", el.Status)
	}

	// Nothing runs again on the same day with no new settings set: a source that finished is skipped (a new set
	// ends that skip: see resume_set_test.go).
	if res, err := e.run(before); err != nil || len(res.Sources) != 0 {
		t.Fatalf("a second run on the same day: %d source(s), err %v, want none", len(res.Sources), err)
	}

	edited := parsingFrom(t, parsingData(t, map[string]string{
		"parsing/red_flags.yaml": "- phrase: \"(?i)must reside in Narnia\"\n  lang: en\n  reason: invented\n",
	}), geo.Evaluator{})
	res, err := e.runDay(edited)
	if err != nil {
		t.Fatalf("run on the next day: %v", err)
	}
	gh := parsingOutcome(t, res, "greenhouse")
	if gh.Returned != 1 || gh.Stored != 0 || gh.Updated != 0 {
		t.Errorf("greenhouse = %+v, want the job returned and neither stored nor updated", gh)
	}
	second := e.row(url)
	if el := decodeEligibility(t, second); el.Status != geo.StatusRestricted {
		t.Errorf("after the rule edit the job is %q, want restricted", el.Status)
	}
	if second.Version == first.Version || second.ContentHash != first.ContentHash {
		t.Errorf("version %v -> %v and content hash %q -> %q: want a new version and the same hash",
			first.Version, second.Version, first.ContentHash, second.ContentHash)
	}
}

func TestParsedRun_RegionsAreMergedAndReplacedBeforeAnySourceStarts(t *testing.T) {
	e := newParsingEnv(t)
	if _, err := e.pool.Exec(e.ctx, "INSERT INTO regions (name, countries) VALUES ('Old', '{PE}')"); err != nil {
		t.Fatalf("seed region: %v", err)
	}
	var atFirstRequest map[string][]string
	var once sync.Once // both sources ask at about the same time
	e.onRequest = func() { once.Do(func() { atFirstRequest = e.regionsQuietly() }) }
	p := parsingFrom(t, parsingData(t, map[string]string{"geo/regions.yaml": regionsWithDuplicates}), geo.Evaluator{})
	if _, err := e.run(p); err != nil {
		t.Fatalf("first run: %v", err)
	}
	want := map[string][]string{
		"LATAM": {
			"AR",
			"BR",
			"CL",
			"CO",
			"MX",
		},
		"worldwide": {"AR", "BR", "CL", "CO", "MX", "US"},
		"Nordics":   {"NO", "SE"},
	}
	seen := map[string]map[string][]string{"after the run": e.regions(), "at the first request": atFirstRequest}
	for name, got := range seen {
		if len(got) != len(want) {
			t.Errorf("%s: regions = %v, want %v", name, got, want)
			continue
		}
		for region, countries := range want {
			if !slices.Equal(got[region], countries) {
				t.Errorf("%s: %s = %v, want the merged %v", name, region, got[region], countries)
			}
		}
	}

	// A region removed from the data disappears on the next run.
	next := parsingFrom(t, parsingData(t, map[string]string{"geo/regions.yaml": regionsLatamOnly}), geo.Evaluator{})
	if _, err := e.runDay(next); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if got := e.regions(); len(got) != 1 || !slices.Equal(got["LATAM"], []string{"AR", "BR", "CL", "CO", "MX"}) {
		t.Errorf("regions after a removal = %v, want only LATAM", got)
	}
}

func TestParsedRun_AFailedRegionReplacementStopsBeforeAnythingStarts(t *testing.T) {
	e := newParsingEnv(t)
	if _, err := e.pool.Exec(e.ctx, "INSERT INTO regions (name, countries) VALUES ('Old', '{PE}')"); err != nil {
		t.Fatalf("seed region: %v", err)
	}
	e.db = &faultDB{pool: e.pool, fail: failSQL("INTO regions")}
	p := parsingFrom(t, parsingData(t, nil), geo.Evaluator{})

	if _, err := e.run(p); err == nil {
		t.Fatal("the run went on although the regions could not be stored")
	}
	if got := e.regions(); len(got) != 1 || !slices.Equal(got["Old"], []string{"PE"}) {
		t.Errorf("regions after a failed replacement = %v, want the old ones kept", got)
	}
	if n := e.count("SELECT count(*) FROM source_runs"); n != 0 {
		t.Errorf("%d source run(s) were started before the regions were stored", n)
	}
	if n := e.requestCount(); n != 0 {
		t.Errorf("%d request(s) were made before the regions were stored", n)
	}
}

func TestParsedRun_AParserWithoutAGazetteerStopsBeforeAnyRequest(t *testing.T) {
	e := newParsingEnv(t)
	p := parsingSample(t)
	p.Gazetteer = nil
	if _, err := e.run(p); err == nil {
		t.Fatal("the run accepted a parser with no gazetteer")
	}
	if n, runs := e.requestCount(), e.count("SELECT count(*) FROM source_runs"); n != 0 || runs != 0 {
		t.Errorf("%d request(s) and %d source run(s), want none", n, runs)
	}
}

func TestParsedRun_MissingRegionsDoNotStopTheRun(t *testing.T) {
	e := newParsingEnv(t)
	e.serve(greenhouseAcme, ghBody(t, ghJob(1, "Engineer", "<p>Remote, LATAM.</p>",
		map[string]any{"location": map[string]any{"name": "Remote - LATAM"}})))
	// No LATAM and no worldwide: valid for the loader, reported by the places that name them (FR-021).
	p := parsingFrom(
		t,
		parsingData(t, map[string]string{"geo/regions.yaml": "- name: Nordics\n  countries: [SE]\n"}),
		geo.Evaluator{},
	)
	if _, err := e.run(p); err != nil {
		t.Fatalf("the run stopped for missing regions: %v", err)
	}
	r := e.row(ghURL(1))
	checkStoredShape(t, r)
	if got := e.regions(); len(got) != 1 || got["Nordics"] == nil {
		t.Errorf("regions = %v, want the data's own", got)
	}
}

func TestParsedRun_NoParserRunsAsBeforeAndKeepsStoredFeatures(t *testing.T) {
	e := newParsingEnv(t)
	url := ghURL(1)
	e.serve(greenhouseAcme, ghBody(t, ghJob(1, "Role", "<p>d</p>", nil)))

	// A run with no parser: nothing is read, regions stay, and the fingerprint is the one v0-02 computed.
	if _, err := e.pool.Exec(e.ctx, "INSERT INTO regions (name, countries) VALUES ('Old', '{PE}')"); err != nil {
		t.Fatalf("seed region: %v", err)
	}
	if _, err := e.run(ingest.Parsing{}); err != nil {
		t.Fatalf("run without a parser: %v", err)
	}
	r := e.row(url)
	if r.Features != nil || r.Eligibility != nil || r.Version.Valid {
		t.Error("a run without a parser interpreted the job")
	}
	if got := e.regions(); len(got) != 1 || got["Old"] == nil {
		t.Errorf("regions = %v, want them untouched without a parser", got)
	}
	type v02 struct {
		Title             string `json:"title"`
		Summary           string `json:"summary"`
		PostedAt          string `json:"posted_at"`
		ExternalID        string `json:"external_id"`
		AttributionName   string `json:"attribution_name"`
		AttributionType   string `json:"attribution_type"`
		AttributionURL    string `json:"attribution_url"`
		AttributionCredit string `json:"attribution_credit"`
	}
	b, _ := json.Marshal(v02{"Role", "d", "2026-10-01T09:00:00Z", "1", "Greenhouse", "ats", url, "via Greenhouse"})
	if sum := sha256.Sum256(b); r.ContentHash != hex.EncodeToString(sum[:]) {
		t.Errorf("content hash = %s, want the v0-02 fingerprint", r.ContentHash)
	}

	// Stored features stay when a later run has no parser.
	e.serve(greenhouseAcme, ghBody(t, ghJob(1, "Role", "<p>d</p>", nil)))
	if _, err := e.runDay(parsingSample(t)); err != nil {
		t.Fatalf("run with a parser: %v", err)
	}
	parsed := e.row(url)
	e.serve(greenhouseAcme, ghBody(t, ghJob(1, "Role", "<p>changed</p>", nil)))
	if _, err := e.runDay(ingest.Parsing{}); err != nil {
		t.Fatalf("run without a parser again: %v", err)
	}
	after := e.row(url)
	if string(after.Features) != string(parsed.Features) || after.Version != parsed.Version ||
		after.Summary != "changed" {
		t.Errorf(
			"stored features changed or the job was not updated: %q %v %q",
			after.Features,
			after.Version,
			after.Summary,
		)
	}
}

func TestParsedRun_APanicStaysInOneJob(t *testing.T) {
	const marker = "PANIC_MARKER_77"
	real := parsingSample(t)
	evalPanics := real
	evalPanics.Evaluator = evaluatorFunc("panics", func(in geo.Input) geo.Result {
		if len(in.Locations) > 0 && in.Locations[0] == "Boom" {
			panic(marker)
		}
		return geo.Result{Eligibility: geo.Eligibility{Status: geo.StatusUnknown}}
	})
	for name, p := range map[string]ingest.Parsing{"parser": panicOn(real, marker), "evaluator": evalPanics} {
		t.Run(name, func(t *testing.T) {
			e := newParsingEnv(t)
			loc := map[string]any{"location": map[string]any{"name": "Boom"}}
			e.serve(greenhouseAcme, ghBody(t,
				ghJob(1, "First", "<p>One.</p>", nil),
				ghJob(2, "Boom", "<p>Two.</p>", loc),
				ghJob(3, "Third", "<p>Three.</p>", nil)))
			var res ingest.RunResult
			logs := withCapturedLogs(t, func() { res, _ = e.run(p) })

			gh := parsingOutcome(t, res, "greenhouse")
			if gh.Crashed != 1 || gh.Unsaved != 0 || gh.Outcome != "partial" || gh.Stored != 3 {
				t.Errorf("greenhouse = %+v, want 3 stored, 1 crashed, 0 unsaved, partial", gh)
			}
			for _, id := range []int{1, 3} {
				r := e.row(ghURL(id))
				if !r.Version.Valid || len(r.Eligibility) == 0 {
					t.Errorf("job %d did not store normally", id)
				}
			}
			bad := e.row(ghURL(2))
			unknownJob(t, bad)
			checkStoredShape(t, bad)
			if decodeMap(t, bad.Sources)["name"] != "Greenhouse" {
				t.Error("the crashed job has no source object")
			}
			boundaryScanAllColumnsForMarker(e.ctx, t, e.pool, marker)
			if strings.Contains(logs, marker) {
				t.Error("the panic value reached a log")
			}
			// Trusted: a job stored with unknown features was still seen.
			isGreenhouse := func(x ingest.TargetTrust) bool { return x.Source == "greenhouse" }
			target := res.Targets[slices.IndexFunc(res.Targets, isGreenhouse)]
			if !target.Trusted || len(target.URLs) != 3 {
				t.Errorf("target = %+v, want trusted with all 3 links", target)
			}

			// The next day the job is tried again with rules that do not crash it.
			if _, err := e.runDay(real); err != nil {
				t.Fatalf("next run: %v", err)
			}
			if r := e.row(ghURL(2)); !r.Version.Valid {
				t.Error("the crashed job was not retried on the next run")
			}
		})
	}
}

func TestParsedRun_ABadJobDoesNotStopItsTargetAndNothingCloses(t *testing.T) {
	const quote = "DB_QUOTE_MARKER_19"
	e := newParsingEnv(t)
	p := parsingFrom(t, parsingData(t, nil), placesEvaluator())
	nul := map[string]any{"location": map[string]any{"name": "Atlan\u0000tis"}}
	day := func(desc string) string {
		return ghBody(t,
			ghJob(1, "A", "<p>a</p>", nil),
			ghJob(2, "B", "<p>"+desc+"</p>", nil),
			ghJob(3, "C", "<p>"+desc+"</p>", nil),
			ghJob(5, "E", "<p>"+desc+"</p>", nul)) // job 4 ("D") is gone from the board
	}
	e.serve(greenhouseAcme, ghBody(t,
		ghJob(1, "A", "<p>a</p>", nil), ghJob(2, "B", "<p>b</p>", nil),
		ghJob(3, "C", "<p>c</p>", nil), ghJob(4, "D", "<p>d</p>", nil)))
	if _, err := e.run(p); err != nil {
		t.Fatalf("first run: %v", err)
	}

	e.db = &faultDB{pool: e.pool, fail: failJobWrite(ghURL(2), quote)}
	for dayNo := 2; dayNo <= 3; dayNo++ {
		e.serve(greenhouseAcme, day(fmt.Sprintf("changed on day %d", dayNo)))
		var res ingest.RunResult
		logs := withCapturedLogs(t, func() { res, _ = e.runDay(p) })

		gh := parsingOutcome(t, res, "greenhouse")
		if gh.Unsaved != 1 || gh.Outcome != "partial" {
			t.Errorf("day %d: greenhouse = %+v, want 1 unsaved and partial", dayNo, gh)
		}
		if r := e.row(ghURL(3)); r.Summary != fmt.Sprintf("changed on day %d", dayNo) {
			t.Errorf(
				"day %d: the job after the bad one has summary %q: the target stopped at the first error",
				dayNo,
				r.Summary,
			)
		}
		if strings.Contains(logs, quote) || strings.Contains(gh.Error, quote) {
			t.Errorf("day %d: the database error's quoted value reached a log or the run record", dayNo)
		}
		if _, err := ingest.CloseMissed(e.ctx, store.New(e.pool), res.Targets, e.clock.Now()); err != nil {
			t.Fatalf("CloseMissed: %v", err)
		}
		for _, id := range []int{2, 4} { // the unsaved job, and the one that left the board
			r := e.row(ghURL(id))
			if r.Status != "open" || r.MissedRuns != 0 {
				t.Errorf(
					"day %d: job %d is %q with %d missed run(s), want open and 0",
					dayNo,
					id,
					r.Status,
					r.MissedRuns,
				)
			}
		}
	}
	if r := e.row(ghURL(5)); r.Title != "E" {
		t.Error("a NUL in a location lost the job")
	}
	// Job 5 is written on day 2 and again on day 3: one count per write.
	if got := unknownTermCounts(e.ctx, t, e.pool); got["Atlantis"] != 2 || len(got) != 1 {
		t.Errorf("places = %v, want only Atlantis (no NUL), counted once per write", got)
	}
}

func TestParsedRun_ADamagedRunSaysSoPerSource(t *testing.T) {
	e := newParsingEnv(t)
	real := parsingSample(t)
	e.serve(
		greenhouseAcme,
		ghBody(t, ghJob(1, "Fine", "<p>a</p>", nil), ghJob(2, "Boom", "<p>b</p>", nil)),
	)
	e.serve("lever/acme", leverBody(t, leverJob("l1", "Lever job", "<p>l</p>", nil)))
	res, err := e.run(real)
	if err != nil {
		t.Fatalf("clean run: %v", err)
	}
	for _, src := range []string{"greenhouse", "lever"} {
		s := parsingOutcome(t, res, src)
		if s.Outcome != "ok" || s.Crashed != 0 || s.Unsaved != 0 || s.Error != "" {
			t.Errorf("clean run: %s = %+v, want ok with no counts and no error", src, s)
		}
	}

	// Greenhouse: one job crashes. Lever: its one job cannot be stored.
	e.serve("lever/acme", leverBody(t, leverJob("l1", "Lever job", "<p>changed</p>", nil)))
	e.db = &faultDB{pool: e.pool, fail: failJobWrite(leverURL("l1"), "x")}
	res, _ = e.runDay(panicOn(real, "m"))

	gh, lv := parsingOutcome(t, res, "greenhouse"), parsingOutcome(t, res, "lever")
	if gh.Outcome != "partial" || gh.Crashed != 1 || gh.Unsaved != 0 ||
		!strings.HasPrefix(gh.Error, "crashed jobs: 1; unsaved jobs: 0") {
		t.Errorf("greenhouse = %+v, want partial with 1 crashed and 0 unsaved first in the error", gh)
	}
	if lv.Outcome != "failed" || lv.Crashed != 0 || lv.Unsaved != 1 ||
		!strings.HasPrefix(lv.Error, "crashed jobs: 0; unsaved jobs: 1") {
		t.Errorf("lever = %+v, want failed with 0 crashed and 1 unsaved first in the error", lv)
	}
	for src, want := range map[string]string{"greenhouse": gh.Outcome, "lever": lv.Outcome} {
		if outcome, errText := e.sourceRun(src); outcome != want || !errText.Valid {
			t.Errorf("source_runs %s = %q %+v, want %q with an error text", src, outcome, errText, want)
		}
	}
	// A target with only crashed jobs stays trusted; one with an unsaved job does not.
	for _, tt := range res.Targets {
		if want := tt.Source == "greenhouse"; tt.Trusted != want {
			t.Errorf("target %s trusted = %v, want %v", tt.Source, tt.Trusted, want)
		}
	}
}

func TestParsedRun_ALongErrorTextKeepsTheCountsFirst(t *testing.T) {
	var companies strings.Builder
	companies.WriteString("- name: Acme\n  source: greenhouse\n  board: acme\n")
	for i := range 40 { // boards with no reply: each one adds a failure to the text
		fmt.Fprintf(
			&companies,
			"- name: Gone 日本 %02d\n  source: greenhouse\n  board: gone-board-with-a-long-name-%02d\n",
			i,
			i,
		)
	}
	e := newParsingEnvFor(t, companies.String())
	e.serve(greenhouseAcme, ghBody(t, ghJob(1, "Boom", "<p>b</p>", nil)))
	res, _ := e.run(panicOn(parsingSample(t), "m"))

	gh := parsingOutcome(t, res, "greenhouse")
	_, stored := e.sourceRun("greenhouse")
	for name, text := range map[string]string{"run result": gh.Error, "source_runs": stored.String} {
		if n := len([]rune(text)); n != 500 {
			t.Errorf("%s: error text has %d characters, want it cut at 500", name, n)
		}
		if !strings.HasPrefix(text, "crashed jobs: 1; unsaved jobs: 0; ") {
			t.Errorf("%s: error text starts %.50q, want the counts first", name, text)
		}
	}
}

func TestParsedRun_LogsAndRunRecordsStayPrivate(t *testing.T) {
	const (
		panicMarker = "PANIC_MARKER_5"
		dbMarker    = "DB_QUOTE_MARKER_6"
		textMarker  = "TEXT_MARKER_7"
		ruleMarker  = "zq9 rule phrase"
		// aliasMarker is an alias of the gazetteer; it must never reach a log, the record or a column.
		aliasMarker = "zqaliasmarker"
	)
	e := newParsingEnv(t)
	dir := parsingData(t, map[string]string{
		"parsing/red_flags.yaml": "- phrase: \"(?i)" + ruleMarker + "\"\n  lang: en\n  reason: RULE_REASON_MARKER_8\n",
		"geo/aliases.yaml":       parsingSampleFile(t, "geo/aliases.yaml") + aliasMarker + ": LATAM\n",
	})
	p := panicOn(parsingFrom(t, dir, geo.Evaluator{}), panicMarker)
	e.serve(greenhouseAcme, ghBody(t,
		ghJob(1, "Boom", "<p>"+textMarker+"</p>", nil),
		ghJob(2, "Unsaved", "<p>"+textMarker+"</p>", nil),
		ghJob(3, "Flagged", "<p>"+parsingFiller()+" "+textMarker+" "+ruleMarker+"</p>", nil)))
	e.db = &faultDB{pool: e.pool, fail: failJobWrite(ghURL(2), dbMarker)}

	logs := withCapturedLogs(t, func() { _, _ = e.run(p) })

	if got := e.row(ghURL(3)); !strings.Contains(string(got.Eligibility), "red_flag:") {
		t.Fatalf("control: the flagged job is %s, want a red flag found", got.Eligibility)
	}
	_, record := e.sourceRun("greenhouse")
	for _, marker := range []string{panicMarker, dbMarker, ruleMarker, "RULE_REASON_MARKER_8", aliasMarker} {
		if strings.Contains(logs, marker) || strings.Contains(record.String, marker) {
			t.Errorf("%q reached a log or the run record", marker)
		}
		boundaryScanAllColumnsForMarker(e.ctx, t, e.pool, marker)
	}
	// The job text may be in the stored excerpt (titles and excerpts are allowed) but never in logs or the record.
	if strings.Contains(logs, textMarker) || strings.Contains(record.String, textMarker) {
		t.Error("job text reached a log or the run record")
	}
	if !strings.Contains(logs, ghURL(2)) {
		t.Error("control: the unsaved job's link is not in the log")
	}
}

func TestParsedRun_ATargetNeverLosesAJobItCouldNotSaveAsMissing(t *testing.T) {
	e := newParsingEnv(t)
	p := parsingSample(t)
	url := ghURL(1)
	e.serve(greenhouseAcme, ghBody(t, ghJob(1, "A", "<p>a</p>", nil)))
	if _, err := e.run(p); err != nil {
		t.Fatalf("first run: %v", err)
	}
	// The job is open and visible; now it changes and cannot be saved, twice in a row.
	e.db = &faultDB{pool: e.pool, fail: failJobWrite(url, "x")}
	for dayNo := 2; dayNo <= 3; dayNo++ {
		e.serve(greenhouseAcme, ghBody(t, ghJob(1, "A", fmt.Sprintf("<p>change %d</p>", dayNo), nil)))
		res, _ := e.runDay(p)
		if _, err := ingest.CloseMissed(e.ctx, store.New(e.pool), res.Targets, e.clock.Now()); err != nil {
			t.Fatalf("CloseMissed: %v", err)
		}
		r := e.row(url)
		if r.Status != "open" || r.MissedRuns != 0 || !ingest.Visible(r.Status, r.MissedRuns, false) {
			t.Errorf(
				"day %d: the unsaved job is %q with %d missed run(s), want open, visible, 0",
				dayNo,
				r.Status,
				r.MissedRuns,
			)
		}
	}
}

func TestParsedRun_TheSourceDateIsStored(t *testing.T) {
	e := newParsingEnv(t)
	e.serve(greenhouseAcme, ghBody(t, ghJob(1, "A", "<p>a</p>", nil)))
	if _, err := e.run(parsingSample(t)); err != nil {
		t.Fatalf("run: %v", err)
	}
	want := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	if got := e.row(ghURL(1)).PostedAt; !got.Valid || !got.Time.Equal(want) {
		t.Errorf("posted_at = %+v, want %v (Greenhouse's first_published)", got, want)
	}
}
