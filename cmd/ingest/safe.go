package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/JorgeBoscan/techlatam/internal/ingest"
)

// closeOne closes the postings a run's targets no longer return; ingest.CloseMissed has this shape.
type closeOne func(context.Context, []ingest.TargetTrust) (ingest.ClosureStats, error)

// safeText is the only form in which this command says why something failed: the type of the innermost error and
// the context's own error. A database error's text can quote the value that broke it, and that value can be job
// text. (internal/ingest has the same rule, but does not export it.)
func safeText(err error) string {
	inner := err
	for next := errors.Unwrap(inner); next != nil; next = errors.Unwrap(inner) {
		inner = next
	}
	text := fmt.Sprintf("error type %T", inner)
	for _, ctxErr := range []error{context.DeadlineExceeded, context.Canceled} {
		if errors.Is(err, ctxErr) {
			text += "; " + ctxErr.Error()
		}
	}
	return text
}

// stepFailed is how this command reports that a step failed: fixed words naming the step, then safeText. Whatever
// the error says, its text is never passed on: a company file's or a database's message can quote a name or a value.
func stepFailed(step string, err error) error {
	return fmt.Errorf("ingest: %s failed (%s)", step, safeText(err))
}

// closeAndReport runs the miss ladder, one target at a time so that a failure can name its source, and says what
// it did. The error it returns and logs holds the source and safe text, never the database's own.
func closeAndReport(
	ctx context.Context, w io.Writer, targets []ingest.TargetTrust, closeTarget closeOne,
) error {
	var total ingest.ClosureStats
	for _, t := range targets {
		stats, err := closeTarget(ctx, []ingest.TargetTrust{t})
		total.Hidden += stats.Hidden
		total.Closed += stats.Closed
		if err != nil {
			safe := fmt.Errorf("ingest: close missed: source %q (%s)", t.Source, safeText(err))
			slog.Error("ingest: close missed failed", "source", t.Source, "error", safe)
			return safe
		}
	}
	_, _ = fmt.Fprintf(w, "miss ladder: %d hidden, %d closed\n", total.Hidden, total.Closed)
	return nil
}
