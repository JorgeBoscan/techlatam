package httpapi

import (
	"context"
	"log/slog"
	"net/http"
)

// AdminReviewsService reads the service review aggregates and the newest comments for the admin page. It reads no
// user: its result type has no field that could hold one (F12).
type AdminReviewsService interface {
	AdminReviews(ctx context.Context) (AdminReviews, error)
}

// WithAdminReviews turns on GET /v1/admin/reviews.
func WithAdminReviews(svc AdminReviewsService) ServerOption {
	return func(s *Server) { s.reviews = svc }
}

// GetAdminReviews serves the admin Service reviews page. The route sits under /v1/admin/, so AdminGuard has already
// let only an admin session through; there is no second check here. It is read-only and writes no audit row.
func (s *Server) GetAdminReviews(w http.ResponseWriter, r *http.Request) {
	if s.reviews == nil {
		notImplemented(w)

		return
	}

	out, err := s.reviews.AdminReviews(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "admin reviews failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")

		return
	}

	writeJSON(w, out)
}
