package pass

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/source"
)

// quotedText stands for text that an error would print: connection error text, or a file's contents.
const quotedText = "CONNECTION-ERROR-TEXT-MARKER"

// A set whose limits break a rule is a startup error that names the step and never the set's contents. Such a set
// cannot be activated, so it is stored directly, as a set stored before the rule existed would be.
func TestExecute_BrokenLimitsNeverReachTheError(t *testing.T) {
	cases := map[string]struct{ old, replacement string }{
		"per-host above global":    {"per_host_concurrency: 5", "per_host_concurrency: 25"},
		"request above task limit": {"request_timeout: 30s", "request_timeout: 3m"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			pool := freshPool(t)
			requests := countingSources(t)
			m := sampleWith(t, "settings/global.yaml", c.old, c.replacement)
			m["settings/global.yaml"] = &fstest.MapFile{
				Data: []byte(
					strings.Replace(string(m["settings/global.yaml"].Data), "hola@techlatam.dev", quotedText, 1),
				),
			}
			storeActive(t, pool, m)

			err := Run(context.Background(), pool, &bytes.Buffer{}, Options{})

			if err == nil || exitCode(err) != exitStartupFailed {
				t.Fatalf("exit code %d for %v, want %d", exitCode(err), err, exitStartupFailed)
			}
			if strings.Contains(err.Error(), quotedText) {
				t.Errorf("the set's contents reached the error: %q", err)
			}
			if !strings.Contains(err.Error(), "source limits") || !strings.Contains(err.Error(), "error type") {
				t.Errorf("the step or the error type is missing: %q", err)
			}
			if requests.Load() != 0 {
				t.Error("requests were made before the limits were checked")
			}
		})
	}
}

// Building the tasks fails on a duplicate company entry, whose own message quotes the board's name. The command
// names the step and the error type, never that message.
func TestBuildTasks_NeverCarriesTheBoardName(t *testing.T) {
	twice := []ingest.Company{
		{Source: "lever", Board: quotedText},
		{Source: "lever", Board: quotedText},
	}

	_, err := buildTasks(twice, source.Limits{})

	if err == nil {
		t.Fatal("a duplicate entry was accepted")
	}
	if strings.Contains(err.Error(), quotedText) {
		t.Errorf("the board's name reached the error: %q", err)
	}
	if !strings.Contains(err.Error(), "building the tasks") || !strings.Contains(err.Error(), "error type") {
		t.Errorf("the step or the error type is missing: %q", err)
	}
}
