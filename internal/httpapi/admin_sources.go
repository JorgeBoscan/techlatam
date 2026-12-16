package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/sourcesadmin"
)

// AdminSourcesService is what the admin Sources routes call. *sourcesadmin.Service implements it.
type AdminSourcesService interface {
	List(ctx context.Context, admin uuid.UUID) (sourcesadmin.Sources, error)
	Rerun(ctx context.Context, admin uuid.UUID, source string) (*time.Time, error)
}

// WithAdminSources turns on GET /v1/admin/sources and POST /v1/admin/sources/{source}/rerun.
func WithAdminSources(svc AdminSourcesService) ServerOption {
	return func(s *Server) { s.sources = svc }
}

// ListAdminSources serves the Sources tab. The route sits under /v1/admin/, so AdminGuard has already let only an
// admin session through. The view is audited by the service before anything is read.
func (s *Server) ListAdminSources(w http.ResponseWriter, r *http.Request) {
	if s.sources == nil {
		notImplemented(w)

		return
	}

	id, _ := auth.FromContext(r.Context())

	list, err := s.sources.List(r.Context(), id.UserID)
	if err != nil {
		slog.ErrorContext(r.Context(), "admin sources failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")

		return
	}

	writeJSON(w, adminSourcesBody(list))
}

// RerunAdminSource starts collection for one source. The key is checked against the configured sources by the
// service, not here: the path pattern only keeps odd input out of the logs.
func (s *Server) RerunAdminSource(w http.ResponseWriter, r *http.Request, source string) {
	if s.sources == nil {
		notImplemented(w)

		return
	}

	id, _ := auth.FromContext(r.Context())

	next, err := s.sources.Rerun(r.Context(), id.UserID, source)
	if err != nil {
		writeSourcesError(w, r, err)

		return
	}

	writeJSONStatus(w, http.StatusAccepted, AdminSourceRerun{Source: source, NextRerunAt: next})
}

func writeSourcesError(w http.ResponseWriter, r *http.Request, err error) {
	var conflict *sourcesadmin.ConflictError

	switch {
	case errors.Is(err, sourcesadmin.ErrUnknownSource):
		writeError(w, http.StatusNotFound, "not_found", "There is no such source.")
	case errors.As(err, &conflict):
		writeJSONStatus(w, http.StatusConflict, AdminSourceRerunConflict{
			Error:       AdminSourceRerunConflictErrorConflict,
			Reason:      AdminSourceRerunConflictReason(conflict.Reason),
			NextRerunAt: conflict.NextAt,
		})
	case errors.Is(err, sourcesadmin.ErrUnavailable):
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusServiceUnavailable, "unavailable", "The run could not be started. Try again later.")
	default:
		slog.ErrorContext(r.Context(), "admin source re-run failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

// writeJSONStatus answers with a status other than 200 and a JSON body.
func writeJSONStatus(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // a fixed struct; the status is already sent
}

func adminSourcesBody(list sourcesadmin.Sources) AdminSources {
	out := AdminSources{
		GeneratedAt: list.GeneratedAt, CooldownHours: list.CooldownHours,
		Sources: make([]AdminSourceStatus, 0, len(list.Sources)),
	}

	for _, st := range list.Sources {
		row := AdminSourceStatus{Source: st.Source, Enabled: st.Enabled, NextRerunAt: st.NextRerunAt}

		if st.Run != nil {
			run := sourcesBody([]metrics.Source{*st.Run})[0]
			row.Run = &run
		}

		out.Sources = append(out.Sources, row)
	}

	return out
}
