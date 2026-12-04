package main

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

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

// A broken source-limits file is a startup error that names the step and never the file's contents: an unknown
// field, a duplicate key and a bad anchor each quote what they found.
func TestExecute_LimitsFileNeverReachesTheError(t *testing.T) {
	cases := map[string]string{
		"unknown field":  "run:\n  " + quotedText + ": 1\n",
		"duplicate key":  quotedText + ": 1\n" + quotedText + ": 2\nrun:\n",
		"anchor not set": "run:\n  request_timeout: *" + quotedText + "\n",
	}
	for name, replacement := range cases {
		t.Run(name, func(t *testing.T) {
			dir := dataCopy(t, "sources/limits.yaml", "run:\n", replacement)

			err := execute(context.Background(), &config.Config{DataDir: dir}, nil, &bytes.Buffer{})

			if err == nil || exitCode(err) != exitStartupFailed {
				t.Fatalf("exit code %d for %v, want %d", exitCode(err), err, exitStartupFailed)
			}
			if strings.Contains(err.Error(), quotedText) {
				t.Errorf("the limits file's contents reached the error: %q", err)
			}
			if !strings.Contains(err.Error(), "source limits") || !strings.Contains(err.Error(), "error type") {
				t.Errorf("the step or the error type is missing: %q", err)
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
