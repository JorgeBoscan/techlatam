package usage

import (
	"context"
	"fmt"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/kcut"
)

// Daily counts of people go through the same cut as the weekly cells: a day under k people is shown as {lt: k} (a
// point with a null value and `lt`), and a total over days is hidden whenever a hidden day is in it, because the total
// minus the visible days would give the hidden days back. Counts of events (requests, runs, votes, reviews, reports,
// views, calls) are not people and stay plain.

// dauFigures are the daily active accounts: any channel, and by channel (nil first: the split has not begun).
type dauFigures struct{ total, web, mcp figure }

// recentDay is one of the last two days (today, yesterday) and its exact sign-up count.
type recentDay struct {
	day time.Time
	n   int
}

// recentDays are the sign-ups of today and yesterday: the counts Operations shows as today.signups and
// today.previous_signups. They sit inside the week cells of the Product tab (funnel, retention sizes) and its range
// total, so those go through the cut together with them: a week minus today's and yesterday's sign-ups would otherwise
// give back a hidden day, or a group of 1 to k-1 people no cell names.
type recentDays []recentDay

func newDAU(daily map[string]byDay, channels *time.Time) dauFigures {
	return dauFigures{
		total: figure{values: daily["dau"], first: &always},
		web:   figure{values: daily["dau_"+channelWeb], first: channels},
		mcp:   figure{values: daily["dau_"+channelMCP], first: channels},
	}
}

// channelStart is the first day of the channel split, nil before the table has rows.
func (s *Service) channelStart(ctx context.Context) (*time.Time, error) {
	start, err := s.cfg.Store.UsageChannelStart(ctx)
	if err != nil {
		return nil, fmt.Errorf("usage: channel start: %w", err)
	}

	if !start.Valid {
		return nil, nil //nolint:nilnil // no channel row yet is a valid answer: every channel day is then null
	}

	d := start.Time.UTC()

	return &d, nil
}

// cellOfValue is the cut of a count that may be missing (nil: nothing collected).
func cellOfValue(v *float64, minGroup int) *Cell {
	if v == nil {
		return nil
	}

	c := cell(int(*v), minGroup)

	return &c
}

// exactCell is a count shown as it is (nil: nothing collected): the sign-up counts, which are never hidden.
func exactCell(v *float64) *Cell {
	if v == nil {
		return nil
	}

	c := Cell{N: int(*v)}

	return &c
}

// day is one day's cut figures (nil: not collected). The any-channel cell is hidden too when it would pin a hidden
// channel cell (kcut.UnionPinned), so the three cannot be subtracted against each other.
func (d dauFigures) day(day time.Time, minGroup int) (total, web, mcp *Cell) {
	t, w, m := d.total.value(day), d.web.value(day), d.mcp.value(day)
	total, web, mcp = cellOfValue(t, minGroup), cellOfValue(w, minGroup), cellOfValue(m, minGroup)

	if t != nil && w != nil && m != nil && kcut.UnionPinned(int(*t), int(*w), int(*m), minGroup) {
		*total = kcut.Hidden(minGroup)
	}

	return total, web, mcp
}

// series is the three daily series over w.
func (d dauFigures) series(w window, minGroup int) DAU {
	shown := func(pick func(t, w, m *Cell) *Cell) func(time.Time) *Cell {
		return func(day time.Time) *Cell {
			t, web, mcp := d.day(day, minGroup)

			return pick(t, web, mcp)
		}
	}

	return DAU{
		Total: d.total.peopleSeries(w, shown(func(t, _, _ *Cell) *Cell { return t }), minGroup),
		Web:   d.web.peopleSeries(w, shown(func(_, web, _ *Cell) *Cell { return web }), minGroup),
		MCP:   d.mcp.peopleSeries(w, shown(func(_, _, mcp *Cell) *Cell { return mcp }), minGroup),
	}
}

// pointOf is a day's response point: a count, {value: null, lt: k} when it is hidden, null when nothing was collected.
func pointOf(day time.Time, c *Cell) Point {
	p := Point{Date: day.Format(dateLayout)}

	switch {
	case c == nil:
	case c.Lt > 0:
		p.Lt = c.Lt
	default:
		n := float64(c.N)
		p.Value = &n
	}

	return p
}

// peopleSeries builds the response series of a count of people over w; shown is each day's cut cell.
func (f figure) peopleSeries(w window, shown func(time.Time) *Cell, minGroup int) Series {
	cur := w.current()
	out := Series{Points: make([]Point, len(cur))}

	for i, d := range cur {
		out.Points[i] = pointOf(d, shown(d))
	}

	out.Total, out.TotalLt = f.peopleTotal(cur, shown, minGroup)
	out.PreviousTotal, out.PreviousTotalLt = f.peopleTotal(w.previous(), shown, minGroup)
	out.Change = change(out.Total, out.PreviousTotal)

	return out
}

// peopleTotal is the sum of a count of people over days, or (nil, k) when it is hidden: under k, or leaving a hidden
// day to recover (kcut.Total over the days' true counts), or covering a day hidden only by the union rule.
func (f figure) peopleTotal(days []time.Time, shown func(time.Time) *Cell, minGroup int) (*float64, int) {
	var parts []kcut.Part

	sum := 0

	for _, d := range days {
		v := f.value(d)
		if v == nil {
			continue
		}

		n := int(*v)
		parts, sum = append(parts, kcut.Part{N: n, Shown: *shown(d)}), sum+n
	}

	if len(parts) == 0 {
		return nil, 0
	}

	if kcut.Total(sum, parts, minGroup).Lt > 0 {
		return nil, minGroup
	}

	total := float64(sum)

	return &total, 0
}

func recentSignups(daily map[string]byDay, today time.Time) recentDays {
	signups := figure{values: daily["signups"], first: &always}
	yesterday := today.AddDate(0, 0, -1)

	return recentDays{{today, int(*signups.value(today))}, {yesterday, int(*signups.value(yesterday))}}
}

// parts are the recent days as a total covers them.
func (r recentDays) parts() []kcut.Part {
	return r.within(time.Time{}, time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC))
}

// within is the recent days from start up to, not including, end.
func (r recentDays) within(start, end time.Time) []kcut.Part {
	var out []kcut.Part

	for _, d := range r {
		if !d.day.Before(start) && d.day.Before(end) {
			out = append(out, kcut.Part{N: d.n, Shown: Cell{N: d.n}})
		}
	}

	return out
}

// signUpCell is the sign-up count of the week starting on the Monday week, cut together with the recent days inside it.
func (r recentDays) signUpCell(week string, n, minGroup int) Cell {
	start, _ := time.Parse(dateLayout, week) // written by this package a moment ago

	return kcut.Total(n, r.within(start, start.AddDate(0, 0, daysPerWeek)), minGroup)
}
