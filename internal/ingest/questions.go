package ingest

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// freshJob is a job this run has just inserted: the only kind that gets its questions fetched.
type freshJob struct {
	externalID string
	id         pgtype.UUID
}

// noteFresh remembers res's job when it was newly inserted (FR-004, NFR-004): an updated, reopened or unchanged
// job never costs a request. A job a setting hides is fetched too: questions are fetched only on first sight, so
// skipping it would leave it without questions for good once a setting change shows it.
func (s *storedJobs) noteFresh(raw source.RawJob, res Result) {
	if res.Outcome == OutcomeStored && res.JobID.Valid {
		s.fresh = append(s.fresh, freshJob{externalID: raw.ExternalID, id: res.JobID})
	}
}

// storeQuestions fetches and stores the application questions of the fresh jobs, one GET each. It runs only
// after the task's jobs and outcomes are recorded, on whatever time the task has left, and stops once less than
// one request timeout remains: a slow or hanging endpoint, or a large new board, can only cost questions, never
// a job, a count or the task's outcome. A failure is logged (source, id and error kind, never the reply) and
// the next job goes on.
func storeQuestions(
	ctx context.Context,
	q *store.Queries,
	qf source.QuestionFetcher,
	task Task,
	fresh []freshJob,
	minLeft time.Duration,
) {
	if qf == nil {
		return
	}
	for _, j := range fresh {
		if deadline, ok := ctx.Deadline(); ctx.Err() != nil || ok && time.Until(deadline) < minLeft {
			slog.Warn("ingest: application questions skipped, task time is up", "source", task.Source)
			return
		}
		if err := fetchAndStore(ctx, q, qf, task, j); err != nil {
			slog.Warn("ingest: application questions not stored",
				"source", task.Source, "external_id", cutChars(cleanLine(j.externalID), 40), "reason", errKind(err))
		}
	}
}

func fetchAndStore(ctx context.Context, q *store.Queries, qf source.QuestionFetcher, task Task, j freshJob) error {
	questions, err := qf.Questions(ctx, task.Target, j.externalID)
	if err != nil {
		return err
	}
	body, err := json.Marshal(questions)
	if err != nil {
		return err
	}
	return q.SetJobApplicationQuestions(ctx, store.SetJobApplicationQuestionsParams{Questions: body, ID: j.id})
}
