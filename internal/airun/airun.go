// Package airun is the seam of the monthly AI run (F12): the interfaces the CV-reading part and the ranking part share
// (the model call, the usage ledger, the guards) and the Service that joins the two parts into the HTTP routes. It
// holds no logic: each part lives in cmd/api and is built by a hook there, so the two can be written apart.
package airun

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

// The purposes of an AI call: reading a CV and ranking (F12), and tailoring a CV to a job (F22).
const (
	PurposeCVRead Purpose = "cv_read"
	PurposeAIRank Purpose = "ai_rank"
	// PurposeTailoring is CV tailoring (F22): its own consent, text version and monthly allowance.
	PurposeTailoring Purpose = "tailoring"
	// PurposeCVReadOnboarding is a CV read that saves nothing (POST /v1/ai-run/cv?save=false, onboarding): the AI run's
	// guards, except that the eligibility gate and new-account cap apply only once the person's onboarding is complete,
	// the monthly allowance does not count, and a per-user read cap applies. Ledger rows keep purpose PurposeCVRead.
	PurposeCVReadOnboarding Purpose = "cv_read_onboarding"
)

var _ httpapi.AIRunService = Service{}

// Purpose is what an AI call is for; the guards and the ledger count each one on its own.
type Purpose string

// Usage is what one model call cost.
type Usage struct {
	InputTokens  int
	OutputTokens int
	CostUSD      float64
	// ReasoningTokens is the part of OutputTokens the model spent reasoning, as the provider reports it. The live eval
	// reads it; it is never stored.
	ReasoningTokens int
}

// CompletionRequest is one model call. Hosts are the only providers it may be routed to; Schema is the JSON Schema the
// answer must satisfy.
type CompletionRequest struct {
	Model   string
	Hosts   []string
	System  string
	User    string
	Schema  json.RawMessage
	Timeout time.Duration
	// ReasoningEffort is OpenRouter's reasoning.effort ("none", "minimal", "low", …); empty sends none, so the model
	// keeps its own default.
	ReasoningEffort string
}

// CompletionResult is the model's JSON answer and what it cost.
type CompletionResult struct {
	JSON  json.RawMessage
	Usage Usage
}

// LLM is the one way the AI run reaches a model.
type LLM interface {
	Complete(ctx context.Context, req CompletionRequest) (CompletionResult, error)
}

// UsageEntry is one row of the usage ledger (ai_usage).
type UsageEntry struct {
	UserID    uuid.UUID
	Purpose   Purpose
	Model     string
	Usage     Usage
	RankingID *uuid.UUID
	Succeeded bool
}

// Ledger records every model call, whether it succeeded or not.
type Ledger interface {
	Record(ctx context.Context, entry UsageEntry) error
}

// User is who a guard is asked about. Username is the sign-in provider's user name (Cognito `cognito:username`,
// `Google_<id>` for Google users); the ranking derives the subject key from it.
type User struct {
	ID       uuid.UUID
	Username string
	Admin    bool
}

// Refusal is why a call is not allowed: Reason is one of the AI run reasons in api/openapi.yaml (`used`, `paused`,
// `budget`, `no_consent`, `cv_cooldown`, `unreadable_cv`, `unavailable`, `no_matches`, `running`, `not_eligible`,
// `new_account_cap`).
type Refusal struct{ Reason string }

// Guards decides whether a call may start: consent, the per-user limit, the global budget and the pause. It returns a
// *Refusal when the answer is no, and any other error when it could not decide (the caller refuses then too).
type Guards interface {
	Check(ctx context.Context, user User, purpose Purpose) error
}

// ModelEntry is the active model from the settings set.
type ModelEntry struct {
	ID                 string
	Maker              string
	Hosts              []string
	RetentionCopy      string
	InputUSDPerMTok    float64
	OutputUSDPerMTok   float64
	ConsentTextVersion string
	// TailoringConsentTextVersion is the CV tailoring (F22) consent text version; empty means tailoring is unavailable.
	TailoringConsentTextVersion string
	// CVReadReasoningEffort is settings ai.cv_read_reasoning_effort; empty leaves the model's default.
	CVReadReasoningEffort string
}

// Shared is what both parts use; the rank part builds it and the CV part is built with it.
type Shared struct {
	LLM    LLM
	Ledger Ledger
	Guards Guards
	Model  func() ModelEntry
}

// CVPart is POST /v1/ai-run/cv.
type CVPart interface {
	ReadAIRunCV(ctx context.Context, r httpapi.ReadAIRunCVRequestObject) (httpapi.ReadAIRunCVResponseObject, error)
}

// RankPart is every other /v1/ai-run* operation.
type RankPart interface {
	GetAIRunState(
		ctx context.Context,
		r httpapi.GetAIRunStateRequestObject,
	) (httpapi.GetAIRunStateResponseObject, error)
	StartAIRun(ctx context.Context, r httpapi.StartAIRunRequestObject) (httpapi.StartAIRunResponseObject, error)
	GrantAIRunConsent(
		ctx context.Context, r httpapi.GrantAIRunConsentRequestObject,
	) (httpapi.GrantAIRunConsentResponseObject, error)
	WithdrawAIRunConsent(
		ctx context.Context, r httpapi.WithdrawAIRunConsentRequestObject,
	) (httpapi.WithdrawAIRunConsentResponseObject, error)
	GetAIRunResult(
		ctx context.Context, r httpapi.GetAIRunResultRequestObject,
	) (httpapi.GetAIRunResultResponseObject, error)
	VoteAIRun(ctx context.Context, r httpapi.VoteAIRunRequestObject) (httpapi.VoteAIRunResponseObject, error)
}

// ReviewPart is the three service review operations under /v1/ai-run/{id}/review.
type ReviewPart interface {
	GetAIRunReview(
		ctx context.Context, r httpapi.GetAIRunReviewRequestObject,
	) (httpapi.GetAIRunReviewResponseObject, error)
	PutAIRunReview(
		ctx context.Context, r httpapi.PutAIRunReviewRequestObject,
	) (httpapi.PutAIRunReviewResponseObject, error)
	DismissAIRunReview(
		ctx context.Context, r httpapi.DismissAIRunReviewRequestObject,
	) (httpapi.DismissAIRunReviewResponseObject, error)
}

// Service joins the three parts into httpapi.AIRunService. A nil part answers 501 for its operations.
type Service struct {
	CV     CVPart
	Rank   RankPart
	Review ReviewPart
}

// UserFromContext reads the signed-in website user the auth middleware verified; false when there is none or the
// caller is not a website session (these routes are session only).
func UserFromContext(ctx context.Context) (User, bool) {
	id, ok := httpapi.SessionIdentity(ctx)
	if !ok {
		return User{}, false
	}

	return User{ID: id.UserID, Username: id.Username, Admin: id.Admin}, true
}

func (r *Refusal) Error() string { return "ai run refused: " + r.Reason }

func (s Service) ReadAIRunCV(
	ctx context.Context, r httpapi.ReadAIRunCVRequestObject,
) (httpapi.ReadAIRunCVResponseObject, error) {
	if s.CV == nil {
		return httpapi.AIRunNotImplemented{}, nil
	}

	return s.CV.ReadAIRunCV(ctx, r)
}

func (s Service) GetAIRunState(
	ctx context.Context, r httpapi.GetAIRunStateRequestObject,
) (httpapi.GetAIRunStateResponseObject, error) {
	if s.Rank == nil {
		return httpapi.AIRunNotImplemented{}, nil
	}

	return s.Rank.GetAIRunState(ctx, r)
}

func (s Service) StartAIRun(
	ctx context.Context, r httpapi.StartAIRunRequestObject,
) (httpapi.StartAIRunResponseObject, error) {
	if s.Rank == nil {
		return httpapi.AIRunNotImplemented{}, nil
	}

	return s.Rank.StartAIRun(ctx, r)
}

func (s Service) GrantAIRunConsent(
	ctx context.Context, r httpapi.GrantAIRunConsentRequestObject,
) (httpapi.GrantAIRunConsentResponseObject, error) {
	if s.Rank == nil {
		return httpapi.AIRunNotImplemented{}, nil
	}

	return s.Rank.GrantAIRunConsent(ctx, r)
}

func (s Service) WithdrawAIRunConsent(
	ctx context.Context, r httpapi.WithdrawAIRunConsentRequestObject,
) (httpapi.WithdrawAIRunConsentResponseObject, error) {
	if s.Rank == nil {
		return httpapi.AIRunNotImplemented{}, nil
	}

	return s.Rank.WithdrawAIRunConsent(ctx, r)
}

func (s Service) GetAIRunResult(
	ctx context.Context, r httpapi.GetAIRunResultRequestObject,
) (httpapi.GetAIRunResultResponseObject, error) {
	if s.Rank == nil {
		return httpapi.AIRunNotImplemented{}, nil
	}

	return s.Rank.GetAIRunResult(ctx, r)
}

func (s Service) VoteAIRun(
	ctx context.Context, r httpapi.VoteAIRunRequestObject,
) (httpapi.VoteAIRunResponseObject, error) {
	if s.Rank == nil {
		return httpapi.AIRunNotImplemented{}, nil
	}

	return s.Rank.VoteAIRun(ctx, r)
}

func (s Service) GetAIRunReview(
	ctx context.Context, r httpapi.GetAIRunReviewRequestObject,
) (httpapi.GetAIRunReviewResponseObject, error) {
	if s.Review == nil {
		return httpapi.AIRunNotImplemented{}, nil
	}

	return s.Review.GetAIRunReview(ctx, r)
}

func (s Service) PutAIRunReview(
	ctx context.Context, r httpapi.PutAIRunReviewRequestObject,
) (httpapi.PutAIRunReviewResponseObject, error) {
	if s.Review == nil {
		return httpapi.AIRunNotImplemented{}, nil
	}

	return s.Review.PutAIRunReview(ctx, r)
}

func (s Service) DismissAIRunReview(
	ctx context.Context, r httpapi.DismissAIRunReviewRequestObject,
) (httpapi.DismissAIRunReviewResponseObject, error) {
	if s.Review == nil {
		return httpapi.AIRunNotImplemented{}, nil
	}

	return s.Review.DismissAIRunReview(ctx, r)
}
