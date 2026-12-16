package auth

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// secondFactorRoutes are the only admin routes the guard lets through before the second-factor check, because they
// are how an admin gets past it. They still need an admin session.
var secondFactorRoutes = map[string]bool{
	"POST /v1/admin/second-factor/enrol":   true,
	"POST /v1/admin/second-factor/confirm": true,
	"POST /v1/admin/second-factor/verify":  true,
}

// NewAdminGuard lets only an admin session that has passed its second factor through. It checks Method again even
// though WithIdentity already clears Admin for tokens, so an Identity built by hand cannot slip past. Which paths it
// guards is the caller's job. Order: sign-in, waitlist, admin role, then the factor: no confirmed factor is 403
// second_factor_enrolment_required, an unverified (or locked) session is 403 second_factor_required, and a state
// that cannot be read is 503, never a pass.
func NewAdminGuard(states FactorStates) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := FromContext(r.Context())

			switch {
			case !ok:
				w.Header().Set("WWW-Authenticate", "Bearer")
				writeError(w, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")
			case id.Status == StatusWaitlist:
				writeError(w, http.StatusForbidden, "waitlisted", "Your account is on the waitlist.")
			case !id.Admin || id.Method != MethodSession:
				writeError(w, http.StatusForbidden, "forbidden", "You do not have access to this.")
			case secondFactorRoutes[r.Pattern]:
				next.ServeHTTP(w, r)
			default:
				if factorPasses(w, r, states, id) {
					next.ServeHTTP(w, r)
				}
			}
		})
	}
}

// factorPasses is true only when the session is verified; otherwise it has written the refusal.
func factorPasses(w http.ResponseWriter, r *http.Request, states FactorStates, id Identity) bool {
	if states == nil {
		writeFactorUnavailable(w)

		return false
	}

	st, err := states.State(r.Context(), id.UserID, id.SessionID)
	if err != nil {
		// No value in the log: not the session id, not the user.
		slog.ErrorContext(r.Context(), "admin second-factor state unreadable; request refused", "err", err)
		writeFactorUnavailable(w)

		return false
	}

	switch st.State {
	case FactorVerified:
		return true
	case FactorNone, FactorPending:
		writeError(w, http.StatusForbidden, "second_factor_enrolment_required",
			"Set up your authenticator app to use the admin area.")
	default: // required, locked, and anything unknown: closed
		writeError(w, http.StatusForbidden, "second_factor_required", "Enter the code from your authenticator app.")
	}

	return false
}

func writeFactorUnavailable(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "30")
	writeError(w, http.StatusServiceUnavailable, "auth_unavailable", "Sign-in is temporarily unavailable.")
}

// writeError writes the schemas/error.v1.json shape. Kept local so auth does
// not import httpapi.
func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	body := map[string]map[string]string{"error": {"code": code, "message": message}}
	// A fixed map always encodes; headers are sent, so there is nothing safe left to do on failure.
	_ = json.NewEncoder(w).Encode(body)
}
