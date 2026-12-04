// Tests of WP06 (T017): a link or an id reaches a log line only in a safe form
// (logLink, logID). Logging only: what is stored, returned or refused stays as
// it was. Every text here is invented.
package ingest_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/source"
)

const logMarker = "LOG_TEXT_MARKER_93"

const (
	wordLink = "link-not-logged"
	wordID   = "id-not-logged"
)

// logCase is one link or id and what a log line may say about it ("" for the
// link or id itself, unchanged).
type logCase struct {
	name  string
	value string
	want  string
}

func (c logCase) logged() string {
	if c.want == "" {
		return c.value
	}
	return c.want
}

func longLink() string { return "https://jobs.lever.co/acme/" + strings.Repeat("a", 300) + logMarker }

func linkCases() []logCase {
	return []logCase{
		{"free text", "see the offer " + logMarker, wordLink},
		{"http link", "http://jobs.lever.co/acme/" + logMarker, wordLink},
		{"user info", "https://user:" + logMarker + "@jobs.lever.co/acme/u1", wordLink},
		{"query", "https://jobs.lever.co/acme/q1?x=" + logMarker, wordLink},
		{"fragment", "https://jobs.lever.co/acme/f1#" + logMarker, wordLink},
		{"no host", "https:///" + logMarker, wordLink},
		{"very long link", longLink(), longLink()[:200]},
		{"control characters", "https://jobs.lever.co/acme/c1\nlevel=ERROR " + logMarker, wordLink},
		// Only the plain-ASCII check refuses these: url.Parse accepts each one, and each
		// has exactly one bad feature.
		{"space in the path", "https://jobs.lever.co/acme/see " + logMarker, wordLink},
		{"non-ASCII character", "https://jobs.lever.co/acme/caf\u00e9-" + logMarker, wordLink},
		{"bidi character", "https://jobs.lever.co/acme/a\u202e" + logMarker, wordLink},
		{"lookalike host", "https://jobs.lev\u0435r.co/acme/l1-" + logMarker, wordLink},
		{"valid", leverURL("v1"), ""},
		{"valid Greenhouse", "https://job-boards.greenhouse.io/invented-nebula/jobs/1001", ""},
		{"valid Ashby", "https://jobs.ashbyhq.com/invented-zenith/job-2001", ""},
		{"valid Get on Board", boardURL("programming/fleet-analyst-meridian-remote"), ""},
	}
}

func idCases() []logCase {
	return []logCase{
		{"long id", strings.Repeat("a", 200) + logMarker, wordID},
		{"id with spaces", "id " + logMarker + " x", wordID},
		// One bad character each: the marker and the "x" are valid id characters.
		{"newline in the id", "x\n" + logMarker, wordID},
		{"tab in the id", "x\t" + logMarker, wordID},
		{"carriage return in the id", "x\r" + logMarker, wordID},
		{"NUL in the id", "x\x00" + logMarker, wordID},
		{"escape in the id", "x\x1b" + logMarker, wordID},
		{"DEL in the id", "x\x7f" + logMarker, wordID},
		{"path characters", "a/b?" + logMarker, wordID},
		{"valid number", "12345", ""},
		{"valid UUID", "0b8f1c2e-5d3a-4f7b-9c1e-2a6d8e4b7f10", ""},
		{"valid slug", "fleet-analyst-meridian-remote", ""},
		{"valid id with underscore", "job_2001", ""},
	}
}

// hasField reports whether one log line has key=value as a whole field.
func hasField(logs, key, value string) bool {
	for _, line := range strings.Split(logs, "\n") {
		for _, f := range strings.Split(line, " ") {
			if f == key+"="+value {
				return true
			}
		}
	}
	return false
}

// TestLog_LinkAndIdOfARefusedPostingAreSafe covers the log line of a refusal,
// and that the refusal itself still carries the link and the id as given.
func TestLog_LinkAndIdOfARefusedPostingAreSafe(t *testing.T) {
	for _, c := range linkCases() {
		t.Run("link/"+c.name, func(t *testing.T) {
			var rej ingest.Rejection
			logs := withCapturedLogs(t, func() {
				rej = ingest.RejectAdapter("lever", source.Rejection{ExternalID: "x1", URL: c.value, Reason: "fixed"})
			})
			if !hasField(logs, "url", c.logged()) {
				t.Errorf("the log lacks url=%s: %q", c.logged(), logs)
			}
			if strings.Contains(logs, logMarker) || strings.Count(logs, "\n") != 1 {
				t.Errorf("text of the link reached the log, or split it in lines: %q", logs)
			}
			if rej.URL != c.value {
				t.Errorf("the refusal's link changed: %q", rej.URL)
			}
		})
	}
	for _, c := range idCases() {
		t.Run("id/"+c.name, func(t *testing.T) {
			var rej ingest.Rejection
			logs := withCapturedLogs(t, func() {
				rej = ingest.RejectAdapter("lever", source.Rejection{ExternalID: c.value, Reason: "fixed"})
			})
			if !hasField(logs, "external_id", c.logged()) {
				t.Errorf("the log lacks external_id=%s: %q", c.logged(), logs)
			}
			if strings.Contains(logs, logMarker) || strings.Count(logs, "\n") != 1 {
				t.Errorf("text of the id reached the log, or split it in lines: %q", logs)
			}
			if rej.ExternalID != c.value {
				t.Errorf("the refusal's id changed: %q", rej.ExternalID)
			}
		})
	}
}

// panicParsing is the sample parsing with a parser that crashes on every job, so
// every stored job is one that is logged.
func panicParsing(t *testing.T) ingest.Parsing {
	t.Helper()
	p := parsingSample(t)
	p.Parser = fakeParser{version: "p", parse: func(parse.Input) parse.Features { panic("invented crash") }}
	return p
}

// runLeverJob runs one Lever job with the given id and link, and returns the
// log, the returned result and the stored records as text.
func runLeverJob(t *testing.T, id, link string) (logs, returned string, e *parsingEnv) {
	t.Helper()
	e = newParsingEnvWith(t, leakCompaniesYAML, leakLimitsYAML)
	e.board = boardHandler(`"Acme"`, [][]string{{}})
	e.serve("lever/acme", leverBody(t, leverJob(id, "Role", "<p>d</p>", map[string]any{"hostedUrl": link})))
	var res ingest.RunResult
	var runErr error
	logs = withCapturedLogs(t, func() { res, runErr = e.run(panicParsing(t)) })
	return logs, fmt.Sprintf("%+v %v", res, runErr), e
}

// TestLog_LinkOfAJobInARunIsSafe covers a job the run stored with unknown
// features, or that an adapter refused: the log says the safe form, and the
// stored row still has the link as given.
func TestLog_LinkOfAJobInARunIsSafe(t *testing.T) {
	for _, c := range linkCases() {
		if strings.Contains(c.name, "Greenhouse") || strings.Contains(c.name, "Ashby") ||
			strings.Contains(c.name, "Get on Board") {
			continue // not a Lever link: covered above
		}
		t.Run(c.name, func(t *testing.T) {
			logs, returned, e := runLeverJob(t, "l1", c.value)

			if !hasField(logs, "url", c.logged()) {
				t.Errorf("the log lacks url=%s: %q", c.logged(), logs)
			}
			if strings.Contains(logs, logMarker) {
				t.Errorf("text of the link reached the log: %q", logs)
			}
			if strings.Contains(e.sourceRunsText(), logMarker) {
				t.Error("text of the link reached source_runs")
			}
			stored := e.count("SELECT count(*) FROM jobs WHERE url = $1", c.value)
			if crashed := strings.Contains(logs, "stored with unknown features"); crashed != (stored == 1) {
				t.Errorf("a job stored with unknown features is logged (%v) iff its row has the link as given (%d)",
					crashed, stored)
			}
			// What the run returns is as before: the links of the jobs it stored, and no other.
			if kept := strings.Contains(returned, c.value); kept != (stored == 1) {
				t.Errorf("the returned result keeps the link (%v) iff the job was stored (%d)", kept, stored)
			}
		})
	}
}

// TestLog_IdOfARefusedJobInARunIsSafe covers the id of a job an adapter refused.
func TestLog_IdOfARefusedJobInARunIsSafe(t *testing.T) {
	for _, c := range idCases() {
		t.Run(c.name, func(t *testing.T) {
			logs, returned, e := runLeverJob(t, c.value, "") // no link: the adapter refuses the job

			if !hasField(logs, "external_id", c.logged()) {
				t.Errorf("the log lacks external_id=%s: %q", c.logged(), logs)
			}
			for where, got := range map[string]string{
				"the log": logs, "the returned result": returned, "source_runs": e.sourceRunsText(),
			} {
				if strings.Contains(got, logMarker) {
					t.Errorf("text of the id reached %s", where)
				}
			}
		})
	}
}

// TestLog_LinkOfAnUnsavedJobIsSafe covers a job that could not be written: the
// log says the safe form of its link, and no row of it exists.
func TestLog_LinkOfAnUnsavedJobIsSafe(t *testing.T) {
	for _, c := range linkCases() {
		if !strings.HasPrefix(c.value, "http") || strings.Contains(c.value, "\n") ||
			!strings.Contains(c.value, "jobs.lever.co") {
			continue // not a Lever link an adapter hands over, so no write is tried
		}
		t.Run(c.name, func(t *testing.T) {
			e := newParsingEnvWith(t, leakCompaniesYAML, leakLimitsYAML)
			e.board = boardHandler(`"Acme"`, [][]string{{}})
			e.serve(
				"lever/acme",
				leverBody(t, leverJob("l1", "Role", "<p>d</p>", map[string]any{"hostedUrl": c.value})),
			)
			e.db = &faultDB{pool: e.pool, fail: failJobWrite(c.value, "invented quote")}

			logs := withCapturedLogs(t, func() { _, _ = e.run(ingest.Parsing{}) })

			if !hasField(logs, "url", c.logged()) || !strings.Contains(logs, "job not stored") {
				t.Errorf("the log lacks the unsaved job with url=%s: %q", c.logged(), logs)
			}
			if strings.Contains(logs, logMarker) {
				t.Errorf("text of the link reached the log: %q", logs)
			}
			if n := e.count("SELECT count(*) FROM jobs WHERE url = $1", c.value); n != 0 {
				t.Errorf("the job was written (%d rows)", n)
			}
		})
	}
}
