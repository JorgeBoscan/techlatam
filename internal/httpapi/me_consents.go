package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
)

// ListMyConsents answers the caller's own consent records, newest first. Session only, never cached. The user id
// comes from the verified identity, never from the request.
func (s *Server) ListMyConsents(w http.ResponseWriter, r *http.Request) {
	id, ok := tokenCaller(w, r, true)
	if !ok {
		return
	}

	rows, err := s.me.ListMyConsents(r.Context(), pgtype.UUID{Bytes: id.UserID, Valid: true})
	if err != nil {
		slog.ErrorContext(r.Context(), "list consents failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")

		return
	}

	out := ListMyConsents200JSONResponse{Consents: make([]ConsentRecord, 0, len(rows))} // [] not null when empty
	for _, c := range rows {
		out.Consents = append(out.Consents, ConsentRecord{
			Purpose:     ConsentRecordPurpose(c.Purpose),
			Granted:     c.Granted,
			TextVersion: c.TextVersion,
			CreatedAt:   c.CreatedAt.Time.UTC(),
		})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(out) // headers are sent; nothing safe left on failure
}
