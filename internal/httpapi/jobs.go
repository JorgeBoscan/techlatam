package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
)

// Limits of the Job schema (api/openapi.yaml). Third-party text is sanitized when it is ingested; this is the
// last guard on what leaves the API.
const (
	maxTitleRunes   = 300
	maxCompanyRunes = 200
	maxSummaryRunes = 500
)

// JobsService is what the job routes call. *jobs.Service implements it.
type JobsService interface {
	List(ctx context.Context, userID uuid.UUID, q jobs.Query) (jobs.Page, error)
	Get(ctx context.Context, userID uuid.UUID, jobID uuid.UUID, locale string) (jobs.Item, error)
}

// ListJobs returns the user's ranked list. Only the filters the job data supports are applied; the contract's
// description of this route lists which.
func (s *Server) ListJobs(w http.ResponseWriter, r *http.Request, params ListJobsParams) {
	s.jobsCall(w, r, func(id uuid.UUID) (any, error) {
		page, err := s.jobs.List(r.Context(), id, jobsQuery(params))
		if err != nil {
			return nil, err
		}

		out := ListJobs200JSONResponse{Jobs: make([]Job, 0, len(page.Items))}

		for _, item := range page.Items {
			if job, ok := toJob(item); ok { // an item with an unreadable source is left out, never sent without one
				out.Jobs = append(out.Jobs, job)
			}
		}

		if page.NextCursor != "" {
			out.NextCursor = &page.NextCursor
		}

		return out, nil
	})
}

// GetJob returns one job with the same analysis the list gives it.
func (s *Server) GetJob(w http.ResponseWriter, r *http.Request, jobID openapi_types.UUID, params GetJobParams) {
	s.jobsCall(w, r, func(id uuid.UUID) (any, error) {
		item, err := s.jobs.Get(r.Context(), id, jobID, deref(params.Locale))
		if err != nil {
			return nil, err
		}

		job, ok := toJob(item)
		if !ok {
			return nil, errors.New("stored source is unreadable")
		}

		return job, nil
	})
}

func (s *Server) jobsCall(w http.ResponseWriter, r *http.Request, call func(uuid.UUID) (any, error)) {
	w.Header().Set("Cache-Control", "no-store") // a per-person ranking

	id, ok := auth.FromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")

		return
	}

	out, err := call(id.UserID)
	if err != nil {
		writeJobsError(w, r, err)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(out) // headers are sent; nothing safe left on failure
}

func writeJobsError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, jobs.ErrProfileRequired):
		writeError(w, http.StatusConflict, "profile_required", "Save a profile first.")
	case errors.Is(err, jobs.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "There is no such job.")
	case errors.Is(err, jobs.ErrBadCursor):
		writeError(w, http.StatusBadRequest, "bad_request", "A request parameter is not valid.")
	case errors.Is(err, jobs.ErrScoringUnavailable):
		slog.ErrorContext(r.Context(), "jobs cannot be ranked", "err", err) // names the settings problem, no user data
		writeError(w, http.StatusServiceUnavailable, "scoring_unavailable", "Job ranking is unavailable right now.")
	default:
		slog.ErrorContext(r.Context(), "jobs request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

// jobsQuery maps the request's parameters to the filters the service applies.
func jobsQuery(p ListJobsParams) jobs.Query {
	q := jobs.Query{MinSalary: p.MinSalary, Locale: deref(p.Locale)}

	if p.Limit != nil {
		q.Limit = *p.Limit
	}

	if p.Cursor != nil {
		q.Cursor = *p.Cursor
	}

	if p.Q != nil {
		q.Q = *p.Q
	}

	if p.Sort != nil {
		q.Sort = string(*p.Sort)
	}

	if p.Status != nil {
		q.Status = string(*p.Status)
	}

	if p.WorkMode != nil {
		q.WorkModes = *p.WorkMode
	}

	if p.Seniority != nil {
		q.Seniorities = *p.Seniority
	}

	return q
}

// toJob maps a ranked item to the contract's Job. ok is false when the stored source cannot be read.
func toJob(it jobs.Item) (Job, bool) {
	var src Source
	if json.Unmarshal(it.Source, &src) != nil || src.Name == "" || src.Url == "" {
		return Job{}, false
	}

	breakdown := make(map[string]float32, len(it.Analysis.Components))
	for _, c := range it.Analysis.Components {
		breakdown[c.Key] = float32(c.Points)
	}

	job := Job{
		Id:      it.ID,
		Title:   truncateRunes(it.Title, maxTitleRunes),
		Company: truncateRunes(it.Company, maxCompanyRunes),
		Source:  src,
		Analysis: &Analysis{
			Score: it.Analysis.Score, Breakdown: breakdown, Confidence: it.Analysis.Confidence, Why: it.Analysis.Why,
		},
	}

	if it.Summary != "" {
		summary := truncateRunes(it.Summary, maxSummaryRunes)
		job.Summary = &summary
	}

	if it.Status != nil && validApplicationStatus(*it.Status) {
		status := ApplicationStatus(*it.Status)
		job.Status = &status
	}

	return job, true
}

func validApplicationStatus(s string) bool {
	switch ApplicationStatus(s) {
	case ApplicationStatusSaved, ApplicationStatusApplied, ApplicationStatusInterview, ApplicationStatusOffer,
		ApplicationStatusClosed:
		return true
	}

	return false
}

func truncateRunes(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit])
	}

	return s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
