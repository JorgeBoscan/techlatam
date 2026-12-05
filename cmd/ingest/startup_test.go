package main

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/ingest"
	"github.com/JorgeBoscan/techlatam/internal/source"
)

// quotedText stands for text that an error would print: connection error text, or a file's contents.
const quotedText = "CONNECTION-ERROR-TEXT-MARKER"

// Opening the database fails with fixed words, the error type and the context's own error: the connection error's
// text is never passed on.
func TestOpenPool_NeverCarriesConnectionText(t *testing.T) {
	for name, cause := range map[string]error{
		"plain":    fmt.Errorf("db: connect: %s", quotedText),
		"deadline": fmt.Errorf("db: connect: %s: %w", quotedText, context.DeadlineExceeded),
	} {
		t.Run(name, func(t *testing.T) {
			open := func(context.Context, *config.Config) (*pgxpool.Pool, func(), error) { return nil, nil, cause }

			_, _, err := openPool(context.Background(), &config.Config{}, open)

			if err == nil || exitCode(err) != exitStartupFailed {
				t.Fatalf("exit code %d for %v, want %d", exitCode(err), err, exitStartupFailed)
			}
			if strings.Contains(err.Error(), quotedText) {
				t.Error("the connection error's text reached the error")
			}
			if !strings.Contains(err.Error(), "opening the database") || !strings.Contains(err.Error(), "error type") {
				t.Errorf("the step or the error type is missing: %q", err)
			}
		})
	}
}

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

			err := execute(context.Background(), pool, &bytes.Buffer{})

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

// The numbers themselves are the contract with a scheduler: 0 ran, 1 a source broke, 2 could not start.
func TestExitCodes_AreTheNumbers(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want int
	}{
		{"no error", nil, 0},
		{"a source broke", context.DeadlineExceeded, 1},
		{"could not start", &startupError{context.Canceled}, 2},
	} {
		if got := exitCode(c.err); got != c.want {
			t.Errorf("%s: exit code %d, want %d", c.name, got, c.want)
		}
	}
}
