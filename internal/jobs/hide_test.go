package jobs

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// secondUser is another account with the same profile.
func (e *env) secondUser() uuid.UUID {
	e.t.Helper()

	id := uuid.New()
	e.exec("INSERT INTO users (id, email) VALUES ($1, $2)", id, id.String()+"@example.test")

	if _, err := e.profile.SetProfile(context.Background(), id, []byte(defaultProfile)); err != nil {
		e.t.Fatalf("SetProfile: %v", err)
	}

	return id
}

func (e *env) report(user, job uuid.UUID, problem string) {
	e.t.Helper()
	e.exec(`INSERT INTO job_reports (id, user_id, job_id, problem, status) VALUES ($1, $2, $3, $4, 'open')`,
		uuid.New(), user, job, problem)
}

func (e *env) listFor(user uuid.UUID) []uuid.UUID {
	e.t.Helper()

	p, err := e.svc.List(context.Background(), user, Query{})
	if err != nil {
		e.t.Fatalf("List: %v", err)
	}

	return ids(p)
}

func contains(list []uuid.UUID, id uuid.UUID) bool {
	for _, x := range list {
		if x == id {
			return true
		}
	}

	return false
}

// FR-007 (privacy path): a closed or wrong-location report removes the job from the reporter's list, and only theirs.
func TestList_ReportedClosedOrLocationLeavesOnlyTheReportersList(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	other := e.secondUser()
	closed := e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go"})
	location := e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go and Postgres"})
	salary := e.seed(jobSpec{title: "Senior Backend Engineer", summary: "Go and Kubernetes"})

	e.report(e.user, closed, "closed")
	e.report(e.user, location, "location")
	e.report(e.user, salary, "salary")

	mine, theirs := e.listFor(e.user), e.listFor(other)

	for _, id := range []uuid.UUID{closed, location} {
		if contains(mine, id) {
			t.Errorf("job %s reported by the user is still in their list", id)
		}

		if !contains(theirs, id) {
			t.Errorf("job %s is missing from another user's list: a report hid it for everyone", id)
		}
	}

	if !contains(mine, salary) {
		t.Error("a salary report removed the job; only closed and location hide it")
	}

	if e.userJobRows() != 0 {
		t.Error("a report wrote a user_jobs row; it must not be a discard (discard learning, Applications page)")
	}

	if _, err := e.svc.Get(context.Background(), e.user, closed, "en"); err != nil {
		t.Errorf("Get of a reported job: %v; the job is still readable by id", err)
	}
}

func TestGet_ReturnsTheStoredApplicationQuestions(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	with := e.seed(jobSpec{title: "Senior Backend Engineer"})
	without := e.seed(jobSpec{title: "Senior Backend Engineer"})
	broken := e.seed(jobSpec{title: "Senior Backend Engineer"})

	e.exec(`UPDATE jobs SET application_questions_json = $2 WHERE id = $1`, with,
		`[{"label":"Why this role?","required":true},{"label":"Years of Go?","required":false}]`)
	e.exec(`UPDATE jobs SET application_questions_json = '{"not":"a list"}' WHERE id = $1`, broken)

	got, err := e.svc.Get(context.Background(), e.user, with, "en")
	if err != nil || len(got.Questions) != 2 ||
		got.Questions[0] != (Question{Label: "Why this role?", Required: true}) {
		t.Fatalf("questions = %+v, %v", got.Questions, err)
	}

	for name, id := range map[string]uuid.UUID{"NULL": without, "invalid": broken} {
		got, err = e.svc.Get(context.Background(), e.user, id, "en")
		if err != nil || got.Questions == nil || len(got.Questions) != 0 {
			t.Errorf("%s questions = %#v, %v; want an empty list", name, got.Questions, err)
		}
	}
}
