package usage_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// ops runs the Operations tab for a new viewer admin each time (before both ranges, so the sign-up counts stay put).
func (r *rig) ops(t *testing.T, days int) usage.Operations {
	t.Helper()

	admin := r.user(t, uuid.NewString()+"@example.test", "2026-11-01T00:00:00Z")

	got, err := r.svc.Operations(context.Background(), admin, days)
	if err != nil {
		t.Fatalf("Operations: %v", err)
	}

	return got
}

// Every source of the last run is listed with its own outcome, open jobs and finish time, the run finished when the
// last source did, and the old counts are unchanged.
func TestOperations_SourcesCarryTheirOwnRun(t *testing.T) {
	got := newRig(t, 1).ops(t, 7).SourcesLastRun

	if len(got.Sources) != 3 {
		t.Fatalf("sources = %+v, want the three of the overview", got.Sources)
	}

	g, l, a := got.Sources[0], got.Sources[1], got.Sources[2]

	if g.Name != "greenhouse" || !g.OK || g.OpenJobs != 120 || !g.FinishedAt.Equal(sourceEarly) {
		t.Errorf("greenhouse = %+v", g)
	}

	if l.Name != "lever" || l.OK || l.OpenJobs != 7 || !l.FinishedAt.Equal(sourceLate) {
		t.Errorf("lever = %+v, want a failed run with 7 open jobs", l)
	}

	if a.Name != "ashby" || a.OK || a.FinishedAt != nil {
		t.Errorf("ashby = %+v, want not ok and no finish time", a)
	}

	if got.RunFinishedAt == nil || !got.RunFinishedAt.Equal(sourceLate) {
		t.Errorf("run_finished_at = %v, want the latest finish %v", got.RunFinishedAt, sourceLate)
	}

	if got.OK != 1 || got.Failed != 2 || !slices.Equal(got.NamesFailed, []string{"lever", "ashby"}) {
		t.Errorf("counts changed: %+v", got)
	}
}

// The threshold is null for 0, for a negative value and for no setting at all (never a 0 the page would read as "warn
// at every error"), and the number itself otherwise.
func TestOperations_ServerErrorRateThresholdIsNullWhenOffOrAbsent(t *testing.T) {
	percent := func(p float64) func(*usage.Config) {
		return func(c *usage.Config) { c.ErrorRatePercent = func(context.Context) float64 { return p } }
	}

	for name, configure := range map[string][]func(*usage.Config){
		"absent": nil, "zero": {percent(0)}, "negative": {percent(-1)},
	} {
		if got := newRig(t, 1, configure...).ops(t, 7).ServerErrorRateThreshold; got != nil {
			t.Errorf("%s: threshold = %v, want null", name, *got)
		}
	}

	want(t, "threshold", newRig(t, 1, percent(2.5)).ops(t, 7).ServerErrorRateThreshold, 2.5)
}

// The reviews average is over the reviews of the range only, without the admin's and the test account's, and null when
// there are none; the open reports come from the overview.
func TestOperations_ReviewsAverageAndOpenReports(t *testing.T) {
	r := newRig(t, 1)

	if got := r.ops(t, 7); got.ReviewsAverage != nil || got.JobReportsOpen != 3 {
		t.Errorf("no reviews: average %v, open reports %d, want null and 3", got.ReviewsAverage, got.JobReportsOpen)
	}

	a := r.user(t, "a@example.test", "2026-12-01T09:00:00Z")
	b := r.user(t, "b@example.test", "2026-12-01T09:00:00Z")
	adm := r.user(t, adminEmail, "2026-12-01T09:00:00Z")
	qa := r.user(t, testerEmail, "2026-12-01T09:00:00Z")

	review := func(u uuid.UUID, stars int, at string) {
		r.exec(
			t,
			"INSERT INTO service_reviews (id, user_id, ai_ranking_id, stars, created_at) VALUES ($1, $2, $3, $4, $5)",
			uuid.New(),
			u,
			r.ranking(t, u, at[:10], nil),
			stars,
			at,
		)
	}

	review(a, 5, "2026-12-11T10:00:00Z")
	review(b, 2, "2026-12-16T10:00:00Z")
	review(a, 1, "2026-12-05T10:00:00Z") // before the range
	review(adm, 1, "2026-12-11T10:00:00Z")
	review(qa, 1, "2026-12-12T10:00:00Z")

	want(t, "reviews_average (7 days)", r.ops(t, 7).ReviewsAverage, 3.5)
	want(t, "reviews_average (30 days)", r.ops(t, 30).ReviewsAverage, (5+2+1)/3.0)
}

// Today's three figures come with yesterday's: null when the site summary has no row for yesterday, and the
// account-based ones leave out the admin and the test account.
func TestOperations_TodayCarriesYesterday(t *testing.T) {
	r := newRig(t, 1)
	a := r.user(t, "a@example.test", "2026-12-15T09:00:00Z")
	b := r.user(t, "b@example.test", "2026-12-15T10:00:00Z")
	adm := r.user(t, adminEmail, "2026-12-15T11:00:00Z")
	r.user(t, "c@example.test", "2026-12-16T09:00:00Z")

	for _, u := range []uuid.UUID{a, b, adm} {
		r.activeDay(t, u, "2026-12-15")
	}

	r.activeDay(t, a, "2026-12-16")

	today := r.ops(t, 7).Today
	if today.PreviousUniqueVisitors != nil {
		t.Errorf(
			"previous_unique_visitors = %d, want null (no site summary row for Dec 15)",
			*today.PreviousUniqueVisitors,
		)
	}

	if today.PreviousActiveUsers == nil || *today.PreviousActiveUsers != (usage.Cell{N: 2}) ||
		today.ActiveUsers != (usage.Cell{N: 1}) {
		t.Errorf("active users: today %+v, yesterday %v, want 1 and 2 (the admin left out)", today.ActiveUsers,
			today.PreviousActiveUsers)
	}

	if today.PreviousSignups == nil || *today.PreviousSignups != (usage.Cell{N: 2}) ||
		today.Signups != (usage.Cell{N: 1}) {
		t.Errorf("signups: today %+v, yesterday %v, want 1 and 2", today.Signups, today.PreviousSignups)
	}

	r.counter(t, "2026-12-15", "site:uniques", 40)

	if got := r.ops(t, 7).Today.PreviousUniqueVisitors; got == nil || *got != 40 {
		t.Errorf("previous_unique_visitors = %v, want 40", got)
	}
}

// The summary time comes from the configured schedule: HH:MM for a plain daily cron, null for anything else.
func TestOperations_SummaryTimeComesFromTheSchedule(t *testing.T) {
	schedule := func(expr string) func(*usage.Config) {
		return func(c *usage.Config) { c.SummarySchedule = expr }
	}

	if got := newRig(
		t,
		1,
		schedule("cron(30 3 * * ? *)"),
	).ops(t, 7).
		Today.SummaryTimeUTC; got == nil ||
		*got != "03:30" {
		t.Errorf("summary_time_utc = %v, want 03:30", got)
	}

	for _, expr := range []string{"", "rate(1 day)", "cron(0,30 3 * * ? *)"} {
		if got := newRig(t, 1, schedule(expr)).ops(t, 7).Today.SummaryTimeUTC; got != nil {
			t.Errorf("summary_time_utc for %q = %q, want null", expr, *got)
		}
	}
}

// The waitlist and the unknown-term share are levels: null before the first snapshot, the snapshot's value on the days
// that have one, and today's point live.
func TestOperations_SnapshotLevels(t *testing.T) {
	r := newRig(t, 1) // the overview fixture: unknown share 12.5 today; the range is Dec 10-16
	r.waitlisted(t, 2, "w")
	r.waitlistedAs(t, adminEmail) // a waitlisted admin is left out of the live point

	before := r.ops(t, 7)
	levels := map[string]usage.Series{"waitlist": before.Waitlist, "unknown_term_pct": before.UnknownTermPct}
	for name, s := range levels {
		if s.Points[5].Value != nil || s.Points[6].Value == nil || s.PreviousTotal != nil || s.Change != nil {
			t.Errorf("%s before any snapshot = %+v, want only today's live point", name, s)
		}
	}

	want(t, "waitlist.total", before.Waitlist.Total, 2)

	r.counter(t, "2026-12-14", "ops:waitlist", 9)
	r.counter(t, "2026-12-15", "ops:waitlist", 7)
	r.counter(t, "2026-12-14", "ops:unknown_term_pct", 30.5)

	after := r.ops(t, 7)

	for i := range 4 { // Dec 10-13: before the first snapshot
		if after.Waitlist.Points[i].Value != nil {
			t.Errorf("waitlist on %s = %v, want null before the first snapshot", after.Waitlist.Points[i].Date,
				*after.Waitlist.Points[i].Value)
		}
	}

	if val(t, after.Waitlist, 4) != 9 || val(t, after.Waitlist, 5) != 7 || val(t, after.Waitlist, 6) != 2 {
		t.Errorf("waitlist points = %+v, want 9 on Dec 14, 7 on Dec 15 and today's live 2", after.Waitlist.Points)
	}

	want(t, "waitlist.total (a level: today, live)", after.Waitlist.Total, 2)
	wantNil(
		t,
		"waitlist.previous_total (the previous range is before the first snapshot)",
		after.Waitlist.PreviousTotal,
	)

	// Dec 15 has a waitlist snapshot but no unknown-term one: that day is null, never an invented 0 %.
	if val(t, after.UnknownTermPct, 4) != 30.5 || val(t, after.UnknownTermPct, 6) != 12.5 ||
		after.UnknownTermPct.Points[5].Value != nil {
		t.Errorf("unknown_term_pct points = %+v, want 30.5 on Dec 14, null on Dec 15 and today's live 12.5",
			after.UnknownTermPct.Points)
	}

	// A snapshot on the previous range's last day gives the level its previous total and its change.
	r.counter(t, "2026-12-09", "ops:waitlist", 1)

	withPrevious := r.ops(t, 7).Waitlist
	want(t, "waitlist.previous_total", withPrevious.PreviousTotal, 1)
	want(t, "waitlist.change", withPrevious.Change, 1)
}

// A day with no snapshot row inside the series is null, never 0: a waitlist of 0 or an unknown-term share of 0 % would
// be an invented figure. The total still comes from today's live point, and a missing day at the end of the previous
// range leaves the previous total and the change null.
func TestOperations_MissingSnapshotDaysAreNullNotZero(t *testing.T) {
	r := newRig(t, 1)
	r.waitlisted(t, 2, "w") // today's live waitlist
	r.counter(
		t,
		"2026-12-08",
		"ops:waitlist",
		4,
	) // the series starts before the range; Dec 9 (the previous range's last day) has none
	r.counter(t, "2026-12-11", "ops:waitlist", 9)
	r.counter(t, "2026-12-15", "ops:waitlist", 7) // Dec 12-14 missing inside the series
	r.counter(t, "2026-12-11", "ops:unknown_term_pct", 30.5)

	got := r.ops(t, 7)

	for name, s := range map[string]usage.Series{"waitlist": got.Waitlist, "unknown_term_pct": got.UnknownTermPct} {
		for _, i := range []int{0, 2, 3, 4} { // Dec 10, 12, 13, 14
			if s.Points[i].Value != nil {
				t.Errorf("%s on %s = %v, want null (no snapshot)", name, s.Points[i].Date, *s.Points[i].Value)
			}
		}

		if s.PreviousTotal != nil || s.Change != nil {
			t.Errorf(
				"%s previous_total %v, change %v, want null (Dec 9 has no snapshot)",
				name,
				s.PreviousTotal,
				s.Change,
			)
		}
	}

	if val(t, got.Waitlist, 1) != 9 || val(t, got.Waitlist, 5) != 7 || val(t, got.Waitlist, 6) != 2 {
		t.Errorf("waitlist points = %+v, want the snapshots on Dec 11 and 15 and today's live 2", got.Waitlist.Points)
	}

	want(t, "waitlist.total", got.Waitlist.Total, 2) // today is live
	want(t, "unknown_term_pct.total", got.UnknownTermPct.Total, 12.5)

	// Positive control: a snapshot on Dec 9 gives the previous total and the change.
	r.counter(t, "2026-12-09", "ops:waitlist", 1)

	withPrevious := r.ops(t, 7).Waitlist
	want(t, "waitlist.previous_total", withPrevious.PreviousTotal, 1)
	want(t, "waitlist.change", withPrevious.Change, 1)
}

// The live waitlist (the users block and the series' today point) leaves out the excluded accounts.
func TestOperations_WaitlistLeavesOutAdminsAndTestAccounts(t *testing.T) {
	r := newRig(t, 1)
	r.waitlisted(t, 3, "w")
	r.waitlistedAs(t, adminEmail)
	r.waitlistedAs(t, testerEmail)

	got := r.ops(t, 7)
	if got.Users.Waitlist != 3 {
		t.Errorf("users.waitlist = %d, want 3 (the admin and the test account left out)", got.Users.Waitlist)
	}

	want(t, "waitlist.total (today, live)", got.Waitlist.Total, 3)
}
