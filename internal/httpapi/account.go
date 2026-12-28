package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/account"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// maxSettingsBody caps the settings request: two short words.
const maxSettingsBody = 1 << 10

// retryAfterSeconds is how long the website waits before retrying a deletion whose identity step failed.
const retryAfterSeconds = "5"

// AccountService is what the account routes call. *account.Service implements it.
type AccountService interface {
	Delete(ctx context.Context, id auth.Identity) error
	Export(ctx context.Context, userID uuid.UUID) ([]byte, error)
	UpdateSettings(ctx context.Context, userID uuid.UUID, locale, theme *string) (store.User, error)
}

// DeleteMe deletes the caller's account and sign-in identity. Session only: a personal token cannot delete the
// account it belongs to.
func (s *Server) DeleteMe(w http.ResponseWriter, r *http.Request) {
	if s.account == nil {
		notImplemented(w)

		return
	}

	id, ok := tokenCaller(w, r, true)
	if !ok {
		return
	}

	switch err := s.account.Delete(r.Context(), id); {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, account.ErrAdmin):
		writeError(w, http.StatusConflict, "admin_cannot_delete", "Admin accounts cannot be deleted here.")
	case errors.Is(err, account.ErrIncomplete):
		w.Header().Set("Retry-After", retryAfterSeconds)
		writeError(w, http.StatusServiceUnavailable, "deletion_incomplete",
			"Your data was deleted but signing you out did not finish. Try again.")
	default:
		slog.ErrorContext(r.Context(), "delete account failed", "err", err) // driver errors hold no personal data
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

// GetMyExport downloads everything stored about the caller as one JSON file. Session only, never cached.
func (s *Server) GetMyExport(w http.ResponseWriter, r *http.Request) {
	if s.account == nil {
		notImplemented(w)

		return
	}

	id, ok := tokenCaller(w, r, true)
	if !ok {
		return
	}

	doc, err := s.account.Export(r.Context(), id.UserID)
	if err == nil {
		doc, err = withDisplayName(doc, id.DisplayName)
	}

	if err != nil {
		slog.ErrorContext(r.Context(), "export failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="techlatam-export.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(doc) // headers are sent; nothing safe left on failure
}

// withDisplayName adds the session's name to the export document as `display_name`. The name is not stored: it comes
// from the caller's own sign-in token. No name, no key.
func withDisplayName(doc []byte, name string) ([]byte, error) {
	if name == "" {
		return doc, nil
	}

	var m map[string]json.RawMessage
	if err := json.Unmarshal(doc, &m); err != nil {
		return nil, err
	}

	quoted, err := json.Marshal(name)
	if err != nil {
		return nil, err
	}

	m["display_name"] = quoted

	return json.Marshal(m)
}

// GetMySettings answers the session, which carries locale and theme. Personal tokens may read it.
func (s *Server) GetMySettings(w http.ResponseWriter, r *http.Request) { s.GetMe(w, r) }

// PatchMySettings changes locale and/or theme and answers the updated session. Session only. A value outside the
// contract's lists changes nothing; an empty body changes nothing and answers the session.
func (s *Server) PatchMySettings(w http.ResponseWriter, r *http.Request) {
	if s.account == nil {
		notImplemented(w)

		return
	}

	id, ok := tokenCaller(w, r, true)
	if !ok {
		return
	}

	locale, theme, ok := readSettingsBody(w, r)
	if !ok {
		return
	}

	if locale != nil || theme != nil {
		u, err := s.account.UpdateSettings(r.Context(), id.UserID, locale, theme)
		if err != nil {
			slog.ErrorContext(r.Context(), "update settings failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")

			return
		}

		// The answer is the session, built from the row the update returned instead of one more read.
		r = r.WithContext(auth.WithUser(r.Context(), u))
	}

	s.GetMe(w, r)
}

func writeInvalidSettings(w http.ResponseWriter) {
	writeError(w, http.StatusBadRequest, "invalid_settings", "Locale or theme is not one of the allowed values.")
}

// readSettingsBody decodes and validates the PATCH body; it writes the 400 itself and returns false on a bad one.
func readSettingsBody(w http.ResponseWriter, r *http.Request) (locale, theme *string, ok bool) {
	var body PatchMySettingsJSONBody

	dec := json.NewDecoder(io.LimitReader(r.Body, maxSettingsBody))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&body); err != nil && !errors.Is(err, io.EOF) { // io.EOF: an empty body
		writeInvalidSettings(w)

		return nil, nil, false
	}

	if (body.Locale != nil && !body.Locale.Valid()) || (body.Theme != nil && !body.Theme.Valid()) {
		writeInvalidSettings(w)

		return nil, nil, false
	}

	if body.Locale != nil {
		v := string(*body.Locale)
		locale = &v
	}

	if body.Theme != nil {
		v := string(*body.Theme)
		theme = &v
	}

	return locale, theme, true
}
