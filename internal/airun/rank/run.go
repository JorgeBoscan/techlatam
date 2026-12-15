package rank

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// attempts is how many times a ranking asks the model: the first call and one retry after an invalid answer.
const attempts = 2

// outcome is what the model work gave: the ranking to store and what its call cost (to be written to the ledger
// once the
// ranking is saved), or the error code of a failed ranking (every failed call is already in the ledger).
type outcome struct {
	output json.RawMessage
	usage  airun.Usage
	model  string
	code   string
}

// RunRanking is the ranking job: the airank Lambda calls it with the id StartAIRun stored, and a local start
// calls it in
// a goroutine. It reads the profile and the input jobs from the database (nothing else travels with the id), asks the
// model, checks the answer, and sets the ranking `done` or `failed`. A ranking that is not running (finished, failed by
// the poll, or deleted with its account) is left alone, so a repeated invoke does nothing and costs nothing.
//
// It returns an error only when the outcome could not be written; every other failure is the ranking's own `failed`.
func (s *Service) RunRanking(ctx context.Context, rankingID string) error {
	id, err := uuid.Parse(rankingID)
	if err != nil {
		return fmt.Errorf("rank: the ranking id is not valid: %w", err)
	}

	row, err := s.Queries.GetAIRankingByID(ctx, pgUUID(id))
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.Status != "running") {
		return nil
	}

	if err != nil {
		return fmt.Errorf("rank: reading the ranking: %w", err)
	}

	start := time.Now()

	out := s.rank(ctx, row)
	if out.code != "" {
		s.Log.WarnContext(ctx, "ai rank: ranking failed", "error_code", out.code,
			"duration_ms", time.Since(start).Milliseconds())

		return s.fail(ctx, row, out.code)
	}

	// A successful call counts toward the allowance only if the ranking is still running when it is saved: one the poll
	// already failed (stuck) keeps its cost in the ledger but does not use the month's run.
	n, saveErr := s.Queries.FinishAIRanking(ctx, store.FinishAIRankingParams{ID: row.ID, OutputJson: out.output})

	recErr := s.record(ctx, row, out.model, out.usage, saveErr == nil && n == 1)
	if saveErr != nil {
		return fmt.Errorf("rank: saving the ranking: %w", saveErr)
	}

	if recErr != nil {
		// The ranking is saved and its cost is not in the ledger: say so loudly, there is nothing left to undo.
		s.Log.ErrorContext(ctx, "ai run: a finished ranking is missing from the usage ledger", "error", recErr)
	}

	return nil
}

func (s *Service) fail(ctx context.Context, row store.AiRanking, code string) error {
	_, err := s.Queries.FailAIRanking(context.WithoutCancel(ctx), store.FailAIRankingParams{
		ID: row.ID, ErrorCode: pgtype.Text{String: code, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("rank: closing a failed ranking: %w", err)
	}

	return nil
}

// rank is the model work: up to `attempts` calls, each after the guards.
func (s *Service) rank(ctx context.Context, row store.AiRanking) outcome {
	model, ok := s.model(ctx)
	if !ok {
		return outcome{code: codeUnavailable}
	}

	prompt, input, code := s.prompt(ctx, row)
	if code != "" {
		return outcome{code: code}
	}

	ids := make([]uuid.UUID, 0, len(input))
	for _, it := range input {
		ids = append(ids, it.ID)
	}

	for n := range attempts {
		if code = s.precall(ctx, row, model.ConsentTextVersion); code != "" {
			return outcome{code: code}
		}

		out, retry := s.attempt(ctx, row, n+1, model.ID, prompt, ids)
		if !retry {
			return out
		}
	}

	return outcome{code: codeInvalidOutput}
}

// precall is the guards before every model call, the retry included: the pause, the budget and the user's consent still
// hold. (The monthly allowance was checked at the start, and a second ranking cannot start while this one runs.)
func (s *Service) precall(ctx context.Context, row store.AiRanking, consentVersion string) string {
	if _, err := s.checkGlobal(ctx); err != nil {
		return codeOf(err)
	}

	ok, err := s.consented(ctx, row.UserID, consentVersion)
	if err != nil {
		return codeInternal
	}

	if !ok {
		return ReasonNoConsent
	}

	return ""
}

func codeOf(err error) string {
	var r *airun.Refusal
	if errors.As(err, &r) {
		return r.Reason
	}

	return codeUnavailable
}

// attempt makes one model call. A call that fails is written to the ledger here; one that succeeds is returned with its
// usage, for the caller to write after saving. retry is true only for an answer that is not a valid ranking, which the
// caller may ask for once more.
func (s *Service) attempt(
	ctx context.Context, row store.AiRanking, n int, model, prompt string, ids []uuid.UUID,
) (out outcome, retry bool) {
	start := time.Now()
	res, err := s.LLM.Complete(ctx, airun.CompletionRequest{
		Model:           model,
		Hosts:           s.hostSlugs(ctx),
		System:          SystemPromptFor(s.localeOf(ctx, row)),
		User:            prompt,
		Schema:          ProviderSchema(),
		Timeout:         s.RankTimeout,
		ReasoningEffort: s.rankEffort(ctx),
	})

	var (
		valid json.RawMessage
		check outputCheck
	)

	if err == nil {
		if valid, check = checkOutput(s.Validator, res.JSON, ids); check.reason != "" {
			err = errInvalidOutput
		}
	}

	s.logAttempt(ctx, n, len(ids), check, err, time.Since(start))

	if err == nil {
		return outcome{output: valid, usage: res.Usage, model: model}, false
	}

	if ledgerErr := s.record(ctx, row, model, res.Usage, false); ledgerErr != nil {
		s.Log.ErrorContext(ctx, "ai run: a model call could not be written to the ledger", "error", ledgerErr)

		return outcome{code: codeInternal}, false
	}

	switch {
	case errors.Is(err, errInvalidOutput):
		return outcome{}, true
	case attemptClass(err) == codeTimeout: // the adapter's ErrTimeout or a context deadline
		return outcome{code: codeTimeout}, false
	}

	return outcome{code: codeUnavailable}, false
}

// logAttempt writes one line per model call: its number, outcome class, duration and counts. Never a value from the
// profile, the jobs or the answer, and no id.
func (s *Service) logAttempt(ctx context.Context, n, sent int, c outputCheck, err error, d time.Duration) {
	args := []any{
		"attempt", n, "duration_ms", d.Milliseconds(), "jobs_sent", sent, "items_returned", c.returned,
		"dropped_duplicate", c.duplicates, "dropped_unknown", c.unknown, "appended_missing", c.appended,
	}

	if err == nil {
		s.Log.InfoContext(ctx, "ai rank: model attempt", append(args, "outcome", "ok")...)

		return
	}

	s.Log.WarnContext(ctx, "ai rank: model attempt", append(args, "outcome", attemptClass(err), "reason", c.reason)...)
}

// attemptClass is why a call gave no ranking, never what it said: invalid_output, the provider adapter's own class
// (timeout, call_failed, provider_status_<status>_<code>), timeout, or unknown.
func attemptClass(err error) string {
	var classed interface{ FailureClass() string }

	switch {
	case errors.Is(err, errInvalidOutput):
		return codeInvalidOutput
	case errors.As(err, &classed):
		return classed.FailureClass()
	case errors.Is(err, context.DeadlineExceeded):
		return codeTimeout
	}

	return "unknown"
}

// record writes one ledger row for a call of this ranking, with a context that outlives a cancelled request.
func (s *Service) record(ctx context.Context, row store.AiRanking, model string, u airun.Usage, ok bool) error {
	id := toUUID(row.ID)

	return Ledger{s}.Record(context.WithoutCancel(ctx), airun.UsageEntry{
		UserID: toUUID(row.UserID), Purpose: airun.PurposeAIRank, Model: model, Usage: s.priced(u),
		RankingID: &id, Succeeded: ok,
	})
}

// priced fills in a call's cost from the model's declared price when the provider reported tokens but no cost, so the
// global budget never undercounts.
func (s *Service) priced(u airun.Usage) airun.Usage {
	if u.CostUSD > 0 || (u.InputTokens == 0 && u.OutputTokens == 0) {
		return u
	}

	m := s.ModelEntry()
	u.CostUSD = (float64(u.InputTokens)*m.InputUSDPerMTok + float64(u.OutputTokens)*m.OutputUSDPerMTok) / 1e6

	return u
}

// rankEffort is settings ai.rank_reasoning_effort; empty (also when settings cannot be read) sends no parameter.
func (s *Service) rankEffort(ctx context.Context) string {
	g, err := s.Settings.ActiveGlobal(ctx)
	if err != nil {
		return ""
	}

	return g.AI.RankReasoningEffort
}

func (s *Service) hostSlugs(ctx context.Context) []string {
	m, _ := s.model(ctx)
	slugs := make([]string, 0, len(m.Hosts))

	for _, h := range m.Hosts {
		slugs = append(slugs, h.Slug)
	}

	return slugs
}

// prompt reads the profile and the input jobs and builds the user message. A job that is no longer in the user's list
// (closed) is left out; with none left, or no profile, the ranking fails as unavailable.
func (s *Service) prompt(ctx context.Context, row store.AiRanking) (string, []jobs.Item, string) {
	userID := toUUID(row.UserID)

	prof, err := s.Profiles.Get(ctx, userID)
	if err != nil {
		if !errors.Is(err, profile.ErrNotFound) {
			s.Log.ErrorContext(ctx, "ai run: the profile could not be read", "error", err)
		}

		return "", nil, codeUnavailable
	}

	page, err := s.Matches.List(ctx, userID, jobs.Query{Limit: jobs.MaxLimit, Sort: jobs.SortMatch})
	if err != nil {
		s.Log.ErrorContext(ctx, "ai run: the matches could not be read", "error", err)

		return "", nil, codeUnavailable
	}

	byID := make(map[uuid.UUID]jobs.Item, len(page.Items))
	for _, it := range page.Items {
		byID[it.ID] = it
	}

	var input []jobs.Item

	for _, id := range row.InputJobIds {
		if it, ok := byID[toUUID(id)]; ok {
			input = append(input, it)
		}
	}

	if len(input) == 0 {
		return "", nil, codeUnavailable
	}

	prompt, err := BuildPrompt(prof.Profile, input, s.localeOf(ctx, row))
	if err != nil {
		return "", nil, codeInternal
	}

	return prompt, input, ""
}

// localeOf is the person's interface language (en, es or pt), for the language of the reasons; en when unknown.
func (s *Service) localeOf(ctx context.Context, row store.AiRanking) string {
	u, err := s.Queries.GetUserByID(ctx, row.UserID)
	if err != nil {
		return "en"
	}

	switch u.Locale {
	case "es", "pt":
		return u.Locale
	}

	return "en"
}
