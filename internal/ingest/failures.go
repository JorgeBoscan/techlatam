package ingest

import (
	"encoding/json"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Failed targets of a source's run (v1-25): what the admin Sources tab lists behind a Partial or Failed status.
// An entry holds fixed words and numbers only (never an error's text, a URL or a response body), so nothing a source
// said can reach the database through it.

// maxTargetFailures is how many failed targets one run keeps; the rest are only counted. It is the contract's maxItems
// of AdminSourceFailures.failures and the database CHECK source_runs_target_failures_list.
const maxTargetFailures = 50

// maxTargetChars is the longest target id kept: the contract's maxLength of AdminSourceFailure.target.
const maxTargetChars = 64

// targetFailure is one failed board or company of a run. Its JSON is the stored and the served shape.
type targetFailure struct {
	Target string    `json:"target"`
	Kind   string    `json:"kind"`
	Status int       `json:"status,omitempty"`
	At     time.Time `json:"at"`
}

// failureTarget names the failed target for an admin: a curated company's board id, or the source key for a job board
// (a board has one target, the whole board). Cleaned like any third-party string and cut to maxTargetChars.
func failureTarget(task Task) string {
	name := task.Source
	if task.isCuratedCompany() {
		name = task.Company.Board
	}

	if name = cutChars(cleanLine(name), maxTargetChars); name != "" {
		return name
	}

	return cutChars(cleanLine(task.Source), maxTargetChars)
}

// addTargetFailure keeps task's failure in t, or counts it when maxTargetFailures are already kept.
func (t *sourceTally) addTargetFailure(task Task, err error, at time.Time) {
	if len(t.targetFailures) >= maxTargetFailures {
		t.failuresMore++
		return
	}

	kind, status := errKindStatus(err)
	t.targetFailures = append(t.targetFailures, targetFailure{
		Target: failureTarget(task), Kind: kind, Status: status, At: at.UTC(),
	})
}

// storeFailuresIn sets the failure columns of a source's finished-run record: the list, and the three counts that say
// why a run with an empty list is still not ok.
func (t sourceTally) storeFailuresIn(arg *store.FinishSourceRunParams) {
	arg.TargetFailures = t.failuresJSON()
	arg.TargetFailuresMore = int32(t.failuresMore) //nolint:gosec // bounded by one run's tasks
	arg.TasksNotStarted = int32(t.undispatched)    //nolint:gosec // bounded by one run's tasks
	arg.JobsUnsaved = int32(t.unsaved)             //nolint:gosec // bounded by one run's postings
	arg.JobsCrashed = int32(t.crashed)             //nolint:gosec // bounded by one run's postings
}

// failuresJSON is the stored list of t's failed targets: "[]" when none failed, never null.
func (t sourceTally) failuresJSON() []byte {
	list := t.targetFailures
	if list == nil {
		list = []targetFailure{}
	}

	raw, err := json.Marshal(list)
	if err != nil { // plain strings, an int and a time: cannot fail; an empty list is the safe answer anyway
		return []byte("[]")
	}

	return raw
}
