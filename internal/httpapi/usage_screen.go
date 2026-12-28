package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// maxScreenBody is far more than {"screen": "..."} needs.
const maxScreenBody = 1 << 10

// WithScreenCounter turns on POST /v1/usage/screen.
func WithScreenCounter(c RequestCounter) ServerOption { return func(s *Server) { s.screens = c } }

// ReportUsageScreen counts one view of a signed-in screen. Website sessions only (a personal token is a 403); the
// screen must be one of the contract's list (else 400 and nothing is counted); no cookie is set and no account is
// stored with the count. An excluded account is answered 204 like any other, but nothing is counted.
func (s *Server) ReportUsageScreen(w http.ResponseWriter, r *http.Request) {
	if s.screens == nil {
		notImplemented(w)

		return
	}

	id, ok := SessionIdentity(r.Context())
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden", "Sign in on the website to do this.")

		return
	}

	var body UsageScreenRequest

	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxScreenBody))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&body); err != nil || !usage.ValidScreen(string(body.Screen)) {
		writeError(w, http.StatusBadRequest, "invalid_screen", "The screen is not one of the listed ones.")

		return
	}

	// One counter write for the request: the screen's key rides on the request counter's own write. With no request
	// counter around (no note on the context) the screen is counted here.
	if key := usage.ScreenKey(string(body.Screen)); !usage.NoteKey(r.Context(), key) {
		s.screens.Add(r.Context(), id.UserID, key)
	}

	w.WriteHeader(http.StatusNoContent)
}
