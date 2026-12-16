package sourcesadmin_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/sourcesadmin"
)

func (r *rig) seedFailures(t *testing.T, source, failures string, more int) {
	t.Helper()
	r.exec(
		t,
		`INSERT INTO source_runs
		(source, started_at, finished_at, outcome, error, target_failures, target_failures_more)
		VALUES ($1, $2, $2, 'partial', 'some failed', $3::jsonb, $4)`,
		source,
		stateNow,
		failures,
		more,
	)
}

// FR-004/FR-005: the view returns the stored list and the count of the rest, and writes one audit row naming the
// source.
func TestFailures_ReturnsTheStoredListAndAuditsOnce(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.seedFailures(t, "lever", `[
		{"target":"acme-gone","kind":"http_status","status":404,"at":"2026-12-16T12:00:00Z"},
		{"target":"acme-slow","kind":"timeout","at":"2026-12-16T12:00:01Z"}]`, 7)

	got, err := r.svc.Failures(context.Background(), r.admin, "lever")
	if err != nil {
		t.Fatal(err)
	}

	if !got.Recorded || got.More != 7 || len(got.Failures) != 2 || got.RunStartedAt == nil ||
		!got.RunStartedAt.Equal(stateNow) {
		t.Fatalf("failures = %+v, want recorded, 7 more, 2 entries, the run's start", got)
	}

	if f := got.Failures[0]; f.Target != "acme-gone" || f.Kind != "http_status" || f.Status != 404 {
		t.Errorf("first = %+v, want acme-gone http_status 404", f)
	}

	var targetType, targetID string
	if err = r.pool.QueryRow(context.Background(),
		`SELECT target_type, target_id FROM admin_audit WHERE action = 'sources.failures_view'`).
		Scan(&targetType, &targetID); err != nil || targetType != "source" || targetID != "lever" {
		t.Errorf("audit row = %q %q (%v), want one for source lever", targetType, targetID, err)
	}

	if n := r.audits(t, "sources.failures_view"); n != 1 {
		t.Errorf("sources.failures_view audit rows = %d, want 1", n)
	}
}

// FR-004: a run recorded before the list existed (null) and a source that never ran both say nothing was recorded; an
// empty list from a run that recorded is recorded, with no entries.
func TestFailures_NullAndNoRunAreNotRecordedAndEmptyIsRecorded(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.exec(t, `INSERT INTO source_runs (source, started_at, finished_at, outcome, error)
		VALUES ('lever', now(), now(), 'failed', 'old run')`)
	r.seedFailures(t, "greenhouse", `[]`, 0)

	for source, want := range map[string]bool{"lever": false, "greenhouse": true, "ashby": false} {
		got, err := r.svc.Failures(context.Background(), r.admin, source)
		if err != nil || got.Recorded != want || got.Failures == nil || len(got.Failures) != 0 {
			t.Errorf("%s: %+v, %v, want recorded=%v and an empty non-nil list", source, got, err, want)
		}
	}
}

// What the read side returns stays inside the contract even if a row held something else.
func TestFailures_AnUnknownKindAndALongTargetAreMadeSafe(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	long := make([]byte, 200)
	for i := range long {
		long[i] = 'a'
	}

	r.seedFailures(t, "lever", `[{"target":"`+string(long)+`","kind":"<script>","at":"2026-12-16T12:00:00Z"}]`, 0)

	got, err := r.svc.Failures(context.Background(), r.admin, "lever")
	if err != nil {
		t.Fatal(err)
	}

	if f := got.Failures[0]; f.Kind != "other" || len(f.Target) != 64 {
		t.Errorf("entry = %+v, want kind other and a 64-character target", f)
	}
}

func TestFailures_AnUnknownSourceIsRefusedAndNotAudited(t *testing.T) {
	r := newRig(t, loadSample(t, nil))

	for _, key := range []string{"nope", "https://x.test", ""} {
		if _, err := r.svc.Failures(
			context.Background(),
			r.admin,
			key,
		); !errors.Is(
			err,
			sourcesadmin.ErrUnknownSource,
		) {
			t.Errorf("Failures(%q) = %v, want ErrUnknownSource", key, err)
		}
	}

	if n := r.audits(t, "sources.failures_view"); n != 0 {
		t.Errorf("audit rows = %d, want none: nothing was viewed", n)
	}
}

// FR-005 (ARCHITECTURE §16): an unaudited view is not allowed; when the audit cannot be written nothing is returned.
func TestFailures_AFailedAuditRefusesTheView(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.seedFailures(t, "lever", `[{"target":"acme","kind":"timeout","at":"2026-12-16T12:00:00Z"}]`, 0)

	got, err := r.svc.Failures(context.Background(), uuid.New(), "lever")
	if err == nil || len(got.Failures) != 0 {
		t.Fatalf("a view by an admin the audit cannot record was served: %+v, %v", got, err)
	}
}

// A Partial run with no failed target says why: the counts stored with it come back with the empty list.
func TestFailures_ReturnsTheCountsThatExplainAnEmptyList(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.exec(
		t,
		`INSERT INTO source_runs
		(source, started_at, finished_at, outcome, error, target_failures,
		 tasks_not_started, jobs_unsaved, jobs_crashed)
		VALUES ('lever', $1, $1, 'partial', 'unsaved jobs: 4', '[]'::jsonb, 3, 4, 2)`,
		stateNow,
	)

	got, err := r.svc.Failures(context.Background(), r.admin, "lever")
	if err != nil {
		t.Fatal(err)
	}

	if !got.Recorded || len(got.Failures) != 0 || got.NotStarted != 3 || got.Unsaved != 4 || got.Crashed != 2 {
		t.Fatalf("failures = %+v, want recorded, no entries, 3 not started, 4 unsaved, 2 crashed", got)
	}
}
