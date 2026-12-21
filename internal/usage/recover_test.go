package usage_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// week is one sign-up cohort of a seed: n people sign up on the day after the Monday, `onboarded` of them onboard (the
// first half of those also save a job, the first quarter apply, the first one connects MCP), and in their week 4
// (days 28-34 after sign-up) `web` of them are active on the web and `mcp` others on MCP (disjoint).
type week struct {
	monday             string
	n, onboarded       int
	web, mcp           int
	signupOffsetInDays int // 0 means the day after the Monday
}

// family is one total with the weekly cells of the same response that cover the same people.
type family struct {
	name  string
	total usage.Cell
	cells []usage.Cell
}

func day(t *testing.T, s string, plus int) string {
	t.Helper()

	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Fatal(err)
	}

	return d.AddDate(0, 0, plus).Format("2006-01-02")
}

// seedWeeks creates the cohorts. Emails are unique per week and person.
func (r *rig) seedWeeks(t *testing.T, weeks []week) {
	t.Helper()

	for _, w := range weeks {
		signup := day(t, w.monday, 1+w.signupOffsetInDays)

		for i := range w.n {
			u := r.user(t, fmt.Sprintf("p%d-%s@example.test", i, w.monday), signup+"T09:00:00Z")

			if i < w.onboarded {
				r.milestones(t, u, i < w.onboarded/2, i < w.onboarded/4, i < 1)
			}

			switch {
			case i < w.web:
				r.activeDay(t, u, day(t, signup, 31), "web")
			case i < w.web+w.mcp:
				r.activeDay(t, u, day(t, signup, 32), "mcp")
			}
		}
	}
}

func hidden(c usage.Cell) bool { return c.Lt > 0 }

// recovered says what an attacker who knows only the response's own numbers learns about the hidden cells of a family:
// the people left over when the visible cells are taken from the total (hidden cells, and the people of the partial
// first week that no weekly cell covers). It reports a leftover under k (a count of fewer than k people read straight
// off the response) or a hidden cell that the leftover pins to one non-zero value. A total that is itself hidden
// reveals nothing.
func recovered(f family, k int) string {
	if hidden(f.total) {
		return ""
	}

	visible, n := 0, 0

	for _, c := range f.cells {
		if hidden(c) {
			n++
		} else {
			visible += c.N
		}
	}

	left := f.total.N - visible

	switch {
	case left >= 1 && left < k:
		return fmt.Sprintf("%s: total %d minus the visible cells %d leaves %d, fewer than %d people", f.name, f.total.N,
			visible, left, k)
	case n >= 1 && left == n*(k-1) && left > 0:
		return fmt.Sprintf("%s: the leftover %d forces each of the %d hidden cells to %d", f.name, left, n, k-1)
	}

	return ""
}

// unionPins says whether a visible any-channel cell and the two channel cells pin a hidden channel cell: the channels'
// people together cover the any-channel people, so a hidden channel is at least a minus the other channel's most.
func unionPins(name string, a usage.Cell, ch [2]usage.Cell, k int) string {
	if hidden(a) {
		return ""
	}

	upper := func(c usage.Cell) int {
		if hidden(c) {
			return k - 1
		}

		return c.N
	}

	for i := range ch {
		if hidden(ch[i]) && a.N-upper(ch[1-i]) >= k-1 {
			return fmt.Sprintf(
				"%s: any-channel %d with the other channel at most %d pins a hidden channel cell to %d",
				name,
				a.N,
				upper(ch[1-i]),
				k-1,
			)
		}
	}

	return ""
}

func cellOf(c *usage.Cell) usage.Cell {
	if c == nil {
		return usage.Cell{N: -1} // not yet ended: no figure at all
	}

	return *c
}

// recoveries tries every subtraction the Product response allows over its own numbers.
func recoveries(p usage.Product, k int) []string {
	var out []string

	add := func(s string) {
		if s != "" {
			out = append(out, s)
		}
	}

	steps := []struct {
		name  string
		total usage.Cell
		get   func(usage.FunnelWeek) usage.Cell
	}{
		{"signed_up", p.FunnelTotals.SignedUp, func(w usage.FunnelWeek) usage.Cell { return w.SignedUp }},
		{"onboarded", p.FunnelTotals.Onboarded, func(w usage.FunnelWeek) usage.Cell { return w.Onboarded }},
		{"first_saved", p.FunnelTotals.FirstSaved, func(w usage.FunnelWeek) usage.Cell { return w.FirstSaved }},
		{"first_applied", p.FunnelTotals.FirstApplied, func(w usage.FunnelWeek) usage.Cell { return w.FirstApplied }},
		{"first_mcp", p.FunnelTotals.FirstMCP, func(w usage.FunnelWeek) usage.Cell { return w.FirstMCP }},
	}

	for _, s := range steps {
		f := family{name: "funnel_totals." + s.name, total: s.total}
		for _, w := range p.Funnel {
			f.cells = append(f.cells, s.get(w))
		}

		add(recovered(f, k))
	}

	// The retention tables repeat each week's sign-ups as `size`: the same total against them.
	for name, rows := range map[string][]usage.RetentionWeek{
		"retention": p.Retention, "retention_by_channel.web": p.RetentionByChannel.Web,
		"retention_by_channel.mcp": p.RetentionByChannel.MCP,
	} {
		f := family{name: "funnel_totals.signed_up vs " + name + ".size", total: p.FunnelTotals.SignedUp}
		for _, w := range rows {
			f.cells = append(f.cells, w.Size)
		}

		add(recovered(f, k))
	}

	for name, ch := range map[string]struct {
		fig  usage.ChannelFigures
		rows []usage.RetentionWeek
	}{"web": {p.Channels.Web, p.RetentionByChannel.Web}, "mcp": {p.Channels.MCP, p.RetentionByChannel.MCP}} {
		if ch.fig.RetentionW4 == nil {
			continue
		}

		size := family{name: "channels." + name + ".retention_w4.size", total: ch.fig.RetentionW4.Size}
		active := family{name: "channels." + name + ".retention_w4.active", total: ch.fig.RetentionW4.Active}

		for _, w := range ch.rows {
			if w.W4 != nil { // the weeks whose week 4 has ended
				size.cells = append(size.cells, w.Size)
				active.cells = append(active.cells, *w.W4)
			}
		}

		add(recovered(size, k))
		add(recovered(active, k))
	}

	for i, any := range p.Retention {
		web, mcp := p.RetentionByChannel.Web[i], p.RetentionByChannel.MCP[i]

		for n, cells := range [][3]*usage.Cell{{any.W1, web.W1, mcp.W1}, {any.W2, web.W2, mcp.W2},
			{any.W4, web.W4, mcp.W4}, {any.W8, web.W8, mcp.W8}} {
			if cells[0] != nil && cells[1] != nil && cells[2] != nil {
				add(unionPins(fmt.Sprintf("week %s, w%d", any.WeekStart, [...]int{1, 2, 4, 8}[n]), cellOf(cells[0]),
					[2]usage.Cell{cellOf(cells[1]), cellOf(cells[2])}, k))
			}
		}
	}

	return out
}

// Privacy tier (FULL), rule PRD F15: no figure covers fewer than k people directly or by combining figures of the same
// response. For every seed below, no subtraction over the Product response's own numbers gives a count under k or pins
// a hidden cell: each total whose leftover would do so is itself {lt: k}.
func TestProduct_NoHiddenCellCanBeRecoveredBySubtraction(t *testing.T) {
	scenarios := map[string][]week{
		// One hidden cell among visible ones in every family: the total minus the visible cells is that cell.
		"one hidden week": {
			{monday: "2026-10-05", n: 9, onboarded: 9, web: 9},
			{monday: "2026-10-12", n: 4, onboarded: 3, web: 2},
			{monday: "2026-10-19", n: 8, onboarded: 8, web: 8},
		},
		// Two hidden cells, one of them zero in a step, with a visible week.
		"two hidden weeks": {
			{monday: "2026-10-05", n: 12, onboarded: 12, web: 10, mcp: 2},
			{monday: "2026-10-12", n: 4, onboarded: 4, web: 4},
			{monday: "2026-10-19", n: 4, onboarded: 4, web: 4},
		},
		// A hidden channel cell pinned by the any-channel cell and the other channel: 10 people, 4 web and 6 MCP.
		"channels cover any": {
			{monday: "2026-10-26", n: 10, onboarded: 10, web: 4, mcp: 6},
			{monday: "2026-10-05", n: 7, onboarded: 7, web: 6, mcp: 1},
		},
		// All weeks visible, and two people in the partial first week (the window starts on Friday Sep 18).
		"partial first week": {
			{monday: "2026-10-05", n: 6, onboarded: 6, web: 6},
			{monday: "2026-10-12", n: 6, onboarded: 6, web: 6},
			{monday: "2026-09-14", n: 2, onboarded: 2, signupOffsetInDays: 5},
		},
	}

	for name, weeks := range scenarios {
		t.Run(name, func(t *testing.T) {
			const k = 5

			r := newRig(t, k)
			r.seedWeeks(t, weeks)
			admin := r.user(t, "viewer-admin@example.test", "2026-01-01T00:00:00Z")

			got, err := r.svc.Product(context.Background(), admin, 90)
			if err != nil {
				t.Fatal(err)
			}

			for _, problem := range recoveries(got, k) {
				t.Error(problem)
			}
		})
	}
}

// The positive control: with every weekly cell visible and no partial week, the totals are shown as numbers (the rule
// hides a total only when its leftover would give something away).
func TestProduct_TotalsStayVisibleWhenNothingCanBeRecovered(t *testing.T) {
	r := newRig(t, 5)
	r.seedWeeks(t, []week{
		{monday: "2026-10-05", n: 7, onboarded: 7, web: 6, mcp: 1},
		{monday: "2026-10-12", n: 8, onboarded: 8, web: 7, mcp: 1},
		{monday: "2026-10-19", n: 9, onboarded: 9, web: 8, mcp: 1},
	})
	admin := r.user(t, "viewer-admin@example.test", "2026-01-01T00:00:00Z")

	got, err := r.svc.Product(context.Background(), admin, 90)
	if err != nil {
		t.Fatal(err)
	}

	if j := cellJSON(t, got.FunnelTotals.SignedUp); j != "24" {
		t.Errorf("funnel_totals.signed_up = %s, want 24", j)
	}

	w4 := got.Channels.Web.RetentionW4
	if w4 == nil || cellJSON(t, w4.Size) != "24" || cellJSON(t, w4.Active) != "21" {
		t.Errorf("web retention_w4 = %+v, want 24 people and 21 active", w4)
	}

	if problems := recoveries(got, 5); len(problems) > 0 {
		t.Errorf("recoverable: %v", problems)
	}
}
