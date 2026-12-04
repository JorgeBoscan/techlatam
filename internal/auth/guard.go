package auth

import (
	"encoding/json"
	"net/http"
)

// RequireAdmin lets only an admin session through. It checks Method again
// even though WithIdentity already clears Admin for tokens, so an Identity
// built by hand cannot slip past. Which paths it guards is the caller's job.
func RequireAdmin(next http.Handler) http.Handler {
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
		default:
			next.ServeHTTP(w, r)
		}
	})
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
