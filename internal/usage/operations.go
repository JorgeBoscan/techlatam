package usage

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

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
}

// SourcesLastRun counts the sources whose last run was ok, and names the others.
type SourcesLastRun struct {
	OK          int      `json:"ok"`
	Failed      int      `json:"failed"`
	NamesFailed []string `json:"names_failed"`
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
	UniqueVisitors *int `json:"unique_visitors"`
	ActiveUsers    int  `json:"active_users"`
	Signups        int  `json:"signups"`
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

	snap, err := s.cfg.Overview.Snapshot(ctx)
	if err != nil {
		return Operations{}, fmt.Errorf("usage: overview figures: %w", err)
	}

	daily, err := s.daily(ctx, v)
	if err != nil {
		return Operations{}, err
	}

	open, err := s.jobsOpen(ctx, v)
	if err != nil {
		return Operations{}, err
	}

	reqs, uniques, err := s.requests(ctx, v)
	if err != nil {
		return Operations{}, err
	}

	return buildOperations(v, snap, daily, open, reqs, uniques), nil
}

// buildOperations assembles the tab from what was read.
func buildOperations(
	v view, snap metrics.Overview, daily map[string]byDay, open byDay, reqs Requests, uniques *int,
) Operations {
	day := v.w.today.Format(dateLayout)
	live := func(kind string) Series { return figure{values: daily[kind], first: &always}.series(v.w) }

	return Operations{
		Days: v.w.days, GeneratedAt: v.now, SourcesLastRun: sourcesLastRun(snap.Sources), Requests: reqs,
		Spend: Spend{
			AWSMonthUSD: snap.AWSMonthUSD, AWSCeilingUSD: snap.CeilingUSD,
			AIMonthUSD: snap.AISpentUSD, AIBudgetUSD: snap.AIBudgetUSD,
		},
		Today: Today{
			UniqueVisitors: uniques, ActiveUsers: int(daily["dau"][day]), Signups: int(daily["signups"][day]),
		},
		JobsOpen:       figure{values: open, first: &always, level: true}.series(v.w),
		JobsClosed:     live("jobs_closed"),
		UnknownTermPct: onlyToday(v.w, snap.ParseUnknownPct),
		AIRuns:         live("ai_runs"),
		AIVotes:        AIVotes{AI: live("vote_ai"), Algo: live("vote_algo"), Same: live("vote_same")},
		Reviews:        live("reviews"),
		JobReports:     live("job_reports"),
		Users:          OpsUsers{Active: snap.UsersActive, Cap: snap.UserCap, Waitlist: snap.UsersWaitlist},

		SignupBurstThreshold: snap.SignupBurstThreshold,
	}
}

func sourcesLastRun(sources []metrics.Source) SourcesLastRun {
	out := SourcesLastRun{NamesFailed: []string{}}

	for _, src := range sources {
		if src.Status == sourceOK {
			out.OK++

			continue
		}

		out.Failed++
		out.NamesFailed = append(out.NamesFailed, src.Name)
	}

	return out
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

// requests reads the API and MCP request series, and today's unique visitors (null until the site summary ran).
func (s *Service) requests(ctx context.Context, v view) (Requests, *int, error) {
	api, api4, api5 := requestKeys("api")
	mcp, mcp4, mcp5 := requestKeys("mcp")

	c, err := s.counters(ctx, v, []string{api, api4, api5, mcp, mcp4, mcp5, siteUniques}, nil)
	if err != nil {
		return Requests{}, nil, err
	}

	first, err := s.firstDays(ctx, api, mcp)
	if err != nil {
		return Requests{}, nil, err
	}

	series := func(key, family string) Series {
		return figure{values: c[key], first: first[family]}.series(v.w)
	}

	var uniques *int

	if n, ok := c[siteUniques][v.w.today.Format(dateLayout)]; ok {
		u := int(n)
		uniques = &u
	}

	return Requests{
		API: series(api, api), API4xx: series(api4, api), API5xx: series(api5, api),
		MCP: series(mcp, mcp), MCP4xx: series(mcp4, mcp), MCP5xx: series(mcp5, mcp),
	}, uniques, nil
}
