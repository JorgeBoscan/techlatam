package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/settings/github"
)

// maxDetails is the most problems a 422 lists (the contract's maxItems).
const maxDetails = 50

// refreshCooldown is the least time between two settings refreshes by anyone, website or CLI (maintainer decision
// 2026-12-25, docs/DECISIONS.md). It is a security policy, not curated data, and not a setting on purpose: a bad
// settings set must not be able to lock out the refresh that fixes it.
const refreshCooldown = 60 * time.Second

// refreshErrors maps a failure class to its status, code and fixed message.
var refreshErrors = []struct {
	is      error
	status  int
	code    string
	message string
}{
	{settings.ErrTokenMissing, http.StatusBadGateway, "settings_token_missing", "The settings token is missing."},
	{github.ErrTimeout, http.StatusGatewayTimeout, "refresh_timeout", "The refresh took too long."},
	{context.DeadlineExceeded, http.StatusGatewayTimeout, "refresh_timeout", "The refresh took too long."},
	{
		github.ErrAuth,
		http.StatusBadGateway,
		"repo_refused",
		"The data repository refused access. Check the token and the repository.",
	},
	{github.ErrTooLarge, http.StatusBadGateway, "settings_too_large", "The settings set is over the size limits."},
	{
		github.ErrUpstream,
		http.StatusBadGateway,
		"repo_bad_response",
		"The data repository answered in an unexpected way.",
	},
	{settings.ErrFetch, http.StatusBadGateway, "repo_unreachable", "The data repository could not be read."},
}

// SettingsRefresher is the refresh the endpoint runs; *settings.Refresher fits.
type SettingsRefresher interface {
	Run(ctx context.Context, actor settings.Actor) (settings.Result, error)
}

// ServerOption adds a dependency to a Server.
type ServerOption func(*Server)

// LastRefreshFunc is the age of the newest settings refresh attempt (any outcome, any channel), measured on the
// database clock that stamps the audit row, so the server's own clock never feeds the cooldown; false when none.
type LastRefreshFunc func(ctx context.Context) (age time.Duration, found bool, err error)

// refreshGate is what the refresh route needs besides the refresher: the cooldown's lookup and the route's own write
// deadline (zero keeps the server's).
type refreshGate struct {
	last  LastRefreshFunc
	write time.Duration
}

// WithSettingsRefresh turns on POST /v1/admin/settings/refresh. last feeds the global cooldown and is required (a
// nil one would be a refresh with no cooldown, so it panics when the server is built, never on a request). write is
// the route's own write deadline, so a slow refresh still reaches the browser; zero keeps the server's.
func WithSettingsRefresh(r SettingsRefresher, last LastRefreshFunc, write time.Duration) ServerOption {
	return func(s *Server) {
		if last == nil {
			panic("httpapi: WithSettingsRefresh needs a last-refresh lookup, or the route would have no cooldown")
		}
		s.refresh, s.rgate = r, refreshGate{last, write}
	}
}

// refreshWait is how long until the cooldown ends, rounded up to whole seconds (never 0); zero when it has ended.
// A negative age (a database clock jump) waits the whole cooldown, never more.
func refreshWait(age time.Duration) int {
	left := refreshCooldown - age
	if left <= 0 {
		return 0
	}
	return int(math.Ceil(min(left, refreshCooldown).Seconds()))
}

// cooldownRefused answers 429 and reports true when a refresh ran less than refreshCooldown ago. It runs before any
// repo read and writes no audit row. A failed lookup fails closed (500, no detail).
// ponytail: two calls in the same instant both see the old age and both run; the advisory lock serialises them and
// the second reports "unchanged". Add a lock around the check if that ever matters.
func (s *Server) cooldownRefused(w http.ResponseWriter, r *http.Request) bool {
	age, found, err := s.rgate.last(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "settings refresh: the cooldown lookup failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "The refresh could not start. Try again shortly.")
		return true
	}
	if !found {
		return false
	}
	wait := refreshWait(age)
	if wait == 0 {
		return false
	}
	w.Header().Set("Retry-After", strconv.Itoa(wait))
	writeError(w, http.StatusTooManyRequests, "rate_limited",
		"A settings refresh ran less than a minute ago. Try again in a minute.")
	return true
}

// RefreshSettings fetches, validates and activates the settings set (FR-017).
// The route sits under /v1/admin/, so AdminGuard (auth.RequireAdmin) has
// already let only an admin session through; there is no second check here.
// The audit row is written by the refresh itself, on every outcome. Nothing in
// an error body comes from the error text: it can carry a token or a value
// from a file.
func (s *Server) RefreshSettings(w http.ResponseWriter, r *http.Request) {
	if s.refresh == nil {
		notImplemented(w)
		return
	}
	if s.cooldownRefused(w, r) {
		return
	}
	if s.rgate.write > 0 {
		// A writer without deadline support (a test recorder) keeps the server's limit, so the error is ignored.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(s.rgate.write))
	}
	id, _ := auth.FromContext(r.Context())
	res, err := s.refresh.Run(r.Context(), settings.Actor{UserID: id.UserID.String()})
	if err != nil {
		writeRefreshError(w, err)
		return
	}
	body := SettingsRefreshResult{
		Outcome: SettingsRefreshResultOutcome(res.Outcome), Origin: res.Origin, Files: res.Files,
		JobsSkipped: res.JobsSkipped, JobsUnskipped: res.JobsUnskipped, UnusedJobIds: res.UnusedJobIDs,
	}
	if body.UnusedJobIds == nil {
		body.UnusedJobIds = []string{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body) // a fixed struct; the status is already sent
}

func writeRefreshError(w http.ResponseWriter, err error) {
	var verr *settings.ValidationError
	if errors.As(err, &verr) {
		writeInvalidSet(w, verr)
		return
	}
	for _, e := range refreshErrors {
		if errors.Is(err, e.is) {
			writeError(w, e.status, e.code, e.message+" The active settings are unchanged.")
			return
		}
	}
	writeError(
		w,
		http.StatusInternalServerError,
		"refresh_failed",
		"The refresh failed. The active settings are unchanged.",
	)
}

func writeInvalidSet(w http.ResponseWriter, verr *settings.ValidationError) {
	body := Error{}
	body.Error.Code = "settings_invalid"
	body.Error.Message = "The settings files are not valid. The active settings are unchanged."
	details := make([]struct {
		File string `json:"file"`
		Path string `json:"path"`
		Rule string `json:"rule"`
	}, 0, min(len(verr.Problems), maxDetails))
	for _, p := range verr.Problems[:min(len(verr.Problems), maxDetails)] {
		details = append(details, struct {
			File string `json:"file"`
			Path string `json:"path"`
			Rule string `json:"rule"`
		}{p.File, p.Path, p.Rule})
	}
	body.Error.Details = &details
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(body)
}
