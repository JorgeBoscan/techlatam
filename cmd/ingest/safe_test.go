package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
)

// marker stands for a job title that a database error quoted.
const marker = "QUOTED-JOB-TITLE-MARKER"

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

func failWith(err error) closeOne {
	return func(context.Context, []ingest.TargetTrust) (ingest.ClosureStats, error) {
		return ingest.ClosureStats{}, err
	}
}

// A miss-ladder failure is returned and logged as source, error type and the context's own error: never the text,
// which can quote a value.
func TestCloseAndReport_NeverCarriesDatabaseText(t *testing.T) {
	targets := []ingest.TargetTrust{{Source: "lever", Target: "acme", Trusted: true}}
	for name, cause := range map[string]error{
		"plain":    fmt.Errorf("update jobs: title %q is too long", marker),
		"deadline": fmt.Errorf("update jobs: title %q: %w", marker, context.DeadlineExceeded),
		"pg":       &pgconn.PgError{Message: "bad value " + marker},
	} {
		t.Run(name, func(t *testing.T) {
			logs := captureLogs(t)
			err := closeAndReport(context.Background(), io.Discard, targets, failWith(cause))
			if err == nil {
				t.Fatal("the failure was swallowed")
			}
			for where, text := range map[string]string{"error": err.Error(), "log": logs.String()} {
				if strings.Contains(text, marker) {
					t.Errorf("the %s holds the database text", where)
				}
				if !strings.Contains(text, "lever") || !strings.Contains(text, "error type") {
					t.Errorf("the %s lost the source or the error type: %q", where, text)
				}
			}
			if errors.Is(cause, context.DeadlineExceeded) && !strings.Contains(err.Error(), "deadline exceeded") {
				t.Error("the context's own error was lost")
			}
		})
	}
}

func TestCloseAndReport_TotalsAndStopsAtTheFirstFailure(t *testing.T) {
	targets := []ingest.TargetTrust{{Source: "a"}, {Source: "b"}, {Source: "c"}}
	var out bytes.Buffer
	var failure error // nil until a case sets it
	calls := 0
	count := func(context.Context, []ingest.TargetTrust) (ingest.ClosureStats, error) {
		calls++
		return ingest.ClosureStats{Hidden: 2, Closed: 1}, failure
	}
	if err := closeAndReport(context.Background(), &out, targets, count); err != nil {
		t.Fatal(err)
	}
	if calls != 3 || !strings.Contains(out.String(), "6 hidden, 3 closed") {
		t.Errorf("calls %d, output %q", calls, out.String())
	}

	seen := 0
	second := func(ctx context.Context, ts []ingest.TargetTrust) (ingest.ClosureStats, error) {
		if seen++; seen == 2 {
			return ingest.ClosureStats{}, errors.New("boom")
		}
		return count(ctx, ts)
	}
	if err := closeAndReport(context.Background(), io.Discard, targets, second); err == nil || seen != 2 {
		t.Errorf("err %v after %d calls, want a failure at the second", err, seen)
	}
}

// A failed step is reported with fixed words, the error type and the context's own error: whatever the error is,
// its text is never passed on.
func TestStepFailed(t *testing.T) {
	for name, cause := range map[string]error{
		"database": fmt.Errorf("upsert lever/acme: %w", &pgconn.PgError{Message: "value " + marker}),
		"plain":    fmt.Errorf("entry %q: duplicate source+board pair", marker),
		"deadline": fmt.Errorf("entry %q: %w", marker, context.DeadlineExceeded),
	} {
		t.Run(name, func(t *testing.T) {
			got := stepFailed("loading the companies", cause).Error()
			if strings.Contains(got, marker) {
				t.Errorf("the error holds the quoted text: %q", got)
			}
			if !strings.Contains(got, "loading the companies") || !strings.Contains(got, "error type") {
				t.Errorf("the step or the error type is missing: %q", got)
			}
			if errors.Is(cause, context.DeadlineExceeded) && !strings.Contains(got, "deadline exceeded") {
				t.Errorf("the context's own error was lost: %q", got)
			}
		})
	}
}
