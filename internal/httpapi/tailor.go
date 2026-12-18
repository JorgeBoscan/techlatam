package httpapi

import (
	"context"
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"
)

// TailorService is CV tailoring (F22), one method per /v1/tailor* operation, in the generated strict types.
// tailor.Service implements it; the routes answer 501 until WithTailor gives one.
type TailorService interface {
	GetTailoringState(
		ctx context.Context, request GetTailoringStateRequestObject,
	) (GetTailoringStateResponseObject, error)
	GrantTailoringConsent(
		ctx context.Context, request GrantTailoringConsentRequestObject,
	) (GrantTailoringConsentResponseObject, error)
	WithdrawTailoringConsent(
		ctx context.Context, request WithdrawTailoringConsentRequestObject,
	) (WithdrawTailoringConsentResponseObject, error)
	TailorCV(ctx context.Context, request TailorCVRequestObject) (TailorCVResponseObject, error)
}

// tailorStrict adapts TailorService to the generated StrictServerInterface; the other operations are never reached.
type tailorStrict struct {
	StrictServerInterface
	svc TailorService
}

// WithTailor turns on the /v1/tailor* routes (tailor.Service). The request and response bodies of these routes are
// never logged: the strict handler's error functions answer with fixed text.
func WithTailor(t TailorService) ServerOption {
	return func(s *Server) {
		if t != nil {
			s.tailor = NewStrictHandlerWithOptions(tailorStrict{svc: t}, nil, StrictHTTPServerOptions{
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

func (a tailorStrict) GetTailoringState(
	ctx context.Context, r GetTailoringStateRequestObject,
) (GetTailoringStateResponseObject, error) {
	return a.svc.GetTailoringState(ctx, r)
}

func (a tailorStrict) GrantTailoringConsent(
	ctx context.Context, r GrantTailoringConsentRequestObject,
) (GrantTailoringConsentResponseObject, error) {
	return a.svc.GrantTailoringConsent(ctx, r)
}

func (a tailorStrict) WithdrawTailoringConsent(
	ctx context.Context, r WithdrawTailoringConsentRequestObject,
) (WithdrawTailoringConsentResponseObject, error) {
	return a.svc.WithdrawTailoringConsent(ctx, r)
}

func (a tailorStrict) TailorCV(ctx context.Context, r TailorCVRequestObject) (TailorCVResponseObject, error) {
	return a.svc.TailorCV(ctx, r)
}

// tailorHandler is the one gate for the four routes: 501 without a service, and only a website session gets through
// (a personal token is refused with 403, never reaching the service). It returns nil when it has answered.
func (s *Server) tailorHandler(w http.ResponseWriter, r *http.Request) ServerInterface {
	if s.tailor == nil {
		notImplemented(w)

		return nil
	}

	if _, ok := SessionIdentity(r.Context()); !ok {
		writeError(w, http.StatusForbidden, "forbidden", "Sign in on the website to do this.")

		return nil
	}

	return s.tailor
}

func (s *Server) GetTailoringState(w http.ResponseWriter, r *http.Request) {
	if h := s.tailorHandler(w, r); h != nil {
		h.GetTailoringState(w, r)
	}
}

func (s *Server) GrantTailoringConsent(w http.ResponseWriter, r *http.Request) {
	if h := s.tailorHandler(w, r); h != nil {
		h.GrantTailoringConsent(w, r)
	}
}

func (s *Server) WithdrawTailoringConsent(w http.ResponseWriter, r *http.Request) {
	if h := s.tailorHandler(w, r); h != nil {
		h.WithdrawTailoringConsent(w, r)
	}
}

// TailorCV runs the model call, so its write deadline is the api function's, like the CV read's (WithAPITimeout): the
// server's own limit would cut a slow call off before its answer.
func (s *Server) TailorCV(w http.ResponseWriter, r *http.Request, jobID openapi_types.UUID) {
	if h := s.tailorHandler(w, r); h != nil {
		if s.cvWrite > 0 {
			// A writer without deadline support (a test recorder) keeps the server's limit, so the error is ignored.
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(s.cvWrite))
		}

		h.TailorCV(w, r, jobID)
	}
}
