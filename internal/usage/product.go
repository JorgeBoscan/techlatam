package usage

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/kcut"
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
	FunnelTotals       FunnelTotals     `json:"funnel_totals"`
	Channels           Channels         `json:"channels"`
}

// FunnelTotals is the distinct people who signed up in the range and reached each step, as cohort cells.
type FunnelTotals struct {
	SignedUp     Cell `json:"signed_up"`
	Onboarded    Cell `json:"onboarded"`
	FirstSaved   Cell `json:"first_saved"`
	FirstApplied Cell `json:"first_applied"`
	FirstMCP     Cell `json:"first_mcp"`
}

// Channels are the web and MCP figures of the range.
type Channels struct {
	Web ChannelFigures `json:"web"`
	MCP ChannelFigures `json:"mcp"`
}

// ChannelFigures is one channel's distinct active people in the range and the range before (null before the channel
// split began), and its week-4 retention (null when no sign-up week of the range has finished week 4).
type ChannelFigures struct {
	ActiveUsers         Cell         `json:"active_users"`
	PreviousActiveUsers *Cell        `json:"previous_active_users"`
	RetentionW4         *RetentionW4 `json:"retention_w4"`
}

// RetentionW4 is the people of the finished sign-up weeks and how many of them were active on the channel in week 4.
type RetentionW4 struct {
	Size   Cell `json:"size"`
	Active Cell `json:"active"`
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
	Screen   string  `json:"screen"`
	Views    int     `json:"views"`
	Previous *int    `json:"previous"`
	Points   []Point `json:"points"`
}

// ToolRow is one MCP tool's calls over the range and the range before.
type ToolRow struct {
	Tool     string  `json:"tool"`
	Calls    int     `json:"calls"`
	Previous *int    `json:"previous"`
	Points   []Point `json:"points"`
}

// SourceRow is one source's jobs open and the people who saved or applied to one of its jobs.
type SourceRow struct {
	Source  string `json:"source"`
	Open    int    `json:"open"`
	Saved   Cell   `json:"saved"`
	Applied Cell   `json:"applied"`
}

type useRow struct {
	name   string
	cur    int
	prev   *int
	points []Point
}

// Product returns the Product tab for the last days days. It writes the audit row first.
func (s *Service) Product(ctx context.Context, admin uuid.UUID, days int) (Product, error) {
	v, err := s.begin(ctx, admin, TabProduct, days)
	if err != nil {
		return Product{}, err
	}

	out := Product{Days: days, GeneratedAt: v.now}

	daily, err := s.daily(ctx, v)
	if err != nil {
		return Product{}, err
	}

	if err = s.cohorts(ctx, v, recentSignups(daily, v.w.today), &out); err != nil {
		return Product{}, err
	}

	if out.DAU, err = s.dau(ctx, v, daily); err != nil {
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
func (s *Service) cohorts(ctx context.Context, v view, recent recentDays, out *Product) error {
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
	sizes := make(map[string]kcut.Part, len(funnel)) // each week's sign-ups: the count and the cell shown for it

	for _, r := range funnel {
		week := r.WeekStart.Time.UTC().Format(dateLayout)
		sizes[week] = kcut.Part{N: int(r.SignedUp), Shown: recent.signUpCell(week, int(r.SignedUp), v.minGroup)}
		out.Funnel = append(out.Funnel, FunnelWeek{
			WeekStart:    week,
			SignedUp:     sizes[week].Shown,
			Onboarded:    cell(int(r.Onboarded), v.minGroup),
			FirstSaved:   cell(int(r.FirstSaved), v.minGroup),
			FirstApplied: cell(int(r.FirstApplied), v.minGroup),
			FirstMCP:     cell(int(r.FirstMcp), v.minGroup),
		})
	}

	retained := retainedCounts(ret)
	out.Retention = retention(sizes, retained[channelAny], v, unionPinned(retained, v.minGroup))
	out.RetentionByChannel = ChannelRetention{
		Web: retention(sizes, retained[channelWeb], v, nil), MCP: retention(sizes, retained[channelMCP], v, nil),
	}

	return s.people(ctx, v, recent, out, funnel, sizes, retained)
}

// weekParts are one funnel step over the weeks as a total covers them: each week's count and the cell shown for it.
func weekParts(
	rows []store.UsageFunnelRow, weeks []FunnelWeek, raw func(store.UsageFunnelRow) int64, shown func(FunnelWeek) Cell,
) []kcut.Part {
	parts := make([]kcut.Part, len(rows))
	for i, r := range rows {
		parts[i] = kcut.Part{N: int(raw(r)), Shown: shown(weeks[i])}
	}

	return parts
}

// funnelTotals are the range's steps. Each total beside the weekly funnel cells goes through kcut.Totals over the cells
// as shown (a week's sign-ups can be hidden above k by the recent days), so a hidden week cannot be read off by
// subtraction; the sign-ups also go beside today's and yesterday's, which sit inside the same weeks.
func funnelTotals(
	t store.UsageFunnelTotalsRow, rows []store.UsageFunnelRow, weeks []FunnelWeek, recent recentDays, k int,
) FunnelTotals {
	step := func(
		n int64, raw func(store.UsageFunnelRow) int64, shown func(FunnelWeek) Cell, extra ...[]kcut.Part,
	) Cell {
		return kcut.Totals(int(n), k, append(extra, weekParts(rows, weeks, raw, shown))...)
	}

	return FunnelTotals{
		SignedUp: step(t.SignedUp, func(r store.UsageFunnelRow) int64 { return r.SignedUp },
			func(w FunnelWeek) Cell { return w.SignedUp }, recent.parts()),
		Onboarded: step(t.Onboarded, func(r store.UsageFunnelRow) int64 { return r.Onboarded },
			func(w FunnelWeek) Cell { return w.Onboarded }),
		FirstSaved: step(t.FirstSaved, func(r store.UsageFunnelRow) int64 { return r.FirstSaved },
			func(w FunnelWeek) Cell { return w.FirstSaved }),
		FirstApplied: step(t.FirstApplied, func(r store.UsageFunnelRow) int64 { return r.FirstApplied },
			func(w FunnelWeek) Cell { return w.FirstApplied }),
		FirstMCP: step(t.FirstMcp, func(r store.UsageFunnelRow) int64 { return r.FirstMcp },
			func(w FunnelWeek) Cell { return w.FirstMCP }),
	}
}

// people fills the range's exact distinct-people totals: the funnel's steps and each channel's active people and
// week-4 retention. Every count of people goes through cell, like the weekly tables.
func (s *Service) people(
	ctx context.Context, v view, recent recentDays, out *Product, funnel []store.UsageFunnelRow,
	sizes map[string]kcut.Part, retained map[string]map[string]map[int]int,
) error {
	// The totals count the weeks the funnel shows (from its first week to today), never the range's partial first week
	// that no week cell covers; with no week shown they count from tomorrow, which is nobody.
	from := v.w.today.AddDate(0, 0, 1)
	if len(out.Funnel) > 0 {
		from, _ = time.Parse(dateLayout, out.Funnel[0].WeekStart) // written by this package a moment ago
	}

	t, err := s.cfg.Store.UsageFunnelTotals(
		ctx,
		store.UsageFunnelTotalsParams{FromDay: pgDate(from), Excluded: v.excluded},
	)
	if err != nil {
		return fmt.Errorf("usage: funnel totals: %w", err)
	}

	out.FunnelTotals = funnelTotals(t, funnel, out.Funnel, recent, v.minGroup)

	cur, prev, err := s.channelPeople(ctx, v)
	if err != nil {
		return err
	}

	out.Channels = Channels{
		Web: channelFigures(channelWeb, cur, prev, sizes, retained, v),
		MCP: channelFigures(channelMCP, cur, prev, sizes, retained, v),
	}

	return nil
}

// channelPeople is the distinct people active per channel in the range and in the range before; prev is nil when that
// range starts before the channel split began (its days are "no data", not zero).
func (s *Service) channelPeople(ctx context.Context, v view) (cur, prev map[string]int, err error) {
	start, err := s.cfg.Store.UsageChannelStart(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("usage: channel start: %w", err)
	}

	read := func(days []time.Time) (map[string]int, error) {
		rows, readErr := s.cfg.Store.UsageChannelPeople(ctx, store.UsageChannelPeopleParams{
			FromDay: pgDate(days[0]), ToDay: pgDate(days[len(days)-1]), Excluded: v.excluded,
		})
		if readErr != nil {
			return nil, fmt.Errorf("usage: channel people: %w", readErr)
		}

		out := make(map[string]int, len(rows))
		for _, r := range rows {
			out[r.Channel] = int(r.People)
		}

		return out, nil
	}

	if cur, err = read(v.w.current()); err != nil {
		return nil, nil, err
	}

	if start.Valid && !start.Time.UTC().After(v.w.start()) {
		prev, err = read(v.w.previous())
	}

	return cur, prev, err
}

// channelFigures is one channel's cells; prev is nil when the previous range has no channel data.
func channelFigures(
	channel string,
	cur, prev map[string]int,
	sizes map[string]kcut.Part,
	retained map[string]map[string]map[int]int,
	v view,
) ChannelFigures {
	out := ChannelFigures{
		ActiveUsers: cell(cur[channel], v.minGroup),
		RetentionW4: retentionW4(sizes, retained[channel], v),
	}

	if prev != nil {
		c := cell(prev[channel], v.minGroup)
		out.PreviousActiveUsers = &c
	}

	return out
}

// retentionW4 is week-4 retention over the sign-up weeks of the range whose week 4 has ended for the whole cohort (the
// same rule as the weekly tables); nil when there is no such week.
func retentionW4(sizes map[string]kcut.Part, retained map[string]map[int]int, v view) *RetentionW4 {
	var size, active []kcut.Part

	for week, part := range sizes {
		start, _ := time.Parse(dateLayout, week) // written by this package a moment ago
		if weekEnded(start, retentionWeeks[2], v.w.today) {
			n := retained[week][retentionWeeks[2]]
			size, active = append(size, part), append(active, kcut.Part{N: n, Shown: cell(n, v.minGroup)})
		}
	}

	if len(size) == 0 {
		return nil
	}

	// Both go through kcut.Total against the weekly cells of the same weeks in retention_by_channel.
	return &RetentionW4{
		Size: kcut.Total(sumOf(size), size, v.minGroup), Active: kcut.Total(sumOf(active), active, v.minGroup),
	}
}

func sumOf(parts []kcut.Part) int {
	var total int
	for _, p := range parts {
		total += p.N
	}

	return total
}

// weekEnded reports whether retention week n has ended for the whole sign-up week starting at start: its last member
// signs up six days after the Monday, and week n ends 7n+6 days after that.
func weekEnded(start time.Time, n int, today time.Time) bool {
	return today.After(start.AddDate(0, 0, daysPerWeek*(n+2)-2))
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
func retention(
	sizes map[string]kcut.Part, retained map[string]map[int]int, v view, suppress func(week string, n int) bool,
) []RetentionWeek {
	weeks := make([]string, 0, len(sizes))
	for week := range sizes {
		weeks = append(weeks, week)
	}

	slices.Sort(weeks)

	out := make([]RetentionWeek, 0, len(weeks))

	for _, week := range weeks {
		start, _ := time.Parse(dateLayout, week) // written by this package a moment ago
		cellFor := func(n int) *Cell {
			if !weekEnded(start, n, v.w.today) {
				return nil
			}

			if suppress != nil && suppress(week, n) {
				c := Cell{Lt: v.minGroup}

				return &c
			}

			c := cell(retained[week][n], v.minGroup)

			return &c
		}

		out = append(out, RetentionWeek{
			WeekStart: week, Size: sizes[week].Shown,
			W1: cellFor(retentionWeeks[0]), W2: cellFor(retentionWeeks[1]),
			W4: cellFor(retentionWeeks[2]), W8: cellFor(retentionWeeks[3]),
		})
	}

	return out
}

// unionPinned says which any-channel retention cells must be hidden (see kcut.UnionPinned).
func unionPinned(retained map[string]map[string]map[int]int, k int) func(week string, n int) bool {
	return func(week string, n int) bool {
		return kcut.UnionPinned(
			retained[channelAny][week][n], retained[channelWeb][week][n], retained[channelMCP][week][n], k,
		)
	}
}

// dau is the daily active accounts: the total from user_active_days, the channels from user_channel_days (null
// before that table has rows).
func (s *Service) dau(ctx context.Context, v view, daily map[string]byDay) (DAU, error) {
	channels, err := s.channelStart(ctx)
	if err != nil {
		return DAU{}, err
	}

	return newDAU(daily, channels).series(v.w, v.minGroup), nil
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
		screens = append(screens, ScreenRow{Screen: r.name, Views: r.cur, Previous: r.prev, Points: r.points})
	}

	tools := make([]ToolRow, 0)
	for _, r := range useRows(c, toolPrefix, first[toolPrefix], v.w) {
		tools = append(tools, ToolRow{Tool: r.name, Calls: r.cur, Previous: r.prev, Points: r.points})
	}

	return screens, tools, nil
}

// useRows sums each key with the prefix over both ranges, most used first.
func useRows(c map[string]byDay, prefix string, first *time.Time, w window) []useRow {
	cur, prev := totals(c, prefix, w.current()), totals(c, prefix, w.previous())
	hasPrev := hasPrevious(first, w)
	out := make([]useRow, 0, len(cur))

	for name, n := range cur {
		// A plain count per day (calls and views are not people): null before the family's first day, 0 after it.
		row := useRow{name: name, cur: n, points: figure{values: c[prefix+name], first: first}.points(w.current())}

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
