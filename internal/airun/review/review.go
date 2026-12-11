// Package review is the service review part of the monthly AI run (F12): the card below a ranking that asks the person
// to rate TechLatam. A review belongs to one ranking and is kept private; only admins read the aggregates (admin.go).
package review

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// MaxComment is the longest comment, in characters; the column enforces the same limit.
const MaxComment = 500

var _ airun.ReviewPart = (*Service)(nil)

var (
	notFound = errorBody("not_found", "There is no such ranking.")
	locked   = errorBody("locked", "This month's reviews are closed.")
	adminNo  = errorBody("admin_no_review", "Admin accounts do not send reviews.")
)

// ranking is what the card needs of one of the caller's rankings.
type ranking = store.GetServiceReviewForRankingRow

// Service is the review part. Who may review is MayReview, set by cmd/api: nothing under internal/airun reads a role
// itself (limits_gate_test.go), so the one place that reads the admin flag stays in the wiring.
type Service struct {
	Q         *store.Queries
	MayReview func(airun.User) bool
	Now       func() time.Time
	Log       *slog.Logger
}

// New builds the part. now is nil in production (the clock).
func New(q *store.Queries, mayReview func(airun.User) bool, log *slog.Logger) *Service {
	return &Service{Q: q, MayReview: mayReview, Now: time.Now, Log: log}
}

func (s *Service) ownRanking(ctx context.Context, userID, id uuid.UUID) (ranking, bool, error) {
	row, err := s.Q.GetServiceReviewForRanking(ctx, store.GetServiceReviewForRankingParams{
		RankingID: pgtype.UUID{Bytes: id, Valid: true}, UserID: pgtype.UUID{Bytes: userID, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ranking{}, false, nil
	}

	return row, err == nil, err
}

// past reports whether the ranking's UTC month is over, which is when its review locks.
func (s *Service) past(r ranking) bool {
	n := s.Now().UTC()

	return r.Month.Time.Before(time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, time.UTC))
}

func errorBody(code, message string) httpapi.Error {
	var e httpapi.Error

	e.Error.Code = code
	e.Error.Message = message

	return e
}

func unauthorized() httpapi.UnauthorizedJSONResponse {
	return httpapi.UnauthorizedJSONResponse(errorBody("unauthorized", "Sign in to do this."))
}

func (s *Service) stateOf(ctx context.Context, user airun.User, r ranking) (httpapi.ServiceReviewState, error) {
	none := httpapi.ServiceReviewState{State: httpapi.ServiceReviewStateStateNone}
	if r.Status != "done" || !s.MayReview(user) {
		return none, nil
	}

	past := s.past(r)

	if r.Stars.Valid {
		state := httpapi.ServiceReviewStateStateSent
		if past {
			state = httpapi.ServiceReviewStateStateLocked
		}

		return reviewState(state, r.Stars.Int32, r.Comment, r.UpdatedAt.Time), nil
	}

	if past {
		// An unreviewed ranking of an earlier month can no longer be reviewed, so there is nothing to offer.
		return none, nil
	}

	dismissed, err := s.Q.GetReviewPromptDismissal(ctx, store.GetReviewPromptDismissalParams{
		UserID: r.UserID, AiRankingID: r.RankingID,
	})
	if err != nil {
		return none, err
	}

	if dismissed {
		return httpapi.ServiceReviewState{State: httpapi.ServiceReviewStateStateDismissed}, nil
	}

	return httpapi.ServiceReviewState{State: httpapi.ServiceReviewStateStateOffer}, nil
}

func reviewState(
	state httpapi.ServiceReviewStateState, stars int32, comment pgtype.Text, at time.Time,
) httpapi.ServiceReviewState {
	n := int(stars)
	out := httpapi.ServiceReviewState{State: state, Stars: &n, UpdatedAt: &at}

	if comment.Valid {
		out.Comment = &comment.String
	}

	return out
}

// GetAIRunReview is GET /v1/ai-run/{id}/review.
func (s *Service) GetAIRunReview(
	ctx context.Context, req httpapi.GetAIRunReviewRequestObject,
) (httpapi.GetAIRunReviewResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return httpapi.GetAIRunReview401JSONResponse{UnauthorizedJSONResponse: unauthorized()}, nil
	}

	r, found, err := s.ownRanking(ctx, user.ID, req.Id)
	if err != nil {
		return nil, s.fail(ctx, err)
	}

	if !found {
		return httpapi.GetAIRunReview404JSONResponse(notFound), nil
	}

	state, err := s.stateOf(ctx, user, r)
	if err != nil {
		return nil, s.fail(ctx, err)
	}

	return httpapi.GetAIRunReview200JSONResponse(state), nil
}

// PutAIRunReview is PUT /v1/ai-run/{id}/review: it sends the review, or replaces it during the ranking's month.
func (s *Service) PutAIRunReview(
	ctx context.Context, req httpapi.PutAIRunReviewRequestObject,
) (httpapi.PutAIRunReviewResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return httpapi.PutAIRunReview401JSONResponse{UnauthorizedJSONResponse: unauthorized()}, nil
	}

	if !s.MayReview(user) {
		return httpapi.PutAIRunReview403JSONResponse{
			AIRunRefusedJSONResponse: httpapi.AIRunRefusedJSONResponse(adminNo),
		}, nil
	}

	r, found, err := s.ownRanking(ctx, user.ID, req.Id)
	if err != nil {
		return nil, s.fail(ctx, err)
	}

	if !found || r.Status != "done" {
		return httpapi.PutAIRunReview404JSONResponse(notFound), nil
	}

	if s.past(r) {
		return httpapi.PutAIRunReview409JSONResponse(locked), nil
	}

	stars, comment, valid := validate(req.Body)
	if !valid {
		return httpapi.PutAIRunReview400JSONResponse(
			errorBody("bad_request", "Give 1 to 5 stars and a comment of at most 500 characters.")), nil
	}

	saved, err := s.Q.UpsertServiceReview(ctx, store.UpsertServiceReviewParams{
		ID: pgtype.UUID{Bytes: uuid.New(), Valid: true}, UserID: r.UserID, AiRankingID: r.RankingID,
		Stars: stars, Comment: comment,
	})
	if err != nil {
		return nil, s.fail(ctx, err)
	}

	return httpapi.PutAIRunReview200JSONResponse(
		reviewState(httpapi.ServiceReviewStateStateSent, saved.Stars, saved.Comment, saved.UpdatedAt.Time)), nil
}

// validate checks the stars and the comment; an empty comment is stored as NULL. It never echoes the comment.
func validate(body *httpapi.PutAIRunReviewJSONRequestBody) (int32, pgtype.Text, bool) {
	if body == nil || body.Stars < 1 || body.Stars > 5 {
		return 0, pgtype.Text{}, false
	}

	var comment pgtype.Text

	if body.Comment != nil {
		text := strings.TrimSpace(*body.Comment)
		// A NUL byte cannot be stored in text and has no place in a comment.
		if utf8.RuneCountInString(text) > MaxComment || strings.ContainsRune(text, 0) {
			return 0, pgtype.Text{}, false
		}

		comment = pgtype.Text{String: text, Valid: text != ""}
	}

	return int32(body.Stars), comment, true
}

// DismissAIRunReview is POST /v1/ai-run/{id}/review/dismiss: "Not now", remembered per ranking.
func (s *Service) DismissAIRunReview(
	ctx context.Context, req httpapi.DismissAIRunReviewRequestObject,
) (httpapi.DismissAIRunReviewResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return httpapi.DismissAIRunReview401JSONResponse{UnauthorizedJSONResponse: unauthorized()}, nil
	}

	r, found, err := s.ownRanking(ctx, user.ID, req.Id)
	if err != nil {
		return nil, s.fail(ctx, err)
	}

	if !found {
		return httpapi.DismissAIRunReview404JSONResponse(notFound), nil
	}

	err = s.Q.DismissReviewPrompt(ctx, store.DismissReviewPromptParams{UserID: r.UserID, AiRankingID: r.RankingID})
	if err != nil {
		return nil, s.fail(ctx, err)
	}

	return httpapi.DismissAIRunReview204Response{}, nil
}

// fail logs a storage error without the request (a comment is never logged) and gives it to the strict handler.
func (s *Service) fail(ctx context.Context, err error) error {
	s.Log.ErrorContext(ctx, "ai run review: storage failed", "error", err)

	return err
}
