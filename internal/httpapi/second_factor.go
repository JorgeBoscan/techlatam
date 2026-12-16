package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

// maxFactorBody is far more than {"code":"123456"} needs.
const maxFactorBody = 1 << 10

// codePattern is the contract's code: six digits.
var codePattern = regexp.MustCompile(`^[0-9]{6}$`)

// SecondFactorService is the admin's second factor (*auth.SecondFactor): its state for the session, enrolment, and the
// two ways to present a code.
type SecondFactorService interface {
	auth.FactorStates
	StartEnrolment(ctx context.Context, who auth.Identity, email string) (b32, uri string, err error)
	Confirm(ctx context.Context, who auth.Identity, code string) error
	Verify(ctx context.Context, who auth.Identity, code string) error
}

// WithSecondFactor turns on the three /v1/admin/second-factor/* routes and the second-factor state in GET /v1/me.
func WithSecondFactor(f SecondFactorService) ServerOption { return func(s *Server) { s.factor = f } }

// AdminSecondFactorEnrol starts (or restarts) enrolment and returns the new secret once, as text and as an otpauth
// address. It is never cached.
func (s *Server) AdminSecondFactorEnrol(w http.ResponseWriter, r *http.Request) {
	who, ok := s.factorCaller(w, r)
	if !ok {
		return
	}

	u, err := s.me.GetUserByID(r.Context(), pgtype.UUID{Bytes: who.UserID, Valid: true})
	if err != nil {
		slog.ErrorContext(r.Context(), "second factor: reading the account failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")

		return
	}

	b32, uri, err := s.factor.StartEnrolment(r.Context(), who, u.Email)
	if err != nil {
		writeFactorError(w, r, err)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store") // holds the secret
	w.WriteHeader(http.StatusOK)
	//nolint:gosec // the one-time enrolment secret, answered only to the admin who is enrolling, never stored in clear
	_ = json.NewEncoder(w).Encode(SecondFactorEnrolment{Secret: b32, OtpauthUri: uri})
	// headers sent; nothing safe left
}

// AdminSecondFactorConfirm activates the pending factor with a current code.
func (s *Server) AdminSecondFactorConfirm(w http.ResponseWriter, r *http.Request) {
	s.presentCode(w, r, func(who auth.Identity, code string) error { return s.factor.Confirm(r.Context(), who, code) })
}

// AdminSecondFactorVerify verifies this sign-in session with a current code.
func (s *Server) AdminSecondFactorVerify(w http.ResponseWriter, r *http.Request) {
	s.presentCode(w, r, func(who auth.Identity, code string) error { return s.factor.Verify(r.Context(), who, code) })
}

func (s *Server) presentCode(w http.ResponseWriter, r *http.Request, present func(auth.Identity, string) error) {
	who, ok := s.factorCaller(w, r)
	if !ok {
		return
	}

	var body SecondFactorCode

	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxFactorBody))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&body); err != nil {
		writeBadRequest(w, "The request body is not valid.")

		return
	}

	// A malformed code is not a guess: it is refused as any wrong code is, but never checked or counted.
	if !codePattern.MatchString(body.Code) {
		writeFactorError(w, r, auth.ErrInvalidCode)

		return
	}

	if err := present(who, body.Code); err != nil {
		writeFactorError(w, r, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// factorCaller is the admin session making the call, or a written refusal: the guard already let only admin sessions
// in, and this asks again so the handler never trusts its mount.
func (s *Server) factorCaller(w http.ResponseWriter, r *http.Request) (auth.Identity, bool) {
	if s.factor == nil || s.me == nil {
		notImplemented(w)

		return auth.Identity{}, false
	}

	who, ok := auth.FromContext(r.Context())
	if !ok || !who.Admin || who.Method != auth.MethodSession {
		writeError(w, http.StatusForbidden, "forbidden", "You do not have access to this.")

		return auth.Identity{}, false
	}

	return who, true
}

// writeFactorError maps the second factor's refusals to the contract's answers. A code is never echoed, and one
// answer covers a wrong, a replayed and an out-of-window code.
func writeFactorError(w http.ResponseWriter, r *http.Request, err error) {
	var locked *auth.LockedError

	switch {
	case errors.Is(err, auth.ErrInvalidCode):
		writeError(w, http.StatusBadRequest, "invalid_code", "That code is not valid.")
	case errors.As(err, &locked):
		w.Header().Set("Retry-After", strconv.Itoa(lockRetryAfter(time.Until(locked.Until))))
		writeError(w, http.StatusTooManyRequests, "second_factor_locked",
			"Too many wrong codes. Try again later.")
	case errors.Is(err, auth.ErrNotPending):
		writeError(
			w,
			http.StatusConflict,
			"second_factor_not_pending",
			"There is no enrolment waiting to be confirmed.",
		)
	case errors.Is(err, auth.ErrEnrolmentRequired):
		writeError(w, http.StatusConflict, "second_factor_enrolment_required", "Set up your authenticator app first.")
	case errors.Is(err, auth.ErrAlreadyEnrolled):
		writeError(w, http.StatusConflict, "second_factor_already_enrolled", "A second factor is already set up.")
	default:
		slog.ErrorContext(r.Context(), "second factor failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

// lockRetryAfter rounds a wait up to whole seconds, at least one.
func lockRetryAfter(d time.Duration) int {
	return max(1, int(math.Ceil(d.Seconds())))
}

// factorState is the "admin_second_factor" field of GET /v1/me. It is asked of the service, never guessed, and an
// error is the caller's to refuse.
func (s *Server) factorState(ctx context.Context, id auth.Identity) (*AdminSecondFactor, error) {
	if s.factor == nil {
		return nil, nil //nolint:nilnil // not configured: the field is simply absent
	}

	st, err := s.factor.State(ctx, id.UserID, id.SessionID)
	if err != nil {
		return nil, err
	}

	out := &AdminSecondFactor{State: AdminSecondFactorState(st.State)}
	if st.State == auth.FactorLocked {
		until := st.LockedUntil
		out.LockedUntil = &until
	}

	return out, nil
}
