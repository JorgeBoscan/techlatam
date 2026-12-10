package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/JorgeBoscan/techlatam/internal/applykit"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/reports"
)

// maxReportBody caps a report or resolve request: a problem or an outcome.
const maxReportBody = 4 << 10

// KitService builds a job's Apply kit. *applykit.Service implements it.
type KitService interface {
	Get(ctx context.Context, userID, jobID uuid.UUID, whyLocale, checklistLang string) (applykit.Kit, error)
}

// ReportsService files and reviews job reports. *reports.Service implements it.
type ReportsService interface {
	File(ctx context.Context, userID, jobID uuid.UUID, problem string) (reports.Filed, error)
	ListGroups(ctx context.Context, open bool) ([]reports.Group, error)
	Resolve(ctx context.Context, adminID, jobID uuid.UUID, outcome string) error
}

// WithApplyKit turns on GET /v1/jobs/{id}/apply-kit.
func WithApplyKit(k KitService) ServerOption { return func(s *Server) { s.kit = k } }

// WithReports turns on the report routes. rulesURL is the link the admin list returns for "Fix with a rule"; ""
// leaves it out.
func WithReports(r ReportsService, rulesURL string) ServerOption {
	return func(s *Server) { s.reports, s.rulesURL = r, rulesURL }
}

// GetJobApplyKit returns the Apply kit. It reads only; nothing is sent to the source.
func (s *Server) GetJobApplyKit(
	w http.ResponseWriter, r *http.Request, jobID openapi_types.UUID, params GetJobApplyKitParams,
) {
	if s.kit == nil {
		notImplemented(w)

		return
	}

	s.jobsCall(w, r, func(id uuid.UUID) (any, error) {
		locale := deref(params.Locale)

		kit, err := s.kit.Get(r.Context(), id, jobID, locale, locale)
		if err != nil {
			return nil, err
		}

		job, ok := toJob(kit.Job)
		if !ok {
			return nil, errors.New("stored source is unreadable")
		}

		return toApplyKit(kit, job), nil
	})
}

func toApplyKit(kit applykit.Kit, job Job) ApplyKit {
	out := ApplyKit{
		Job: job, OfficialUrl: kit.OfficialURL, Checklist: kit.Checklist,
		Meets: kitItems(kit.Meets), ToConfirm: kitItems(kit.ToConfirm),
		Questions: make([]KitQuestion, 0, len(kit.Questions)),
	}

	for _, q := range kit.Questions {
		out.Questions = append(out.Questions, KitQuestion{Label: q.Label, Required: q.Required})
	}

	return out
}

// nonEmpty is s as an optional field: absent when empty.
func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}

func kitItems(in []applykit.Item) []KitItem {
	out := make([]KitItem, 0, len(in))
	for _, it := range in {
		out = append(
			out,
			KitItem{Kind: KitItemKind(it.Kind), Label: it.Label, Value: nonEmpty(it.Value), Level: nonEmpty(it.Level)},
		)
	}

	return out
}

// CreateJobReport stores a report on a job for the caller. The user id comes from the session or token.
func (s *Server) CreateJobReport(w http.ResponseWriter, r *http.Request, jobID openapi_types.UUID) {
	if s.reports == nil {
		notImplemented(w)

		return
	}

	id, ok := auth.FromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")

		return
	}

	var body JobReportCreate
	if !decodeBody(w, r, &body) {
		return
	}

	filed, err := s.reports.File(r.Context(), id.UserID, jobID, string(body.Problem))
	if err != nil {
		writeReportError(w, r, err)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(JobReportFiled{Id: filed.ID, Hidden: filed.Hidden}) // headers are sent
}

// decodeBody reads a small JSON body with no unknown field; false means a 400 was written.
func decodeBody(w http.ResponseWriter, r *http.Request, into any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxReportBody))
	dec.DisallowUnknownFields()

	if dec.Decode(into) != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "The request body is not valid.")

		return false
	}

	return true
}

func writeReportError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, reports.ErrInvalid):
		writeError(w, http.StatusBadRequest, "bad_request", "The problem is not valid.")
	case errors.Is(err, reports.ErrAlreadyReported):
		writeError(w, http.StatusConflict, "already_reported", "You already reported this job.")
	case errors.Is(err, reports.ErrLimit):
		writeError(w, http.StatusTooManyRequests, "rate_limited", "You have sent the most reports allowed today.")
	case errors.Is(err, reports.ErrNoReports):
		writeError(w, http.StatusNotFound, "not_found", "There are no open reports on that job.")
	default:
		writeJobsError(w, r, err)
	}
}

// AdminListReports lists the report groups. It sits under /v1/admin/, so AdminGuard has already let only an
// admin session through; there is no second check here.
func (s *Server) AdminListReports(w http.ResponseWriter, r *http.Request, params AdminListReportsParams) {
	if s.reports == nil {
		notImplemented(w)

		return
	}

	status := AdminListReportsParamsStatusOpen
	if params.Status != nil {
		status = *params.Status
	}

	if !status.Valid() {
		writeError(w, http.StatusBadRequest, "bad_request", "A request parameter is not valid.")

		return
	}

	groups, err := s.reports.ListGroups(r.Context(), status == AdminListReportsParamsStatusOpen)
	if err != nil {
		slog.ErrorContext(r.Context(), "listing report groups failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")

		return
	}

	out := AdminReportList{Groups: make([]AdminReportGroup, 0, len(groups))}
	if s.rulesURL != "" {
		out.RulesUrl = &s.rulesURL
	}

	for _, g := range groups {
		out.Groups = append(out.Groups, toReportGroup(g))
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out) // headers are sent; nothing safe left on failure
}

func toReportGroup(g reports.Group) AdminReportGroup {
	out := AdminReportGroup{
		JobId: g.JobID, Title: g.Title, Company: g.Company, Problem: ReportProblem(g.Problem), Reports: g.Reports,
		FirstReportedAt: g.FirstReportedAt, Status: AdminReportGroupStatus(g.Status), Snapshot: map[string]any{},
	}

	_ = json.Unmarshal(g.Snapshot, &out.Snapshot) // a snapshot this service wrote

	if g.JobNow != nil {
		now := map[string]any{}
		_ = json.Unmarshal(g.JobNow, &now)
		out.JobNow = &now
	}

	return out
}

// AdminResolveReports closes every open report on a job. Under /v1/admin/, so only an admin session reaches it;
// the audit row is written by the service in the same transaction as the update.
func (s *Server) AdminResolveReports(w http.ResponseWriter, r *http.Request, jobID openapi_types.UUID) {
	if s.reports == nil {
		notImplemented(w)

		return
	}

	var body ReportResolve
	if !decodeBody(w, r, &body) {
		return
	}

	admin, _ := auth.FromContext(r.Context())

	if err := s.reports.Resolve(r.Context(), admin.UserID, jobID, string(body.Outcome)); err != nil {
		writeReportError(w, r, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}
