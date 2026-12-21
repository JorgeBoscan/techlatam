package usage

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// sourceOK is the outcome of a source whose last run went well; any other outcome counts as failed.
const sourceOK = "ok"

// Counter families the tabs read. A request counter is the channel's total plus its 4xx and 5xx errors.
const (
	siteVisits  = "site:visits"
	siteUniques = "site:uniques"
)

// Operations is the Operations tab.
type Operations struct {
	Days                 int            `json:"days"`
	GeneratedAt          time.Time      `json:"generated_at"`
	SourcesLastRun       SourcesLastRun `json:"sources_last_run"`
	Requests             Requests       `json:"requests"`
	Spend                Spend          `json:"spend"`
	Today                Today          `json:"today"`
	JobsOpen             Series         `json:"jobs_open"`
	JobsClosed           Series         `json:"jobs_closed"`
	UnknownTermPct       Series         `json:"unknown_term_pct"`
	AIRuns               Series         `json:"ai_runs"`
	AIVotes              AIVotes        `json:"ai_votes"`
	Reviews              Series         `json:"reviews"`
	JobReports           Series         `json:"job_reports"`
	Users                OpsUsers       `json:"users"`
	SignupBurstThreshold int            `json:"signup_burst_threshold"`

	// ServerErrorRateThreshold is the settings' percent of requests that may be 5xx; null for 0 or absent.
	ServerErrorRateThreshold *float64 `json:"server_error_rate_threshold"`
	// ReviewsAverage is the mean stars of the reviews in the range; null when there are none.
	ReviewsAverage *float64 `json:"reviews_average"`
	// JobReportsOpen is the reports not resolved now.
	JobReportsOpen int `json:"job_reports_open"`
	// Waitlist is a level: earlier days from the daily snapshot, today live.
	Waitlist Series `json:"waitlist"`
}

// SourcesLastRun counts the sources whose last run was ok, and names the others.
type SourcesLastRun struct {
	OK            int         `json:"ok"`
	Failed        int         `json:"failed"`
	NamesFailed   []string    `json:"names_failed"`
	Sources       []SourceRun `json:"sources"`
	RunFinishedAt *time.Time  `json:"run_finished_at"`
}

// SourceRun is one source's last run.
type SourceRun struct {
	Name       string     `json:"name"`
	OK         bool       `json:"ok"`
	OpenJobs   int        `json:"open_jobs"`
	FinishedAt *time.Time `json:"finished_at"`
}

// Requests are the API and MCP request series with their errors.
type Requests struct {
	API    Series `json:"api"`
	MCP    Series `json:"mcp"`
	API4xx Series `json:"api_errors_4xx"`
	API5xx Series `json:"api_errors_5xx"`
	MCP4xx Series `json:"mcp_errors_4xx"`
	MCP5xx Series `json:"mcp_errors_5xx"`
}

// Spend is this month's AWS and AI spend against their limits.
type Spend struct {
	AWSMonthUSD   *float64 `json:"aws_month_usd"`
	AWSCeilingUSD float64  `json:"aws_ceiling_usd"`
	AIMonthUSD    float64  `json:"ai_month_usd"`
	AIBudgetUSD   float64  `json:"ai_budget_usd"`
}

// Today is the figures of the current UTC day.
type Today struct {
	// UniqueVisitors is anonymous site traffic, admins included: the one figure here that does not leave them out.
	UniqueVisitors *int `json:"unique_visitors"`
	// ActiveUsers counts people, so it is a cell: {lt: k} under the small-group threshold. Signups are exact (never
	// {lt: k}): part of the Q6 b exception, since the Users page lists every account with its sign-up time; they keep
	// the cell type so the contract does not change.
	ActiveUsers Cell `json:"active_users"`
	Signups     Cell `json:"signups"`
	// SignupBurst is true when today's exact sign-up count (not the cell) is above the threshold setting.
	SignupBurst bool `json:"signup_burst"`
	// The previous* values are yesterday's, null when yesterday is before the figure's first day.
	PreviousUniqueVisitors *int  `json:"previous_unique_visitors"`
	PreviousActiveUsers    *Cell `json:"previous_active_users"`
	PreviousSignups        *Cell `json:"previous_signups"`
	// SummaryTimeUTC is "HH:MM" of the daily site summary, null when the schedule is not a plain daily one.
	SummaryTimeUTC *string `json:"summary_time_utc"`
}

// AIVotes is the AI run votes by kind.
type AIVotes struct {
	AI   Series `json:"ai"`
	Algo Series `json:"algo"`
	Same Series `json:"same"`
}

// OpsUsers is the active users against the cap, and the waitlist.
type OpsUsers struct {
	Active   int  `json:"active"`
	Cap      *int `json:"cap"`
	Waitlist int  `json:"waitlist"`
}

// opsInput is everything the Operations tab reads, before it is shaped into series.
type opsInput struct {
	snap      metrics.Overview
	daily     map[string]byDay
	open      byDay
	reqs      Requests
	visitors  visitors
	snapshots snapshots
	reviews   *float64
	waitlist  int
	channels  *time.Time
}

// visitors are today's and yesterday's unique visitors (each null until the site summary has written that day).
type visitors struct{ today, previous *int }

// requestKeys are the counter keys of one channel ("api" or "mcp"): the total, the 4xx errors and the 5xx errors.
func requestKeys(channel string) (total, e4xx, e5xx string) {
	total = "req:" + channel

	return total, total + ":4xx", total + ":5xx"
}

// Operations returns the Operations tab for the last days days. It writes the audit row first.
func (s *Service) Operations(ctx context.Context, admin uuid.UUID, days int) (Operations, error) {
	v, err := s.begin(ctx, admin, TabOperations, days)
	if err != nil {
		return Operations{}, err
	}

	in := opsInput{}

	if in.snap, err = s.cfg.Overview.Snapshot(ctx); err != nil {
		return Operations{}, fmt.Errorf("usage: overview figures: %w", err)
	}

	if in.daily, err = s.daily(ctx, v); err != nil {
		return Operations{}, err
	}

	if in.open, err = s.jobsOpen(ctx, v); err != nil {
		return Operations{}, err
	}

	if in.reqs, in.visitors, err = s.requests(ctx, v); err != nil {
		return Operations{}, err
	}

	if in.snapshots, err = s.snapshots(ctx, v); err != nil {
		return Operations{}, err
	}

	if in.reviews, err = s.reviewsAverage(ctx, v); err != nil {
		return Operations{}, err
	}

	// The waitlist leaves out the excluded accounts, unlike the overview's own count.
	waitlisted, err := s.cfg.Store.UsageWaitlist(ctx, v.excluded)
	if err != nil {
		return Operations{}, fmt.Errorf("usage: waitlist: %w", err)
	}

	in.waitlist = int(waitlisted)

	if in.channels, err = s.channelStart(ctx); err != nil {
		return Operations{}, err
	}

	return s.buildOperations(ctx, v, in), nil
}

// buildOperations assembles the tab from what was read.
func (s *Service) buildOperations(ctx context.Context, v view, in opsInput) Operations {
	live := func(kind string) Series { return figure{values: in.daily[kind], first: &always}.series(v.w) }
	snap := in.snap

	return Operations{
		Days: v.w.days, GeneratedAt: v.now, SourcesLastRun: sourcesLastRun(snap.Sources), Requests: in.reqs,
		Spend: Spend{
			AWSMonthUSD: snap.AWSMonthUSD, AWSCeilingUSD: snap.CeilingUSD,
			AIMonthUSD: snap.AISpentUSD, AIBudgetUSD: snap.AIBudgetUSD,
		},
		Today:          s.today(v, in),
		JobsOpen:       figure{values: in.open, first: &always, level: true}.series(v.w),
		JobsClosed:     live("jobs_closed"),
		UnknownTermPct: in.snapshots.level(v.w, metricUnknownTermPct, snap.ParseUnknownPct),
		AIRuns:         live("ai_runs"),
		AIVotes:        AIVotes{AI: live("vote_ai"), Algo: live("vote_algo"), Same: live("vote_same")},
		Reviews:        live("reviews"),
		JobReports:     live("job_reports"),
		Users:          OpsUsers{Active: snap.UsersActive, Cap: snap.UserCap, Waitlist: in.waitlist},

		SignupBurstThreshold:     snap.SignupBurstThreshold,
		ServerErrorRateThreshold: s.errorRateThreshold(ctx),
		ReviewsAverage:           in.reviews,
		JobReportsOpen:           snap.ReportsOpen,
		Waitlist:                 in.snapshots.level(v.w, metricWaitlist, float64(in.waitlist)),
	}
}

// today is the figures of the current UTC day, each with yesterday's value beside it. The people counts are cut like
// the daily series' points (the same day's cell), and the sign-up burst flag is read from the exact count.
func (s *Service) today(v view, in opsInput) Today {
	day, yesterday := v.w.today, v.w.today.AddDate(0, 0, -1)
	dau, signups := newDAU(in.daily, in.channels), figure{values: in.daily["signups"], first: &always}
	active, _, _ := dau.day(day, v.minGroup)
	previousActive, _, _ := dau.day(yesterday, v.minGroup)
	exact := int(*signups.value(day))

	return Today{
		UniqueVisitors: in.visitors.today, ActiveUsers: *active, Signups: Cell{N: exact},
		SignupBurst:            in.snap.SignupBurstThreshold > 0 && exact > in.snap.SignupBurstThreshold,
		PreviousUniqueVisitors: in.visitors.previous,
		PreviousActiveUsers:    previousActive,
		PreviousSignups:        exactCell(signups.value(yesterday)),
		SummaryTimeUTC:         SummaryTimeUTC(s.cfg.SummarySchedule),
	}
}

// errorRateThreshold is the settings' server-error percent, null for 0, absent or unreadable (no warning).
func (s *Service) errorRateThreshold(ctx context.Context) *float64 {
	if s.cfg.ErrorRatePercent == nil {
		return nil
	}

	if p := s.cfg.ErrorRatePercent(ctx); p > 0 {
		return &p
	}

	return nil
}

func sourcesLastRun(sources []metrics.Source) SourcesLastRun {
	out := SourcesLastRun{NamesFailed: []string{}, Sources: make([]SourceRun, 0, len(sources))}

	for _, src := range sources {
		ok := src.Status == sourceOK
		out.Sources = append(
			out.Sources,
			SourceRun{Name: src.Name, OK: ok, OpenJobs: src.Jobs, FinishedAt: src.FinishedAt},
		)

		if src.FinishedAt != nil && (out.RunFinishedAt == nil || src.FinishedAt.After(*out.RunFinishedAt)) {
			out.RunFinishedAt = src.FinishedAt
		}

		if ok {
			out.OK++

			continue
		}

		out.Failed++
		out.NamesFailed = append(out.NamesFailed, src.Name)
	}

	return out
}

// reviewsAverage is the mean stars of the reviews written in the range; null when there are none.
func (s *Service) reviewsAverage(ctx context.Context, v view) (*float64, error) {
	row, err := s.cfg.Store.UsageReviewsAverage(ctx, store.UsageReviewsAverageParams{
		Since:    pgtype.Timestamptz{Time: v.w.current()[0], Valid: true},
		Excluded: v.excluded,
	})
	if err != nil {
		return nil, fmt.Errorf("usage: reviews average: %w", err)
	}

	if row.Reviews == 0 {
		return nil, nil //nolint:nilnil // no review in the range is a valid answer: the average is null
	}

	return &row.Average, nil
}

// jobsOpen is the jobs open on each day of both ranges.
func (s *Service) jobsOpen(ctx context.Context, v view) (byDay, error) {
	rows, err := s.cfg.Store.UsageJobsOpenByDay(ctx, store.UsageJobsOpenByDayParams{
		FromDay: pgDate(v.w.start()), ToDay: pgDate(v.w.today),
	})
	if err != nil {
		return nil, fmt.Errorf("usage: jobs open by day: %w", err)
	}

	out := make(byDay, len(rows))
	for _, r := range rows {
		out[r.Day.Time.UTC().Format(dateLayout)] = float64(r.OpenJobs)
	}

	return out, nil
}

// requests reads the API and MCP request series, and the unique visitors of today and yesterday.
func (s *Service) requests(ctx context.Context, v view) (Requests, visitors, error) {
	api, api4, api5 := requestKeys("api")
	mcp, mcp4, mcp5 := requestKeys("mcp")

	c, err := s.counters(ctx, v, []string{api, api4, api5, mcp, mcp4, mcp5, siteUniques}, nil)
	if err != nil {
		return Requests{}, visitors{}, err
	}

	first, err := s.firstDays(ctx, api, mcp)
	if err != nil {
		return Requests{}, visitors{}, err
	}

	series := func(key, family string) Series {
		return figure{values: c[key], first: first[family]}.series(v.w)
	}

	var out visitors

	// A day the site summary has not written (yet) has no row: null, never a zero.
	for day, dst := range map[time.Time]**int{v.w.today: &out.today, v.w.today.AddDate(0, 0, -1): &out.previous} {
		if n, ok := c[siteUniques][day.Format(dateLayout)]; ok {
			u := int(n)
			*dst = &u
		}
	}

	return Requests{
		API: series(api, api), API4xx: series(api4, api), API5xx: series(api5, api),
		MCP: series(mcp, mcp), MCP4xx: series(mcp4, mcp), MCP5xx: series(mcp5, mcp),
	}, out, nil
}
