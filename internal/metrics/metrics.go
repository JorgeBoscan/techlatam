// Package metrics is the read model behind the admin overview (F11, "see costs and usage"). Everything it returns
// is an aggregate: no email, job text or review text. The AI figure comes from the same guard F12 asks before a call,
// so the page and the limit can never disagree. It reads the role of nobody: the overview is the same for any admin.
package metrics

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/ceiling"
	"github.com/JorgeBoscan/techlatam/internal/kcut"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// MCPCalls is the metrics_daily metric the MCP server counts a tool call under.
const MCPCalls = "mcp_calls"

// Audit values of the one row each view writes (admin_audit: action, target_type, reason are all required).
const (
	auditAction = "metrics.view"
	auditTarget = "metrics"
	auditReason = "admin overview"
)

// StatusInterrupted is shown for a row that never finished and is older than the ingest run's time limit: the run
// was killed before it could write its end. It is derived here, never stored.
const StatusInterrupted = "interrupted"

// features is how many parsed features a job is judged on (work mode, seniority, salary).
const features = 3

// Store is the reads the overview needs, and the audit insert. *store.Queries implements it.
type Store interface {
	CreateAdminAuditEntry(
		ctx context.Context,
		arg store.CreateAdminAuditEntryParams,
	) (store.CreateAdminAuditEntryRow, error)
	AdminJobCounts(ctx context.Context) (store.AdminJobCountsRow, error)
	AdminUserCounts(ctx context.Context) (store.AdminUserCountsRow, error)
	AdminWeeklyActive(ctx context.Context) (store.AdminWeeklyActiveRow, error)
	AdminDailySeries(ctx context.Context) ([]store.AdminDailySeriesRow, error)
	AdminServiceRating(ctx context.Context) (store.AdminServiceRatingRow, error)
	AdminJobReports(ctx context.Context) (store.AdminJobReportsRow, error)
	AdminParseUnknown(ctx context.Context) (store.AdminParseUnknownRow, error)
	AdminReviewQueue(ctx context.Context) (int64, error)
	AdminSourceRuns(ctx context.Context) ([]store.AdminSourceRunsRow, error)
	CountSignupsToday(ctx context.Context) (int32, error)
}

// SpendSource says what AWS charged this UTC month, in USD (a Budgets adapter in production).
type SpendSource interface {
	MonthSpendUSD(ctx context.Context) (float64, error)
}

// Config wires a Service. Store, AIBudget and Log are required; the rest are optional.
type Config struct {
	Store    Store
	AIBudget *aibudget.Guard
	Log      *slog.Logger
	// Paused reports whether the service is paused for any cause (the manual flag or an open cost-ceiling trip); nil
	// means never paused. Manual is the manual flag alone and Trip the open cost-ceiling trip (nil: none), which the
	// overview shows apart; nil for either leaves that cause out.
	Paused func(ctx context.Context) bool
	Manual func(ctx context.Context) bool
	Trip   func(ctx context.Context) (*ceiling.Trip, error)
	// Spend is the AWS month total; nil means unavailable (month_usd null).
	Spend SpendSource
	// CeilingUSD and AlertUSD are the AWS spend limits shown beside the month total.
	CeilingUSD, AlertUSD float64
	// Cap is the active-user cap from the active settings; nil, or a nil result, means no cap.
	Cap func(ctx context.Context) *int
	// SignupBurst is the sign-ups-a-day threshold of the overview's warning from the active settings; nil, or 0,
	// means no warning.
	SignupBurst func(ctx context.Context) int
	// MinGroup is the fewest people a figure of people may show (metrics_min_group); nil, or under 1, means 5.
	MinGroup func(ctx context.Context) int
	// Sites gives the active settings' job sites by key, for each source's enabled flag and note; nil, or a nil
	// result (no active set, or it cannot be read), means every source is shown as enabled.
	Sites func(ctx context.Context) map[string]settings.SiteState
	// IngestTimeout is the ingest run's own time limit (INGEST_TIMEOUT_SECONDS, from the same Terraform variable that
	// sets the ingest function's timeout); zero means unknown, and then no row is called interrupted.
	IngestTimeout time.Duration
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Service builds the overview.
type Service struct{ cfg Config }

// Source is the last run of one ingestion source.
type Source struct {
	Name string
	// Enabled is false for a source switched off in the active settings (or no longer in them); the views then show
	// "Disabled" instead of Status. Note is the data's note on why, set only for a disabled source.
	Enabled   bool
	Note      string
	Status    string // the run's outcome: ok, failed, partial, not_reached; or interrupted (derived, never stored)
	Jobs      int    // open jobs now from this source
	LastRunAt *time.Time
	// FinishedAt is when the source's own part of its last run finished; nil while it is running.
	FinishedAt *time.Time
	// LastSkippedAt is when a later run last skipped it because it had finished ok that UTC day.
	LastSkippedAt *time.Time
}

// Day is one UTC day of the two 30-day charts.
type Day struct {
	Date       time.Time
	AIUSD      float64
	AIRuns     int
	Tailorings int
	MCPCalls   int
}

// Pause is why the service is paused: the manual flag and the open cost-ceiling trip are independent causes.
type Pause struct {
	Manual  bool
	Ceiling *ceiling.Trip
}

// Overview is every figure of the admin overview.
type Overview struct {
	GeneratedAt time.Time
	// Paused is true for any cause; Pause says which (manual flag, open cost-ceiling trip, or both).
	Paused            bool
	Pause             Pause
	JobsOpen          int
	JobsClosedToday   int
	UsersActive       int
	UserCap           *int
	UsersWaitlist     int
	WeeklyTotal       kcut.Cell // distinct people active on either channel; the three are cut by the small-group rule
	WeeklyWeb         kcut.Cell
	WeeklyMCP         kcut.Cell
	AISpentUSD        float64
	AIBudgetUSD       float64
	AWSMonthUSD       *float64
	CeilingUSD        float64
	AlertUSD          float64
	RatingAverage     *float64
	Reviews           int
	ReportsOpen       int
	ReportsOldestDays *int
	ParseUnknownPct   float64
	ReviewQueue       int
	Sources           []Source
	Days              []Day // thirty, oldest first
	// SignupsToday is the accounts created today (UTC), always exact (never {lt: k}; it keeps the cell type for the
	// contract). SignupBurstThreshold is the setting that makes it a warning, and SignupBurst says whether the count is
	// above it.
	SignupsToday         kcut.Cell
	SignupBurst          bool
	SignupBurstThreshold int
}

// New builds a Service.
func New(cfg Config) (*Service, error) {
	if cfg.Store == nil || cfg.AIBudget == nil || cfg.Log == nil {
		return nil, errors.New("metrics: a store, an AI budget guard and a logger are required")
	}

	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	return &Service{cfg: cfg}, nil
}

// MCPCallCounter returns the CountCall hook for the MCP server: one metrics_daily increment per tool call. A
// failure is logged and never fails the call.
func MCPCallCounter(q interface {
	IncrementDailyMetric(ctx context.Context, metric string) error
}, log *slog.Logger,
) func(context.Context) {
	return func(ctx context.Context) {
		// WithoutCancel: a client that hangs up right after its call still counts.
		if err := q.IncrementDailyMetric(context.WithoutCancel(ctx), MCPCalls); err != nil {
			log.WarnContext(ctx, "mcp call not counted", "err", err)
		}
	}
}

// Overview writes the audit row of this view, then reads every figure. The audit comes first and a failed audit
// refuses the view: an unaudited view is not allowed (ARCHITECTURE §16). A database error is an error; an AWS spend
// that cannot be read is null.
func (s *Service) Overview(ctx context.Context, admin uuid.UUID) (Overview, error) {
	if err := s.audit(ctx, admin); err != nil {
		return Overview{}, err
	}

	return s.Snapshot(ctx)
}

// Snapshot reads every figure of the overview without writing an audit row: the caller audits its own view first
// (the usage dashboard reuses the sources, spend and user figures through it).
func (s *Service) Snapshot(ctx context.Context) (Overview, error) {
	o := Overview{
		GeneratedAt: s.cfg.Now().UTC(), CeilingUSD: s.cfg.CeilingUSD, AlertUSD: s.cfg.AlertUSD,
		Paused: s.cfg.Paused != nil && s.cfg.Paused(ctx),
	}
	o.Pause = s.pause(ctx)

	if s.cfg.Cap != nil {
		o.UserCap = s.cfg.Cap(ctx)
	}

	if s.cfg.SignupBurst != nil {
		o.SignupBurstThreshold = s.cfg.SignupBurst(ctx)
	}

	for _, step := range []func(context.Context, *Overview) error{
		s.counts, s.budget, s.feedback, s.quality, s.sources, s.series,
	} {
		if err := step(ctx, &o); err != nil {
			return Overview{}, err
		}
	}

	o.AWSMonthUSD = s.awsSpend(ctx)

	return o, nil
}

// pause reads the two causes. A trip that cannot be read leaves Ceiling out with a warning (no database text): the
// overview still opens, and its status line, from Paused, still says the service is paused.
func (s *Service) pause(ctx context.Context) Pause {
	var p Pause

	if s.cfg.Manual != nil {
		p.Manual = s.cfg.Manual(ctx)
	}

	if s.cfg.Trip != nil {
		trip, err := s.cfg.Trip(ctx)
		if err != nil {
			s.cfg.Log.WarnContext(ctx, "metrics: the cost-ceiling trip could not be read")

			return p
		}

		p.Ceiling = trip
	}

	return p
}

func (s *Service) audit(ctx context.Context, admin uuid.UUID) error {
	_, err := s.cfg.Store.CreateAdminAuditEntry(ctx, store.CreateAdminAuditEntryParams{
		ID:          pgtype.UUID{Bytes: uuid.New(), Valid: true},
		AdminUserID: pgtype.UUID{Bytes: admin, Valid: true},
		Action:      auditAction, TargetType: auditTarget, Reason: auditReason,
	})
	if err != nil {
		return fmt.Errorf("metrics: audit the view: %w", err)
	}

	return nil
}

func (s *Service) counts(ctx context.Context, o *Overview) error {
	jobs, err := s.cfg.Store.AdminJobCounts(ctx)
	if err != nil {
		return err
	}

	users, err := s.cfg.Store.AdminUserCounts(ctx)
	if err != nil {
		return err
	}

	weekly, err := s.cfg.Store.AdminWeeklyActive(ctx)
	if err != nil {
		return err
	}

	o.JobsOpen, o.JobsClosedToday = int(jobs.OpenJobs), int(jobs.ClosedToday)
	o.UsersActive, o.UsersWaitlist = int(users.ActiveUsers), int(users.WaitlistUsers)
	o.WeeklyTotal, o.WeeklyWeb, o.WeeklyMCP = s.weeklyCells(ctx, int(weekly.TotalUsers), int(weekly.WebUsers),
		int(weekly.McpUsers))

	signups, err := s.cfg.Store.CountSignupsToday(ctx)
	if err != nil {
		return err
	}

	o.SignupsToday = kcut.Cell{N: int(signups)} // exact, like the Users page: the Q6 b exception
	o.SignupBurst = o.SignupBurstThreshold > 0 && int(signups) > o.SignupBurstThreshold

	return nil
}

// minGroup is the small-group threshold of the active settings.
func (s *Service) minGroup(ctx context.Context) int {
	if s.cfg.MinGroup != nil {
		if k := s.cfg.MinGroup(ctx); k >= 1 {
			return k
		}
	}

	return kcut.DefaultMinGroup
}

// weeklyCells cuts the weekly active people: the either-channel count is hidden too when it would pin a hidden channel
// count (kcut.UnionPinned).
func (s *Service) weeklyCells(ctx context.Context, total, web, mcp int) (t, w, m kcut.Cell) {
	k := s.minGroup(ctx)
	t, w, m = kcut.Of(total, k), kcut.Of(web, k), kcut.Of(mcp, k)

	if kcut.UnionPinned(total, web, mcp, k) {
		t = kcut.Hidden(k)
	}

	return t, w, m
}

func (s *Service) budget(ctx context.Context, o *Overview) error {
	spent, budget, err := s.cfg.AIBudget.Status(ctx)
	o.AISpentUSD, o.AIBudgetUSD = spent, budget

	return err
}

func (s *Service) feedback(ctx context.Context, o *Overview) error {
	rating, err := s.cfg.Store.AdminServiceRating(ctx)
	if err != nil {
		return err
	}

	reports, err := s.cfg.Store.AdminJobReports(ctx)
	if err != nil {
		return err
	}

	o.Reviews = int(rating.Reviews)
	if rating.Reviews > 0 {
		o.RatingAverage = &rating.Average
	}

	o.ReportsOpen = int(reports.OpenReports)
	if reports.Oldest.Valid {
		days := int(s.cfg.Now().Sub(reports.Oldest.Time).Hours() / 24)
		o.ReportsOldestDays = &days
	}

	return nil
}

// quality fills the parse-unknown share and the review queue.
func (s *Service) quality(ctx context.Context, o *Overview) error {
	parse, err := s.cfg.Store.AdminParseUnknown(ctx)
	if err != nil {
		return err
	}

	queue, err := s.cfg.Store.AdminReviewQueue(ctx)
	if err != nil {
		return err
	}

	o.ReviewQueue = int(queue)
	o.ParseUnknownPct = UnknownPct(parse)

	return nil
}

// UnknownPct is the share of unknown values among the parsed jobs' required features, in percent to one decimal; 0
// when no job has been parsed. The daily snapshot (internal/usage) uses it so it agrees with the overview.
func UnknownPct(p store.AdminParseUnknownRow) float64 {
	if p.ParsedJobs == 0 {
		return 0
	}

	pct := float64(p.UnknownFields) * 100 / float64(p.ParsedJobs*features)

	return math.Round(pct*10) / 10
}

func (s *Service) sources(ctx context.Context, o *Overview) error {
	runs, err := s.cfg.Store.AdminSourceRuns(ctx)
	if err != nil {
		return err
	}

	var sites map[string]settings.SiteState
	if s.cfg.Sites != nil {
		sites = s.cfg.Sites(ctx)
	}

	o.Sources = make([]Source, 0, len(runs))
	for _, r := range runs {
		row := SourceFromRun(r, s.cfg.Now(), s.cfg.IngestTimeout)
		row.Enabled, row.Note = SiteOf(sites, r.Source)
		o.Sources = append(o.Sources, row)
	}

	return nil
}

// SourceFromRun is one source's row of the overview, and of the admin Sources tab: the run's outcome, or interrupted
// when it never finished and began longer ago than ingestTimeout (zero means unknown: never interrupted).
func SourceFromRun(r store.AdminSourceRunsRow, now time.Time, ingestTimeout time.Duration) Source {
	src := Source{Name: r.Source, Status: r.Outcome, Jobs: int(r.OpenJobs)}
	if Interrupted(r, now, ingestTimeout) {
		src.Status = StatusInterrupted
	}

	src.FinishedAt = utcTime(r.FinishedAt)
	src.LastSkippedAt = utcTime(r.LastSkippedAt)

	src.LastRunAt = utcTime(r.FinishedAt)
	if src.LastRunAt == nil {
		src.LastRunAt = utcTime(r.StartedAt)
	}

	return src
}

// SiteOf is whether source is enabled and its note. A nil sites (no settings read) enables everything; a source the
// settings do not list is disabled, with no note.
func SiteOf(sites map[string]settings.SiteState, source string) (enabled bool, note string) {
	if sites == nil {
		return true, ""
	}

	st := sites[source]

	return st.Enabled, st.Note
}

// Interrupted reports whether r never finished and began longer ago than the ingest run is allowed to last.
func Interrupted(r store.AdminSourceRunsRow, now time.Time, ingestTimeout time.Duration) bool {
	return ingestTimeout > 0 && !r.FinishedAt.Valid && r.StartedAt.Valid && now.Sub(r.StartedAt.Time) > ingestTimeout
}

// utcTime is t in UTC, or nil when it is null.
func utcTime(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}

	at := t.Time.UTC()

	return &at
}

func (s *Service) series(ctx context.Context, o *Overview) error {
	rows, err := s.cfg.Store.AdminDailySeries(ctx)
	if err != nil {
		return err
	}

	o.Days = make([]Day, 0, len(rows))
	for _, r := range rows {
		o.Days = append(o.Days, Day{
			Date: dateOf(r.Day), AIUSD: r.AiUsd, AIRuns: int(r.AiRuns),
			Tailorings: int(r.Tailorings), MCPCalls: int(r.McpCalls),
		})
	}

	return nil
}

func dateOf(d pgtype.Date) time.Time { return d.Time.UTC() }

// awsSpend is the AWS month total, or nil when there is no source or it failed (a warning, never an error).
func (s *Service) awsSpend(ctx context.Context) *float64 {
	if s.cfg.Spend == nil {
		return nil
	}

	v, err := s.cfg.Spend.MonthSpendUSD(ctx)
	if err != nil {
		s.cfg.Log.WarnContext(ctx, "aws month spend unavailable", "err", err)

		return nil
	}

	return &v
}
