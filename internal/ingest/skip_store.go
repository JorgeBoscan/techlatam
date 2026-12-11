// Package ingest: this file (skip_store.go, mission v0-09 WP07) judges a job
// against the settings of the run and stores the verdict with it. A job a
// setting removes is stored with its reason (FR-010), never dropped; it is
// hidden from every user-facing read by the `skip_reason IS NULL` predicate
// (FR-011, internal/store/visibility_test.go).
//
// Skip is judged after interpretation, from the work mode and the countries
// the job's eligibility result carries; skipping never changes that result.
package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/source"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// UpsertOption adds to what Upsert knows about its run.
type UpsertOption func(*upsertConfig)

// upsertConfig is the run's settings, built once per run.
type upsertConfig struct {
	set   *settings.Set
	setID pgtype.UUID
	now   time.Time
	// company is the posting's company name, which its own unknown skill terms leave out (v1-04).
	company string
}

// eligibilityFacts is what the skip rules read of a job's eligibility result.
type eligibilityFacts struct {
	workMode  string   // remote, hybrid, onsite, or "" when unknown
	countries []string // the countries the job is open to; empty when unknown
}

// verdict is one job's judgement: the reason it is skipped, or nil.
type verdict struct {
	reason *settings.Reason
	json   []byte // the skip_reason document, nil when not skipped
}

// skipDoc is the stored skip_reason document (data-model.md "Skip reason").
type skipDoc struct {
	settings.Reason
	SetID string `json:"settings_set_id"`
}

// WithSettings makes Upsert judge every job by set (the settings set the run
// started with, id setID) at time now. Without it nothing is skipped and no
// verdict is stored, as before mission v0-09.
func WithSettings(set *settings.Set, setID pgtype.UUID, now time.Time) UpsertOption {
	return func(c *upsertConfig) { c.set, c.setID, c.now = set, setID, now }
}

// WithCompanyName tells Upsert whose posting it is, so a skill term that is only the company's own name is not
// counted for review.
func WithCompanyName(name string) UpsertOption {
	return func(c *upsertConfig) { c.company = name }
}

func newUpsertConfig(opts []UpsertOption) upsertConfig {
	var c upsertConfig
	for _, o := range opts {
		o(&c)
	}
	return c
}

func (c upsertConfig) active() bool { return c.set != nil && c.setID.Valid }

func factsFrom(workMode string, countries []string) eligibilityFacts {
	if workMode == unknownValue {
		workMode = ""
	}
	return eligibilityFacts{workMode: workMode, countries: countries}
}

// effective resolves the settings that apply to raw, a job whose company is
// companyID. The company key is its id on the site: the board name for an ATS
// job, the employer's id for a board job.
func (c upsertConfig) effective(
	ctx context.Context, q *store.Queries, companyID pgtype.UUID, raw source.RawJob,
) (settings.Effective, error) {
	// A board's own employer id is the company key a company entry matches (`getonbrd: 1234`); without
	// one (an ATS job, or a posting that gave none) it is the company's board.
	key := raw.EmployerID
	if key == "" {
		var err error
		if key, err = q.GetCompanyBoard(ctx, companyID); err != nil {
			return settings.Effective{}, fmt.Errorf("ingest: read the company of %s job: %w", raw.SourceKey, err)
		}
	}
	eff, err := c.set.Resolve(raw.SourceKey, key)
	if err != nil {
		return settings.Effective{}, fmt.Errorf("ingest: resolve the settings of %s job: %w", raw.SourceKey, err)
	}
	return eff, nil
}

// judge asks the job's effective settings whether to skip it.
func (c upsertConfig) judge(
	eff settings.Effective,
	raw source.RawJob,
	title string,
	el eligibilityFacts,
) (verdict, error) {
	reason := eff.Skip(settings.SkipInput{
		ExternalID: raw.ExternalID, Title: title, Description: fullText(raw),
		Department: raw.Facts.Department, Language: raw.Facts.Language,
		PostedAt: raw.PostedAt, WorkMode: el.workMode, Countries: el.countries,
	}, c.now)
	if reason == nil {
		return verdict{}, nil
	}
	doc, err := json.Marshal(skipDoc{Reason: *reason, SetID: c.setID.String()})
	if err != nil {
		return verdict{}, fmt.Errorf("ingest: encode the skip reason: %w", err)
	}
	return verdict{reason: reason, json: doc}, nil
}

// judgeStored judges raw with the eligibility already stored for jobID (or
// unknown when there is none).
func (c upsertConfig) judgeStored(
	ctx context.Context, q *store.Queries, companyID, jobID pgtype.UUID, raw source.RawJob, title string,
) (verdict, error) {
	eff, err := c.effective(ctx, q, companyID, raw)
	if err != nil {
		return verdict{}, err
	}
	var el eligibilityFacts
	if jobID.Valid {
		if el, err = storedEligibility(ctx, q, jobID); err != nil {
			return verdict{}, err
		}
	}
	return c.judge(eff, raw, title, el)
}

// storedEligibility reads the work mode and countries of a job's stored
// eligibility. No row, or no document, is unknown.
func storedEligibility(ctx context.Context, q *store.Queries, jobID pgtype.UUID) (eligibilityFacts, error) {
	doc, err := q.GetJobEligibility(ctx, jobID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && len(doc) == 0) {
		return eligibilityFacts{}, nil
	}
	if err != nil {
		return eligibilityFacts{}, fmt.Errorf("ingest: read the stored eligibility: %w", err)
	}
	var e struct {
		WorkMode  string   `json:"work_mode"`
		Countries []string `json:"countries"`
	}
	if json.Unmarshal(doc, &e) != nil {
		return eligibilityFacts{}, nil
	}
	return factsFrom(e.WorkMode, e.Countries), nil
}

// needsRejudge says whether an unchanged posting must be judged again: its
// verdict came from another settings set, or it has a date and some setting is
// a maximum age, which moves with the clock and not with the posting.
func (c upsertConfig) needsRejudge(existing store.Job) bool {
	if existing.SettingsSetID != c.setID {
		return true
	}
	return existing.PostedAt.Valid && usesMaxAge(c.set)
}

func usesMaxAge(s *settings.Set) bool {
	if s.Global.Defaults.MaxAgeDays != nil {
		return true
	}
	for _, site := range s.Sites {
		if site.Attrs.MaxAgeDays != nil {
			return true
		}
	}
	for _, co := range s.Companies {
		if co.Attrs.MaxAgeDays != nil {
			return true
		}
	}
	return false
}

// rejudgeUnchanged judges an unchanged posting again and rewrites only its
// verdict, and only when it differs from the stored one. The posting itself is
// not rewritten (T032).
func (c upsertConfig) rejudgeUnchanged(
	ctx context.Context, q *store.Queries, existing store.Job, raw source.RawJob, title string,
) (Result, error) {
	v, err := c.judgeStored(ctx, q, existing.CompanyID, existing.ID, raw, title)
	if err != nil {
		return Result{}, err
	}
	if existing.SettingsSetID != c.setID || !sameVerdict(existing.SkipReason, v.json) {
		err = q.SetJobSkip(ctx, store.SetJobSkipParams{ID: existing.ID, SettingsSetID: c.setID, SkipReason: v.json})
		if err != nil {
			return Result{}, fmt.Errorf("ingest: upsert %s: store the verdict: %w", raw.URL, err)
		}
	}
	return Result{URL: existing.Url, JobID: existing.ID, Outcome: OutcomeUnchanged, Skipped: v.reason != nil,
		SkipReason: v.reason}, nil
}

// sameVerdict compares two skip_reason documents by value; jsonb may reorder keys.
func sameVerdict(stored, now []byte) bool {
	if len(stored) == 0 || len(now) == 0 {
		return len(stored) == 0 && len(now) == 0
	}
	var a, b map[string]any
	if json.Unmarshal(stored, &a) != nil || json.Unmarshal(now, &b) != nil {
		return false
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}
