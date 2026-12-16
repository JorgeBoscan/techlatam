package usage

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// daysPerWeek is the length of a sign-up week and of a retention week.
const daysPerWeek = 7

// The counter key prefixes of the per-screen and per-tool counters.
const (
	screenPrefix = "screen:"
	toolPrefix   = "tool:"
)

// Retention channels: any is the website or MCP (the older user_active_days), web and mcp the channel split.
const (
	channelAny = "any"
	channelWeb = "web"
	channelMCP = "mcp"
)

// retentionWeeks are the weeks after sign-up the retention table reports; week N covers days [7N, 7N+6] after the
// person's own sign-up day.
var retentionWeeks = [...]int{1, 2, 4, 8}

// Product is the Product tab.
type Product struct {
	Days               int              `json:"days"`
	GeneratedAt        time.Time        `json:"generated_at"`
	Funnel             []FunnelWeek     `json:"funnel"`
	Retention          []RetentionWeek  `json:"retention"`
	DAU                DAU              `json:"dau"`
	RetentionByChannel ChannelRetention `json:"retention_by_channel"`
	Screens            []ScreenRow      `json:"screens"`
	Tools              []ToolRow        `json:"tools"`
	SourceValue        []SourceRow      `json:"source_value"`
}

// FunnelWeek is one sign-up week: how many signed up and reached each milestone.
type FunnelWeek struct {
	WeekStart    string `json:"week_start"`
	SignedUp     Cell   `json:"signed_up"`
	Onboarded    Cell   `json:"onboarded"`
	FirstSaved   Cell   `json:"first_saved"`
	FirstApplied Cell   `json:"first_applied"`
	FirstMCP     Cell   `json:"first_mcp"`
}

// RetentionWeek is one sign-up week's size and how many were active again in weeks 1, 2, 4 and 8 (null until the
// week has ended for the whole cohort).
type RetentionWeek struct {
	WeekStart string `json:"week_start"`
	Size      Cell   `json:"size"`
	W1        *Cell  `json:"w1"`
	W2        *Cell  `json:"w2"`
	W4        *Cell  `json:"w4"`
	W8        *Cell  `json:"w8"`
}

// ChannelRetention is the retention table for each channel.
type ChannelRetention struct {
	Web []RetentionWeek `json:"web"`
	MCP []RetentionWeek `json:"mcp"`
}

// DAU is the daily active accounts, in total and by channel (null before the channel split began).
type DAU struct {
	Total Series `json:"total"`
	Web   Series `json:"web"`
	MCP   Series `json:"mcp"`
}

// ScreenRow is one screen's views over the range and the range before.
type ScreenRow struct {
	Screen   string `json:"screen"`
	Views    int    `json:"views"`
	Previous *int   `json:"previous"`
}

// ToolRow is one MCP tool's calls over the range and the range before.
type ToolRow struct {
	Tool     string `json:"tool"`
	Calls    int    `json:"calls"`
	Previous *int   `json:"previous"`
}

// SourceRow is one source's jobs open and the people who saved or applied to one of its jobs.
type SourceRow struct {
	Source  string `json:"source"`
	Open    int    `json:"open"`
	Saved   Cell   `json:"saved"`
	Applied Cell   `json:"applied"`
}

type useRow struct {
	name string
	cur  int
	prev *int
}

// Product returns the Product tab for the last days days. It writes the audit row first.
func (s *Service) Product(ctx context.Context, admin uuid.UUID, days int) (Product, error) {
	v, err := s.begin(ctx, admin, TabProduct, days)
	if err != nil {
		return Product{}, err
	}

	out := Product{Days: days, GeneratedAt: v.now}

	if err = s.cohorts(ctx, v, &out); err != nil {
		return Product{}, err
	}

	if out.DAU, err = s.dau(ctx, v); err != nil {
		return Product{}, err
	}

	if out.Screens, out.Tools, err = s.use(ctx, v); err != nil {
		return Product{}, err
	}

	out.SourceValue, err = s.sourceValue(ctx, v)
	if err != nil {
		return Product{}, err
	}

	return out, nil
}

// cohorts fills the funnel and the three retention tables.
func (s *Service) cohorts(ctx context.Context, v view, out *Product) error {
	from := v.w.today.AddDate(0, 0, -(v.w.days - 1))

	funnel, err := s.cfg.Store.UsageFunnel(ctx, store.UsageFunnelParams{FromDay: pgDate(from), Excluded: v.excluded})
	if err != nil {
		return fmt.Errorf("usage: funnel: %w", err)
	}

	ret, err := s.cfg.Store.UsageRetention(ctx, store.UsageRetentionParams{FromDay: pgDate(from), Excluded: v.excluded})
	if err != nil {
		return fmt.Errorf("usage: retention: %w", err)
	}

	out.Funnel = make([]FunnelWeek, 0, len(funnel))
	sizes := make(map[string]int, len(funnel))

	for _, r := range funnel {
		week := r.WeekStart.Time.UTC().Format(dateLayout)
		sizes[week] = int(r.SignedUp)
		out.Funnel = append(out.Funnel, FunnelWeek{
			WeekStart: week, SignedUp: cell(int(r.SignedUp), v.minGroup), Onboarded: cell(int(r.Onboarded), v.minGroup),
			FirstSaved: cell(int(r.FirstSaved), v.minGroup), FirstApplied: cell(int(r.FirstApplied), v.minGroup),
			FirstMCP: cell(int(r.FirstMcp), v.minGroup),
		})
	}

	retained := retainedCounts(ret)
	out.Retention = retention(sizes, retained[channelAny], v)
	out.RetentionByChannel = ChannelRetention{
		Web: retention(sizes, retained[channelWeb], v), MCP: retention(sizes, retained[channelMCP], v),
	}

	return nil
}

// retainedCounts indexes the retention rows by channel, then week_start, then retention week.
func retainedCounts(rows []store.UsageRetentionRow) map[string]map[string]map[int]int {
	out := map[string]map[string]map[int]int{}

	for _, r := range rows {
		week := r.WeekStart.Time.UTC().Format(dateLayout)

		if out[r.Channel] == nil {
			out[r.Channel] = map[string]map[int]int{}
		}

		if out[r.Channel][week] == nil {
			out[r.Channel][week] = map[int]int{}
		}

		out[r.Channel][week][int(r.Week)] = int(r.Retained)
	}

	return out
}

// retention is one table: a row per sign-up week, a cell per retention week once that week has ended for the whole
// cohort (the last member signs up six days after the week's Monday, and week n ends 7n+6 days after that).
func retention(sizes map[string]int, retained map[string]map[int]int, v view) []RetentionWeek {
	weeks := make([]string, 0, len(sizes))
	for week := range sizes {
		weeks = append(weeks, week)
	}

	slices.Sort(weeks)

	out := make([]RetentionWeek, 0, len(weeks))

	for _, week := range weeks {
		start, _ := time.Parse(dateLayout, week) // written by this package a moment ago
		cellFor := func(n int) *Cell {
			if !v.w.today.After(start.AddDate(0, 0, daysPerWeek*(n+2)-2)) {
				return nil
			}

			c := cell(retained[week][n], v.minGroup)

			return &c
		}

		out = append(out, RetentionWeek{
			WeekStart: week, Size: cell(sizes[week], v.minGroup),
			W1: cellFor(retentionWeeks[0]), W2: cellFor(retentionWeeks[1]),
			W4: cellFor(retentionWeeks[2]), W8: cellFor(retentionWeeks[3]),
		})
	}

	return out
}

// dau is the daily active accounts: the total from user_active_days, the channels from user_channel_days (null
// before that table has rows).
func (s *Service) dau(ctx context.Context, v view) (DAU, error) {
	daily, err := s.daily(ctx, v)
	if err != nil {
		return DAU{}, err
	}

	start, err := s.cfg.Store.UsageChannelStart(ctx)
	if err != nil {
		return DAU{}, fmt.Errorf("usage: channel start: %w", err)
	}

	var channels *time.Time

	if start.Valid {
		d := start.Time.UTC()
		channels = &d
	}

	return DAU{
		Total: figure{values: daily["dau"], first: &always}.series(v.w),
		Web:   figure{values: daily["dau_"+channelWeb], first: channels}.series(v.w),
		MCP:   figure{values: daily["dau_"+channelMCP], first: channels}.series(v.w),
	}, nil
}

// use is the views per screen and the calls per MCP tool over the range and the range before. A previous total is
// null when the counters had not started by the last day of that range.
func (s *Service) use(ctx context.Context, v view) ([]ScreenRow, []ToolRow, error) {
	c, err := s.counters(ctx, v, nil, []string{screenPrefix, toolPrefix})
	if err != nil {
		return nil, nil, err
	}

	first, err := s.firstDays(ctx, screenPrefix, toolPrefix)
	if err != nil {
		return nil, nil, err
	}

	screens := make([]ScreenRow, 0)
	for _, r := range useRows(c, screenPrefix, first[screenPrefix], v.w) {
		screens = append(screens, ScreenRow{Screen: r.name, Views: r.cur, Previous: r.prev})
	}

	tools := make([]ToolRow, 0)
	for _, r := range useRows(c, toolPrefix, first[toolPrefix], v.w) {
		tools = append(tools, ToolRow{Tool: r.name, Calls: r.cur, Previous: r.prev})
	}

	return screens, tools, nil
}

// useRows sums each key with the prefix over both ranges, most used first.
func useRows(c map[string]byDay, prefix string, first *time.Time, w window) []useRow {
	cur, prev := totals(c, prefix, w.current()), totals(c, prefix, w.previous())
	hasPrev := first != nil && !first.After(w.previous()[w.days-1])
	out := make([]useRow, 0, len(cur))

	for name, n := range cur {
		row := useRow{name: name, cur: n}

		if hasPrev {
			p := prev[name]
			row.prev = &p
		}

		out = append(out, row)
	}

	slices.SortFunc(out, func(a, b useRow) int {
		if a.cur != b.cur {
			return b.cur - a.cur
		}

		return strings.Compare(a.name, b.name)
	})

	return out
}

// sourceValue is each source's open jobs and the people who saved or applied to one of its jobs.
func (s *Service) sourceValue(ctx context.Context, v view) ([]SourceRow, error) {
	rows, err := s.cfg.Store.UsageSourceValue(ctx, v.excluded)
	if err != nil {
		return nil, fmt.Errorf("usage: source value: %w", err)
	}

	out := make([]SourceRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, SourceRow{
			Source: r.Source, Open: int(r.OpenJobs),
			Saved: cell(int(r.Saved), v.minGroup), Applied: cell(int(r.Applied), v.minGroup),
		})
	}

	return out, nil
}
