package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// deleteMePattern is the one route a deleted account's still-valid token may call: the retry that finishes a
// deletion whose identity step failed.
const deleteMePattern = "DELETE /v1/me"

const bearerPrefix = "bearer "

const suspendedMessage = "This account is suspended."

// waitlistAllowed are the only routes a waitlisted account may call (spec FR-005): enough for the website to show
// its waitlist screen, and to delete the account (an account right; v0-19).
var waitlistAllowed = map[string]bool{"GET /v1/me": true, deleteMePattern: true}

// bannedAllowed are the routes a banned account may still call. None: a ban refuses every route. Whether a banned
// person may still export or delete their account (GET/DELETE /v1/me) is an open product question; the answer is
// one line here, e.g. "GET /v1/me": true, deleteMePattern: true.
var bannedAllowed = map[string]bool{}

// pausedAllowed are the only routes a paused account may call (F21, the maintainer's decision (c) of 2026-12-18): its
// own data rights and the way back. That is the account and its settings, the data export, deletion, the consents the
// Privacy center shows (the list, the AI run, tailoring and CV statistics states, and granting and withdrawing each),
// pause (a no-op)
// and resume. Everything else, the admin routes included, and every MCP request answers 403 account_inactive. Adding
// a route here is a product decision: the route-walk test in internal/httpapi lists the expected set again.
var pausedAllowed = map[string]bool{
	"GET /v1/me":                       true,
	deleteMePattern:                    true,
	"GET /v1/me/settings":              true,
	"PATCH /v1/me/settings":            true,
	"GET /v1/me/export":                true,
	"GET /v1/me/consents":              true,
	"GET /v1/ai-run":                   true,
	"GET /v1/tailor":                   true,
	"POST /v1/ai-run/consent":          true,
	"DELETE /v1/ai-run/consent":        true,
	"POST /v1/tailor/consent":          true,
	"DELETE /v1/tailor/consent":        true,
	"GET /v1/cv-statistics/consent":    true,
	"POST /v1/cv-statistics/consent":   true,
	"DELETE /v1/cv-statistics/consent": true,
	"POST /v1/me/pause":                true,
	"POST /v1/me/resume":               true,
}

// ErrIncompleteConfig means Middleware was built without a part it needs.
var ErrIncompleteConfig = errors.New("auth middleware: verifier, admins, accounts and log are all required")

// accountResolver finds or creates the account for verified claims.
// *Accounts is the only production implementation.
type accountResolver interface {
	Resolve(ctx context.Context, c Claims) (store.User, error)
}

// Config wires the middleware.
type Config struct {
	Verifier Verifier
	Admins   AdminSource
	Accounts *Accounts
	Public   map[string]bool // r.Pattern values that need no sign-in, e.g. "GET /healthz"
	Log      *slog.Logger
	// Activity stamps users.last_web_active_at for website sessions (the weekly-active figure). Nil: no stamp.
	Activity WebActivity
}

type authenticator struct {
	verifier Verifier
	admins   AdminSource
	accounts accountResolver
	public   map[string]bool
	log      *slog.Logger
	activity WebActivity // optional
	touched  *stampGate  // a stamp is sent at most once per webActivityGate per account in this process
}

// Middleware turns a bearer token into an Identity in the request context, or
// refuses the request. Every failure path ends in a response, never in next.
// It refuses at construction when a required part is nil, so a wiring mistake
// stops startup instead of panicking on the first request.
func Middleware(cfg Config) (func(http.Handler) http.Handler, error) {
	if cfg.Verifier == nil || cfg.Admins == nil || cfg.Accounts == nil || cfg.Log == nil {
		return nil, ErrIncompleteConfig
	}

	a := newAuthenticator(cfg.Verifier, cfg.Admins, cfg.Accounts, cfg.Public, cfg.Log)
	a.activity = cfg.Activity
	a.touched = newStampGate(webActivityGate, time.Now)

	return a.middleware, nil
}

func newAuthenticator(v Verifier, ad AdminSource, ac accountResolver, public map[string]bool, log *slog.Logger,
) *authenticator {
	return &authenticator{verifier: v, admins: ad, accounts: ac, public: public, log: log}
}

func (a *authenticator) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.public[r.Pattern] {
			next.ServeHTTP(w, r)

			return
		}

		id, user, ok := a.authenticate(w, r)
		if !ok {
			return
		}

		if !id.Deleted && !statusAllows(w, id.Status, r.Pattern) {
			return
		}

		a.touchWebActivity(r.Context(), id)

		ctx := WithIdentity(r.Context(), id)
		if !id.Deleted {
			ctx = WithUser(ctx, user)
		}

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// touchWebActivity stamps a website session's account. Only a session counts: a personal access token is MCP
// activity (api_tokens.last_used_at), and a deleted account has nothing to stamp. A failure is a warning with no
// user and no claim in it, and never fails the request.
// The statement writes at most once an hour; the gate keeps a busy session from sending it on every request.
func (a *authenticator) touchWebActivity(ctx context.Context, id Identity) {
	if a.activity == nil || id.Method != MethodSession || id.Deleted {
		return
	}

	if !a.touched.allow(id.UserID) {
		return
	}

	if err := a.activity.TouchWebActivity(ctx, toPG(id.UserID)); err != nil {
		a.touched.forget(id.UserID)
		a.log.WarnContext(ctx, "web activity not recorded")
	}
}

// authenticate writes the refusal itself and returns false when it fails. The users row it read comes back too.
func (a *authenticator) authenticate(w http.ResponseWriter, r *http.Request) (Identity, store.User, bool) {
	ctx := r.Context()

	token, ok := bearerToken(r.Header.Get("Authorization"))
	if !ok {
		unauthorized(w)

		return Identity{}, store.User{}, false
	}

	claims, err := a.verifier.Verify(ctx, token)
	if err != nil {
		// The reason says which check failed; verifiers keep values out of it.
		a.log.DebugContext(ctx, "token refused", "reason", err.Error())

		if errors.Is(err, ErrUnavailable) {
			w.Header().Set("Retry-After", "30")
			writeError(w, http.StatusServiceUnavailable, "auth_unavailable", "Sign-in is temporarily unavailable.")
		} else {
			unauthorized(w)
		}

		return Identity{}, store.User{}, false
	}

	u, err := a.accounts.Resolve(ctx, claims)
	if errors.Is(err, ErrAccountDeleted) && r.Pattern == deleteMePattern {
		// The data is gone; the caller is retrying the identity step. No UserID, no admin, no email.
		return Identity{Subject: claims.Subject, Username: claims.Username, Method: MethodSession, Deleted: true},
			store.User{}, true
	}

	if err != nil {
		a.refuseAccount(w, r, err)

		return Identity{}, store.User{}, false
	}

	return Identity{
		UserID:      toUUID(u.ID),
		Subject:     claims.Subject,
		Username:    claims.Username,
		ExternalID:  claims.ExternalID,
		SessionID:   claims.SessionID,
		DisplayName: claims.Name,
		Method:      MethodSession,
		Admin:       a.isAdmin(ctx, claims),
		Status:      Status(u.Status),
	}, u, true
}

func (a *authenticator) refuseAccount(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrAccountConflict) {
		writeError(w, http.StatusConflict, "account_conflict", "This email is already used by another account.")

		return
	}

	if errors.Is(err, ErrAccountSuspended) {
		writeError(w, http.StatusForbidden, "account_suspended", suspendedMessage)

		return
	}

	if errors.Is(err, ErrAccountDeleted) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "account_deleted", "This account was deleted.")

		return
	}

	if errors.Is(err, ErrNoEmail) {
		a.log.DebugContext(r.Context(), "token refused", "reason", err.Error())
		unauthorized(w)

		return
	}

	a.log.ErrorContext(r.Context(), "resolve account failed", "err", err)
	writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
}

// isAdmin needs a verified email and the AdminSource's yes; a source error is no.
func (a *authenticator) isAdmin(ctx context.Context, c Claims) bool {
	if !c.EmailVerified {
		return false
	}

	admin, err := a.admins.IsAdmin(ctx, c)
	if err != nil {
		a.log.WarnContext(ctx, "admin check failed; treating as not admin")

		return false
	}

	return admin
}

// statusAllows applies the account status rules; it writes the refusal itself.
func statusAllows(w http.ResponseWriter, s Status, pattern string) bool {
	switch s {
	case StatusActive:
		return true
	case StatusWaitlist:
		if waitlistAllowed[pattern] {
			return true
		}

		writeError(w, http.StatusForbidden, "waitlisted", "Your account is on the waitlist.")
	case StatusPaused:
		if pausedAllowed[pattern] {
			return true
		}

		writeError(w, http.StatusForbidden, "account_inactive", "This account is paused.")
	case StatusBanned:
		if bannedAllowed[pattern] {
			return true
		}

		writeError(w, http.StatusForbidden, "account_suspended", suspendedMessage)
	default: // deleted, or anything unknown: closed
		writeError(w, http.StatusForbidden, "account_inactive", "This account is not active.")
	}

	return false
}

// bearerToken extracts the token from "Bearer <token>" (scheme is case-insensitive).
func bearerToken(h string) (string, bool) {
	if len(h) <= len(bearerPrefix) || !strings.EqualFold(h[:len(bearerPrefix)], bearerPrefix) {
		return "", false
	}

	t := strings.TrimSpace(h[len(bearerPrefix):])

	return t, t != ""
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")
}
