// More tests of WP06 at the level of a whole daily run: a task that ends early
// (its time runs out, or the run is cancelled) must still report the jobs it
// damaged before that, an employer that cannot be recorded is an unsaved job,
// and a board whose later page fails is partial only when something was saved.
// Every job text here is invented.
package ingest_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
)

// endsAfter describes where an early end happens in a Greenhouse task.
type endsAfter struct {
	failURL   string // the write of this job fails
	pauseURL  string // once this job is stored, the task waits, or the run is cancelled
	pauseOnFw bool   // the wait comes while the write of failURL fails, with nothing stored yet
	cancel    func() // when set, called instead of waiting
}

// hasStringArg reports whether one of a statement's arguments is the string want.
func hasStringArg(args []any, want string) bool {
	return slices.ContainsFunc(args, func(a any) bool { s, ok := a.(string); return ok && s == want })
}

// targetOf finds one source's trust verdict in a run result.
func targetOf(t *testing.T, res ingest.RunResult, src string) ingest.TargetTrust {
	t.Helper()
	i := slices.IndexFunc(res.Targets, func(x ingest.TargetTrust) bool { return x.Source == src })
	if i < 0 {
		t.Fatalf("no trust verdict for %q in %+v", src, res.Targets)
	}
	return res.Targets[i]
}

// earlyEndDB injects the early end into a database.
func earlyEndDB(e *parsingEnv, at endsAfter) *faultDB {
	var mu sync.Mutex
	last := ""
	pause := func() {
		if at.cancel != nil {
			at.cancel()
		} else {
			time.Sleep(taskTimeoutPause)
		}
	}
	return &faultDB{
		pool: e.pool,
		fail: func(sql string, args []any) error {
			if !strings.Contains(sql, "INTO jobs") {
				return nil
			}
			mu.Lock()
			defer mu.Unlock()
			last = ""
			for _, u := range []string{at.failURL, at.pauseURL} {
				if u != "" && hasStringArg(args, u) {
					last = u
				}
			}
			if last != "" && last == at.failURL {
				if at.pauseOnFw {
					pause()
				}
				return fmt.Errorf("ERROR: duplicate key value violates constraint: Key (url)=(%s)", last)
			}
			return nil
		},
		afterCommit: func() {
			mu.Lock()
			hit := at.pauseURL != "" && last == at.pauseURL
			mu.Unlock()
			if hit {
				pause()
			}
		},
	}
}

func TestParsedRun_ATaskThatEndsEarlyKeepsTheDamageCounts(t *testing.T) {
	// Jobs 1 to 6 are on the board. A task ends early after the job named in
	// pause: its time runs out, or the run is cancelled.
	cases := []struct {
		name             string
		at               endsAfter
		crashed, unsaved int
		outcome          string
	}{
		{"timeout after a crash", endsAfter{pauseURL: ghURL(4)}, 1, 0, "partial"},
		{"timeout after an unsaved job", endsAfter{failURL: ghURL(1), pauseURL: ghURL(4)}, 0, 1, "partial"},
		{"timeout after both", endsAfter{failURL: ghURL(2), pauseURL: ghURL(4)}, 1, 1, "partial"},
		{"timeout with nothing saved", endsAfter{failURL: ghURL(1), pauseOnFw: true}, 0, 1, "failed"},
		{"cancelled run", endsAfter{failURL: ghURL(2), pauseURL: ghURL(4)}, 1, 1, "partial"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newParsingEnvWith(t, parsingCompaniesYAML, parsingShortTaskLimitsYAML)
			jobs := make([]map[string]any, 0, 6)
			for i := 1; i <= 6; i++ {
				title := fmt.Sprintf("Job %d", i)
				if i == 1 && tc.crashed > 0 {
					title = "Boom"
				}
				jobs = append(jobs, ghJob(i, title, "<p>text</p>", nil))
			}
			e.serve(greenhouseAcme, ghBody(t, jobs...))
			cancelled := tc.name == "cancelled run"
			if cancelled {
				var cancel context.CancelFunc
				e.runCtx, cancel = context.WithCancel(e.ctx)
				defer cancel()
				tc.at.cancel = cancel
			}
			e.db = earlyEndDB(e, tc.at)

			var res ingest.RunResult
			logs := withCapturedLogs(t, func() { res, _ = e.run(panicOn(parsingSample(t), "m")) })

			gh := parsingOutcome(t, res, "greenhouse")
			wantPrefix := fmt.Sprintf("crashed jobs: %d; unsaved jobs: %d; ", tc.crashed, tc.unsaved)
			if gh.Crashed != tc.crashed || gh.Unsaved != tc.unsaved || gh.Outcome != tc.outcome ||
				!strings.HasPrefix(gh.Error, wantPrefix) {
				t.Errorf("greenhouse = %+v, want %s with %d crashed and %d unsaved first in the error",
					gh, tc.outcome, tc.crashed, tc.unsaved)
			}
			if !strings.Contains(logs, fmt.Sprintf("crashed=%d unsaved=%d", tc.crashed, tc.unsaved)) {
				t.Errorf("the log has no line with crashed=%d unsaved=%d", tc.crashed, tc.unsaved)
			}
			if target := targetOf(t, res, "greenhouse"); target.Trusted {
				t.Error("a task that ended early is trusted: its missing jobs would count as removed")
			}
			if _, ok := tryParsingRow(e.ctx, t, e.pool, ghURL(6)); ok {
				t.Error("control: the last job was stored, so the task did not end early")
			}
			if !cancelled { // a cancelled run cannot write its record either
				if outcome, text := e.sourceRun("greenhouse"); outcome != tc.outcome ||
					!strings.HasPrefix(text.String, wantPrefix) {
					t.Errorf("source_runs = %q %q, want %s with the counts first", outcome, text.String, tc.outcome)
				}
			}
		})
	}
}

// boardEnv is a world where Get on Board is enabled and answers with handler.
func boardEnv(t *testing.T, handler func(*parsingEnv)) *parsingEnv {
	t.Helper()
	e := newParsingEnvWith(t, parsingCompaniesYAML, parsingBoardLimitsYAML)
	handler(e)
	return e
}

func TestParsedRun_AnEmployerThatCannotBeRecordedIsAnUnsavedJob(t *testing.T) {
	const quote = "EMPLOYER_QUOTE_MARKER_31"
	e := boardEnv(t, func(e *parsingEnv) {
		e.board = boardHandler(`"Acme"`, [][]string{{boardPosting("p1", "Role")}})
	})
	e.db = &faultDB{pool: e.pool, fail: func(sql string, _ []any) error {
		if strings.Contains(sql, "INTO companies") {
			return fmt.Errorf("ERROR: duplicate key value violates constraint: Key (name)=(%s)", quote)
		}
		return nil
	}}

	var res ingest.RunResult
	logs := withCapturedLogs(t, func() { res, _ = e.run(parsingSample(t)) })

	gob := parsingOutcome(t, res, "getonbrd")
	if gob.Unsaved != 1 || gob.Crashed != 0 || gob.Outcome != "failed" ||
		!strings.HasPrefix(gob.Error, "crashed jobs: 0; unsaved jobs: 1; ") {
		t.Errorf("getonbrd = %+v, want failed with 1 unsaved first in the error", gob)
	}
	if targetOf(t, res, "getonbrd").Trusted {
		t.Error("a board with an unsaved job is trusted")
	}
	_, record := e.sourceRun("getonbrd")
	if strings.Contains(logs, quote) || strings.Contains(gob.Error, quote) || strings.Contains(record.String, quote) {
		t.Error("the quoted value of the database error reached a log or the run record")
	}
	if !strings.Contains(logs, boardURL("p1")) {
		t.Error("control: the link of the unsaved job is not in the log")
	}
	if runJobExists(e.ctx, t, e.pool, boardURL("p1")) {
		t.Error("the job was stored without its employer")
	}
}

func TestParsedRun_ANULInTheEmployerNameDoesNotLoseTheJob(t *testing.T) {
	e := boardEnv(t, func(e *parsingEnv) {
		e.board = boardHandler(`"Ac\u0000me"`, [][]string{{boardPosting("p1", "Role")}})
	})
	res, err := e.run(parsingSample(t))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if gob := parsingOutcome(t, res, "getonbrd"); gob.Unsaved != 0 || gob.Outcome != "ok" {
		t.Errorf("getonbrd = %+v, want ok with nothing unsaved", gob)
	}
	e.row(boardURL("p1")) // the job is stored with its features
	if n := e.count("SELECT count(*) FROM companies WHERE source = 'getonbrd' AND name = 'Acme'"); n != 1 {
		t.Errorf("%d employer(s) named Acme, want 1 (the NUL removed)", n)
	}
}

func TestParsedRun_ALaterPageThatFailsIsPartialOnlyWhenSomethingWasSaved(t *testing.T) {
	cases := []struct {
		name    string
		fail    func(sql string, args []any) error
		unsaved int
		outcome string
	}{
		{"every job unsaved", failSQL("INTO jobs"), 2, "failed"},
		{"one job unsaved", failJobWrite(boardURL("p1"), "q"), 1, "partial"},
		{"nothing unsaved", nil, 0, "partial"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := boardEnv(t, func(e *parsingEnv) {
				// Page 2 answers 500.
				e.board = boardHandler(`"Acme"`, [][]string{{boardPosting("p1", "A"), boardPosting("p2", "B")}, nil})
			})
			e.db = &faultDB{pool: e.pool, fail: tc.fail}
			res, _ := e.run(parsingSample(t))

			gob := parsingOutcome(t, res, "getonbrd")
			if gob.Unsaved != tc.unsaved || gob.Outcome != tc.outcome {
				t.Errorf("getonbrd = %+v, want %s with %d unsaved", gob, tc.outcome, tc.unsaved)
			}
			if tc.unsaved > 0 &&
				!strings.HasPrefix(gob.Error, fmt.Sprintf("crashed jobs: 0; unsaved jobs: %d; ", tc.unsaved)) {
				t.Errorf("error = %.60q, want the counts first", gob.Error)
			}
			if !strings.Contains(gob.Error, "page") {
				t.Errorf("error = %q, want it to name the failed page", gob.Error)
			}
			if targetOf(t, res, "getonbrd").Trusted {
				t.Error("a board whose later page failed is trusted")
			}
		})
	}
}

func TestParsedRun_LogsAndRunRecordsNeverCarryATitleOrExtraText(t *testing.T) {
	const (
		titleMarker = "TITLE_MARKER_61"
		extraMarker = "EXTRA_TEXT_MARKER_62"
	)
	e := newParsingEnv(t)
	extra := map[string]any{"additionalPlain": extraMarker}
	e.serve("lever/acme", leverBody(t,
		leverJob("l1", "Boom "+titleMarker, "<p>a</p>", extra),    // crashes the parser
		leverJob("l2", "Unsaved "+titleMarker, "<p>b</p>", extra), // cannot be stored
		leverJob("l3", "Fine "+titleMarker, "<p>c</p>", extra)))
	e.db = &faultDB{pool: e.pool, fail: failJobWrite(leverURL("l2"), "q")}

	var res ingest.RunResult
	logs := withCapturedLogs(t, func() { res, _ = e.run(panicOn(parsingSample(t), "m")) })

	lv := parsingOutcome(t, res, "lever")
	if lv.Crashed != 1 || lv.Unsaved != 1 {
		t.Fatalf("control: lever = %+v, want 1 crashed and 1 unsaved, so both log lines are written", lv)
	}
	_, record := e.sourceRun("lever")
	for _, marker := range []string{titleMarker, extraMarker} {
		if strings.Contains(logs, marker) || strings.Contains(record.String, marker) {
			t.Errorf("%q reached a log or the run record", marker)
		}
	}
	if !strings.Contains(logs, leverURL("l1")) || !strings.Contains(logs, leverURL("l2")) {
		t.Error("control: the links of the damaged jobs are not in the log")
	}
}

// sixGreenhouseJobs serves jobs 1 to 6; job 1 is "Boom" when crash is set.
func sixGreenhouseJobs(t *testing.T, e *parsingEnv, crash bool) {
	t.Helper()
	jobs := make([]map[string]any, 0, 6)
	for i := 1; i <= 6; i++ {
		title := fmt.Sprintf("Job %d", i)
		if i == 1 && crash {
			title = "Boom"
		}
		jobs = append(jobs, ghJob(i, title, "<p>text</p>", nil))
	}
	e.serve(greenhouseAcme, ghBody(t, jobs...))
}

func TestParsedRun_AllJobsSavedThenPromoteFailsKeepsTheSavedJobs(t *testing.T) {
	cases := []struct {
		name    string
		crash   bool
		db      func(e *parsingEnv) ingest.DB
		outcome string
	}{
		{"a crashed job, time runs out before Promote", true,
			func(e *parsingEnv) ingest.DB { return earlyEndDB(e, endsAfter{pauseURL: ghURL(6)}) }, "partial"},
		{"a crashed job, Promote fails", true,
			func(e *parsingEnv) ingest.DB { return &faultDB{pool: e.pool, fail: failSQL("last_ok_at")} }, "partial"},
		{"no damage, Promote fails: as in v0-02", false,
			func(e *parsingEnv) ingest.DB { return &faultDB{pool: e.pool, fail: failSQL("last_ok_at")} }, "failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newParsingEnvWith(t, parsingCompaniesYAML, parsingShortTaskLimitsYAML)
			sixGreenhouseJobs(t, e, tc.crash)
			e.db = tc.db(e)

			res, _ := e.run(panicOn(parsingSample(t), "m"))

			gh := parsingOutcome(t, res, "greenhouse")
			wantCrashed := 0
			if tc.crash {
				wantCrashed = 1
			}
			if gh.Outcome != tc.outcome || gh.Crashed != wantCrashed || gh.Stored != 6 || gh.Returned != 6 {
				t.Errorf(
					"greenhouse = %+v, want %s with %d crashed and 6 returned and stored",
					gh,
					tc.outcome,
					wantCrashed,
				)
			}
			if tc.crash && !strings.HasPrefix(gh.Error, "crashed jobs: 1; unsaved jobs: 0; ") {
				t.Errorf("error = %.60q, want the counts first", gh.Error)
			}
			if target := targetOf(t, res, "greenhouse"); target.Trusted {
				t.Error("a target whose Promote failed is trusted")
			}
			if outcome, _ := e.sourceRun("greenhouse"); outcome != tc.outcome {
				t.Errorf("source_runs = %q, want %q", outcome, tc.outcome)
			}
		})
	}
}

func TestParsedRun_AfterAnUnsavedJobOrAnEarlyEndOnlySavedJobsCount(t *testing.T) {
	// Job 1 is refused and job 2 cannot be stored: nothing was saved, so the
	// source failed, whichever way its task ends. When the time runs out the
	// task stops at job 3 and counts nothing after it, as in v0-02.
	greenhouse := func(jobs int) func(t *testing.T, e *parsingEnv) {
		return func(t *testing.T, e *parsingEnv) {
			all := []map[string]any{
				ghJob(1, "Refused", "<p>a</p>", map[string]any{"absolute_url": ""}),
				ghJob(2, "Unsaved", "<p>b</p>", nil),
				ghJob(3, "Last", "<p>c</p>", nil),
			}
			e.serve(greenhouseAcme, ghBody(t, all[:jobs]...))
		}
	}
	cases := []struct {
		name, source     string
		limits           string
		setup            func(t *testing.T, e *parsingEnv)
		db               func(e *parsingEnv) ingest.DB
		unsaved, refused int
		outcome          string
	}{
		{
			"normal end",
			"greenhouse",
			parsingLimitsYAML,
			greenhouse(2),
			func(e *parsingEnv) ingest.DB { return &faultDB{pool: e.pool, fail: failJobWrite(ghURL(2), "q")} },
			1,
			1,
			"failed",
		},
		{
			"time runs out",
			"greenhouse",
			parsingShortTaskLimitsYAML,
			greenhouse(3),
			func(e *parsingEnv) ingest.DB { return earlyEndDB(e, endsAfter{failURL: ghURL(2), pauseOnFw: true}) },
			1,
			0,
			"failed",
		},
		{
			// The adapter takes this link; it is too long for source.v1, so Upsert refuses the posting itself.
			"refused inside Upsert, not by the adapter",
			"greenhouse",
			parsingLimitsYAML,
			func(t *testing.T, e *parsingEnv) {
				e.serve(greenhouseAcme, ghBody(
					t,
					ghJob(
						1,
						"Refused",
						"<p>a</p>",
						map[string]any{
							"absolute_url": "https://boards.greenhouse.io/acme/jobs/" + strings.Repeat("a", 2100),
						},
					),
					ghJob(2, "Unsaved", "<p>b</p>", nil),
				))
			},
			func(e *parsingEnv) ingest.DB { return &faultDB{pool: e.pool, fail: failJobWrite(ghURL(2), "q")} },
			1,
			1,
			"failed",
		},
		{"a later page fails", "getonbrd", parsingBoardLimitsYAML, func(_ *testing.T, e *parsingEnv) {
			e.board = boardHandler(`"Acme"`, [][]string{{boardRefusedPosting("p1"), boardPosting("p2", "B")}, nil})
		}, func(e *parsingEnv) ingest.DB {
			return &faultDB{pool: e.pool, fail: failJobWrite(boardURL("p2"), "q")}
		}, 1, 1, "failed"},
		{"a later page fails after refusals only: as in v0-02", "getonbrd", parsingBoardLimitsYAML,
			func(_ *testing.T, e *parsingEnv) {
				e.board = boardHandler(`"Acme"`, [][]string{{boardRefusedPosting("p1")}, nil})
			}, func(e *parsingEnv) ingest.DB { return e.pool }, 0, 1, "partial"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newParsingEnvWith(t, parsingCompaniesYAML, tc.limits)
			tc.setup(t, e)
			e.db = tc.db(e)

			res, _ := e.run(parsingSample(t))

			s := parsingOutcome(t, res, tc.source)
			if s.Outcome != tc.outcome || s.Unsaved != tc.unsaved || s.Rejected != tc.refused {
				t.Errorf(
					"%s = %+v, want %s with %d unsaved and %d refused",
					tc.source,
					s,
					tc.outcome,
					tc.unsaved,
					tc.refused,
				)
			}
			if targetOf(t, res, tc.source).Trusted {
				t.Error("the target is trusted")
			}
		})
	}
}

func TestParsedRun_NoParserKeepsTheResultsOfV02(t *testing.T) {
	cases := []struct {
		name                    string
		source                  string
		limits                  string
		setup                   func(t *testing.T, e *parsingEnv)
		db                      func(t *testing.T, e *parsingEnv) ingest.DB
		outcome                 string
		returned, stored, rejct int
		trusted                 bool
	}{
		{name: "all good", source: "greenhouse", limits: parsingLimitsYAML,
			setup:   func(t *testing.T, e *parsingEnv) { e.serve(greenhouseAcme, ghBody(t, ghJobs(3)...)) },
			db:      func(_ *testing.T, e *parsingEnv) ingest.DB { return e.pool },
			outcome: "ok", returned: 3, stored: 3, trusted: true},
		{name: "Promote fails with no damage", source: "greenhouse", limits: parsingLimitsYAML,
			setup: func(t *testing.T, e *parsingEnv) { e.serve(greenhouseAcme, ghBody(t, ghJobs(3)...)) },
			db: func(_ *testing.T, e *parsingEnv) ingest.DB {
				return &faultDB{pool: e.pool, fail: failSQL("last_ok_at")}
			},
			outcome: "failed", returned: 3, stored: 3},
		{
			name:   "time runs out",
			source: "greenhouse",
			limits: parsingShortTaskLimitsYAML,
			setup:  func(t *testing.T, e *parsingEnv) { e.serve(greenhouseAcme, ghBody(t, ghJobs(4)...)) },
			db: func(_ *testing.T, e *parsingEnv) ingest.DB {
				return earlyEndDB(e, endsAfter{pauseURL: ghURL(2)})
			},
			outcome: "failed",
			stored:  2,
		},
		{name: "the run is cancelled", source: "greenhouse", limits: parsingShortTaskLimitsYAML,
			setup: func(t *testing.T, e *parsingEnv) { e.serve(greenhouseAcme, ghBody(t, ghJobs(4)...)) },
			db: func(t *testing.T, e *parsingEnv) ingest.DB {
				var cancel context.CancelFunc
				e.runCtx, cancel = context.WithCancel(e.ctx)
				t.Cleanup(cancel)
				return earlyEndDB(e, endsAfter{pauseURL: ghURL(2), cancel: cancel})
			},
			outcome: "failed", stored: 2},
		{
			name:   "a later page fails",
			source: "getonbrd",
			limits: parsingBoardLimitsYAML,
			setup: func(_ *testing.T, e *parsingEnv) {
				e.board = boardHandler(`"Acme"`, [][]string{{boardPosting("p1", "A"), boardPosting("p2", "B")}, nil})
			},
			db:       func(_ *testing.T, e *parsingEnv) ingest.DB { return e.pool },
			outcome:  "partial",
			returned: 2,
			stored:   2,
		},
		{
			name:   "a later page fails after refusals only",
			source: "getonbrd",
			limits: parsingBoardLimitsYAML,
			setup: func(_ *testing.T, e *parsingEnv) {
				e.board = boardHandler(`"Acme"`, [][]string{{boardRefusedPosting("p1")}, nil})
			},
			db:       func(_ *testing.T, e *parsingEnv) ingest.DB { return e.pool },
			outcome:  "partial",
			returned: 1,
			rejct:    1,
		},
		{name: "refusals only", source: "greenhouse", limits: parsingLimitsYAML,
			setup: func(t *testing.T, e *parsingEnv) {
				e.serve(greenhouseAcme, ghBody(t,
					ghJob(1, "A", "<p>a</p>", map[string]any{"absolute_url": ""}),
					ghJob(2, "B", "<p>b</p>", map[string]any{"absolute_url": ""})))
			},
			db:      func(_ *testing.T, e *parsingEnv) ingest.DB { return e.pool },
			outcome: "ok", returned: 2, rejct: 2, trusted: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newParsingEnvWith(t, parsingCompaniesYAML, tc.limits)
			tc.setup(t, e)
			e.db = tc.db(t, e)

			res, _ := e.run(ingest.Parsing{})

			s := parsingOutcome(t, res, tc.source)
			// The error text is not compared: it is always the safe form (see
			// TestParsedRun_ErrorTextNeverCarriesReplyText), with or without a parser.
			if s.Outcome != tc.outcome || (s.Error == "") != (tc.outcome == "ok") || s.Returned != tc.returned ||
				s.Stored != tc.stored || s.Rejected != tc.rejct || s.Crashed != 0 || s.Unsaved != 0 {
				t.Errorf("%s = %+v, want %s returned %d stored %d refused %d", tc.source, s, tc.outcome,
					tc.returned, tc.stored, tc.rejct)
			}
			if got := targetOf(t, res, tc.source).Trusted; got != tc.trusted {
				t.Errorf("trusted = %v, want %v", got, tc.trusted)
			}
		})
	}
}

// ghJobs is the first n jobs of the Greenhouse board "acme".
func ghJobs(n int) []map[string]any {
	jobs := make([]map[string]any, 0, n)
	for i := 1; i <= n; i++ {
		jobs = append(jobs, ghJob(i, fmt.Sprintf("Job %d", i), "<p>text</p>", nil))
	}
	return jobs
}
