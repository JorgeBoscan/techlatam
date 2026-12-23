package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/match"
)

// Limits of the Job schema (api/openapi.yaml). Third-party text is sanitized when it is ingested; this is the
// last guard on what leaves the API.
const (
	maxTitleRunes    = 300
	maxCompanyRunes  = 200
	maxSummaryRunes  = 500
	maxLocationRunes = 200

	maxSeniorityRunes = 200
	maxStatusBody     = 4 << 10 // a status and a 500-character reason
)

// analysisComponent and analysisSkills are the generated Analysis's inline types, named so they can be built.
type (
	analysisComponent = struct {
		Key    string                  `json:"key"`
		Max    int                     `json:"max"`
		Points int                     `json:"points"`
		State  AnalysisComponentsState `json:"state"`
	}
	analysisSkills = struct {
		Matched int      `json:"matched"`
		Missing []string `json:"missing"`
		Total   int      `json:"total"`
	}
)

// JobsService is what the job routes call. *jobs.Service implements it.
type JobsService interface {
	List(ctx context.Context, userID uuid.UUID, q jobs.Query) (jobs.Page, error)
	Get(ctx context.Context, userID uuid.UUID, jobID uuid.UUID, locale string) (jobs.Item, error)
	SetStatus(ctx context.Context, userID, jobID uuid.UUID, status string, reason *string) error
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

		out.Total = &page.Total
		out.Counts = &struct {
			All   int `json:"all"`
			New   int `json:"new"`
			Saved int `json:"saved"`
		}{All: page.Counts.All, New: page.Counts.New, Saved: page.Counts.Saved}
		out.UpdatedAt = page.UpdatedAt

		if page.Country != "" {
			out.Country = &page.Country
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

		addConverted(&job, item.Converted)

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
	q := jobs.Query{MinSalary: p.MinSalary, HasSalary: deref(p.HasSalary), Locale: deref(p.Locale)}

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

	for _, st := range deref2(p.ApplicationStatus) {
		q.ApplicationStatuses = append(q.ApplicationStatuses, string(st))
	}

	if p.WorkMode != nil {
		q.WorkModes = *p.WorkMode
	}

	if p.Seniority != nil {
		q.Seniorities = *p.Seniority
	}

	if p.RoleFamily != nil {
		q.RoleFamilies = *p.RoleFamily
	}

	return q
}

// toJob maps a ranked item to the contract's Job. ok is false when the stored source cannot be read.
func toJob(it jobs.Item) (Job, bool) {
	var src Source
	if json.Unmarshal(it.Source, &src) != nil || src.Name == "" || src.Url == "" {
		return Job{}, false
	}

	job := Job{
		Id:       it.ID,
		Title:    truncateRunes(it.Title, maxTitleRunes),
		Company:  truncateRunes(it.Company, maxCompanyRunes),
		Source:   src,
		Analysis: toAnalysis(it.Analysis),
	}

	addFacts(&job, it)

	if it.Location != "" {
		location := truncateRunes(it.Location, maxLocationRunes)
		job.Location = &location
	}
	if it.Summary != "" {
		summary := truncateRunes(it.Summary, maxSummaryRunes)
		job.Summary = &summary
	}

	if it.Status != nil && validApplicationStatus(*it.Status) {
		status := ApplicationStatus(*it.Status)
		job.Status = &status
	}

	if it.Reason != "" {
		job.DiscardReason = &it.Reason
	}

	job.ReportedAt = it.ReportedAt

	return job, true
}

// toAnalysis maps the scorer's answer to analysis.v1: the breakdown and its maxima, the six components with
// their state, and the skills summary when the job lists required skills.
func toAnalysis(a match.Analysis) *Analysis {
	breakdown := make(map[string]float32, len(a.Components))
	breakdownMax := make(map[string]int, len(a.Components))
	components := make([]analysisComponent, len(a.Components))

	for i, c := range a.Components {
		breakdown[c.Key], breakdownMax[c.Key] = float32(c.Points), c.Max
		components[i] = analysisComponent{
			Key:    c.Key,
			Max:    c.Max,
			Points: c.Points,
			State:  AnalysisComponentsState(c.State),
		}
	}

	out := &Analysis{
		Score: a.Score, Breakdown: breakdown, BreakdownMax: &breakdownMax, Components: &components,
		Confidence: a.Confidence, Why: a.Why,
	}

	if a.Skills != nil {
		missing := append([]string{}, a.Skills.Missing...)
		out.Skills = &analysisSkills{Matched: a.Skills.Matched, Total: a.Skills.Total, Missing: missing}
	}

	return out
}

// addFacts copies the stored parse into the job's facts; each one is left out when unknown.
func addFacts(job *Job, it jobs.Item) {
	if m := JobWorkMode(it.Features.WorkMode.Value); slices.Contains([]JobWorkMode{"remote", "hybrid", "onsite"}, m) {
		job.WorkMode = &m
	}

	if v := it.Features.Seniority.Value; v != "" && v != "unknown" {
		v = truncateRunes(v, maxSeniorityRunes)
		job.Seniority = &v
	}

	if e := JobEligibility(it.Eligibility); slices.Contains([]JobEligibility{"eligible", "restricted", "unknown"}, e) {
		job.Eligibility = &e
	}

	if sal := it.Features.Salary; sal.Min != nil || sal.Max != nil {
		basis := JobSalaryBasis(cmp.Or(sal.Basis, "unknown"))
		job.Salary = zeroOf(job.Salary) // the generated type is anonymous, so it cannot be named here
		job.Salary.Basis, job.Salary.Currency, job.Salary.Min, job.Salary.Max = &basis, sal.Currency, f32(
			sal.Min,
		), f32(
			sal.Max,
		)
		job.Salary.Period = JobSalaryPeriod(sal.Period)
	}

	fromTitle := it.Features.SeniorityFromTitle()
	job.SeniorityFromTitle = &fromTitle

	addPosting(job, it.Facts())
}

// zeroOf is a pointer to a new zero value of the type p points to; it names the generated anonymous struct types.
func zeroOf[T any](*T) *T { return new(T) }

// addConverted adds the converted salary under the published one; getJob only, never a list item or an MCP output.
func addConverted(job *Job, c *jobs.Converted) {
	if c == nil || job.Salary == nil {
		return
	}

	job.Salary.Converted = zeroOf(job.Salary.Converted)
	job.Salary.Converted.Currency, job.Salary.Converted.Min, job.Salary.Converted.Max = c.Currency, f32(
		c.Min,
	), f32(
		c.Max,
	)
	job.Salary.Converted.Period = JobSalaryConvertedPeriod(c.Period)
	job.Salary.Converted.RateDate = openapi_types.Date{Time: c.RateDate}
}

// addPosting copies the facts both the API and the MCP tools return (jobs.Facts).
func addPosting(job *Job, facts jobs.Facts) {
	job.PostedAt = facts.PostedAt
	job.SkillsRequired, job.SkillsNiceToHave = &facts.SkillsRequired, &facts.SkillsNiceToHave

	langs := make([]JobLanguage, 0, len(facts.Languages))
	for _, l := range facts.Languages {
		lang := JobLanguage{Lang: l.Lang, Required: l.Required}
		if l.Level != "" {
			level := JobLanguageLevel(l.Level)
			lang.Level = &level
		}

		langs = append(langs, lang)
	}

	job.Languages = &langs
	job.HiringModel = &JobHiringModel{
		Engagement: JobHiringModelEngagement(facts.HiringModel.Engagement), Eor: facts.HiringModel.EOR,
		PayCurrency: facts.HiringModel.PayCurrency,
	}

	employment := JobEmploymentType(facts.EmploymentType)
	job.EmploymentType = &employment
	job.RoleFamily = &facts.RoleFamily
}

func f32(v *float64) *float32 {
	if v == nil {
		return nil
	}

	out := float32(*v)

	return &out
}

// UpdateJobStatus sets the caller's own status for a job. The user id comes from the session or token, never
// from the request.
func (s *Server) UpdateJobStatus(w http.ResponseWriter, r *http.Request, jobID openapi_types.UUID) {
	id, ok := auth.FromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")

		return
	}

	var body UpdateJobStatusJSONBody

	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxStatusBody))
	dec.DisallowUnknownFields()

	if dec.Decode(&body) != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "The request body is not valid.")

		return
	}

	if err := s.jobs.SetStatus(r.Context(), id.UserID, jobID, string(body.Status), (*string)(body.Reason)); err != nil {
		if errors.Is(err, jobs.ErrInvalidStatus) {
			writeError(w, http.StatusBadRequest, "bad_request", "The status is not valid.")

			return
		}

		if errors.Is(err, jobs.ErrInvalidReason) {
			writeError(w, http.StatusBadRequest, "bad_request",
				"A discarded job needs a reason: one of "+strings.Join(jobs.DiscardReasons, ", ")+".")

			return
		}

		writeJobsError(w, r, err)

		return
	}

	now := time.Now().UTC()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(UpdateJobStatus200JSONResponse{Id: jobID, Status: body.Status, UpdatedAt: &now})
}

func validApplicationStatus(s string) bool {
	switch ApplicationStatus(s) {
	case ApplicationStatusNew, ApplicationStatusSaved, ApplicationStatusApplied, ApplicationStatusInterview,
		ApplicationStatusOffer, ApplicationStatusRejected, ApplicationStatusDiscarded:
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

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}

	return *p
}

func deref2[T any](s *[]T) []T {
	if s == nil {
		return nil
	}

	return *s
}
