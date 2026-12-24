package httpapi

import (
	"context"
	"net/http"
)

// pauseRetryAfter is how long a paused client is told to wait; an operator clears the pause by hand.
const pauseRetryAfter = "3600"

// pauseAllowlist is what still works while the service is paused (ARCHITECTURE §16 "Spend ceiling"): health, the
// user's own data rights (see, change, export, delete, pause and resume their account, withdraw a consent and read
// where each stands) and the admin routes: the two ways back (the settings refresh clears the manual flag, the
// service resume ends the automatic pause at the cost ceiling), the read-only views (the overview, the usage tabs
// including CV statistics, the sources list with its failures, the companies list and export; each audited), the
// Users routes (find, ban, unban, reset and let in an account, and a support profile read for a reason) and the admin
// second-factor routes that let an admin through to those.
// Keys are mux patterns, "METHOD /path".
var pauseAllowlist = map[string]bool{
	"GET /healthz":          true,
	"GET /v1/me":            true,
	"DELETE /v1/me":         true,
	"GET /v1/me/settings":   true,
	"PATCH /v1/me/settings": true,
	"GET /v1/me/export":     true,
	"GET /v1/me/consents":   true,
	"POST /v1/me/pause":     true,
	// Privacy only while paused (maintainer, 2026-12-18): withdrawing a consent is a data right, and the three state
	// reads let the Privacy center show where each consent stands. Granting (the three POSTs) stays paused.
	"DELETE /v1/ai-run/consent":        true,
	"DELETE /v1/tailor/consent":        true,
	"DELETE /v1/cv-statistics/consent": true,
	"GET /v1/ai-run":                   true,
	"GET /v1/tailor":                   true,
	"GET /v1/cv-statistics/consent":    true,
	// The account's own way back is a data right: the service pause never stops a paused person resuming.
	"POST /v1/me/resume":              true,
	"POST /v1/admin/settings/refresh": true,
	// The way back from the automatic pause at the cost ceiling (v1-39): an admin resumes it while it is on.
	"POST /v1/admin/service/resume": true,
	"GET /v1/admin/metrics":         true,
	// The usage dashboard's tabs are read-only twins of the metrics view.
	"GET /v1/admin/usage/operations": true,
	"GET /v1/admin/usage/traffic":    true,
	"GET /v1/admin/usage/product":    true,
	// CV statistics (F15): computed on request and audited, like the tabs.
	"GET /v1/admin/usage/cv-statistics": true,
	// The read-only twin of the metrics view. Its re-run stays closed: a pause stops collection.
	"GET /v1/admin/sources": true,
	// Read-only, and audited like the lists they open from (v1-41). The changes and Check are not on it.
	"GET /v1/admin/companies":                 true,
	"GET /v1/admin/companies/export":          true,
	"GET /v1/admin/sources/{source}/failures": true, // read-only, and audited like the list it opens from
	// Stopping an abusive account matters most when the service is under strain.
	"GET /v1/admin/users":              true,
	"GET /v1/admin/users/suggest":      true,
	"POST /v1/admin/users/{id}/ban":    true,
	"POST /v1/admin/users/{id}/unban":  true,
	"POST /v1/admin/users/{id}/reset":  true,
	"POST /v1/admin/users/{id}/let-in": true,
	// Support reads a profile for a reason and audits it (v1-61, F11); a pause does not stop that.
	"POST /v1/admin/users/{id}/profile": true,
	// The admin routes above need a verified second factor, so the way to present one stays open too: an unverified
	// admin could otherwise not reach the overview or the settings refresh that clear a pause.
	"POST /v1/admin/second-factor/enrol":   true,
	"POST /v1/admin/second-factor/confirm": true,
	"POST /v1/admin/second-factor/verify":  true,
	// The country page figures (v1-64): public aggregates and a cached read, with no account behind them.
	"GET /v1/public/countries": true,
	// The coverage page figures (v1-67): the same, public aggregates and a cached read.
	"GET /v1/public/coverage": true,
}

// KillSwitch answers 503 service_paused to every route outside pauseAllowlist while paused reports true. It never
// reads the caller's role: an admin is paused like everyone else (AGENTS.md: the kill switch applies to everyone).
func KillSwitch(paused func(context.Context) bool) MiddlewareFunc {
	return pauseWhen(paused, func(r *http.Request) bool { return pauseAllowlist[r.Pattern] })
}

// PauseAll is the same switch with no allowlist, for the MCP server: while paused every request gets the 503.
func PauseAll(paused func(context.Context) bool) MiddlewareFunc {
	return pauseWhen(paused, func(*http.Request) bool { return false })
}

func pauseWhen(paused func(context.Context) bool, allowed func(*http.Request) bool) MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if paused == nil || allowed(r) || !paused(r.Context()) {
				next.ServeHTTP(w, r)

				return
			}
			w.Header().Set("Retry-After", pauseRetryAfter)
			writeError(w, http.StatusServiceUnavailable, "service_paused",
				"techlatam is paused. Your account, settings, export and deletion still work.")
		})
	}
}
