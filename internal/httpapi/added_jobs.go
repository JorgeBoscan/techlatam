package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/addedjobs"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
)

// maxAddedJobBody bounds the request: six fields of at most 2000, 200 and 2000 characters.
const maxAddedJobBody = 32 << 10

// AddedJobsService is what the added-job routes call (F18). Until the service is wired (WithAddedJobs) both
// routes answer 501.
type AddedJobsService interface {
	Add(ctx context.Context, userID uuid.UUID, admin bool, in addedjobs.Input) (jobs.Item, error)
	Usage(ctx context.Context, userID uuid.UUID, admin bool) (addedjobs.Usage, error)
}

// WithAddedJobs sets the service behind POST /v1/me/added-jobs and GET /v1/me/added-jobs/usage.
func WithAddedJobs(a AddedJobsService) ServerOption { return func(s *Server) { s.addedJobs = a } }

// AddJob stores one job for the caller. The link is kept as text and never fetched.
func (s *Server) AddJob(w http.ResponseWriter, r *http.Request) {
	id, admin, ok := s.addedJobsCaller(w, r)
	if !ok {
		return
	}

	var body AddJobRequest

	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAddedJobBody))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "The request body is not valid.")

		return
	}

	item, err := s.addedJobs.Add(r.Context(), id, admin, addedjobs.Input{
		URL: body.Url, Company: body.Company, Title: body.Title,
		Location: deref(body.Location), Salary: deref(body.Salary), Notes: deref(body.Notes),
	})
	if err != nil {
		writeAddedJobsError(w, r, err)

		return
	}

	job, ok := toJob(item)
	if !ok {
		writeAddedJobsError(w, r, errors.New("stored source is unreadable"))

		return
	}

	writeAddedJobsJSON(w, http.StatusCreated, job)
}

// GetAddedJobsUsage returns the counter the add-a-job dialog shows.
func (s *Server) GetAddedJobsUsage(w http.ResponseWriter, r *http.Request) {
	id, admin, ok := s.addedJobsCaller(w, r)
	if !ok {
		return
	}

	usage, err := s.addedJobs.Usage(r.Context(), id, admin)
	if err != nil {
		writeAddedJobsError(w, r, err)

		return
	}

	writeAddedJobsJSON(w, http.StatusOK, AddedJobsUsage{
		Today: usage.Today, Total: usage.Total, DailyLimit: usage.DailyLimit, TotalLimit: usage.TotalLimit,
	})
}

// addedJobsCaller answers 501 when no service is wired and 401 without an identity, and otherwise returns who is
// calling. admin is true only for a website session of an admin: a personal token never counts, as in GET /v1/me.
func (s *Server) addedJobsCaller(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool, bool) {
	if s.addedJobs == nil {
		notImplemented(w)

		return uuid.Nil, false, false
	}

	id, ok := auth.FromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")

		return uuid.Nil, false, false
	}

	return id.UserID, id.Admin && id.Method == auth.MethodSession, true
}

func writeAddedJobsError(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *addedjobs.InvalidError

	var limit *addedjobs.LimitError

	switch {
	case errors.As(err, &invalid):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)

		body := Error{}
		body.Error.Code = invalid.Code
		body.Error.Message = "A field is not valid."
		body.Error.Fields = &[]string{"/" + invalid.Field}
		_ = json.NewEncoder(w).Encode(body)
	case errors.As(err, &limit):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)

		body := Error{}
		body.Error.Code = limit.Limit + "_limit_reached"
		body.Error.Message = "The limit for added jobs is reached."
		body.Error.NextAllowedAt = limit.ResetsAt
		_ = json.NewEncoder(w).Encode(body)
	default:
		slog.ErrorContext(r.Context(), "added job request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

func writeAddedJobsJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Cache-Control", "no-store") // a private list
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // headers are sent; nothing safe left on failure
}
