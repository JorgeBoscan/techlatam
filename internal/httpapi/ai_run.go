package httpapi

import (
	"context"
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

// maxCVBody caps the CV upload body: the 5 MB file plus the multipart framing. A longer body fails reading the file,
// which the CV service answers as 413.
const maxCVBody = 6 << 20

// CVWriteTimeout is the CV route's own write deadline: longer than the CV read's total budget
// (internal/airun/cvread), under the api function's 29 s timeout. Every other route keeps the server's.
const CVWriteTimeout = 28 * time.Second

// AIRunService is the monthly AI run (F12), one method per /v1/ai-run* operation, in the generated strict types.
// airun.Service implements it; the routes answer 501 until WithAIRun gives one.
type AIRunService interface {
	GetAIRunState(ctx context.Context, request GetAIRunStateRequestObject) (GetAIRunStateResponseObject, error)
	StartAIRun(ctx context.Context, request StartAIRunRequestObject) (StartAIRunResponseObject, error)
	GrantAIRunConsent(
		ctx context.Context,
		request GrantAIRunConsentRequestObject,
	) (GrantAIRunConsentResponseObject, error)
	WithdrawAIRunConsent(
		ctx context.Context, request WithdrawAIRunConsentRequestObject,
	) (WithdrawAIRunConsentResponseObject, error)
	ReadAIRunCV(ctx context.Context, request ReadAIRunCVRequestObject) (ReadAIRunCVResponseObject, error)
	GetAIRunResult(ctx context.Context, request GetAIRunResultRequestObject) (GetAIRunResultResponseObject, error)
	VoteAIRun(ctx context.Context, request VoteAIRunRequestObject) (VoteAIRunResponseObject, error)
	GetAIRunReview(ctx context.Context, request GetAIRunReviewRequestObject) (GetAIRunReviewResponseObject, error)
	PutAIRunReview(ctx context.Context, request PutAIRunReviewRequestObject) (PutAIRunReviewResponseObject, error)
	DismissAIRunReview(
		ctx context.Context, request DismissAIRunReviewRequestObject,
	) (DismissAIRunReviewResponseObject, error)
}

// aiRunStrict adapts AIRunService to the generated StrictServerInterface; the other operations are never reached.
type aiRunStrict struct {
	StrictServerInterface
	svc AIRunService
}

// AIRunNotImplemented is the 501 answer to any AI run operation, for a service part that is not built yet.
type AIRunNotImplemented struct{}

// WithAIRun turns on the /v1/ai-run* routes (airun.Service).
func WithAIRun(a AIRunService) ServerOption {
	return func(s *Server) {
		if a != nil {
			s.aiRun = NewStrictHandlerWithOptions(aiRunStrict{svc: a}, nil, StrictHTTPServerOptions{
				RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
					writeError(w, http.StatusBadRequest, "bad_request", "The request is not valid.")
				},
				ResponseErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
					writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
				},
			})
		}
	}
}

func (a aiRunStrict) GetAIRunState(
	ctx context.Context,
	r GetAIRunStateRequestObject,
) (GetAIRunStateResponseObject, error) {
	return a.svc.GetAIRunState(ctx, r)
}

func (a aiRunStrict) StartAIRun(ctx context.Context, r StartAIRunRequestObject) (StartAIRunResponseObject, error) {
	return a.svc.StartAIRun(ctx, r)
}

func (a aiRunStrict) GrantAIRunConsent(
	ctx context.Context, r GrantAIRunConsentRequestObject,
) (GrantAIRunConsentResponseObject, error) {
	return a.svc.GrantAIRunConsent(ctx, r)
}

func (a aiRunStrict) WithdrawAIRunConsent(
	ctx context.Context, r WithdrawAIRunConsentRequestObject,
) (WithdrawAIRunConsentResponseObject, error) {
	return a.svc.WithdrawAIRunConsent(ctx, r)
}

func (a aiRunStrict) ReadAIRunCV(ctx context.Context, r ReadAIRunCVRequestObject) (ReadAIRunCVResponseObject, error) {
	return a.svc.ReadAIRunCV(ctx, r)
}

func (a aiRunStrict) GetAIRunResult(
	ctx context.Context, r GetAIRunResultRequestObject,
) (GetAIRunResultResponseObject, error) {
	return a.svc.GetAIRunResult(ctx, r)
}

func (a aiRunStrict) VoteAIRun(ctx context.Context, r VoteAIRunRequestObject) (VoteAIRunResponseObject, error) {
	return a.svc.VoteAIRun(ctx, r)
}

func (a aiRunStrict) GetAIRunReview(
	ctx context.Context, r GetAIRunReviewRequestObject,
) (GetAIRunReviewResponseObject, error) {
	return a.svc.GetAIRunReview(ctx, r)
}

func (a aiRunStrict) PutAIRunReview(
	ctx context.Context, r PutAIRunReviewRequestObject,
) (PutAIRunReviewResponseObject, error) {
	return a.svc.PutAIRunReview(ctx, r)
}

func (a aiRunStrict) DismissAIRunReview(
	ctx context.Context, r DismissAIRunReviewRequestObject,
) (DismissAIRunReviewResponseObject, error) {
	return a.svc.DismissAIRunReview(ctx, r)
}

// SessionIdentity is the caller's identity when it is a website session, the only kind the AI run routes accept.
func SessionIdentity(ctx context.Context) (auth.Identity, bool) {
	id, ok := auth.FromContext(ctx)

	return id, ok && id.Method == auth.MethodSession
}

// aiRunHandler is the one gate for the ten routes: 501 without a service, and only a website session gets through
// (a personal token is refused with 403, never reaching the service). It returns nil when it has answered.
func (s *Server) aiRunHandler(w http.ResponseWriter, r *http.Request) ServerInterface {
	if s.aiRun == nil {
		notImplemented(w)

		return nil
	}

	if _, ok := SessionIdentity(r.Context()); !ok {
		writeError(w, http.StatusForbidden, "forbidden", "Sign in on the website to do this.")

		return nil
	}

	return s.aiRun
}

func (s *Server) GetAIRunState(w http.ResponseWriter, r *http.Request) {
	if h := s.aiRunHandler(w, r); h != nil {
		h.GetAIRunState(w, r)
	}
}

func (s *Server) StartAIRun(w http.ResponseWriter, r *http.Request) {
	if h := s.aiRunHandler(w, r); h != nil {
		h.StartAIRun(w, r)
	}
}

func (s *Server) GrantAIRunConsent(w http.ResponseWriter, r *http.Request) {
	if h := s.aiRunHandler(w, r); h != nil {
		h.GrantAIRunConsent(w, r)
	}
}

func (s *Server) WithdrawAIRunConsent(w http.ResponseWriter, r *http.Request) {
	if h := s.aiRunHandler(w, r); h != nil {
		h.WithdrawAIRunConsent(w, r)
	}
}

func (s *Server) ReadAIRunCV(w http.ResponseWriter, r *http.Request) {
	if h := s.aiRunHandler(w, r); h != nil {
		r.Body = http.MaxBytesReader(w, r.Body, maxCVBody)
		// A writer without deadline support (a test recorder) keeps the server's limit, so the error is ignored.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(CVWriteTimeout))
		h.ReadAIRunCV(w, r)
	}
}

func (s *Server) GetAIRunResult(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	if h := s.aiRunHandler(w, r); h != nil {
		h.GetAIRunResult(w, r, id)
	}
}

func (s *Server) VoteAIRun(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	if h := s.aiRunHandler(w, r); h != nil {
		h.VoteAIRun(w, r, id)
	}
}

func (s *Server) GetAIRunReview(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	if h := s.aiRunHandler(w, r); h != nil {
		h.GetAIRunReview(w, r, id)
	}
}

func (s *Server) PutAIRunReview(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	if h := s.aiRunHandler(w, r); h != nil {
		h.PutAIRunReview(w, r, id)
	}
}

func (s *Server) DismissAIRunReview(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	if h := s.aiRunHandler(w, r); h != nil {
		h.DismissAIRunReview(w, r, id)
	}
}

func (AIRunNotImplemented) write(w http.ResponseWriter) error {
	notImplemented(w)

	return nil
}

func (a AIRunNotImplemented) VisitGetAIRunStateResponse(w http.ResponseWriter) error {
	return a.write(w)
}

func (a AIRunNotImplemented) VisitStartAIRunResponse(w http.ResponseWriter) error { return a.write(w) }

func (a AIRunNotImplemented) VisitGrantAIRunConsentResponse(w http.ResponseWriter) error {
	return a.write(w)
}

func (a AIRunNotImplemented) VisitWithdrawAIRunConsentResponse(w http.ResponseWriter) error {
	return a.write(w)
}

func (a AIRunNotImplemented) VisitReadAIRunCVResponse(w http.ResponseWriter) error { return a.write(w) }

func (a AIRunNotImplemented) VisitGetAIRunResultResponse(w http.ResponseWriter) error {
	return a.write(w)
}

func (a AIRunNotImplemented) VisitVoteAIRunResponse(w http.ResponseWriter) error { return a.write(w) }

func (a AIRunNotImplemented) VisitGetAIRunReviewResponse(w http.ResponseWriter) error {
	return a.write(w)
}

func (a AIRunNotImplemented) VisitPutAIRunReviewResponse(w http.ResponseWriter) error {
	return a.write(w)
}

func (a AIRunNotImplemented) VisitDismissAIRunReviewResponse(w http.ResponseWriter) error {
	return a.write(w)
}
