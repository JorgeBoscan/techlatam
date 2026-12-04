// Tests of WP06 (T017): what RunIngestion returns when it cannot read or write
// a source's run record before the run starts. The error says the step, the
// source, the error type and the context's own error, never the database's
// text, with or without a Parser. Every text here is invented.
package ingest_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestParsedRun_StartErrorsNeverCarryDatabaseText(t *testing.T) {
	steps := []struct{ name, sql, wantStep string }{
		{"resume check", "FROM source_runs", "resume check"},
		{"start", "INSERT INTO source_runs", "start"},
	}
	for _, step := range steps {
		for _, inner := range []error{nil, context.DeadlineExceeded} {
			for _, withParser := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/inner=%v/parser=%v", step.name, inner, withParser), func(t *testing.T) {
					e := newParsingEnvWith(t, leakCompaniesYAML, leakLimitsYAML)
					e.db = &faultDB{pool: e.pool, fail: func(sql string, _ []any) error {
						if strings.Contains(sql, step.sql) {
							return quotingErr(inner)
						}
						return nil
					}}
					parsing := leakParsing(t, withParser)

					var runErr error
					logs := withCapturedLogs(t, func() { _, runErr = e.run(parsing) })

					if runErr == nil {
						t.Fatal("control: the run did not fail, so the step was not reached")
					}
					text := runErr.Error()
					if !strings.Contains(text, step.wantStep) || !strings.Contains(text, "error type ") {
						t.Errorf("error %q lost the step or the error type", text)
					}
					if inner != nil && !strings.Contains(text, inner.Error()) {
						t.Errorf("error %q lost the context's own error %q", text, inner)
					}
					for where, got := range map[string]string{
						"the returned error": text, "the log": logs, "source_runs": e.sourceRunsText(),
					} {
						if strings.Contains(got, leakMarker) {
							t.Errorf("database text reached %s", where)
						}
					}
				})
			}
		}
	}
}
