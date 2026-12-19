package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/companiesadmin"
)

// maxCompanyBody caps a request body of the Companies routes: a name, a site key and a board id.
const maxCompanyBody = 4 << 10

// AdminCompaniesService is what the admin Companies routes call. *companiesadmin.Service implements it.
type AdminCompaniesService interface {
	List(ctx context.Context, admin uuid.UUID) (companiesadmin.Companies, error)
	Add(ctx context.Context, admin uuid.UUID, name, site, board string) (companiesadmin.Company, error)
	Activate(ctx context.Context, admin uuid.UUID, site, board string) (companiesadmin.Company, error)
	Disable(ctx context.Context, admin uuid.UUID, site, board string) (companiesadmin.Company, error)
	Check(ctx context.Context, admin uuid.UUID, site, board string) (*time.Time, error)
	SetSourceEnabled(
		ctx context.Context,
		admin uuid.UUID,
		site string,
		enabled bool,
	) (companiesadmin.SourceState, error)
	Export(ctx context.Context, admin uuid.UUID) ([]byte, error)
}

// WithAdminCompanies turns on the admin Companies routes and PUT /v1/admin/sources/{source}/enabled.
func WithAdminCompanies(svc AdminCompaniesService) ServerOption {
	return func(s *Server) { s.companies = svc }
}

// adminCall is the start of every Companies handler: the service must be wired, and the caller is the verified admin
// (the route sits under /v1/admin/, so AdminGuard has already let only an admin session through).
func (s *Server) adminCall(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	if s.companies == nil {
		notImplemented(w)

		return uuid.Nil, false
	}

	id, _ := auth.FromContext(r.Context())

	return id.UserID, true
}

// ListAdminCompanies serves the page: every ATS company with its status, counts and pending state.
func (s *Server) ListAdminCompanies(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.adminCall(w, r)
	if !ok {
		return
	}

	page, err := s.companies.List(r.Context(), admin)
	if err != nil {
		writeCompaniesError(w, r, err)

		return
	}

	writeJSON(w, adminCompaniesBody(page))
}

// AddAdminCompany adds a company as a pending change.
func (s *Server) AddAdminCompany(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.adminCall(w, r)
	if !ok {
		return
	}

	var body AdminCompanyAdd

	if !decodeCompanyBody(w, r, &body) {
		return
	}

	row, err := s.companies.Add(r.Context(), admin, body.Name, body.Source, body.Board)
	if err != nil {
		writeCompaniesError(w, r, err)

		return
	}

	writeJSONStatus(w, http.StatusCreated, adminCompanyBody(row))
}

// ActivateAdminCompany makes a known company active as a pending change.
func (s *Server) ActivateAdminCompany(w http.ResponseWriter, r *http.Request, source, board string) {
	if s.companies == nil {
		notImplemented(w)

		return
	}

	changeCompany(w, r, source, board, s.companies.Activate)
}

// DisableAdminCompany switches a known company off as a pending change.
func (s *Server) DisableAdminCompany(w http.ResponseWriter, r *http.Request, source, board string) {
	if s.companies == nil {
		notImplemented(w)

		return
	}

	changeCompany(w, r, source, board, s.companies.Disable)
}

// changeCompany is Activate and Disable: one company, answered with its row.
func changeCompany(
	w http.ResponseWriter, r *http.Request, source, board string,
	act func(context.Context, uuid.UUID, string, string) (companiesadmin.Company, error),
) {
	id, _ := auth.FromContext(r.Context())

	row, err := act(r.Context(), id.UserID, source, board)
	if err != nil {
		writeCompaniesError(w, r, err)

		return
	}

	writeJSON(w, adminCompanyBody(row))
}

// CheckAdminCompany fetches one company now.
func (s *Server) CheckAdminCompany(w http.ResponseWriter, r *http.Request, source, board string) {
	admin, ok := s.adminCall(w, r)
	if !ok {
		return
	}

	next, err := s.companies.Check(r.Context(), admin, source, board)
	if err != nil {
		writeCompaniesError(w, r, err)

		return
	}

	writeJSONStatus(w, http.StatusAccepted, AdminCompanyCheck{Source: source, Board: board, NextCheckAt: next})
}

// ExportAdminCompanies serves the pending changes as a YAML download.
func (s *Server) ExportAdminCompanies(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.adminCall(w, r)
	if !ok {
		return
	}

	raw, err := s.companies.Export(r.Context(), admin)
	if err != nil {
		writeCompaniesError(w, r, err)

		return
	}

	w.Header().Set("Content-Type", "application/yaml")
	w.Header().Set("Content-Disposition",
		`attachment; filename="techlatam-pending-`+time.Now().UTC().Format(time.DateOnly)+`.yaml"`)
	_, _ = w.Write(raw) // the status is already sent; a broken connection has nobody to tell
}

// SetAdminSourceEnabled switches one configured source on or off as a pending change, through the companies service.
func (s *Server) SetAdminSourceEnabled(w http.ResponseWriter, r *http.Request, source string) {
	admin, ok := s.adminCall(w, r)
	if !ok {
		return
	}

	var body AdminSourceEnabledRequest

	if !decodeCompanyBody(w, r, &body) {
		return
	}

	got, err := s.companies.SetSourceEnabled(r.Context(), admin, source, body.Enabled)
	if err != nil {
		writeCompaniesError(w, r, err)

		return
	}

	// The row shows what the switch changed; the run and the cooldown are the list's to give (null here).
	writeJSON(w, AdminSourceStatus{Source: got.Source, Enabled: got.Enabled, Note: noteBody(got.Note)})
}

// decodeCompanyBody reads one JSON object with no unknown field, or answers 400 `invalid` and says so.
func decodeCompanyBody(w http.ResponseWriter, r *http.Request, into any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCompanyBody))
	dec.DisallowUnknownFields()

	if dec.Decode(into) != nil {
		writeInvalidField(w, "")

		return false
	}

	return true
}

// writeInvalidField answers 400 `invalid`, naming the field as a JSON pointer (none: the body as a whole).
func writeInvalidField(w http.ResponseWriter, field string) {
	body := Error{}
	body.Error.Code = "invalid"
	body.Error.Message = "A field is not valid."

	if field != "" {
		body.Error.Fields = &[]string{"/" + field}
	}

	writeJSONStatus(w, http.StatusBadRequest, body)
}

func writeCompaniesError(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *companiesadmin.InvalidError

	var conflict *companiesadmin.ConflictError

	switch {
	case errors.As(err, &invalid):
		writeInvalidField(w, invalid.Field)
	case errors.Is(err, companiesadmin.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "There is no such company or source.")
	case errors.Is(err, companiesadmin.ErrExists):
		writeError(w, http.StatusConflict, "exists", "That company already exists.")
	case errors.Is(err, companiesadmin.ErrHostSite):
		writeError(w, http.StatusUnprocessableEntity, "host_site",
			"That job site names hosts as company ids, so it cannot be changed from here.")
	case errors.Is(err, companiesadmin.ErrMultiMatch):
		writeError(w, http.StatusUnprocessableEntity, "multi_match",
			"This company matches several entries; disable it in the data repo.")
	case errors.As(err, &conflict):
		writeJSONStatus(w, http.StatusConflict, AdminCompanyCheckConflict{
			Error:       AdminCompanyCheckConflictErrorConflict,
			Reason:      AdminCompanyCheckConflictReason(conflict.Reason),
			NextCheckAt: conflict.NextAt,
		})
	case errors.Is(err, companiesadmin.ErrUnavailable):
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusServiceUnavailable, "unavailable", "The run could not be started. Try again later.")
	default:
		slog.ErrorContext(r.Context(), "admin companies failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

func adminCompaniesBody(page companiesadmin.Companies) AdminCompanies {
	out := AdminCompanies{
		GeneratedAt: page.GeneratedAt, CooldownHours: page.CooldownHours, PendingCount: page.PendingCount,
		Tiles: AdminCompanyTiles{
			Active: page.Tiles.Active, AtsCount: page.Tiles.ATSCount,
			Discovered: page.Tiles.Discovered, Failing: page.Tiles.Failing,
		},
		Companies: make([]AdminCompany, 0, len(page.Companies)),
	}

	for _, c := range page.Companies {
		out.Companies = append(out.Companies, adminCompanyBody(c))
	}

	return out
}

func adminCompanyBody(c companiesadmin.Company) AdminCompany {
	out := AdminCompany{
		Name: c.Name, Source: c.Source, Board: c.Board, Origin: AdminCompanyOrigin(c.Origin),
		Status: AdminCompanyStatus(c.Status), LastOkAt: c.LastOKAt, JobsTotal: c.JobsTotal, JobsLatam: c.JobsLatam,
		Pending: c.Pending, NextCheckAt: c.NextCheckAt,
	}

	if c.Check != nil {
		out.Check = &struct {
			RequestedAt time.Time              `json:"requested_at"`
			State       AdminCompanyCheckState `json:"state"`
		}{RequestedAt: c.Check.RequestedAt, State: AdminCompanyCheckState(c.Check.State)}
	}

	return out
}
