// Package tailor is CV tailoring (F22): GET /v1/tailor, the consent routes and POST /v1/tailor/{job_id}. It rewrites
// the caller's stored cv_content.v1 for one job using only facts already in it: the model's answer names the original
// item each part comes from, and Check drops whatever does not trace back. Only a tailoring record (job, content hash,
// date) is stored; the tailored content, the prompt and the answer are never stored or logged, and an error carries
// only a failure class. Every model call goes through airun.LLM after the guards and is written to the ledger.
package tailor

import (
	"context"
	_ "embed" // the prompt and the schema of the call
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// defaultMinRetry is Service.MinRetry's default: a retry with less time left than this cannot finish.
const defaultMinRetry = 5 * time.Second

var (
	_ httpapi.TailorService = (*Service)(nil)

	errNotConfigured = errors.New("tailor: no tailoring consent text version is configured")
	errInvalidOutput = errors.New("tailor: invalid model output")
	errLedger        = errors.New("tailor: ledger")
)

//go:embed system.txt
var systemPrompt string

// Jobs is the job service (*jobs.Service): the caller's own added job, or else a shared open job.
type Jobs interface {
	UnrankedAdded(ctx context.Context, userID, jobID uuid.UUID) (jobs.Item, error)
	Get(ctx context.Context, userID, jobID uuid.UUID, locale string) (jobs.Item, error)
}

// Allowance counts the person's successful tailorings this month from the spend ledger (*rank.Service).
type Allowance interface {
	Used(ctx context.Context, user airun.User, purpose airun.Purpose) (int, error)
}

// Service implements httpapi.TailorService.
type Service struct {
	Shared    airun.Shared
	Jobs      Jobs
	Used      Allowance
	Queries   *store.Queries
	Pool      *pgxpool.Pool
	Policy    limits.Policy
	Validator *schema.Validator
	// AnswerSchema is the JSON Schema the model's answer must satisfy (AnswerSchema()).
	AnswerSchema json.RawMessage
	Log          *slog.Logger
	Now          func() time.Time
	// Total is the time the whole tailoring, retry included, may take (httpapi.CVTimeouts, from the api function's
	// timeout); a retry starts only if MinRetry is left. A zero Total refuses every tailoring: there is no default in
	// code. Attempt bounds one model call.
	Total, MinRetry, Attempt time.Duration
}

// result is a checked answer, ready to return.
type result struct {
	content     CVContent
	changes     []Change
	uncovered   []string
	contentHash string
}

// TailorCV implements POST /v1/tailor/{job_id}. The guards run first, before anything is read or called.
func (s *Service) TailorCV(
	ctx context.Context, r httpapi.TailorCVRequestObject,
) (httpapi.TailorCVResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return httpapi.TailorCV401JSONResponse{UnauthorizedJSONResponse: unauthorized()}, nil
	}

	tx, bad := s.lock(ctx, user)
	if bad != nil {
		return bad, nil
	}

	defer func() { _ = tx.Rollback(ctx) }() // releases the lock

	if bad = s.admit(ctx, user); bad != nil {
		return bad, nil
	}

	cv, bad := s.loadCV(ctx, user)
	if bad != nil {
		return bad, nil
	}

	job, added, bad := s.loadJob(ctx, user, r.JobId)
	if bad != nil {
		return bad, nil
	}

	res, bad := s.ask(ctx, user, cv, job)
	if bad != nil {
		return bad, nil
	}

	return s.finish(ctx, user, r.JobId, added, cv, res), nil
}

// lock makes one person's tailorings run one at a time, from the allowance check to the ledger write: a limit checked
// before an AI call that another request may be making is not a limit. The lock is only tried: a second tailoring of
// the same person is refused at once with `running`, with no wait (a wait would come out of the time budget, which
// starts later), no model call and nothing spent. The caller ends the returned transaction, which frees the lock. A
// connection is held for the whole tailoring.
func (s *Service) lock(ctx context.Context, user airun.User) (pgx.Tx, httpapi.TailorCVResponseObject) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		s.log().ErrorContext(ctx, "tailor: the lock could not be taken", "class", "lock")

		return nil, tailorRefusal(reasonUnavailable)
	}

	locked, err := s.Queries.WithTx(tx).TryLockTailoring(ctx, user.ID.String())
	if err != nil || !locked {
		_ = tx.Rollback(ctx)

		if err != nil {
			s.log().ErrorContext(ctx, "tailor: the lock could not be taken", "class", "lock")

			return nil, tailorRefusal(reasonUnavailable)
		}

		return nil, httpapi.TailorCV409JSONResponse(errorBody(reasonRunning))
	}

	return tx, nil
}

// admit runs the guards: pause, budget, model and key, tailoring consent, allowance.
func (s *Service) admit(ctx context.Context, user airun.User) httpapi.TailorCVResponseObject {
	err := s.Shared.Guards.Check(ctx, user, airun.PurposeTailoring)
	if err == nil {
		return nil
	}

	var refusal *airun.Refusal
	if errors.As(err, &refusal) {
		return tailorRefusal(refusal.Reason)
	}

	return tailorRefusal(reasonUnavailable) // the guards could not decide: refuse
}

// loadCV reads the caller's stored CV content; none is `no_cv_content`.
func (s *Service) loadCV(ctx context.Context, user airun.User) (CVContent, httpapi.TailorCVResponseObject) {
	row, err := s.Queries.GetCVContent(ctx, pgUUID(user.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return CVContent{}, tailorRefusal(reasonNoCVContent)
	}

	var cv CVContent
	if err == nil {
		err = json.Unmarshal(row.ContentJson, &cv)
	}

	if err != nil {
		s.log().ErrorContext(ctx, "tailor: the stored CV content could not be read", "class", "stored_content")

		return CVContent{}, tailorRefusal(reasonUnavailable)
	}

	return cv, nil
}

// loadJob reads the job the caller may open: one of their own added jobs, or else a shared open job. Any other job,
// another person's added job included, is 404. The second result is true for an added job.
func (s *Service) loadJob(
	ctx context.Context, user airun.User, id uuid.UUID,
) (jobs.Item, bool, httpapi.TailorCVResponseObject) {
	item, err := s.Jobs.UnrankedAdded(ctx, user.ID, id)
	if err == nil {
		return item, true, nil
	}

	if errors.Is(err, jobs.ErrNotFound) {
		item, err = s.Jobs.Get(ctx, user.ID, id, jobs.ProfileLocale)
		if err == nil {
			return item, false, nil
		}
	}

	if errors.Is(err, jobs.ErrNotFound) {
		return jobs.Item{}, false, httpapi.TailorCV404JSONResponse(errorBody(reasonNotFound))
	}

	s.log().ErrorContext(ctx, "tailor: the job could not be read", "class", "job_read")

	return jobs.Item{}, false, tailorRefusal(reasonUnavailable)
}

// ask calls the model, checking its answer, and retries once while enough time is left. Every attempt is recorded in
// the ledger; only a usable answer is recorded as a success, which is what the allowance counts.
func (s *Service) ask(
	ctx context.Context, user airun.User, cv CVContent, job jobs.Item,
) (result, httpapi.TailorCVResponseObject) {
	if s.Total <= 0 {
		s.log().ErrorContext(ctx, "tailor: no time budget is configured")

		return result{}, tailorRefusal(reasonUnavailable)
	}

	prompt, names, err := buildPrompt(cv, job)
	if err != nil {
		return result{}, tailorRefusal(reasonUnavailable)
	}

	minRetry := s.MinRetry
	if minRetry == 0 {
		minRetry = defaultMinRetry
	}

	deadline := s.now().Add(s.Total)
	class, detail := "no_attempt", ""

	for attempt := 0; attempt < 2; attempt++ {
		remaining := deadline.Sub(s.now())
		if (attempt > 0 && remaining < minRetry) || ctx.Err() != nil {
			break
		}

		res, err := s.attempt(ctx, user, cv, prompt, names, min(remaining, s.attemptTimeout()))
		if err == nil {
			return res, nil
		}

		if errors.Is(err, errLedger) {
			return result{}, tailorRefusal(reasonUnavailable)
		}

		class, detail = failureClass(err), schemaDetail(err)
	}

	// Only the class of the last failure and, for a schema failure, the field pointers and rules it broke: nothing of
	// the answer, the prompt or the CV reaches the log.
	s.log().WarnContext(ctx, "tailor: no usable model answer", "class", class, "detail", detail)

	return result{}, tailorRefusal(reasonUnavailable)
}

// attempt is one model call, recorded in the ledger whether or not its answer is usable.
func (s *Service) attempt(
	ctx context.Context, user airun.User, cv CVContent, prompt string, names []string, timeout time.Duration,
) (result, error) {
	model := s.Shared.Model()

	out, err := s.Shared.LLM.Complete(ctx, airun.CompletionRequest{
		Model:   model.ID,
		Hosts:   model.Hosts,
		System:  systemPrompt,
		User:    prompt,
		Schema:  s.AnswerSchema,
		Timeout: timeout,
	})

	var res result
	if err == nil {
		res, err = s.parse(out.JSON, cv, names)
	}

	entry := airun.UsageEntry{
		UserID: user.ID, Purpose: airun.PurposeTailoring, Model: model.ID, Usage: out.Usage, Succeeded: err == nil,
	}
	if recErr := s.Shared.Ledger.Record(ctx, entry); recErr != nil {
		return result{}, errLedger
	}

	return res, err
}

// parse decodes the answer, validates it against its schema, runs the trace-back check and validates what is left
// against cv_content.v1. The error holds no value from the answer.
func (s *Service) parse(raw []byte, cv CVContent, names []string) (result, error) {
	if err := s.validate("tailoring_answer.v1", raw); err != nil {
		return result{}, err
	}

	var a Answer
	if err := json.Unmarshal(raw, &a); err != nil {
		return result{}, errInvalidOutput
	}

	content, changes, err := Check(cv, a)
	if err != nil {
		return result{}, err
	}

	encoded, err := json.Marshal(content)
	if err != nil {
		return result{}, errInvalidOutput
	}

	if err = s.validate("cv_content.v1", encoded); err != nil {
		return result{}, err
	}

	return result{
		content: content, changes: changes, uncovered: filterRequirements(a.UncoveredRequirements, names),
		contentHash: hashOf(encoded),
	}, nil
}

// validate checks raw JSON against a named schema; a failure is errInvalidOutput or the schema's own error (which names
// fields and rules, never values).
func (s *Service) validate(name string, raw []byte) error {
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return errInvalidOutput
	}

	if err := s.Validator.Validate(name, payload); err != nil {
		return fmt.Errorf("%w: %w", errInvalidOutput, err)
	}

	return nil
}

func (s *Service) attemptTimeout() time.Duration {
	if s.Attempt > 0 {
		return s.Attempt
	}

	return s.Total
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}

	return time.Now()
}

func (s *Service) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}

	return slog.Default()
}
