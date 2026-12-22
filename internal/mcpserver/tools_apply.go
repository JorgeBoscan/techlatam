package mcpserver

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/applykit"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/reports"
)

const (
	unavailableMessage     = "This tool is not available right now."
	limitMessage           = "You have sent the most reports allowed today."
	alreadyReportedMessage = "already_reported: you already reported this job."
	badReportMessage       = "The problem is not valid."
)

// kitOut is the Apply kit as get_apply_kit returns it (schemas/mcp/get_apply_kit.output.json).
type kitOut struct {
	Job         jobOut          `json:"job"`
	OfficialURL string          `json:"official_url"`
	Meets       []applykit.Item `json:"meets"`
	ToConfirm   []applykit.Item `json:"to_confirm"`
	Questions   []jobs.Question `json:"questions"`
	Checklist   []string        `json:"checklist"`
}

// setPreferences saves the preference fields sent, the same body as PUT /v1/me/preferences, and answers with the
// stored preferences.
func (t *tools) setPreferences(ctx context.Context, userID uuid.UUID, args json.RawMessage) (result, error) {
	res, err := t.svc.Profiles.PutPreferences(ctx, userID, args)
	if err != nil {
		return result{}, profileError(err)
	}

	return result{data: res.Profile.Wire()}, nil
}

// searchJobs is the website's search: the filters map to jobs.Query, and every job goes through toJobOut, so a job
// without a complete source is left out.
func (t *tools) searchJobs(ctx context.Context, userID uuid.UUID, args json.RawMessage) (result, error) {
	var in struct {
		Q          string   `json:"q"`
		WorkMode   []string `json:"work_mode"`
		Seniority  []string `json:"seniority"`
		RoleFamily []string `json:"role_family"`
		MinSalary  *int     `json:"min_salary"`
		Status     string   `json:"status"`
		Limit      int      `json:"limit"`
		Cursor     string   `json:"cursor"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return result{}, &toolError{invalidArgsMessage}
	}

	page, err := t.svc.Jobs.List(ctx, userID, jobs.Query{
		Q:            in.Q,
		WorkModes:    in.WorkMode,
		Seniorities:  in.Seniority,
		RoleFamilies: in.RoleFamily,
		MinSalary:    in.MinSalary,
		Status:       in.Status,
		Limit:        in.Limit,
		Cursor:       in.Cursor,
		Sort:         jobs.SortMatch,
		Locale:       jobs.ProfileLocale,
	})
	if err != nil {
		return result{}, jobsError(err)
	}

	out := jobsPage{Jobs: make([]jobOut, 0, len(page.Items)), Total: page.Total, NextCursor: page.NextCursor}

	for _, item := range page.Items {
		if job, ok := toJobOut(item); ok {
			out.Jobs = append(out.Jobs, job)
		}
	}

	return result{data: out}, nil
}

// getApplyKit builds the kit with the same service as the HTTP route. The checklist is English here: a client's
// own assistant translates.
func (t *tools) getApplyKit(ctx context.Context, userID uuid.UUID, args json.RawMessage) (result, error) {
	kit, err := t.kit(ctx, userID, args)
	if err != nil {
		return result{}, err
	}

	job, ok := toJobOut(kit.Job)
	if !ok {
		return result{}, errors.New("stored source is unreadable")
	}

	return result{data: kitOut{
		Job: job, OfficialURL: kit.OfficialURL, Meets: kit.Meets, ToConfirm: kit.ToConfirm, Questions: kit.Questions,
		Checklist: kit.Checklist,
	}}, nil
}

// kit reads job_id from the arguments and builds that job's kit.
func (t *tools) kit(ctx context.Context, userID uuid.UUID, args json.RawMessage) (applykit.Kit, error) {
	var in struct {
		JobID uuid.UUID `json:"job_id"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return applykit.Kit{}, &toolError{invalidArgsMessage}
	}

	if t.svc.Kit == nil {
		return applykit.Kit{}, &toolError{unavailableMessage}
	}

	kit, err := t.svc.Kit.Get(ctx, userID, in.JobID, jobs.ProfileLocale, "en")
	if err != nil {
		return applykit.Kit{}, jobsError(err)
	}

	return kit, nil
}

// reportJob files a report on a job for the caller.
func (t *tools) reportJob(ctx context.Context, userID uuid.UUID, args json.RawMessage) (result, error) {
	var in struct {
		JobID   uuid.UUID `json:"job_id"`
		Problem string    `json:"problem"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return result{}, &toolError{invalidArgsMessage}
	}

	if t.svc.Reports == nil {
		return result{}, &toolError{unavailableMessage}
	}

	filed, err := t.svc.Reports.File(ctx, userID, in.JobID, in.Problem)
	switch {
	case errors.Is(err, reports.ErrInvalid):
		return result{}, &toolError{badReportMessage}
	case errors.Is(err, reports.ErrAlreadyReported):
		return result{}, &toolError{alreadyReportedMessage}
	case errors.Is(err, reports.ErrLimit):
		return result{}, &toolError{limitMessage}
	case err != nil:
		return result{}, jobsError(err)
	}

	return result{data: struct {
		ID     uuid.UUID `json:"id"`
		Hidden bool      `json:"hidden"`
	}{filed.ID, filed.Hidden}}, nil
}
