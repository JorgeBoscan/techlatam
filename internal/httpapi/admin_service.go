package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/ceiling"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Audit values of the resume (admin_audit: action, target_type and reason are all required).
const (
	resumeAction = "service.resume"
	resumeTarget = "service"
	resumeReason = "admin resumed the pause at the cost ceiling"
)

// ServiceResumer ends the open cost-ceiling trip, running audit in the same transaction. *ceiling.Service fits.
type ServiceResumer interface {
	Resume(
		ctx context.Context, admin uuid.UUID, audit func(context.Context, *store.Queries, ceiling.Trip) error,
	) (bool, error)
}

// WithServiceResume turns on POST /v1/admin/service/resume.
func WithServiceResume(r ServiceResumer) ServerOption { return func(s *Server) { s.resumer = r } }

// ResumeService ends the automatic pause at the cost ceiling. The route sits under /v1/admin/, so AdminGuard has let
// only an admin session with a verified second factor through, and the kill switch lets it through while paused
// (it is the way back); the identity is checked again here because a route that ends a pause must not rest on its
// middleware alone. The audit row is written in the resume's own transaction: no audit, no resume.
func (s *Server) ResumeService(w http.ResponseWriter, r *http.Request) {
	if s.resumer == nil {
		notImplemented(w)

		return
	}

	id, ok := auth.FromContext(r.Context())
	if !ok || !id.Admin || id.Method != auth.MethodSession {
		writeError(w, http.StatusForbidden, "forbidden", "You do not have access to this.")

		return
	}

	resumed, err := s.resumer.Resume(r.Context(), id.UserID, auditResume(id.UserID))
	if err != nil {
		slog.ErrorContext(r.Context(), "service resume failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")

		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ResumeService200JSONResponse{Resumed: resumed}) // headers are sent; nothing safe left
}

// auditResume writes the resume's admin_audit row with the trip's month, spend and ceiling.
func auditResume(admin uuid.UUID) func(context.Context, *store.Queries, ceiling.Trip) error {
	return func(ctx context.Context, q *store.Queries, t ceiling.Trip) error {
		details, err := json.Marshal(map[string]any{
			"month": t.Month.Format("2006-01"), "spend_usd": t.SpendUSD, "ceiling_usd": t.CeilingUSD,
		})
		if err != nil {
			return err
		}

		_, err = q.CreateAdminAuditEntry(ctx, store.CreateAdminAuditEntryParams{
			ID:          pgtype.UUID{Bytes: uuid.New(), Valid: true},
			AdminUserID: pgtype.UUID{Bytes: admin, Valid: true},
			Action:      resumeAction, TargetType: resumeTarget, Reason: resumeReason, DetailsJson: details,
		})

		return err
	}
}
