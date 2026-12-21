package usage_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// burstOverview is the overview fixture with a sign-up threshold of its own.
type burstOverview struct {
	usage.Overview
	threshold int
}

// people is who is active on one day: web only, MCP only, both channels, and accounts with no channel row (they
// are in the any-channel count alone).
type people struct{ web, mcp, both, anyOnly int }

// seedDay makes the accounts of one day. Emails are unique per day and person; the accounts were created long before
// every range, so they are no sign-ups of the days under test.
func (r *rig) seedDay(t *testing.T, day string, p people) {
	t.Helper()

	n := 0
	person := func(channels ...string) {
		n++
		u := r.user(t, fmt.Sprintf("d%d-%s@example.test", n, day), "2026-01-01T09:00:00Z")
		r.activeDay(t, u, day, channels...)
	}

	for range p.web {
		person("web")
	}

	for range p.mcp {
		person("mcp")
	}

	for range p.both {
		person("web", "mcp")
	}

	for range p.anyOnly {
		person()
	}
}

func (r *rig) product(t *testing.T, days int) usage.Product {
	t.Helper()

	admin := r.user(t, uuid.NewString()+"@example.test", "2026-01-01T00:00:00Z")

	got, err := r.svc.Product(context.Background(), admin, days)
	if err != nil {
		t.Fatalf("Product: %v", err)
	}

	return got
}

// point is the day's point of a series, found by its date.
func point(t *testing.T, s usage.Series, date string) usage.Point {
	t.Helper()

	for _, p := range s.Points {
		if p.Date == date {
			return p
		}
	}

	t.Fatalf("no point for %s", date)

	return usage.Point{}
}

func pointCell(p usage.Point) usage.Cell {
	if p.Lt > 0 {
		return usage.Cell{Lt: p.Lt}
	}

	return usage.Cell{N: int(*p.Value)}
}

// totalCellOf is a series' total as a cell (a null total with no lt is "nothing collected": N -1).
func totalCellOf(total *float64, lt int) usage.Cell {
	switch {
	case lt > 0:
		return usage.Cell{Lt: lt}
	case total == nil:
		return usage.Cell{N: -1}
	}

	return usage.Cell{N: int(*total)}
}

// dauRecoveries is what the response's own daily people figures give away: a per-day number under k, a series total
// that minus its visible days leaves a group under k or pins a hidden day, and a day whose any-channel count pins a
// hidden channel count.
func dauRecoveries(d usage.DAU, k int) []string {
	var out []string

	series := map[string]usage.Series{"total": d.Total, "web": d.Web, "mcp": d.MCP}
	for name, s := range series {
		f := family{name: "dau." + name + " total"}

		for _, p := range s.Points {
			switch {
			case p.Value != nil && p.Lt > 0:
				out = append(out, fmt.Sprintf("dau.%s %s has a value and an lt", name, p.Date))
			case p.Value != nil && *p.Value < float64(k):
				out = append(out, fmt.Sprintf("dau.%s %s shows %v people, fewer than %d", name, p.Date, *p.Value, k))
			case p.Value != nil || p.Lt > 0:
				f.cells = append(f.cells, pointCell(p))
			}
		}

		if s.Total != nil && s.TotalLt > 0 {
			out = append(out, "dau."+name+" has a total and a total_lt")
		}

		if s.Total != nil && *s.Total < float64(k) {
			out = append(out, fmt.Sprintf("dau.%s total %v is fewer than %d", name, *s.Total, k))
		}

		f.total = totalCellOf(s.Total, s.TotalLt)

		if p := recovered(f, k); p != "" && f.total.N >= 0 {
			out = append(out, p)
		}

		if s.PreviousTotal != nil && *s.PreviousTotal < float64(k) {
			out = append(out, fmt.Sprintf("dau.%s previous_total %v is fewer than %d", name, *s.PreviousTotal, k))
		}
	}

	out = append(out, soleHiddenDay(d, k)...)

	for i, p := range d.Total.Points {
		if d.Web.Points[i].Value == nil && d.Web.Points[i].Lt == 0 {
			continue // the channel split had not begun: no channel figure to pin
		}

		pin := unionPins(
			"dau "+p.Date,
			pointCell(p),
			[2]usage.Cell{pointCell(d.Web.Points[i]), pointCell(d.MCP.Points[i])},
			k,
		)
		if pin != "" {
			out = append(out, pin)
		}
	}

	return out
}

// soleHiddenDay is the attack on a visible total with exactly one hidden day: that day is the total minus the visible
// days, and when it is at least k it still pins a hidden channel count of the same day.
func soleHiddenDay(d usage.DAU, k int) []string {
	s := d.Total
	if s.Total == nil {
		return nil
	}

	left, hiddenAt := int(*s.Total), -1

	for i, p := range s.Points {
		switch {
		case p.Lt > 0 && hiddenAt >= 0:
			return nil // two hidden days: the leftover is their sum, which pins neither
		case p.Lt > 0:
			hiddenAt = i
		case p.Value != nil:
			left -= int(*p.Value)
		}
	}

	if hiddenAt < 0 || d.Web.Points[hiddenAt].Date == "" ||
		(d.Web.Points[hiddenAt].Value == nil && d.Web.Points[hiddenAt].Lt == 0) {
		return nil
	}

	pin := unionPins("dau total minus the visible days, "+s.Points[hiddenAt].Date, usage.Cell{N: left},
		[2]usage.Cell{pointCell(d.Web.Points[hiddenAt]), pointCell(d.MCP.Points[hiddenAt])}, k)
	if pin == "" {
		return nil
	}

	return []string{pin}
}

// A day under k people is returned as {value: null, lt: k}; a day with nothing collected has no lt. The series total
// is hidden whenever a hidden day (small, empty-but-collected, or pinned by the union rule) is in its range, because
// total minus the visible days would give the hidden days back.
func TestProduct_SmallDailyPeopleCountsAreHidden(t *testing.T) {
	const k = 5

	r := newRig(t, k)
	r.seedDay(t, "2026-12-10", people{web: 6})
	r.seedDay(t, "2026-12-11", people{web: 3})
	r.seedDay(t, "2026-12-12", people{web: 4, mcp: 4}) // 8 any: 8 minus 4 pins either hidden channel to 4
	r.seedDay(t, "2026-12-13", people{anyOnly: 7})     // visible, no channel row
	r.seedDay(t, "2026-12-14", people{web: 5, mcp: 3}) // web visible, mcp hidden, nothing pinned
	r.seedDay(t, "2026-11-01", people{anyOnly: 8})     // previous range (30 days: Oct 18 - Nov 16): visible
	r.seedDay(t, "2026-11-02", people{anyOnly: 3})     // previous range: hidden
	d := r.product(t, 30).DAU

	cases := []struct {
		name   string
		s      usage.Series
		date   string
		hidden bool
		value  float64
	}{
		{"total, 6 people", d.Total, "2026-12-10", false, 6},
		{"total, 3 people", d.Total, "2026-12-11", true, 0},
		{"total, 8 people pinned by two hidden channels", d.Total, "2026-12-12", true, 0},
		{"total, 7 people", d.Total, "2026-12-13", false, 7},
		{"total, 8 people", d.Total, "2026-12-14", false, 8},
		{"total, nobody that day", d.Total, "2026-12-15", true, 0},
		{"web, 6 people", d.Web, "2026-12-10", false, 6},
		{"web, 4 people", d.Web, "2026-12-12", true, 0},
		{"web, 5 people", d.Web, "2026-12-14", false, 5},
		{"mcp, 3 people", d.MCP, "2026-12-14", true, 0},
	}

	for _, c := range cases {
		p := point(t, c.s, c.date)

		switch {
		case c.hidden && (p.Value != nil || p.Lt != k):
			t.Errorf("%s: point = %+v, want value null and lt %d", c.name, p, k)
		case !c.hidden && (p.Value == nil || *p.Value != c.value || p.Lt != 0):
			t.Errorf("%s: point = %+v, want %v and no lt", c.name, p, c.value)
		}
	}

	// A day before the channel split began was not collected: null with no lt, not hidden.
	if p := d.Web.Points[0]; p.Date != "2026-11-17" || p.Value != nil || p.Lt != 0 {
		t.Errorf("web before the split = %+v, want value null and no lt", p)
	}

	for name, s := range map[string]usage.Series{"total": d.Total, "web": d.Web, "mcp": d.MCP} {
		if s.Total != nil || s.TotalLt != k || s.Change != nil {
			t.Errorf("dau.%s: total %v lt %d change %v, want a hidden total (null, lt %d) and no change",
				name, deref(s.Total), s.TotalLt, deref(s.Change), k)
		}
	}

	if d.Total.PreviousTotal != nil || d.Total.PreviousTotalLt != k {
		t.Errorf("dau.total previous_total = %v lt %d, want hidden: the previous range has a day of 3",
			deref(d.Total.PreviousTotal), d.Total.PreviousTotalLt)
	}

	for _, problem := range dauRecoveries(d, k) {
		t.Error(problem)
	}
}

// The positive control: when every day with people is a visible count, the total is the plain sum (a hidden empty day
// reveals nothing), and so is the change.
func TestProduct_DailyPeopleTotalsStayVisibleWhenNothingIsHidden(t *testing.T) {
	const k = 5

	r := newRig(t, k)
	r.seedDay(t, "2026-12-10", people{web: 6})
	r.seedDay(t, "2026-12-11", people{web: 7})
	r.seedDay(t, "2026-11-01", people{web: 6, mcp: 1}) // previous range: 7 people
	d := r.product(t, 30).DAU

	if d.Total.Total == nil || *d.Total.Total != 13 || d.Total.TotalLt != 0 {
		t.Errorf("dau.total total = %v lt %d, want 13", deref(d.Total.Total), d.Total.TotalLt)
	}

	if d.Total.PreviousTotal == nil || *d.Total.PreviousTotal != 7 || d.Total.PreviousTotalLt != 0 {
		t.Errorf("dau.total previous_total = %v lt %d, want 7", deref(d.Total.PreviousTotal), d.Total.PreviousTotalLt)
	}

	if d.Total.Change == nil {
		t.Error("dau.total change is null with both totals visible")
	}

	// MCP had one person on one day: that day, its total and the empty ones are all under k.
	if d.MCP.Total != nil || d.MCP.TotalLt != k {
		t.Errorf("dau.mcp total = %v lt %d, want hidden", deref(d.MCP.Total), d.MCP.TotalLt)
	}

	for _, problem := range dauRecoveries(d, k) {
		t.Error(problem)
	}
}

func (b burstOverview) Snapshot(ctx context.Context) (metrics.Overview, error) {
	o, err := b.Overview.Snapshot(ctx)
	o.SignupBurstThreshold = b.threshold

	return o, err
}

// signUpToday makes n accounts created on Dec 16, the day the rig's clock stands on.
func (r *rig) signUpToday(t *testing.T, n int) {
	t.Helper()

	for i := range n {
		r.user(t, fmt.Sprintf("today%d@example.test", i), "2026-12-16T07:00:00Z")
	}
}

func withThreshold(n int) func(*usage.Config) {
	return func(c *usage.Config) {
		c.Overview = burstOverview{Overview: c.Overview, threshold: n}
	}
}

// Today's active users follow the same cut as the daily series: under k they are {lt: k}, yesterday's too. Sign-up
// counts are exact (part of the Q6 b exception: the Users page lists every account with its sign-up time), and the
// burst flag is computed from the exact count.
func TestOperations_TodayActiveUsersAreHiddenUnderKAndSignupsExact(t *testing.T) {
	const k = 5

	r := newRig(t, k, withThreshold(2))
	r.signUpToday(t, 3) // fewer than k, more than the threshold of 2
	r.seedDay(t, "2026-12-16", people{web: 2})
	r.seedDay(t, "2026-12-15", people{web: 6})

	today := r.ops(t, 7).Today

	if today.Signups != (usage.Cell{N: 3}) || today.ActiveUsers != (usage.Cell{Lt: k}) {
		t.Errorf("today signups %+v, active_users %+v, want 3 exact and {lt: %d}", today.Signups, today.ActiveUsers, k)
	}

	if today.PreviousActiveUsers == nil || *today.PreviousActiveUsers != (usage.Cell{N: 6}) {
		t.Errorf("previous_active_users = %+v, want 6", today.PreviousActiveUsers)
	}

	if today.PreviousSignups == nil || *today.PreviousSignups != (usage.Cell{N: 0}) {
		t.Errorf("previous_signups = %+v, want 0 exact", today.PreviousSignups)
	}

	if !today.SignupBurst {
		t.Error("signup_burst is false: 3 sign-ups are above the threshold of 2, whatever the hidden cell shows")
	}
}

func TestOperations_SignupBurstFollowsTheExactCount(t *testing.T) {
	const k = 5

	for _, tc := range []struct {
		name               string
		signups, threshold int
		burst              bool
		shown              usage.Cell // the exact count: sign-ups are never hidden
	}{
		{"above the threshold and k", 8, 6, true, usage.Cell{N: 8}},
		{"at the threshold", 6, 6, false, usage.Cell{N: 6}},
		{"under k and the threshold", 3, 25, false, usage.Cell{N: 3}},
		{"the warning is off", 9, 0, false, usage.Cell{N: 9}},
	} {
		r := newRig(t, k, withThreshold(tc.threshold))
		r.signUpToday(t, tc.signups)

		today := r.ops(t, 7).Today
		if today.SignupBurst != tc.burst || today.Signups != tc.shown {
			t.Errorf("%s: burst %v signups %+v, want %v and %+v", tc.name, today.SignupBurst, today.Signups, tc.burst,
				tc.shown)
		}
	}
}

// Today's active users are the daily series' point of the day: the same cut, including the day hidden because its
// any-channel count would pin a hidden channel count, so the two tabs cannot be subtracted against each other.
func TestOperations_TodayActiveUsersAreTheSeriesPointOfTheDay(t *testing.T) {
	const k = 5

	r := newRig(t, k)
	r.seedDay(t, "2026-12-16", people{web: 4, mcp: 4}) // 8 people, a hidden channel cell of 4 on each side

	if got := r.ops(t, 7).Today.ActiveUsers; got != (usage.Cell{Lt: k}) {
		t.Errorf("today.active_users = %+v, want {lt: %d}: 8 minus a channel of at most 4 pins the other", got, k)
	}

	// 8 people with a visible channel of 5: nothing is pinned, so the number is shown.
	r2 := newRig(t, k)
	r2.seedDay(t, "2026-12-16", people{web: 5, mcp: 3})

	if got := r2.ops(t, 7).Today.ActiveUsers; got != (usage.Cell{N: 8}) {
		t.Errorf("today.active_users = %+v, want 8", got)
	}
}

// group makes n accounts that are active on every one of days, on the given channels.
func (r *rig) group(t *testing.T, tag string, n int, channels []string, days ...string) {
	t.Helper()

	for i := range n {
		u := r.user(t, fmt.Sprintf("%s%d@example.test", tag, i), "2026-01-01T09:00:00Z")
		for _, d := range days {
			r.activeDay(t, u, d, channels...)
		}
	}
}

// Privacy tier (FULL), E1 and E2: the daily figures cannot be used to recover a hidden channel cell or a hidden total.
// For every seed, from the response alone: no daily number is under k, no total or previous total leaves a hidden day
// to recover, a hidden channel's weekly cell leaves no visible daily point of that channel, and today's active users
// are exactly the series' point of the day, so the two tabs cannot be subtracted against each other.
func TestProduct_DailyPeopleCannotRecoverAHiddenCellOrTotal(t *testing.T) {
	const k = 5

	for name, seed := range map[string]func(*testing.T, *rig){
		"a hidden web cell with small days": func(t *testing.T, r *rig) {
			r.group(t, "w", 4, []string{"web"}, "2026-12-10", "2026-12-11", "2026-12-16")
		},
		"a hidden channel pinned by the other and the union": func(t *testing.T, r *rig) {
			r.group(t, "w", 4, []string{"web"}, "2026-12-12", "2026-12-16")
			r.group(t, "m", 9, []string{"mcp"}, "2026-12-12", "2026-12-16")
		},
		"everything visible": func(t *testing.T, r *rig) {
			r.group(t, "w", 6, []string{"web"}, "2026-12-14", "2026-12-16")
			r.group(t, "m", 6, []string{"mcp"}, "2026-12-14", "2026-12-16")
		},
		"a whole week of visible days but one pinned by the union": func(t *testing.T, r *rig) {
			for _, d := range []string{
				"2026-12-10", "2026-12-11", "2026-12-13", "2026-12-14", "2026-12-15", "2026-12-16",
			} {
				r.seedDay(t, d, people{anyOnly: 6})
			}

			r.seedDay(t, "2026-12-12", people{web: 4, mcp: 4})
		},
		"one small day among visible ones, and a previous range": func(t *testing.T, r *rig) {
			r.group(t, "a", 7, nil, "2026-12-13", "2026-11-01")
			r.group(t, "b", 2, nil, "2026-12-15", "2026-11-02")
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, k)
			seed(t, r)

			for _, days := range []int{7, 30} {
				assertDailyPeopleSafe(t, r, days, k)
			}
		})
	}
}

func assertDailyPeopleSafe(t *testing.T, r *rig, days, k int) {
	t.Helper()

	p := r.product(t, days)
	for _, problem := range dauRecoveries(p.DAU, k) {
		t.Errorf("%d days: %s", days, problem)
	}

	for ch, c := range map[string]struct {
		weekly usage.Cell
		s      usage.Series
	}{"web": {p.Channels.Web.ActiveUsers, p.DAU.Web}, "mcp": {p.Channels.MCP.ActiveUsers, p.DAU.MCP}} {
		if !hidden(c.weekly) {
			continue
		}

		for _, pt := range c.s.Points {
			if pt.Value != nil {
				t.Errorf(
					"%d days: channels.%s.active_users is hidden but dau.%s shows %v on %s",
					days,
					ch,
					ch,
					*pt.Value,
					pt.Date,
				)
			}
		}
	}

	last := p.DAU.Total.Points[len(p.DAU.Total.Points)-1]
	if got := r.ops(t, days).Today.ActiveUsers; got != pointCell(last) {
		t.Errorf(
			"%d days: today.active_users = %+v, but the series' point of the day is %+v",
			days,
			got,
			pointCell(last),
		)
	}
}
