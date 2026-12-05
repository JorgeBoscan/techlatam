package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/settings/github"
)

// maxDetails is the most problems a 422 lists (the contract's maxItems).
const maxDetails = 50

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

// WithSettingsRefresh turns on POST /v1/admin/settings/refresh.
func WithSettingsRefresh(r SettingsRefresher) ServerOption {
	return func(s *Server) { s.refresh = r }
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
