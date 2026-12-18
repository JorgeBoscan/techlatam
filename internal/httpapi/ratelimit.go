package httpapi

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/ratelimit"
)

// rateLimitedMessage is the static text of the 429: nothing from the request goes into it.
const rateLimitedMessage = "Too many requests. Try again in a minute."

// Limits counts every signed-in call per user per clock minute (UTC) and answers 429 `rate_limited` with Retry-After
// to the call over the limit (ARCHITECTURE §10 "Limits"). It runs after authentication, so the Identity is known; a
// request with none (a public route) is not counted. The limit comes from policy.For: that is the only place a role
// skips it, and an Identity of a personal token is never admin (auth.WithIdentity), so a token is always limited. A
// store error answers 500 and the call does not go through (fail closed). limiter must not be nil.
func Limits(policy limits.Policy, limiter *ratelimit.Limiter) MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := auth.FromContext(r.Context())
			if !ok || id.Deleted || id.UserID == uuid.Nil { // nothing to key on: a retried account deletion
				next.ServeHTTP(w, r)

				return
			}

			limit := policy.For(id.Admin).APICallsPerMinute

			granted, retryAfter, err := limiter.Take(
				r.Context(), ratelimit.APICalls, id.UserID, id.UserID, time.Minute, 1, limit,
			)
			if err != nil {
				slog.ErrorContext(r.Context(), "api rate limit: the counter store failed", "err", err)
				writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")

				return
			}

			if granted == 0 {
				w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter/time.Second)))
				writeError(w, http.StatusTooManyRequests, "rate_limited", rateLimitedMessage)

				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
