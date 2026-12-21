package usage_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// signUps creates n accounts on the given day.
func (r *rig) signUps(t *testing.T, day string, n int) {
	t.Helper()

	for i := range n {
		r.user(t, fmt.Sprintf("su%d-%s@example.test", i, day), day+"T09:00:00Z")
	}
}

// inWeek keeps the cells of the recent days (date -> cell) that fall in the week starting on monday.
func inWeek(monday string, recent map[string]usage.Cell) []usage.Cell {
	start, _ := time.Parse("2006-01-02", monday)

	var out []usage.Cell

	for date, c := range recent {
		d, _ := time.Parse("2006-01-02", date)
		if !d.Before(start) && d.Before(start.AddDate(0, 0, 7)) {
			out = append(out, c)
		}
	}

	return out
}

// crossTabRecoveries is what the Operations `today` sign-ups and the Product week cells give away together: a week cell
// (funnel, retention size, retention_by_channel size) or the range total of sign-ups covers today and yesterday, so
// the week minus the visible days is a group the response never names. Every such leftover must be hidden or empty.
func crossTabRecoveries(ops usage.Operations, p usage.Product, now time.Time, k int) []string {
	day := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	recent := map[string]usage.Cell{day: ops.Today.Signups}

	if ops.Today.PreviousSignups != nil {
		recent[yesterday] = *ops.Today.PreviousSignups
	}

	var out []string

	check := func(name string, total usage.Cell, cells []usage.Cell) {
		if problem := recovered(family{name: name, total: total, cells: cells}, k); problem != "" && len(cells) > 0 {
			out = append(out, fmt.Sprintf("%s (clock %s): %s", name, day, problem))
		}
	}

	for _, w := range p.Funnel {
		check("funnel "+w.WeekStart+" signed_up", w.SignedUp, inWeek(w.WeekStart, recent))
	}

	for name, rows := range map[string][]usage.RetentionWeek{
		"retention": p.Retention, "retention_by_channel.web": p.RetentionByChannel.Web,
		"retention_by_channel.mcp": p.RetentionByChannel.MCP,
	} {
		for _, w := range rows {
			check(name+" "+w.WeekStart+" size", w.Size, inWeek(w.WeekStart, recent))
		}
	}

	all := make([]usage.Cell, 0, len(recent))
	for _, c := range recent {
		all = append(all, c)
	}

	check("funnel_totals.signed_up", p.FunnelTotals.SignedUp, all)

	return append(out, soleHiddenWeek(p, recent, k)...)
}

// soleHiddenWeek is the attack through the range total: the total minus the visible week cells is the one hidden week
// (a week can be hidden while its count is at least k, when the recent days inside it would give it back), and that
// week minus the visible recent days inside it is a group the response never names. Visibility is read from the cells
// as shown. It needs a range with no partial first week, which the seeds leave empty.
func soleHiddenWeek(p usage.Product, recent map[string]usage.Cell, k int) []string {
	if hidden(p.FunnelTotals.SignedUp) {
		return nil
	}

	left, monday, sole := p.FunnelTotals.SignedUp.N, "", 0

	for _, w := range p.Funnel {
		if hidden(w.SignedUp) {
			monday, sole = w.WeekStart, sole+1
		} else {
			left -= w.SignedUp.N
		}
	}

	if sole != 1 {
		return nil
	}

	for _, c := range inWeek(monday, recent) {
		if !hidden(c) {
			left -= c.N
		}
	}

	if left < 1 || left >= k {
		return nil
	}

	return []string{
		fmt.Sprintf("funnel_totals.signed_up minus the visible weeks and days leaves %d people of the hidden "+
			"week %s, fewer than %d", left, monday, k),
	}
}

// Privacy tier (FULL): across the Operations and Product responses, which are computed from the same counts and the
// same clock, no hidden sign-up count and no unnamed group of 1 to k-1 people can be computed exactly: a week cell, a
// retention size or the range total minus today's and yesterday's sign-ups (the visible ones) leaves a group that is
// hidden or empty. Monday (yesterday is in the previous week), Tuesday and Wednesday clocks.
func TestCrossTabs_NoSignUpCountCanBeRecoveredFromAWeekAndToday(t *testing.T) {
	const k = 5

	scenarios := map[string]map[string]int{
		"3 on Monday, 5 on Tuesday": {"2026-12-14": 3, "2026-12-15": 5},
		"a small Sunday ends a big week": {
			"2026-12-07": 6, "2026-12-08": 6, "2026-12-09": 6, "2026-12-13": 2, "2026-12-14": 1, "2026-12-15": 2,
			"2026-12-16": 6,
		},
		// The reviewer's case (round 4): the current week is hidden by the recent-day rule while its count is above k.
		"four full weeks, then 3 and 5": {
			"2026-11-17": 5, "2026-11-24": 5, "2026-12-01": 5, "2026-12-08": 5, "2026-12-14": 3, "2026-12-15": 5,
		},
		"three full weeks, then 3, 5 and 5": {
			"2026-11-24": 5, "2026-12-01": 5, "2026-12-08": 5, "2026-12-14": 3, "2026-12-15": 5, "2026-12-16": 5,
		},
		"one early day under k":      {"2026-12-14": 2, "2026-12-15": 7, "2026-12-16": 8},
		"today and yesterday hidden": {"2026-12-13": 1, "2026-12-14": 1, "2026-12-15": 3, "2026-12-16": 2},
		"every day above k": {
			"2026-12-07": 6, "2026-12-08": 6, "2026-12-13": 6, "2026-12-14": 6, "2026-12-15": 6, "2026-12-16": 6,
		},
	}

	for name, signups := range scenarios {
		for _, clock := range []string{"2026-12-14", "2026-12-15", "2026-12-16"} {
			t.Run(name+" at "+clock, func(t *testing.T) {
				now, _ := time.Parse("2006-01-02", clock)
				now = now.Add(12 * time.Hour)
				r := newRig(t, k, func(c *usage.Config) { c.Now = func() time.Time { return now } })

				for day, n := range signups {
					if day <= clock {
						r.signUps(t, day, n)
					}
				}

				ops := r.ops(t, 7)

				for _, days := range []int{7, 30} {
					p := r.product(t, days)
					for _, problem := range crossTabRecoveries(ops, p, now, k) {
						t.Errorf("%d days: %s", days, problem)
					}

					// Positive control: nothing is hidden when nothing could be recovered (6 a day: 18-6-6 = 6).
					if name == "every day above k" && clock == "2026-12-16" {
						if w := find(
							t,
							p.Funnel,
							func(w usage.FunnelWeek) bool { return w.WeekStart == "2026-12-14" },
						); w.SignedUp != (usage.Cell{N: 18}) {
							t.Errorf("%d days: funnel 2026-12-14 signed_up = %+v, want 18", days, w.SignedUp)
						}
					}
				}
			})
		}
	}

}

// funnel_totals counts only the weeks the funnel shows, so the range total is the sum of the week cells and the
// range's uncovered partial first week is in no figure: the 7-day total minus the 30-day total names no single day. The
// reviewer's case A: Monday 12-14, k=5, 5 sign-ups on each of 11-17, 11-24 and 12-01, 2 on Monday 12-07, 5 on Thursday
// 12-10 and 5 today.
func TestProduct_FunnelTotalsCountOnlyTheWeeksTheFunnelShows(t *testing.T) {
	const k = 5

	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	r := newRig(t, k, func(c *usage.Config) { c.Now = func() time.Time { return now } })

	for day, n := range map[string]int{
		"2026-11-17": 5, "2026-11-24": 5, "2026-12-01": 5, "2026-12-07": 2, "2026-12-10": 5, "2026-12-14": 5,
	} {
		r.signUps(t, day, n)
	}

	for _, days := range []int{7, 30, 90} {
		p := r.product(t, days)
		sum := 0

		for _, w := range p.Funnel {
			if hidden(w.SignedUp) {
				t.Fatalf("%d days: week %s is hidden; the seed keeps every week visible", days, w.WeekStart)
			}

			sum += w.SignedUp.N
		}

		if p.FunnelTotals.SignedUp != (usage.Cell{N: sum}) {
			t.Errorf("%d days: funnel_totals.signed_up = %+v, want the sum of the weeks shown, %d", days,
				p.FunnelTotals.SignedUp, sum)
		}
	}
}
