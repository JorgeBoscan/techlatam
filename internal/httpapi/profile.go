package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/profile"
)

// maxProfileBody caps a profile or preferences request body. profile.v1 and Preferences are bounded
// far below it (the largest legal document is a few tens of KiB).
const maxProfileBody = 64 << 10

// ProfileService is what the profile and preferences routes call. *profile.Service implements it.
type ProfileService interface {
	Get(ctx context.Context, userID uuid.UUID) (profile.Result, error)
	PutCV(ctx context.Context, userID uuid.UUID, body json.RawMessage, src profile.Source) (profile.Result, error)
	PutPreferences(ctx context.Context, userID uuid.UUID, body json.RawMessage) (profile.Result, error)
}

// GetMyProfile returns the stored profile.v1, or 404 when there is none.
func (s *Server) GetMyProfile(w http.ResponseWriter, r *http.Request) {
	s.profileCall(w, r, func(id uuid.UUID, _ json.RawMessage) (any, error) {
		res, err := s.profiles.Get(r.Context(), id)

		return res.Profile, err
	}, false)
}

// PutMyProfile replaces the CV part, under the 30-day rule. source=paste also refuses an incomplete result.
func (s *Server) PutMyProfile(w http.ResponseWriter, r *http.Request, params PutMyProfileParams) {
	var src profile.Source // empty: the stored source stays

	if params.Source != nil {
		if !params.Source.Valid() { // the generated binding does not check the enum
			writeError(w, http.StatusBadRequest, "bad_request", "source must be form or paste.")

			return
		}

		src = profile.Source(*params.Source)
	}

	s.profileCall(w, r, func(id uuid.UUID, body json.RawMessage) (any, error) {
		res, err := s.profiles.PutCV(r.Context(), id, body, src)

		return res.Profile, err
	}, true)
}

// GetMyPreferences returns the stored preferences in the provisional wire shape, or 404.
func (s *Server) GetMyPreferences(w http.ResponseWriter, r *http.Request) {
	s.profileCall(w, r, func(id uuid.UUID, _ json.RawMessage) (any, error) {
		res, err := s.profiles.Get(r.Context(), id)

		return res.Profile.Wire(), err
	}, false)
}

// PutMyPreferences merges preferences into the profile. CV-part fields in the body count as a CV change
// only when they differ from the stored ones.
func (s *Server) PutMyPreferences(w http.ResponseWriter, r *http.Request) {
	s.profileCall(w, r, func(id uuid.UUID, body json.RawMessage) (any, error) {
		res, err := s.profiles.PutPreferences(r.Context(), id, body)

		return res.Profile.Wire(), err
	}, true)
}

// profileCall is the shared shape of the four routes: identify the caller, read a bounded body when the
// route has one, call the service, answer with its value or a mapped error. Nothing the person sent goes
// to the log or into an error message.
func (s *Server) profileCall(
	w http.ResponseWriter, r *http.Request, call func(uuid.UUID, json.RawMessage) (any, error), hasBody bool,
) {
	w.Header().Set("Cache-Control", "no-store") // holds the person's profile

	id, ok := auth.FromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")

		return
	}

	var body json.RawMessage

	if hasBody {
		var err error
		if body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, maxProfileBody)); err != nil {
			writeProfileError(w, r, &profile.ErrInvalid{Fields: []string{""}}) // too large or unreadable

			return
		}
	}

	out, err := call(id.UserID, body)
	if err != nil {
		writeProfileError(w, r, err)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(out) // headers are sent; nothing safe left on failure
}

// writeProfileError maps the profile service's errors to the contract's responses.
func writeProfileError(w http.ResponseWriter, r *http.Request, err error) {
	var (
		invalid    *profile.ErrInvalid
		incomplete *profile.ErrIncomplete
		blocked    *profile.ErrBlocked
	)

	switch {
	case errors.Is(err, profile.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "There is no profile yet.")
	case errors.As(err, &invalid):
		writeErrorDetail(w, http.StatusUnprocessableEntity, "invalid_profile",
			strings.TrimSpace("The profile is not valid. The fields list names what to fix. "+invalid.Hint),
			func(e *Error) { e.Error.Fields = &invalid.Fields })
	case errors.As(err, &incomplete):
		writeErrorDetail(w, http.StatusUnprocessableEntity, "invalid_profile",
			"The profile is missing required fields. The fields list names them.",
			func(e *Error) { e.Error.Fields = &incomplete.Fields })
	case errors.As(err, &blocked):
		writeErrorDetail(w, http.StatusConflict, "cv_change_blocked",
			"The CV part cannot change yet. next_allowed_at says when it can.",
			func(e *Error) { at := blocked.NextAllowed.UTC(); e.Error.NextAllowedAt = &at })
	default:
		// The error text can come from the database driver; it never holds the request body.
		slog.ErrorContext(r.Context(), "profile request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

// writeErrorDetail is writeError with the optional members error.v1 allows (fields, next_allowed_at).
func writeErrorDetail(w http.ResponseWriter, status int, code, message string, detail func(*Error)) {
	body := Error{}
	body.Error.Code = code
	body.Error.Message = message
	detail(&body)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // headers are sent; nothing safe left on failure
}
