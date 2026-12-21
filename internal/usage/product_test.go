package usage_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// milestones sets the four funnel milestones of an account at fixed times.
func (r *rig) milestones(t *testing.T, u uuid.UUID, saved, applied, mcp bool) {
	t.Helper()

	for col, on := range map[string]bool{
		"onboarded_at": true, "first_saved_at": saved, "first_applied_at": applied, "first_mcp_at": mcp,
	} {
		if on {
			r.exec(t, "UPDATE users SET "+col+" = created_at + interval '1 hour' WHERE id = $1", u)
		}
	}
}

// seedProduct: the sign-up week of Nov 30 (3 normal accounts and a test account that did everything) and the week of
// Nov 23 (3 normal accounts and an admin), with activity for retention, and the channel split from Dec 12.
func (r *rig) seedProduct(t *testing.T) {
	t.Helper()

	n1 := r.user(t, "n1@example.test", "2026-12-01T09:00:00Z")
	n2 := r.user(t, "n2@example.test", "2026-12-02T09:00:00Z")
	n3 := r.user(t, "n3@example.test", "2026-12-03T09:00:00Z")
	qa := r.user(t, testerEmail2, "2026-12-02T10:00:00Z")
	r.milestones(t, n1, true, true, true)
	r.milestones(t, n2, true, false, false)
	r.milestones(t, n3, false, false, false)
	r.milestones(t, qa, true, true, true)

	m1 := r.user(t, "m1@example.test", "2026-11-24T09:00:00Z")
	m2 := r.user(t, "m2@example.test", "2026-11-25T09:00:00Z")
	r.user(t, "m3@example.test", "2026-11-26T09:00:00Z")
	adm := r.user(t, adminEmail2, "2026-11-24T10:00:00Z")

	// Week 1 after sign-up is days 7-13 after the person's own day: m1 Dec 1-7, m2 Dec 2-8.
	r.activeDay(t, m1, "2026-12-03", "web")
	r.activeDay(t, m2, "2026-12-01", "web") // the day before m2's own week 1: not counted
	r.activeDay(t, m2, "2026-12-08", "mcp")
	r.activeDay(t, adm, "2026-12-04", "web") // an admin of the cohort: never counted

	r.activeDay(t, qa, "2026-12-12", "mcp")
	r.activeDay(t, n1, "2026-12-12", "web", "mcp")
	r.activeDay(t, n2, "2026-12-14", "web")
	r.activeDay(t, n3, "2026-12-11") // before the channel split began: any channel only
}

func find[T any](t *testing.T, rows []T, match func(T) bool) T {
	t.Helper()

	for _, r := range rows {
		if match(r) {
			return r
		}
	}

	t.Fatalf("no matching row in %+v", rows)

	return rows[0]
}

func cellJSON(t *testing.T, c any) string {
	t.Helper()

	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}

	return string(raw)
}

func cellPtr(t *testing.T, c *usage.Cell) string {
	t.Helper()

	if c == nil {
		return "null"
	}

	return cellJSON(t, *c)
}

// User Story 3, scenarios 1-3: funnel counts per sign-up week, retention against each person's own sign-up day with
// null for weeks not yet ended, and the channel split of DAU (one person on both channels is 1 total, 1 web, 1 mcp).
func TestProduct_FunnelRetentionAndDAU(t *testing.T) {
	r := newRig(t, 1)
	r.seedProduct(t)
	admin := r.user(t, "viewer-admin@example.test", "2026-11-01T00:00:00Z")

	got, err := r.svc.Product(context.Background(), admin, 30)
	if err != nil {
		t.Fatalf("Product: %v", err)
	}

	// Weeks starting Nov 23, Nov 30 (Dec 7 and Dec 14 have nobody). The test account is left out.
	if len(got.Funnel) != 2 || got.Funnel[0].WeekStart != "2026-11-23" || got.Funnel[1].WeekStart != "2026-11-30" {
		t.Fatalf("funnel weeks = %+v", got.Funnel)
	}

	w := got.Funnel[1]
	if cellJSON(t, []usage.Cell{w.SignedUp, w.Onboarded, w.FirstSaved, w.FirstApplied, w.FirstMCP}) != "[3,3,2,1,1]" {
		t.Errorf("week Nov 30 funnel = %+v, want 3/3/2/1/1 (the test account would make 4/4/3/2/2)", w)
	}

	// Cohort Nov 23 (3 normal + the admin, who is left out): week 1 ended; weeks 2, 4 and 8 have not (null).
	c := find(t, got.Retention, func(x usage.RetentionWeek) bool { return x.WeekStart == "2026-11-23" })
	if cellJSON(t, c.Size) != "3" || cellPtr(t, c.W1) != "2" {
		t.Errorf(
			"cohort Nov 23: size %s, w1 %s, want 3 and 2 (m1, m2; not the admin, not m2's early day)",
			cellJSON(t, c.Size),
			cellPtr(t, c.W1),
		)
	}

	if c.W2 != nil || c.W4 != nil || c.W8 != nil {
		t.Errorf("weeks not yet ended must be null: w2 %v w4 %v w8 %v", c.W2, c.W4, c.W8)
	}

	if y := find(
		t,
		got.Retention,
		func(x usage.RetentionWeek) bool { return x.WeekStart == "2026-11-30" },
	); y.W1 != nil {
		t.Errorf("cohort Nov 30 week 1 ends Dec 19, after today: got %s, want null", cellPtr(t, y.W1))
	}

	web := find(t, got.RetentionByChannel.Web, func(x usage.RetentionWeek) bool { return x.WeekStart == "2026-11-23" })
	mcp := find(t, got.RetentionByChannel.MCP, func(x usage.RetentionWeek) bool { return x.WeekStart == "2026-11-23" })

	if cellPtr(t, web.W1) != "1" || cellPtr(t, mcp.W1) != "1" {
		t.Errorf("by channel w1: web %s, mcp %s, want 1 and 1", cellPtr(t, web.W1), cellPtr(t, mcp.W1))
	}

	// DAU: Dec 11 {n3} any channel only; Dec 12 {n1 on both, the test account is out}; Dec 14 {n2}.
	i11, i12, i14 := 24, 25, 27 // positions of Dec 11, 12 and 14 in the 30 days ending Dec 16
	if got.DAU.Total.Points[i11].Date != "2026-12-11" {
		t.Fatalf("point %d is %s", i11, got.DAU.Total.Points[i11].Date)
	}

	if val(t, got.DAU.Total, i11) != 1 || val(t, got.DAU.Total, i12) != 1 || val(t, got.DAU.Total, i14) != 1 {
		t.Errorf("dau total points = %+v", got.DAU.Total.Points)
	}

	if val(t, got.DAU.Web, i12) != 1 || val(t, got.DAU.MCP, i12) != 1 {
		t.Errorf("one person on both channels the same day: web %v, mcp %v, want 1 and 1",
			got.DAU.Web.Points[i12], got.DAU.MCP.Points[i12])
	}

	// The first channel row is Dec 1 (m2): earlier days are null, not 0, and Dec 11 has data (n3 had no channel): an
	// empty web day is under k (1), so it is hidden, not null.
	if p := got.DAU.Web.Points[i11]; got.DAU.Web.Points[0].Value != nil || p.Value != nil || p.Lt != 1 {
		t.Errorf(
			"web before the split %+v, Dec 11 %+v, want null then hidden",
			got.DAU.Web.Points[0],
			got.DAU.Web.Points[i11],
		)
	}
}

// Q4: a funnel or retention cell under k people is returned as {"lt": k}, every cell of a cohort under k.
func TestProduct_SmallGroupsAreHidden(t *testing.T) {
	r := newRig(t, 3)
	r.seedProduct(t)
	admin := r.user(t, "viewer-admin@example.test", "2026-11-01T00:00:00Z")

	got, err := r.svc.Product(context.Background(), admin, 30)
	if err != nil {
		t.Fatal(err)
	}

	w := got.Funnel[1] // 3 signed up, 3 onboarded, 2 saved, 1 applied, 1 mcp
	if cellJSON(t, []usage.Cell{w.SignedUp, w.Onboarded, w.FirstSaved, w.FirstApplied, w.FirstMCP}) !=
		`[3,3,{"lt":3},{"lt":3},{"lt":3}]` {
		t.Errorf("funnel with k=3 = %s", cellJSON(t, w))
	}

	c := find(t, got.Retention, func(x usage.RetentionWeek) bool { return x.WeekStart == "2026-11-23" })
	if cellJSON(t, c.Size) != "3" || cellPtr(t, c.W1) != `{"lt":3}` {
		t.Errorf("retention with k=3: size %s, w1 %s, want 3 and fewer than 3", cellJSON(t, c.Size), cellPtr(t, c.W1))
	}

	r5 := newRig(t, 5)
	r5.seedProduct(t)

	admin = r5.user(t, "viewer-admin@example.test", "2026-11-01T00:00:00Z")

	small, err := r5.svc.Product(context.Background(), admin, 30)
	if err != nil {
		t.Fatal(err)
	}

	if cellJSON(t, small.Funnel[1].SignedUp) != `{"lt":5}` || cellJSON(t, small.Retention[0].Size) != `{"lt":5}` ||
		cellPtr(t, small.Retention[0].W1) != `{"lt":5}` {
		t.Errorf("with k=5 every cell of a cohort of 3 must be fewer than 5: %+v", small.Funnel[1])
	}
}

// channelJSON is one channel's three figures as the response carries them.
func channelJSON(t *testing.T, c usage.ChannelFigures) string {
	t.Helper()

	return cellJSON(t, c)
}

// seedWeek4 adds the cohort of the sign-up week of Oct 26 (three people and an admin), whose week 4 has ended by Dec
// 16: u1 is active on the web on Nov 25 (day 29 after sign-up), u2 on MCP on Nov 30 (day 33), u3 on the web on Nov 20
// (day 22: not week 4) and the admin on the web on Nov 28 (week 4, but never counted).
func (r *rig) seedWeek4(t *testing.T) {
	t.Helper()

	u1 := r.user(t, "u1@example.test", "2026-10-27T09:00:00Z")
	u2 := r.user(t, "u2@example.test", "2026-10-28T09:00:00Z")
	u3 := r.user(t, "u3@example.test", "2026-10-29T09:00:00Z")
	adm := r.user(t, adminEmail, "2026-10-28T10:00:00Z")

	r.activeDay(t, u1, "2026-11-25", "web")
	r.activeDay(t, u2, "2026-11-30", "mcp")
	r.activeDay(t, u3, "2026-11-20", "web")
	r.activeDay(t, adm, "2026-11-28", "web")
}

// SC-003 totals: the funnel's distinct people over the range, each channel's distinct active people with the range
// before, and week-4 retention over the finished sign-up weeks, all equal to a hand count of the seed.
func TestProduct_TotalsAndChannelsEqualAHandCount(t *testing.T) {
	r := newRig(t, 1)
	r.seedProduct(t)
	admin := r.user(t, "viewer-admin@example.test", "2026-11-01T00:00:00Z")

	// 30 days (Nov 17 - Dec 16): n1-n3 and m1-m3 signed up (the test account and the admin are left out); the
	// milestones are n1 (all four), n2 (onboarded, saved) and n3 (onboarded).
	long, err := r.svc.Product(context.Background(), admin, 30)
	if err != nil {
		t.Fatal(err)
	}

	if got := cellJSON(
		t,
		long.FunnelTotals,
	); got != `{"signed_up":6,"onboarded":3,"first_saved":2,"first_applied":1,"first_mcp":1}` {
		t.Errorf("funnel_totals (30 days) = %s", got)
	}

	// Web Dec 1 m2, Dec 3 m1, Dec 12 n1, Dec 14 n2 = 4 (the admin's Dec 4 is out); MCP Dec 8 m2, Dec 12 n1 = 2 (the
	// test account's Dec 12 is out). The range before starts Oct 18, before the channel split (Dec 1): no comparison.
	if got := channelJSON(
		t,
		long.Channels.Web,
	); got != `{"active_users":4,"previous_active_users":null,"retention_w4":null}` {
		t.Errorf("web (30 days) = %s", got)
	}

	if got := channelJSON(
		t,
		long.Channels.MCP,
	); got != `{"active_users":2,"previous_active_users":null,"retention_w4":null}` {
		t.Errorf("mcp (30 days) = %s", got)
	}

	// 7 days (Dec 10-16): nobody signed up, so every step is "fewer than 1"; web n1 and n2, MCP n1; before (Dec 3-9)
	// web m1 and MCP m2, the channel split having begun on Dec 1.
	short, err := r.svc.Product(context.Background(), admin, 7)
	if err != nil {
		t.Fatal(err)
	}

	if got := cellJSON(
		t,
		short.FunnelTotals,
	); got != `{"signed_up":{"lt":1},"onboarded":{"lt":1},"first_saved":{"lt":1},`+
		`"first_applied":{"lt":1},"first_mcp":{"lt":1}}` {
		t.Errorf("funnel_totals (7 days) = %s", got)
	}

	if got := channelJSON(
		t,
		short.Channels.Web,
	); got != `{"active_users":2,"previous_active_users":1,"retention_w4":null}` {
		t.Errorf("web (7 days) = %s", got)
	}

	if got := channelJSON(
		t,
		short.Channels.MCP,
	); got != `{"active_users":1,"previous_active_users":1,"retention_w4":null}` {
		t.Errorf("mcp (7 days) = %s", got)
	}
}

// Week-4 retention covers the sign-up weeks of the range whose week 4 has ended: with the week of Oct 26 in a 90-day
// range it is 3 people, 1 active on the web and 1 on MCP; the weeks of Nov 23 and Nov 30 have not finished and add
// nothing; a range with no finished week has none (null).
func TestProduct_RetentionW4(t *testing.T) {
	r := newRig(t, 1)
	r.seedProduct(t)
	r.seedWeek4(t)
	admin := r.user(t, "viewer-admin@example.test", "2026-01-01T00:00:00Z")

	long, err := r.svc.Product(context.Background(), admin, 90)
	if err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]usage.ChannelFigures{"web": long.Channels.Web, "mcp": long.Channels.MCP} {
		if c.RetentionW4 == nil || cellJSON(t, c.RetentionW4.Size) != "3" || cellJSON(t, c.RetentionW4.Active) != "1" {
			t.Errorf(
				"%s retention_w4 = %+v, want 3 people and 1 active (u1 on the web, u2 on MCP)",
				name,
				c.RetentionW4,
			)
		}
	}

	// 30 days starts Nov 17: the Oct 26 week is before it, and no later week has finished week 4.
	mid, err := r.svc.Product(context.Background(), admin, 30)
	if err != nil {
		t.Fatal(err)
	}

	if mid.Channels.Web.RetentionW4 != nil || mid.Channels.MCP.RetentionW4 != nil {
		t.Errorf("retention_w4 with no finished week = %+v / %+v, want null", mid.Channels.Web.RetentionW4,
			mid.Channels.MCP.RetentionW4)
	}
}

// Every new count of people is hidden under the small-group threshold: with k = 5 so are the 6 sign-ups (two hidden
// weeks);
// with k = 3 the 6 web users of 90 days and the 3 people of the finished week show, their single active one does not,
// and neither do 7 days' 2 web users or the range before's 1. A count under k carries no number at all.
func TestProduct_NewPeopleCountsAreHiddenUnderK(t *testing.T) {
	r5 := newRig(t, 5)
	r5.seedProduct(t)
	admin := r5.user(t, "viewer-admin@example.test", "2026-01-01T00:00:00Z")

	got, err := r5.svc.Product(context.Background(), admin, 30)
	if err != nil {
		t.Fatal(err)
	}

	// 6 signed up in two weeks of 3 (both hidden): 6 minus nothing visible could be 3 and 3, so the total hides too.
	if j := cellJSON(t, got.FunnelTotals); j != `{"signed_up":{"lt":5},"onboarded":{"lt":5},"first_saved":{"lt":5},`+
		`"first_applied":{"lt":5},"first_mcp":{"lt":5}}` {
		t.Errorf("funnel_totals with k=5 = %s", j)
	}

	if j := channelJSON(
		t,
		got.Channels.Web,
	); j != `{"active_users":{"lt":5},"previous_active_users":null,"retention_w4":null}` {
		t.Errorf("web with k=5 = %s", j)
	}

	r3 := newRig(t, 3)
	r3.seedProduct(t)
	r3.seedWeek4(t)
	admin = r3.user(t, "viewer-admin@example.test", "2026-01-01T00:00:00Z")

	got, err = r3.svc.Product(context.Background(), admin, 90)
	if err != nil {
		t.Fatal(err)
	}

	if j := channelJSON(t, got.Channels.Web); j != `{"active_users":6,"previous_active_users":null,`+
		`"retention_w4":{"size":3,"active":{"lt":3}}}` {
		t.Errorf("web with k=3 (90 days) = %s", j)
	}

	short, err := r3.svc.Product(context.Background(), admin, 7)
	if err != nil {
		t.Fatal(err)
	}

	if j := channelJSON(
		t,
		short.Channels.Web,
	); j != `{"active_users":{"lt":3},"previous_active_users":{"lt":3},"retention_w4":null}` {
		t.Errorf("web with k=3 (7 days) = %s", j)
	}

	// With k = 4 the finished week's 3 people are themselves too few to show.
	r4 := newRig(t, 4)
	r4.seedProduct(t)
	r4.seedWeek4(t)
	admin4 := r4.user(t, "viewer-admin@example.test", "2026-01-01T00:00:00Z")

	got, err = r4.svc.Product(context.Background(), admin4, 90)
	if err != nil {
		t.Fatal(err)
	}

	if j := cellJSON(t, got.Channels.MCP.RetentionW4); j != `{"size":{"lt":4},"active":{"lt":4}}` {
		t.Errorf("mcp retention_w4 with k=4 = %s", j)
	}
}

// Screens and tools are totals per key over the range and the range before; the previous total is null when the
// counters had not started by then.
func TestProduct_ScreensToolsAndSourceValue(t *testing.T) {
	r := newRig(t, 1)
	r.counter(t, "2026-12-05", "screen:jobs", 2)
	r.counter(t, "2026-12-12", "screen:jobs", 5)
	r.counter(t, "2026-12-13", "screen:today", 3)
	r.counter(t, "2026-12-14", "tool:search_jobs", 4)

	n1 := r.user(t, "n1@example.test", "2026-12-01T09:00:00Z")
	n2 := r.user(t, "n2@example.test", "2026-12-02T09:00:00Z")
	adm := r.user(t, adminEmail, "2026-12-02T10:00:00Z")
	l1 := r.job(t, "lever", "2026-12-01T00:00:00Z", nil)
	l2 := r.job(t, "lever", "2026-12-01T00:00:00Z", nil)
	r.job(t, "greenhouse", "2026-12-01T00:00:00Z", nil)

	for u, jobs := range map[uuid.UUID]map[uuid.UUID]string{
		n1: {l1: "saved", l2: "applied"}, n2: {l1: "saved"}, adm: {l1: "applied", l2: "offer"},
	} {
		for j, status := range jobs {
			r.exec(t, "INSERT INTO user_jobs (user_id, job_id, status) VALUES ($1, $2, $3)", u, j, status)
		}
	}

	admin := r.user(t, "viewer-admin@example.test", "2026-11-01T00:00:00Z")

	got, err := r.svc.Product(context.Background(), admin, 7)
	if err != nil {
		t.Fatal(err)
	}

	jobs := find(t, got.Screens, func(s usage.ScreenRow) bool { return s.Screen == "jobs" })
	if jobs.Views != 5 || jobs.Previous == nil || *jobs.Previous != 2 {
		t.Errorf("screen jobs = %+v, want 5 views and 2 before", jobs)
	}

	today := find(t, got.Screens, func(s usage.ScreenRow) bool { return s.Screen == "today" })
	if today.Views != 3 || today.Previous == nil || *today.Previous != 0 {
		t.Errorf("screen today = %+v, want 3 views and 0 before", today)
	}

	if tool := find(t, got.Tools, func(s usage.ToolRow) bool { return s.Tool == "search_jobs" }); tool.Calls != 4 {
		t.Errorf("tool search_jobs = %+v", tool)
	}

	// n1 and n2 saved a lever job, n1 applied to one; the admin's applied and offer are left out.
	lever := find(t, got.SourceValue, func(s usage.SourceRow) bool { return s.Source == "lever" })
	if lever.Open != 2 || cellJSON(t, lever.Saved) != "2" || cellJSON(t, lever.Applied) != "1" {
		t.Errorf("source lever = open %d saved %s applied %s, want 2, 2 and 1", lever.Open, cellJSON(t, lever.Saved),
			cellJSON(t, lever.Applied))
	}

	// With 30 days the previous range (Oct 18 - Nov 16) ended before the counters began: no comparison at all.
	long, err := r.svc.Product(context.Background(), admin, 30)
	if err != nil {
		t.Fatal(err)
	}

	// Per-day points are plain counts: one per day of the range, null before the first counter day (Dec 5), 0 after it.
	pts := find(t, long.Screens, func(s usage.ScreenRow) bool { return s.Screen == "jobs" }).Points
	if len(pts) != 30 || pts[0].Date != "2026-11-17" || pts[29].Date != "2026-12-16" {
		t.Fatalf("screen jobs points = %d from %s to %s, want 30 from Nov 17 to Dec 16", len(pts), pts[0].Date,
			pts[len(pts)-1].Date)
	}

	if pts[17].Value != nil || pts[18].Value == nil || *pts[18].Value != 2 || *pts[19].Value != 0 ||
		*pts[25].Value != 5 {
		t.Errorf("screen jobs points = %+v, want null to Dec 4, 2 on Dec 5, 0 after it and 5 on Dec 12", pts)
	}

	if tp := find(t, got.Tools, func(s usage.ToolRow) bool { return s.Tool == "search_jobs" }).Points; len(tp) != 7 ||
		*tp[4].Value != 4 || tp[4].Date != "2026-12-14" {
		t.Errorf("tool search_jobs points = %+v, want 7 days and 4 calls on Dec 14", tp)
	}

	if sp := today.Points; len(sp) != 7 || *sp[3].Value != 3 {
		t.Errorf("screen today points = %+v, want 3 views on Dec 13", sp)
	}

	if j := find(t, long.Screens, func(s usage.ScreenRow) bool { return s.Screen == "jobs" }); j.Previous != nil {
		t.Errorf("previous before the counters began = %d, want null", *j.Previous)
	}
}

// Traffic reads the site totals the summary writes by key, folds the rarest referrers into "other", and a day before
// the first site row is null.
func TestTraffic_ReadsSiteTotals(t *testing.T) {
	r := newRig(t, 1)
	r.counter(t, "2026-12-08", "site:visits", 10)
	r.counter(t, "2026-12-08", "site:uniques", 4)
	r.counter(t, "2026-12-12", "site:visits", 30)
	r.counter(t, "2026-12-12", "site:uniques", 12)
	r.counter(t, "2026-12-12", "site:page:landing", 20)
	r.counter(t, "2026-12-12", "site:page:faq", 10)
	r.counter(t, "2026-12-08", "site:page:landing", 10)
	r.counter(t, "2026-12-12", "site:country:CO", 25)
	r.counter(t, "2026-12-12", "site:country:MX", 5)
	r.counter(t, "2026-12-12", "site:ref:google.com", 9)
	r.counter(t, "2026-12-12", "site:ref:_other", 3)
	r.counter(t, "2026-12-12", "req:mcp", 7)
	// The range before (Dec 3-9): CO had 7 visits, MX none; google.com 4; the summary's own "other" 2; a host that is
	// not named now ("old.example") 6.
	r.counter(t, "2026-12-08", "site:country:CO", 7)
	r.counter(t, "2026-12-08", "site:ref:google.com", 4)
	r.counter(t, "2026-12-08", "site:ref:_other", 2)
	r.counter(t, "2026-12-08", "site:ref:old.example", 6)

	admin := r.user(t, "viewer-admin@example.test", "2026-11-01T00:00:00Z")

	got, err := r.svc.Traffic(context.Background(), admin, 7)
	if err != nil {
		t.Fatal(err)
	}

	want(t, "visits.total", got.Visits.Total, 30)
	want(t, "visits.previous_total", got.Visits.PreviousTotal, 10)
	want(t, "visits.change", got.Visits.Change, 2)
	want(t, "unique_visitors.total", got.UniqueVisitors.Total, 12)
	want(t, "mcp_requests.total", got.MCPRequests.Total, 7)
	wantNil(t, "api_requests.total (never counted)", got.APIRequests.Total)

	landing := find(t, got.ByPage, func(p usage.PageRow) bool { return p.Group == "landing" })
	if landing.Visits != 20 || landing.Previous == nil || *landing.Previous != 10 || got.ByPage[0].Group != "landing" {
		t.Errorf("by_page = %+v, want landing first with 20 now and 10 before", got.ByPage)
	}

	if len(got.ByCountry) != 2 || got.ByCountry[0].Country != "CO" || got.ByCountry[0].Visits != 25 {
		t.Errorf("by_country = %+v", got.ByCountry)
	}

	if len(got.ByReferrer) != 2 || got.ByReferrer[0].Host != "google.com" || got.ByReferrer[1].Host != "other" ||
		got.ByReferrer[1].Visits != 3 {
		t.Errorf("by_referrer = %+v", got.ByReferrer)
	}

	// Each row has its own previous total: 0 for a country with no visit before, and the "other" bucket's previous is
	// everything the range before had from hosts this range does not name (the summary's 2 and old.example's 6).
	co, mx := got.ByCountry[0], got.ByCountry[1]
	if co.Previous == nil || *co.Previous != 7 || mx.Previous == nil || *mx.Previous != 0 {
		t.Errorf("by_country previous = %v and %v, want 7 and 0", co.Previous, mx.Previous)
	}

	if g, o := got.ByReferrer[0], got.ByReferrer[1]; g.Previous == nil || *g.Previous != 4 || o.Previous == nil ||
		*o.Previous != 8 {
		t.Errorf("by_referrer previous = %v and %v, want 4 and 8", g.Previous, o.Previous)
	}

	// With 30 days the previous range (Oct 18 - Nov 16) ended before the site summary began: no comparison.
	long, err := r.svc.Traffic(context.Background(), admin, 30)
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range long.ByCountry {
		if c.Previous != nil {
			t.Errorf("country %s previous = %d before the summary began, want null", c.Country, *c.Previous)
		}
	}

	for _, h := range long.ByReferrer {
		if h.Previous != nil {
			t.Errorf("referrer %s previous = %d before the summary began, want null", h.Host, *h.Previous)
		}
	}
}
