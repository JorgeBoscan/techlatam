package rank

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The vote as the API says it and as ai_rankings.vote stores it: the API's `regular` is stored as `algo`.
const (
	voteRegularAPI    = "regular"
	voteRegularStored = "algo"
)

// GetAIRunResult is GET /v1/ai-run/{id}: the caller's own ranking, its status and its two lists. A ranking still
// running
// after StuckAfter is failed here (the poll is the timeout).
func (s *Service) GetAIRunResult(
	ctx context.Context, r httpapi.GetAIRunResultRequestObject,
) (httpapi.GetAIRunResultResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return httpapi.GetAIRunResult401JSONResponse{UnauthorizedJSONResponse: unauthorizedBody()}, nil
	}

	row, err := s.Queries.GetAIRankingForUser(
		ctx,
		store.GetAIRankingForUserParams{ID: pgUUID(r.Id), UserID: pgUUID(user.ID)},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpapi.GetAIRunResult404JSONResponse(errorBody("not_found")), nil
	}

	if err == nil {
		row, err = s.failIfStuck(ctx, row)
	}

	res := httpapi.AIRunResult{
		Status: httpapi.AIRunResultStatus(
			row.Status,
		),
		Regular: []httpapi.AIRunRegularItem{},
		Ai:      []httpapi.AIRunAIItem{},
	}

	if err == nil && row.Status == "done" {
		err = s.fillLists(ctx, user.ID, row, &res)
	}

	if err != nil {
		s.Log.ErrorContext(ctx, "ai run: the result could not be read", "error", err)

		return httpapi.GetAIRunResult503JSONResponse{
			AuthUnavailableOrPausedJSONResponse: serviceError(ReasonUnavailable),
		}, nil
	}

	if row.Vote.Valid {
		res.Vote = voteOut(row.Vote.String)
	}

	return httpapi.GetAIRunResult200JSONResponse(res), nil
}

func voteOut(stored string) *httpapi.AIRunResultVote {
	v := httpapi.AIRunResultVote(stored)
	if stored == voteRegularStored {
		v = httpapi.AIRunResultVoteRegular
	}

	return &v
}

// fillLists fills the regular list (the ranking's input, in its order, with the user's current score) and the AI list
// (the model's order, with its reasons). A job that is gone since (closed) is left out of both. Every job carries its
// source (ARCHITECTURE §11).
func (s *Service) fillLists(
	ctx context.Context,
	userID uuid.UUID,
	row store.AiRanking,
	res *httpapi.AIRunResult,
) error {
	page, err := s.Matches.List(ctx, userID, jobs.Query{Limit: jobs.MaxLimit, Sort: jobs.SortMatch})
	if err != nil && !errors.Is(err, jobs.ErrProfileRequired) {
		return fmt.Errorf("rank: listing the matches: %w", err)
	}

	byID := make(map[uuid.UUID]jobs.Item, len(page.Items))
	for _, it := range page.Items {
		byID[it.ID] = it
	}

	if err = fillRegular(res, row.InputJobIds, byID); err != nil {
		return err
	}

	return fillAI(res, row.OutputJson, byID)
}

func fillRegular(res *httpapi.AIRunResult, inputIDs []pgtype.UUID, byID map[uuid.UUID]jobs.Item) error {
	for _, id := range inputIDs {
		if it, ok := byID[toUUID(id)]; ok {
			item, err := regularItem(it)
			if err != nil {
				return err
			}

			res.Regular = append(res.Regular, item)
		}
	}

	return nil
}

func fillAI(res *httpapi.AIRunResult, output []byte, byID map[uuid.UUID]jobs.Item) error {
	var out rankedOutput
	if err := json.Unmarshal(output, &out); err != nil {
		return fmt.Errorf("rank: the stored ranking is not readable: %w", err)
	}

	for _, ri := range out.Items {
		id, parseErr := uuid.Parse(ri.JobID)
		if it, ok := byID[id]; ok && parseErr == nil {
			item, err := aiItem(it, ri)
			if err != nil {
				return err
			}

			res.Ai = append(res.Ai, item)
		}
	}

	return nil
}

func regularItem(it jobs.Item) (httpapi.AIRunRegularItem, error) {
	var src httpapi.Source
	if err := json.Unmarshal(it.Source, &src); err != nil {
		return httpapi.AIRunRegularItem{}, fmt.Errorf("rank: a job has no readable source: %w", err)
	}

	return httpapi.AIRunRegularItem{
		JobId:   it.ID,
		Title:   it.Title,
		Company: it.Company,
		Score:   float64(it.Analysis.Score),
		Source:  src,
	}, nil
}

func aiItem(it jobs.Item, ri rankedItem) (httpapi.AIRunAIItem, error) {
	var src httpapi.Source
	if err := json.Unmarshal(it.Source, &src); err != nil {
		return httpapi.AIRunAIItem{}, fmt.Errorf("rank: a job has no readable source: %w", err)
	}

	out := httpapi.AIRunAIItem{
		JobId: it.ID, Title: it.Title, Company: it.Company, Reason: ri.Reason, Source: src,
	}
	if ri.Concern != "" {
		out.Concern = &ri.Concern
	}

	return out, nil
}

// VoteAIRun is PUT /v1/ai-run/{id}/vote: only the owner, and only while the ranking's month is the current one.
func (s *Service) VoteAIRun(
	ctx context.Context, r httpapi.VoteAIRunRequestObject,
) (httpapi.VoteAIRunResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return httpapi.VoteAIRun401JSONResponse{UnauthorizedJSONResponse: unauthorizedBody()}, nil
	}

	stored, valid := storedVote(r.Body)
	if !valid {
		return httpapi.VoteAIRun400JSONResponse(errorBody("bad_request")), nil
	}

	id := pgUUID(r.Id)

	n, err := s.Queries.VoteAIRanking(ctx, store.VoteAIRankingParams{
		Vote: pgtype.Text{String: stored, Valid: true}, ID: id, UserID: pgUUID(user.ID),
	})
	if err != nil {
		s.Log.ErrorContext(ctx, "ai run: the vote could not be saved", "error", err)

		return httpapi.VoteAIRun503JSONResponse{
			AuthUnavailableOrPausedJSONResponse: serviceError(ReasonUnavailable),
		}, nil
	}

	if n == 1 {
		return httpapi.VoteAIRun204Response{}, nil
	}

	// Nothing changed: either it is not the caller's ranking (404) or its month is over (the vote is closed).
	if _, err = s.Queries.GetAIRankingForUser(
		ctx,
		store.GetAIRankingForUserParams{ID: id, UserID: pgUUID(user.ID)},
	); err != nil {
		return httpapi.VoteAIRun404JSONResponse(errorBody("not_found")), nil
	}

	return httpapi.VoteAIRun403JSONResponse{AIRunRefusedJSONResponse: refused("vote_closed")}, nil
}

func storedVote(body *httpapi.VoteAIRunJSONRequestBody) (string, bool) {
	if body == nil {
		return "", false
	}

	switch string(body.Vote) {
	case voteRegularAPI:
		return voteRegularStored, true
	case "ai", "same":
		return string(body.Vote), true
	}

	return "", false
}
