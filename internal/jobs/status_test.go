package jobs

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// userJobRow is one user_jobs row as the tests read it.
type userJobRow struct {
	status, reason *string
	score          *int
	breakdown      *string
	confidence     *string
	why            *string
}

func (e *env) userJob(user, job uuid.UUID) (row userJobRow, found bool) {
	e.t.Helper()

	rows, err := e.pool.Query(context.Background(),
		`SELECT status, discard_reason, score, breakdown_json::text, confidence, why FROM user_jobs
		 WHERE user_id = $1 AND job_id = $2`, user, job)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()

	if !rows.Next() {
		return userJobRow{}, false
	}

	if err := rows.Scan(&row.status, &row.reason, &row.score, &row.breakdown, &row.confidence, &row.why); err != nil {
		e.t.Fatal(err)
	}

	return row, true
}

func (e *env) setStatus(job uuid.UUID, status string, reason *string) error {
	e.t.Helper()

	return e.svc.SetStatus(context.Background(), e.user, job, status, reason)
}

func str(s string) *string { return &s }

func TestSetStatus_StoresEveryApplicationStatus(t *testing.T) {
	e := newEnv(t)
	job := e.seed(jobSpec{title: "Senior Backend Engineer"})

	for _, status := range ApplicationStatuses {
		var reason *string
		if status == StatusDiscarded {
			reason = str("other")
		}

		if err := e.setStatus(job, status, reason); err != nil {
			t.Fatalf("SetStatus(%q): %v", status, err)
		}

		row, found := e.userJob(e.user, job)
		if status == StatusNew { // "new" clears the user's row
			if found {
				t.Fatalf("after %q the user still has a row: %+v", status, row)
			}

			continue
		}

		if !found || row.status == nil || *row.status != status || (row.reason != nil) != (reason != nil) {
			t.Fatalf("after %q: row = %+v, found %v", status, row, found)
		}
	}
}

func TestSetStatus_RefusesAnUnknownStatusAndAnUnknownJob(t *testing.T) {
	e := newEnv(t)
	job := e.seed(jobSpec{})

	for _, status := range []string{"", "SAVED", "closed", "saved ", "Discarded"} {
		if err := e.setStatus(job, status, nil); !errors.Is(err, ErrInvalidStatus) {
			t.Errorf("SetStatus(%q) = %v, want ErrInvalidStatus", status, err)
		}
	}

	if err := e.setStatus(uuid.New(), "saved", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown job: %v, want ErrNotFound", err)
	}

	if n := e.userJobRows(); n != 0 {
		t.Fatalf("a refused call left %d user_jobs rows", n)
	}
}

// C-003 falsifier: update_job_status writes status, discard_reason and updated_at only. A row that already holds
// a score keeps every one of those columns.
func TestSetStatus_NeverWritesAScoreColumn(t *testing.T) {
	e := newEnv(t)
	job := e.seed(jobSpec{})
	e.exec(`INSERT INTO user_jobs (user_id, job_id, score, breakdown_json, confidence, why)
		VALUES ($1, $2, 77, '{"skills":5}', 'high', 'kept')`, e.user, job)

	if err := e.setStatus(job, "applied", str("changed my mind")); err != nil {
		t.Fatal(err)
	}

	row, _ := e.userJob(e.user, job)
	if row.score == nil || *row.score != 77 || row.breakdown == nil || !strings.Contains(*row.breakdown, "skills") ||
		row.confidence == nil || *row.confidence != "high" || row.why == nil || *row.why != "kept" {
		t.Fatalf("a score column changed: %+v", row)
	}

	// And a fresh row gets no score either.
	other := e.seed(jobSpec{})
	if err := e.setStatus(other, "saved", nil); err != nil {
		t.Fatal(err)
	}

	row, _ = e.userJob(e.user, other)
	if row.score != nil || row.breakdown != nil || row.confidence != nil || row.why != nil {
		t.Fatalf("a new row has score data: %+v", row)
	}
}

// A discarded job leaves the lists; the reason is kept only with `discarded`; any other status brings it back.
func TestSetStatus_ReasonDiscardsAndEmptyClears(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)
	job := e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go and Postgres"})

	if err := e.setStatus(job, "discarded", str("salary")); err != nil {
		t.Fatal(err)
	}

	row, _ := e.userJob(e.user, job)
	if row.reason == nil || *row.reason != "salary" {
		t.Fatalf("stored reason = %v, want salary", row.reason)
	}

	if got := ids(e.list(Query{})); len(got) != 0 {
		t.Fatalf("a discarded job is still listed: %v", got)
	}

	for _, reason := range []*string{nil, str(""), str("  \t "), str("kept?")} {
		if err := e.setStatus(job, "saved", reason); err != nil {
			t.Fatal(err)
		}

		if row, _ := e.userJob(e.user, job); row.reason != nil {
			t.Fatalf("reason %v left %q stored", reason, *row.reason)
		}
	}

	if got := ids(e.list(Query{})); len(got) != 1 {
		t.Fatalf("after moving it to saved the job should list again, got %v", got)
	}
}

// v0-33 FR-006: discarding needs one of the eight reasons, for a shared job and for the user's own added job. A
// refused call stores nothing. Any other status still drops the reason.
func TestSetStatus_DiscardNeedsOneOfTheEightReasons(t *testing.T) {
	e := newEnv(t)
	shared := e.seed(jobSpec{})
	added := e.addJob(e.user, addedSpec{title: "Added role"})

	for name, job := range map[string]uuid.UUID{"shared": shared, "added": added} {
		for _, reason := range []*string{nil, str(""), str("too far"), str("Salary"), str(strings.Repeat("a", 800))} {
			if err := e.setStatus(job, "discarded", reason); !errors.Is(err, ErrInvalidReason) {
				t.Errorf("%s: discarded with %v = %v, want ErrInvalidReason", name, reason, err)
			}
		}

		if err := e.setStatus(job, "saved", str("too far")); err != nil {
			t.Errorf("%s: saved with a reason = %v, want ok (the reason is dropped)", name, err)
		}
	}

	if row, found := e.userJob(
		e.user,
		shared,
	); !found || row.status == nil || *row.status != "saved" ||
		row.reason != nil {
		t.Fatalf("a refused discard changed the shared job's row: %+v", row)
	}

	for _, reason := range DiscardReasons {
		if err := e.setStatus(shared, "discarded", str(reason)); err != nil {
			t.Errorf("discarded with %q: %v", reason, err)
		}
	}
}

// FR-021 falsifier: list_new_jobs gives only jobs the user has no status on; a saved job leaves it.
func TestSetStatus_AJobWithAStatusLeavesTheNewList(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)
	keep := e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go"})
	gone := e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go and Postgres"})

	if got := ids(e.list(Query{OnlyNew: true})); len(got) != 2 {
		t.Fatalf("new list = %v, want both jobs", got)
	}

	if err := e.setStatus(gone, "saved", nil); err != nil {
		t.Fatal(err)
	}

	if got := ids(e.list(Query{OnlyNew: true})); len(got) != 1 || got[0] != keep {
		t.Fatalf("new list = %v, want only %v", got, keep)
	}
}

// NFR-006 proof 3: one user's status never shows in, or changes, another user's view.
func TestSetStatus_AnotherUsersViewIsUnchanged(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)
	job := e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go"})

	other := uuid.New()
	e.exec("INSERT INTO users (id, email) VALUES ($1, 'other@example.test')", other)

	if _, err := e.profile.SetProfile(context.Background(), other, []byte(defaultProfile)); err != nil {
		t.Fatal(err)
	}

	if err := e.setStatus(job, "discarded", str("other")); err != nil {
		t.Fatal(err)
	}

	if _, found := e.userJob(other, job); found {
		t.Fatal("setting a status for one user created a row for another")
	}

	page, err := e.svc.List(context.Background(), other, Query{OnlyNew: true})
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != job || page.Items[0].Status != nil {
		t.Fatalf("the other user's new list = %+v, %v; want the job, with no status", page, err)
	}
}

// v0-33 FR-006, no database: the reason check runs before any query, so a zero Service is enough.
func TestSetStatus_DiscardReasonIsCheckedBeforeAnyQuery(t *testing.T) {
	var svc Service

	for _, reason := range []*string{nil, str(""), str("too far"), str("Salary"), str(strings.Repeat("a", 800))} {
		err := svc.SetStatus(context.Background(), uuid.New(), uuid.New(), "discarded", reason)
		if !errors.Is(err, ErrInvalidReason) {
			t.Errorf("discarded with %v = %v, want ErrInvalidReason", reason, err)
		}
	}
}
