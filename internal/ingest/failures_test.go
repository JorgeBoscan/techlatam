package ingest

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The admin failure list (v1-25) keeps fixed words, a status and a cleaned target: nothing a source said.

func TestErrKindStatus_SplitsTheStatusFromTheKind(t *testing.T) {
	cases := []struct {
		err    error
		kind   string
		status int
	}{
		{&source.StatusError{Code: 404}, "http_status", 404},
		{fmt.Errorf("wrapped: %w", &source.StatusError{Code: 503}), "http_status", 503},
		{source.ErrChallenge, "bot_challenge", 0},
		{errors.New("anything"), "other", 0},
	}
	for _, c := range cases {
		if kind, status := errKindStatus(c.err); kind != c.kind || status != c.status {
			t.Errorf("errKindStatus(%v) = %q, %d, want %q, %d", c.err, kind, status, c.kind, c.status)
		}
	}
	// errKind keeps its log form: the status joined back to the kind.
	if got := errKind(&source.StatusError{Code: 404}); got != "http_status 404" {
		t.Errorf("errKind(404) = %q, want %q", got, "http_status 404")
	}
}

func TestFailureTarget_IsCleanedAndCut(t *testing.T) {
	company := func(board string) Task {
		return Task{Source: "greenhouse", Company: Company{ID: pgtype.UUID{Valid: true}, Board: board}}
	}
	cases := []struct {
		name string
		task Task
		want string
	}{
		{"a curated company is its board id", company("acme-gone"), "acme-gone"},
		{"control characters are removed", company("ac\x1b[31mme\u202e-x\x00"), "ac[31mme-x"},
		{"a long id is cut to 64 characters", company(strings.Repeat("a", 200)), strings.Repeat("a", 64)},
		{"a board has the source key as target", Task{Source: "getonbrd", Target: "1"}, "getonbrd"},
		{"an empty id falls back to the source key", company("\x00 "), "greenhouse"},
	}
	for _, c := range cases {
		if got := failureTarget(c.task); got != c.want {
			t.Errorf("%s: failureTarget = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAddTargetFailure_KeepsFiftyAndCountsTheRest(t *testing.T) {
	var tally sourceTally
	at := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	boom := fmt.Errorf("secret employer name Acme Corp: %w", &source.StatusError{Code: 500})

	for i := range 60 {
		tally.addTargetFailure(Task{Source: "greenhouse", Company: Company{
			ID: pgtype.UUID{Valid: true}, Board: fmt.Sprintf("acme-%02d", i),
		}}, boom, at)
	}

	if len(tally.targetFailures) != maxTargetFailures || tally.failuresMore != 10 {
		t.Fatalf(
			"kept %d (+%d more), want %d and 10 more",
			len(tally.targetFailures),
			tally.failuresMore,
			maxTargetFailures,
		)
	}

	raw := string(tally.failuresJSON())
	if strings.Contains(raw, "Acme Corp") || strings.Contains(raw, "secret") {
		t.Errorf("stored list %q carries the error's text, want fixed words only", raw)
	}

	var back []map[string]any
	if err := json.Unmarshal([]byte(raw), &back); err != nil || len(back) != maxTargetFailures {
		t.Fatalf("failuresJSON() = %v, %v, want a list of %d", back, err, maxTargetFailures)
	}
}

func TestFailuresJSON_NoFailureIsAnEmptyListNotNull(t *testing.T) {
	if got := string(sourceTally{}.failuresJSON()); got != "[]" {
		t.Errorf("failuresJSON() = %q, want []", got)
	}
}

// A Partial run can have no failed target at all: it lost jobs (crashed, unsaved) or never started some tasks. The
// counts are stored beside the list so the admin dialog can say why (v1-25 WP01 follow-up).
func TestStoreFailuresIn_CarriesTheCountsThatExplainAnEmptyList(t *testing.T) {
	var arg store.FinishSourceRunParams

	sourceTally{undispatched: 3, unsaved: 4, crashed: 2}.storeFailuresIn(&arg)

	if arg.TasksNotStarted != 3 || arg.JobsUnsaved != 4 || arg.JobsCrashed != 2 {
		t.Errorf("stored not_started=%d unsaved=%d crashed=%d, want 3, 4, 2",
			arg.TasksNotStarted, arg.JobsUnsaved, arg.JobsCrashed)
	}

	if string(arg.TargetFailures) != "[]" {
		t.Errorf("target_failures = %q, want [] (no target failed)", arg.TargetFailures)
	}
}
