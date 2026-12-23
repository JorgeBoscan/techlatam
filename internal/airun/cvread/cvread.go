// Package cvread is the CV-reading part of the monthly AI run (F12): POST /v1/ai-run/cv. The CV is read in memory, its
// text goes to the model once (twice at most), the answer is scrubbed and validated, and only the profile CV part and
// cv_content.v1 are saved. The CV file, its text and the contact details are never stored and never logged; contact
// goes into the HTTP response only.
package cvread

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	_ "embed" // the prompt and the schema of the call

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// MaxFileBytes is the largest CV file accepted.
const MaxFileBytes = 5 << 20

// defaultMinRetry is Service.MinRetry's default: a retry with less time left than this cannot finish.
const defaultMinRetry = 5 * time.Second

var (
	_         airun.CVPart = (*Service)(nil)
	errLedger              = errors.New("cvread: ledger")
)

//go:embed cv_read_system.txt
var systemPrompt string

//go:embed cv_read.schema.json
var answerSchema json.RawMessage

// Profiles is the profile service the CV part is saved through, so the correction window and the cooldown apply.
type Profiles interface {
	Get(ctx context.Context, userID uuid.UUID) (profile.Result, error)
	PutCV(ctx context.Context, userID uuid.UUID, body json.RawMessage, src profile.Source) (profile.Result, error)
	// PreviewCV is the CV part PutCV would store, with nothing read or written (a read with save=false).
	PreviewCV(ctx context.Context, body json.RawMessage) (profile.CV, error)
}

// Contents is where cv_content.v1 is kept (*store.Queries).
type Contents interface {
	UpsertCVContent(ctx context.Context, arg store.UpsertCVContentParams) error
}

// Service implements airun.CVPart.
type Service struct {
	Shared    airun.Shared
	Profiles  Profiles
	Policy    limits.Policy // the CV cooldown of each caller (ARCHITECTURE §16)
	Contents  Contents
	Validator *schema.Validator
	// Vocabulary gives the role-family keys and seniority levels of the active settings set, the lists the profile
	// write checks against (v1-58). They go into the system instructions only, never into the user turn that holds
	// the CV text; an empty list is left out. An error refuses the read before any model call. Nil: no lists.
	Vocabulary profile.Vocabulary
	Now        func() time.Time
	// Total is the time the whole reading, retry included, may take (httpapi.CVTimeouts, from the api function's
	// timeout); a retry starts only if MinRetry is left. A zero Total refuses every read: there is no default in code.
	Total, MinRetry time.Duration
}

// ReadAIRunCV implements POST /v1/ai-run/cv.
func (s *Service) ReadAIRunCV(
	ctx context.Context, r httpapi.ReadAIRunCVRequestObject,
) (httpapi.ReadAIRunCVResponseObject, error) {
	user, ok := airun.UserFromContext(ctx)
	if !ok {
		return respond(http.StatusUnauthorized, "unauthorized", "Sign in to continue.", nil), nil
	}

	name, data, bad := readFile(r.Body)
	if bad != nil {
		return bad, nil
	}

	save := r.Params.Save == nil || *r.Params.Save // the contract's default is true

	if bad = s.admit(ctx, user, save); bad != nil {
		return bad, nil
	}

	text, err := Extract(name, data)
	if err != nil {
		if errors.Is(err, ErrUnsupported) {
			return respond(http.StatusUnsupportedMediaType, "unsupported_type", "Upload a PDF, DOCX or TXT.", nil), nil
		}

		return respond(http.StatusUnsupportedMediaType, "unreadable_cv", "No text could be read.", nil), nil
	}

	system, err := s.systemFor(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "cv read: the allowed values could not be loaded")

		return refused("unavailable", nil), nil
	}

	res, bad := s.ask(ctx, user, system, text)
	if bad != nil {
		return bad, nil
	}

	if !save {
		return s.preview(ctx, res), nil
	}

	return s.save(ctx, user, res), nil
}

// readFile reads the "file" part into memory, at most MaxFileBytes. The seam caps the whole body a little higher, so
// this limit is the real one. Nothing is written to disk.
func readFile(mr *multipart.Reader) (string, []byte, httpapi.ReadAIRunCVResponseObject) {
	if mr == nil {
		return "", nil, respond(http.StatusBadRequest, "invalid_request", "Send the CV as multipart form data.", nil)
	}

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return "", nil, respond(http.StatusBadRequest, "invalid_request", "The form has no file field.", nil)
		}

		if err != nil {
			return "", nil, readFailed(err)
		}

		if part.FormName() != "file" {
			continue
		}

		data, err := io.ReadAll(io.LimitReader(part, MaxFileBytes+1))
		if err != nil {
			return "", nil, readFailed(err)
		}

		if len(data) > MaxFileBytes {
			return "", nil, tooLarge()
		}

		return part.FileName(), data, nil
	}
}

func readFailed(err error) httpapi.ReadAIRunCVResponseObject {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return tooLarge()
	}

	return respond(http.StatusBadRequest, "invalid_request", "The form could not be read.", nil)
}

func tooLarge() httpapi.ReadAIRunCVResponseObject {
	return respond(http.StatusRequestEntityTooLarge, "file_too_large", "The CV file is larger than 5 MB.", nil)
}

// admit runs the guards and the profile cooldown before any model call. A read that saves nothing (onboarding) has its
// own guard purpose (the gate only once onboarded, the per-user read cap) and no cooldown: it changes no CV part.
func (s *Service) admit(ctx context.Context, user airun.User, save bool) httpapi.ReadAIRunCVResponseObject {
	purpose := airun.PurposeCVRead
	if !save {
		purpose = airun.PurposeCVReadOnboarding
	}

	if err := s.Shared.Guards.Check(ctx, user, purpose); err != nil {
		var refusal *airun.Refusal
		if errors.As(err, &refusal) {
			return refused(refusal.Reason, nil)
		}

		return refused("unavailable", nil) // the guards could not decide: refuse
	}

	if !save {
		return nil
	}

	next, blocked, err := s.cooldownEnds(ctx, user)
	if err != nil {
		return refused("unavailable", nil)
	}

	if blocked {
		return refused("cv_cooldown", &next)
	}

	return nil
}

// cooldownEnds reports whether a CV-part change is blocked now, and until when. It follows the profile service's own
// rule, including that an incomplete stored profile counts as having no CV yet.
func (s *Service) cooldownEnds(ctx context.Context, user airun.User) (next time.Time, blocked bool, err error) {
	if s.Policy.For(user.Admin).CVExempt { // exempt through limits.Policy: no cooldown, no window
		return time.Time{}, false, nil
	}

	res, err := s.Profiles.Get(ctx, user.ID)
	if errors.Is(err, profile.ErrNotFound) {
		return time.Time{}, false, nil
	}

	if err != nil {
		return time.Time{}, false, err
	}

	st := profile.State{
		HasCV: res.Dates.NextAllowed != nil, UploadedAt: res.Dates.UploadedAt,
		CorrectionUntil: res.Dates.CorrectionUntil, NextAllowed: res.Dates.NextAllowed,
	}
	if len(profile.Missing(res.Profile)) > 0 {
		st = profile.State{}
	}

	d := profile.Decide(s.now(), st, 0, 0)

	return d.NextAllowed, !d.Allowed, nil
}

// ask calls the model, validating its answer, and retries once while enough time is left. Every attempt is recorded in
// the ledger. A failure here uses no run: the ledger rows carry succeeded=false.
func (s *Service) ask(
	ctx context.Context, user airun.User, system, text string,
) (result, httpapi.ReadAIRunCVResponseObject) {
	total, minRetry := s.Total, s.MinRetry
	if total <= 0 {
		slog.ErrorContext(ctx, "cv read: no time budget is configured")

		return result{}, refused("unavailable", nil)
	}

	if minRetry == 0 {
		minRetry = defaultMinRetry
	}

	deadline := s.now().Add(total)
	class, detail := "no_attempt", ""

	for attempt := 0; attempt < 2; attempt++ {
		remaining := deadline.Sub(s.now())
		if (attempt > 0 && remaining < minRetry) || ctx.Err() != nil {
			break
		}

		res, err := s.attempt(ctx, user, system, text, remaining)
		if err == nil {
			return res, nil
		}

		if errors.Is(err, errLedger) {
			return result{}, refused("unavailable", nil)
		}

		class, detail = failureClass(err), schemaDetail(err)
	}

	// Only the class of the last failure and, for a schema failure, the field pointers and rules it broke: nothing of
	// the answer, the prompt or the CV may reach the log.
	slog.WarnContext(ctx, "cv read: no usable model answer", "class", class, "detail", detail)

	return result{}, refused("unavailable", nil)
}

// systemFor is the embedded instructions plus one "Allowed …" line for each non-empty list of the active settings
// set's vocabulary. The lists are our own curated data and go here only, never into the user turn that holds the CV.
func (s *Service) systemFor(ctx context.Context) (string, error) {
	if s.Vocabulary == nil {
		return systemPrompt, nil
	}

	families, levels, err := s.Vocabulary(ctx)
	if err != nil {
		return "", err
	}

	var b strings.Builder

	b.WriteString(systemPrompt)

	for _, l := range []struct {
		label string
		items []string
	}{{"Allowed role families: ", families}, {"Allowed seniority levels: ", levels}} {
		if len(l.items) > 0 {
			b.WriteString("\n" + l.label + strings.Join(l.items, ", ") + ".\n")
		}
	}

	return b.String(), nil
}

// failureClass says why a model call gave no usable answer, never what it said: the provider adapter's own class (an
// HTTP status and OpenRouter's error code, or a timeout), an answer that did not fit the schemas, or unknown.
func failureClass(err error) string {
	var classed interface{ FailureClass() string }

	switch {
	case errors.As(err, &classed):
		return classed.FailureClass()
	case errors.Is(err, errInvalidOutput):
		return "schema_invalid"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	default:
		return "unknown"
	}
}

// schemaDetail is the schema, field pointers and rules an invalid answer broke (schema.ValidationError holds no value),
// or empty for any other failure.
func schemaDetail(err error) string {
	var verr *schema.ValidationError
	if errors.As(err, &verr) {
		return verr.Error()
	}

	return ""
}

// attempt is one model call, recorded whether or not its answer is usable.
func (s *Service) attempt(
	ctx context.Context, user airun.User, system, text string, timeout time.Duration,
) (result, error) {
	model := s.Shared.Model()

	out, err := s.Shared.LLM.Complete(ctx, airun.CompletionRequest{
		Model: model.ID, Hosts: model.Hosts, System: system, Schema: answerSchema,
		User: "<cv>\n" + cvTag.ReplaceAllString(text, " ") + "\n</cv>", Timeout: timeout,
		ReasoningEffort: model.CVReadReasoningEffort,
	})

	var res result
	if err == nil {
		res, err = parse(out.JSON, s.Validator)
	}

	entry := airun.UsageEntry{
		UserID: user.ID, Purpose: airun.PurposeCVRead, Model: model.ID, Usage: out.Usage, Succeeded: err == nil,
	}
	if recErr := s.Shared.Ledger.Record(ctx, entry); recErr != nil {
		return result{}, errLedger
	}

	return res, err
}

// save stores the profile CV part and cv_content.v1 and answers with the CV part and the contact details.
func (s *Service) save(ctx context.Context, user airun.User, res result) httpapi.ReadAIRunCVResponseObject {
	ctx = profile.WithLimits(ctx, s.Policy.For(user.Admin))
	// The model is not held to the taxonomy: a role family or seniority outside it is dropped, never a failed read.
	ctx = profile.WithVocabularyDrop(ctx)
	saved, err := s.Profiles.PutCV(ctx, user.ID, res.profile, "")

	var (
		blocked    *profile.ErrBlocked
		incomplete *profile.ErrIncomplete
	)

	switch {
	case errors.As(err, &blocked):
		next := blocked.NextAllowed

		return refused("cv_cooldown", &next)
	case errors.As(err, &incomplete):
		return respond(http.StatusUnsupportedMediaType, "unreadable_cv", "The CV did not give a usable profile.", nil)
	case err != nil:
		return refused("unavailable", nil)
	}

	err = s.Contents.UpsertCVContent(ctx, store.UpsertCVContentParams{
		UserID: pgtype.UUID{Bytes: user.ID, Valid: true}, ContentJson: res.cvContent, SchemaVersion: "cv_content.v1",
	})
	if err != nil {
		return refused("unavailable", nil)
	}

	part, err := cvPartMap(saved.Profile.CV)
	if err != nil {
		return refused("unavailable", nil)
	}

	return httpapi.ReadAIRunCV200JSONResponse{ProfileCvPart: part, Contact: res.contact.response()}
}

// preview answers with the CV part a save would have stored, validated and with the values outside the taxonomy
// dropped, and the contact details. It stores nothing: no profile, no profile history, no cv_content.v1.
func (s *Service) preview(ctx context.Context, res result) httpapi.ReadAIRunCVResponseObject {
	cv, err := s.Profiles.PreviewCV(ctx, res.profile)
	if err != nil {
		return refused("unavailable", nil)
	}

	part, err := cvPartMap(cv)
	if err != nil {
		return refused("unavailable", nil)
	}

	return httpapi.ReadAIRunCV200JSONResponse{ProfileCvPart: part, Contact: res.contact.response()}
}

func cvPartMap(cv profile.CV) (map[string]any, error) {
	raw, err := json.Marshal(cv)
	if err != nil {
		return nil, err
	}

	var m map[string]any

	return m, json.Unmarshal(raw, &m)
}

func (c contact) response() httpapi.Contact {
	var out httpapi.Contact

	set := func(dst **string, v string) {
		if v != "" {
			*dst = &v
		}
	}

	set(&out.Name, c.Name)
	set(&out.Phone, c.Phone)
	set(&out.City, c.City)

	if c.Email != "" {
		e := openapi_types.Email(c.Email)
		out.Email = &e
	}

	if len(c.Links) > 0 {
		out.Links = &c.Links
	}

	return out
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}

	return time.Now()
}

// refused maps an AI run reason (api/openapi.yaml AIRunRefused) to its status.
func refused(reason string, next *time.Time) httpapi.ReadAIRunCVResponseObject {
	status := http.StatusServiceUnavailable

	switch reason {
	case "used", "no_consent", "cv_cooldown", "forbidden", "not_eligible", "new_account_cap":
		status = http.StatusForbidden
	case "running", "no_matches":
		status = http.StatusConflict
	case "unreadable_cv":
		status = http.StatusUnsupportedMediaType
	case "paused", "budget", "unavailable":
	default:
		reason = "unavailable"
	}

	return respond(status, reason, "The AI run could not start: "+reason+".", next)
}

// respond builds the typed response of one status. Messages are fixed text, never a value from the request.
func respond(status int, code, message string, next *time.Time) httpapi.ReadAIRunCVResponseObject {
	body := httpapi.Error{}
	body.Error.Code, body.Error.Message = code, message

	if next != nil {
		at := next.UTC()
		body.Error.NextAllowedAt = &at
	}

	switch status {
	case http.StatusBadRequest:
		return httpapi.ReadAIRunCV400JSONResponse(body)
	case http.StatusUnauthorized:
		return httpapi.ReadAIRunCV401JSONResponse{UnauthorizedJSONResponse: httpapi.UnauthorizedJSONResponse(body)}
	case http.StatusForbidden:
		return httpapi.ReadAIRunCV403JSONResponse{AIRunRefusedJSONResponse: httpapi.AIRunRefusedJSONResponse(body)}
	case http.StatusConflict:
		return httpapi.ReadAIRunCV409JSONResponse(body)
	case http.StatusRequestEntityTooLarge:
		return httpapi.ReadAIRunCV413JSONResponse(body)
	case http.StatusUnsupportedMediaType:
		return httpapi.ReadAIRunCV415JSONResponse(body)
	default:
		return httpapi.ReadAIRunCV503JSONResponse{
			AuthUnavailableOrPausedJSONResponse: httpapi.AuthUnavailableOrPausedJSONResponse{Body: body},
		}
	}
}
