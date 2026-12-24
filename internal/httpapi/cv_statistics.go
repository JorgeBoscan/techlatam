package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/cvstats"
)

// CVStatisticsService is CV statistics (F15): the person's consent and the admin figures. *cvstats.Service implements
// it. Report writes the audit row of the view before it reads any figure.
type CVStatisticsService interface {
	State(ctx context.Context, userID uuid.UUID) (cvstats.ConsentState, error)
	Grant(ctx context.Context, userID uuid.UUID) error
	Withdraw(ctx context.Context, userID uuid.UUID) error
	Report(ctx context.Context, admin uuid.UUID, days int) (cvstats.Statistics, error)
}

// WithCVStatistics turns on the /v1/cv-statistics/consent routes and GET /v1/admin/usage/cv-statistics.
func WithCVStatistics(c CVStatisticsService) ServerOption { return func(s *Server) { s.cvstats = c } }

// cvStatsSession is the one gate for the three consent routes: 501 without a service, and only a website session gets
// through (a personal token is refused with 403, never reaching the service). It returns false when it has answered.
func (s *Server) cvStatsSession(w http.ResponseWriter, r *http.Request) (auth.Identity, bool) {
	if s.cvstats == nil {
		notImplemented(w)

		return auth.Identity{}, false
	}

	id, ok := SessionIdentity(r.Context())
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden", "Sign in on the website to do this.")
	}

	return id, ok
}

// GetCVStatisticsConsent is GET /v1/cv-statistics/consent: the caller's consent. With no text version configured it is
// a 503.
func (s *Server) GetCVStatisticsConsent(w http.ResponseWriter, r *http.Request) {
	id, ok := s.cvStatsSession(w, r)
	if !ok {
		return
	}

	st, err := s.cvstats.State(r.Context(), id.UserID)
	if err != nil {
		cvStatsUnavailable(w, r, err)

		return
	}

	writeJSON(w, st)
}

// GrantCVStatisticsConsent is POST /v1/cv-statistics/consent: consent to the current text version.
func (s *Server) GrantCVStatisticsConsent(w http.ResponseWriter, r *http.Request) {
	id, ok := s.cvStatsSession(w, r)
	if !ok {
		return
	}

	if err := s.cvstats.Grant(r.Context(), id.UserID); err != nil {
		cvStatsUnavailable(w, r, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// WithdrawCVStatisticsConsent is DELETE /v1/cv-statistics/consent. It needs no text version: it is the person's right.
func (s *Server) WithdrawCVStatisticsConsent(w http.ResponseWriter, r *http.Request) {
	id, ok := s.cvStatsSession(w, r)
	if !ok {
		return
	}

	if err := s.cvstats.Withdraw(r.Context(), id.UserID); err != nil {
		cvStatsUnavailable(w, r, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func cvStatsUnavailable(w http.ResponseWriter, r *http.Request, err error) {
	if !errors.Is(err, cvstats.ErrNotConfigured) {
		slog.ErrorContext(r.Context(), "cv statistics consent failed", "err", err)
	}

	writeError(
		w,
		http.StatusServiceUnavailable,
		"unavailable",
		"CV statistics is unavailable right now, try again later.",
	)
}
