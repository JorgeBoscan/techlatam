// Tests of WP06 (T017): the error text of a task is always the safe form, with
// or without a Parser. Whatever a source's reply or a database error says, it
// reaches no log, no run result and no source_runs row. Every reply text field
// here carries leakMarker; every text is invented.
package ingest_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
)

// leakMarker is in every text field of a reply and in every injected error.
const leakMarker = "REPLY_TEXT_MARKER_81"

// leakPause is a little longer than the task time of leakLimitsYAML.
const leakPause = 1200 * time.Millisecond

// leakCompaniesYAML is one company at each ATS; Get on Board has its board task.
const leakCompaniesYAML = parsingCompaniesYAML + "- name: Ash\n  source: ashby\n  board: acme\n"

// leakLimitsYAML enables all four sources, with a task time of one second.
var leakLimitsYAML = strings.NewReplacer(
	"task_timeout: 20s", "task_timeout: 1s",
	"request_timeout: 3s", "request_timeout: 1s",
	"host: api.ashbyhq.com\n    rate: { requests: 1000, per: 1s }\n    enabled: false",
	"host: api.ashbyhq.com\n    rate: { requests: 1000, per: 1s }\n    enabled: true",
).Replace(parsingBoardLimitsYAML)

// leakAdapter is how one source is fed fixtures.
type leakAdapter struct {
	name   string
	taskID string                                                     // how the task is named in the error text
	url    func(i int) string                                         // the link of job i
	jobs   func(t *testing.T, e *parsingEnv, n int)                   // serve n good jobs
	reply  func(t *testing.T, e *parsingEnv, body string, status int) // serve one bad reply for the list request
}

// leakKind is one way a task can fail. setup serves the replies and may set
// e.db and e.runCtx; failsSource says the source must not come out ok.
type leakKind struct {
	name        string
	adapters    []string // nil: every adapter
	setup       func(t *testing.T, e *parsingEnv, a leakAdapter)
	wantLog     string // a line the log must have, so the failure was reached
	failsSource bool
	wantContext string // the context's own error the text must keep
}

func leakAdapters() []leakAdapter {
	ats := func(board string) func(t *testing.T, e *parsingEnv, body string, status int) {
		return func(_ *testing.T, e *parsingEnv, body string, status int) {
			if status == http.StatusOK {
				e.serve(board, body)
			} else {
				e.mu.Lock()
				e.failing[board] = body
				e.mu.Unlock()
			}
		}
	}
	return []leakAdapter{
		{"greenhouse", `greenhouse company "Acme" (board "acme")`, ghURL,
			func(t *testing.T, e *parsingEnv, n int) {
				jobs := make([]map[string]any, 0, n)
				for i := 1; i <= n; i++ {
					jobs = append(jobs, ghJob(i, "Job "+leakMarker, "<p>"+leakMarker+"</p>",
						map[string]any{"location": map[string]any{"name": leakMarker}}))
				}
				e.serve(greenhouseAcme, ghBody(t, jobs...))
			}, ats(greenhouseAcme)},
		{"lever", `lever company "Lev" (board "acme")`, func(i int) string { return leverURL(fmt.Sprint("l", i)) },
			func(t *testing.T, e *parsingEnv, n int) {
				jobs := make([]map[string]any, 0, n)
				for i := 1; i <= n; i++ {
					jobs = append(jobs, leverJob(fmt.Sprint("l", i), "Job "+leakMarker, "<p>"+leakMarker+"</p>",
						map[string]any{
							"descriptionPlain": leakMarker, "additionalPlain": leakMarker,
							"categories": map[string]any{"location": leakMarker},
						}))
				}
				e.serve("lever/acme", leverBody(t, jobs...))
			}, ats("lever/acme")},
		{
			"ashby",
			`ashby company "Ash" (board "acme")`,
			func(i int) string { return fmt.Sprintf("https://jobs.ashbyhq.com/acme/a%d", i) },
			func(t *testing.T, e *parsingEnv, n int) {
				jobs := make([]map[string]any, 0, n)
				for i := 1; i <= n; i++ {
					jobs = append(jobs, map[string]any{
						"id": fmt.Sprint(
							"a",
							i,
						),
						"title":            "Job " + leakMarker,
						"jobUrl":           fmt.Sprintf("https://jobs.ashbyhq.com/acme/a%d", i),
						"descriptionHtml":  "<p>" + leakMarker + "</p>",
						"descriptionPlain": leakMarker,
						"publishedAt":      "2026-10-01T09:00:00Z",
						"location":         leakMarker,
					})
				}
				e.serve("ashby/acme", jsonString(t, map[string]any{"jobs": jobs}))
			},
			ats("ashby/acme"),
		},
		{"getonbrd", `getonbrd board, starting at page "1"`, func(i int) string { return boardURL(fmt.Sprint("p", i)) },
			func(_ *testing.T, e *parsingEnv, n int) {
				postings := make([]string, 0, n)
				for i := 1; i <= n; i++ {
					postings = append(postings, boardPosting(fmt.Sprint("p", i), "Job "+leakMarker))
				}
				e.board = boardHandler(`"Employer `+leakMarker+`"`, [][]string{postings})
			},
			func(_ *testing.T, e *parsingEnv, body string, status int) {
				e.board = func(w http.ResponseWriter, r *http.Request) {
					if runGetonbrdIsCompanyRequest(r) {
						_, _ = fmt.Fprintf(
							w,
							`{"data":{"id":1001,"type":"company","attributes":{"name":"%s"}}}`,
							leakMarker,
						)
						return
					}
					w.WriteHeader(status)
					_, _ = w.Write([]byte(body))
				}
			}},
	}
}

// quotingErr returns the error a database gives when its text quotes a value,
// wrapping inner when it is not nil.
func quotingErr(inner error) error {
	if inner == nil {
		return fmt.Errorf("ERROR: duplicate key value violates constraint: Key (title)=(%s)", leakMarker)
	}
	return fmt.Errorf("ERROR: duplicate key value violates constraint: Key (title)=(%s): %w", leakMarker, inner)
}

// failSecondJob fails the write of job 2 with quotingErr(inner), after before runs.
func failSecondJob(e *parsingEnv, a leakAdapter, before func(), inner error) {
	e.db = &faultDB{pool: e.pool, fail: func(sql string, args []any) error {
		if strings.Contains(sql, "INTO jobs") && hasStringArg(args, a.url(2)) {
			if before != nil {
				before()
			}
			return quotingErr(inner)
		}
		return nil
	}}
}

func leakKinds() []leakKind {
	three := func(t *testing.T, e *parsingEnv, a leakAdapter) { a.jobs(t, e, 3) }
	return []leakKind{
		{name: "bad reply", failsSource: true, wantLog: "task failed",
			setup: func(t *testing.T, e *parsingEnv, a leakAdapter) {
				a.reply(t, e, `{"jobs": [ {"title": "`+leakMarker+`" `, http.StatusOK)
			}},
		{name: "HTTP error", failsSource: true, wantLog: "task failed",
			setup: func(t *testing.T, e *parsingEnv, a leakAdapter) {
				a.reply(t, e, leakMarker, http.StatusInternalServerError)
			}},
		{name: "a later page fails", adapters: []string{"getonbrd"}, failsSource: true, wantLog: "task failed",
			setup: func(t *testing.T, e *parsingEnv, a leakAdapter) {
				e.board = func(w http.ResponseWriter, r *http.Request) {
					if runGetonbrdIsCompanyRequest(r) || r.URL.Query().Get("page") != "2" {
						boardHandler(
							`"Employer `+leakMarker+`"`,
							[][]string{{boardPosting("p1", "Job "+leakMarker)}, nil},
						)(
							w,
							r,
						)
						return
					}
					w.WriteHeader(http.StatusInternalServerError)
					_, _ = w.Write([]byte(leakMarker))
				}
			}},
		{name: "the employer lookup fails (reply)", adapters: []string{"getonbrd"}, wantLog: "posting rejected",
			setup: func(t *testing.T, e *parsingEnv, a leakAdapter) {
				e.board = func(w http.ResponseWriter, r *http.Request) {
					if runGetonbrdIsCompanyRequest(r) {
						w.WriteHeader(http.StatusInternalServerError)
						_, _ = w.Write([]byte(leakMarker))
						return
					}
					boardHandler(`"x"`, [][]string{{boardPosting("p1", "Job "+leakMarker)}})(w, r)
				}
			}},
		{name: "the employer lookup is redirected away", adapters: []string{"getonbrd"}, wantLog: "posting rejected",
			setup: func(t *testing.T, e *parsingEnv, a leakAdapter) {
				e.board = func(w http.ResponseWriter, r *http.Request) {
					if runGetonbrdIsCompanyRequest(r) {
						http.Redirect(w, r, "https://elsewhere.example/"+leakMarker, http.StatusFound)
						return
					}
					boardHandler(`"x"`, [][]string{{boardPosting("p1", "Job "+leakMarker)}})(w, r)
				}
			}},
		{name: "the employer lookup fails (database)", adapters: []string{"getonbrd"}, failsSource: true,
			wantLog: "job not stored",
			setup: func(t *testing.T, e *parsingEnv, a leakAdapter) {
				a.jobs(t, e, 1)
				e.db = &faultDB{pool: e.pool, fail: func(sql string, _ []any) error {
					if strings.Contains(sql, "INTO companies") {
						return quotingErr(nil)
					}
					return nil
				}}
			}},
		{name: "Promote fails", adapters: []string{"greenhouse", "lever", "ashby"}, failsSource: true,
			wantLog: "task failed",
			setup: func(t *testing.T, e *parsingEnv, a leakAdapter) {
				three(t, e, a)
				e.db = &faultDB{pool: e.pool, fail: func(sql string, _ []any) error {
					if strings.Contains(sql, "last_ok_at") {
						return quotingErr(nil)
					}
					return nil
				}}
			}},
		{name: "a database error quotes a value", failsSource: true, wantLog: "job not stored",
			setup: func(t *testing.T, e *parsingEnv, a leakAdapter) { three(t, e, a); failSecondJob(e, a, nil, nil) }},
		{name: "a database error wraps context.Canceled while the context lives", failsSource: true,
			wantLog: "job not stored",
			setup: func(t *testing.T, e *parsingEnv, a leakAdapter) {
				three(t, e, a)
				failSecondJob(e, a, nil, context.Canceled)
			}},
		{name: "the time runs out", failsSource: true, wantLog: "task failed", wantContext: "context deadline exceeded",
			setup: func(t *testing.T, e *parsingEnv, a leakAdapter) {
				three(t, e, a)
				failSecondJob(e, a, func() { time.Sleep(leakPause) }, context.DeadlineExceeded)
			}},
		{name: "the run is cancelled", failsSource: true, wantLog: "task failed", wantContext: "context canceled",
			setup: func(t *testing.T, e *parsingEnv, a leakAdapter) {
				three(t, e, a)
				var cancel context.CancelFunc
				e.runCtx, cancel = context.WithCancel(e.ctx)
				t.Cleanup(cancel)
				failSecondJob(e, a, cancel, context.Canceled)
			}},
		{name: "the run record cannot be written", wantLog: "finish source run failed",
			setup: func(t *testing.T, e *parsingEnv, a leakAdapter) {
				three(t, e, a)
				e.db = &faultDB{pool: e.pool, fail: func(sql string, _ []any) error {
					if strings.Contains(sql, "UPDATE source_runs") {
						return quotingErr(nil)
					}
					return nil
				}}
			}},
	}
}

// sourceRunsText is every source_runs row as text, for a marker scan.
func (e *parsingEnv) sourceRunsText() string {
	e.t.Helper()
	var s string
	if err := e.pool.QueryRow(e.ctx,
		"SELECT coalesce(string_agg(row_to_json(r)::text, ' '), '') FROM source_runs r").Scan(&s); err != nil {
		e.t.Fatalf("read source_runs: %v", err)
	}
	return s
}

// leakParsing is the sample parsing, or none.
func leakParsing(t *testing.T, withParser bool) ingest.Parsing {
	t.Helper()
	if withParser {
		return parsingSample(t)
	}
	return ingest.Parsing{}
}

func TestParsedRun_ErrorTextNeverCarriesReplyText(t *testing.T) {
	for _, kind := range leakKinds() {
		for _, a := range leakAdapters() {
			if kind.adapters != nil && !slices.Contains(kind.adapters, a.name) {
				continue
			}
			for _, withParser := range []bool{true, false} {
				name := fmt.Sprintf("%s/%s/parser=%v", kind.name, a.name, withParser)
				t.Run(name, func(t *testing.T) {
					e := newParsingEnvWith(t, leakCompaniesYAML, leakLimitsYAML)
					e.board = boardHandler(`"Acme"`, [][]string{{}}) // the sources not under test have nothing
					kind.setup(t, e, a)
					parsing := ingest.Parsing{}
					if withParser {
						parsing = parsingSample(t)
					}

					var res ingest.RunResult
					var runErr error
					logs := withCapturedLogs(t, func() { res, runErr = e.run(parsing) })

					checkNoLeak(t, e, kind, a, res, runErr, logs)
				})
			}
		}
	}
}

// checkNoLeak checks the log, the returned result and the stored record for
// the marker, and that the safe text still says what failed.
func checkNoLeak(t *testing.T, e *parsingEnv, kind leakKind, a leakAdapter, res ingest.RunResult,
	runErr error, logs string,
) {
	t.Helper()
	returned := fmt.Sprintf("%+v %v", res, runErr)
	for where, text := range map[string]string{
		"the log": logs, "the run result": returned, "source_runs": e.sourceRunsText(),
	} {
		if strings.Contains(text, leakMarker) {
			t.Errorf("reply or database text reached %s", where)
		}
	}
	got := parsingOutcome(t, res, a.name)
	if kind.failsSource {
		if got.Outcome == "ok" {
			t.Fatalf("control: %s is ok, so the failure was not reached: %+v", a.name, got)
		}
		if !strings.Contains(got.Error, a.taskID) {
			t.Errorf("error text %q lost the task id %q", got.Error, a.taskID)
		}
		if kind.wantContext != "" && !strings.Contains(got.Error, kind.wantContext) {
			t.Errorf("error text %q lost the context's own error %q", got.Error, kind.wantContext)
		}
		if !strings.Contains(got.Error, "error type ") {
			t.Errorf("error text %q has no error type", got.Error)
		}
	}
	if !slices.ContainsFunc(strings.Split(logs, "\n"), func(l string) bool {
		return strings.Contains(l, kind.wantLog) && strings.Contains(l, "source="+a.name)
	}) {
		t.Errorf("control: no %q log line names the source %q, so the failure was not reached", kind.wantLog, a.name)
	}
}
