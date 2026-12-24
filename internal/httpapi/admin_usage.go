package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// AdminUsageService builds the three usage tabs for the admin who asks, writing the audit row of the view before any
// figure is read. *usage.Service implements it.
type AdminUsageService interface {
	Operations(ctx context.Context, admin uuid.UUID, days int) (usage.Operations, error)
	Traffic(ctx context.Context, admin uuid.UUID, days int) (usage.Traffic, error)
	Product(ctx context.Context, admin uuid.UUID, days int) (usage.Product, error)
}

// WithAdminUsage turns on the three GET /v1/admin/usage/* routes.
func WithAdminUsage(u AdminUsageService) ServerOption { return func(s *Server) { s.usage = u } }

// GetAdminUsageOperations serves the Operations tab. The route sits under /v1/admin/, so AdminGuard has already let
// only an admin session through. Totals only; the service audits the view first and a failed audit is a 500.
func (s *Server) GetAdminUsageOperations(w http.ResponseWriter, r *http.Request, p GetAdminUsageOperationsParams) {
	s.serveUsage(w, r, daysOf(p.Days), func(ctx context.Context, admin uuid.UUID, days int) (any, error) {
		return s.usage.Operations(ctx, admin, days)
	})
}

// GetAdminUsageTraffic serves the Traffic tab; see GetAdminUsageOperations.
func (s *Server) GetAdminUsageTraffic(w http.ResponseWriter, r *http.Request, p GetAdminUsageTrafficParams) {
	s.serveUsage(w, r, daysOf(p.Days), func(ctx context.Context, admin uuid.UUID, days int) (any, error) {
		return s.usage.Traffic(ctx, admin, days)
	})
}

// GetAdminUsageProduct serves the Product tab; see GetAdminUsageOperations.
func (s *Server) GetAdminUsageProduct(w http.ResponseWriter, r *http.Request, p GetAdminUsageProductParams) {
	s.serveUsage(w, r, daysOf(p.Days), func(ctx context.Context, admin uuid.UUID, days int) (any, error) {
		return s.usage.Product(ctx, admin, days)
	})
}

func (s *Server) serveUsage(
	w http.ResponseWriter, r *http.Request, days int,
	run func(ctx context.Context, admin uuid.UUID, days int) (any, error),
) {
	if s.usage == nil {
		notImplemented(w)

		return
	}

	id, _ := auth.FromContext(r.Context())

	body, err := run(r.Context(), id.UserID, days)

	switch {
	case errors.Is(err, usage.ErrInvalidRange):
		writeError(w, http.StatusBadRequest, "invalid_range", "days must be 7, 30 or 90.")
	case err != nil:
		slog.ErrorContext(r.Context(), "admin usage failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	default:
		writeJSON(w, body)
	}
}

// GetAdminUsageCVStatistics serves the CV statistics figures (F15). The route sits under /v1/admin/, so AdminGuard has
// already let only an admin session through. The service audits the view first and a failed audit is a 500 without a
// figure.
func (s *Server) GetAdminUsageCVStatistics(
	w http.ResponseWriter, r *http.Request, p GetAdminUsageCVStatisticsParams,
) {
	if s.cvstats == nil {
		notImplemented(w)

		return
	}

	id, _ := auth.FromContext(r.Context())

	body, err := s.cvstats.Report(r.Context(), id.UserID, daysOf(p.Days))

	switch {
	case errors.Is(err, usage.ErrInvalidRange):
		writeError(w, http.StatusBadRequest, "invalid_range", "days must be 7, 30 or 90.")
	case err != nil:
		slog.ErrorContext(r.Context(), "admin cv statistics failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	default:
		writeJSON(w, body)
	}
}

// daysOf is the asked range, 0 (refused by the service as an invalid range) when the parameter is missing.
func daysOf[T ~int](p *T) int {
	if p == nil {
		return 0
	}

	return int(*p)
}
