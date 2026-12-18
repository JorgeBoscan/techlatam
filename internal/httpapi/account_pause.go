package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// PauseMe pauses the caller's own account (F21). Website session only. Idempotent: pausing a paused account answers
// 200 as it is. Only active becomes paused: a waitlisted or banned account never reaches here (the sign-in check
// refuses it first), and the update would not touch it anyway.
func (s *Server) PauseMe(w http.ResponseWriter, r *http.Request) {
	s.setOwnStatus(w, r, auth.StatusActive, auth.StatusPaused)
}

// ResumeMe makes the caller's own paused account active again (F21). Website session only, idempotent. Only the
// owner's explicit call does this: signing in never does.
func (s *Server) ResumeMe(w http.ResponseWriter, r *http.Request) {
	s.setOwnStatus(w, r, auth.StatusPaused, auth.StatusActive)
}

// setOwnStatus moves the caller's status from one value to the other and answers the status the account has now. The
// update names the status it expects, so it changes nothing else; with no row updated the account was already where
// the caller wants it (or is not active or paused at all), and the answer is the status the sign-in check saw.
func (s *Server) setOwnStatus(w http.ResponseWriter, r *http.Request, from, to auth.Status) {
	if s.me == nil {
		notImplemented(w)

		return
	}

	id, ok := tokenCaller(w, r, true)
	if !ok {
		return
	}

	_, err := s.me.SetOwnStatus(r.Context(), store.SetOwnStatusParams{
		ToStatus: string(to), ID: pgtype.UUID{Bytes: id.UserID, Valid: true}, FromStatus: string(from),
	})

	now := to
	if errors.Is(err, pgx.ErrNoRows) {
		now = id.Status // nothing to change: already as asked (the sign-in check only lets active and paused through)
	} else if err != nil {
		slog.ErrorContext(r.Context(), "own status change failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")

		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).
		Encode(AccountStatus{Status: AccountStatusStatus(now)})
	// headers are sent; nothing safe left
}
