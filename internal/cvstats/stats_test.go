package cvstats_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/cvstats"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

const day = 24 * time.Hour

func find(rows []cvstats.Row, key string) (cvstats.Row, bool) {
	for _, g := range rows {
		if g.Key == key {
			return g, true
		}
	}

	return cvstats.Row{}, false
}

func wantCell(t *testing.T, what string, got usage.Cell, want usage.Cell) {
	t.Helper()

	if got != want {
		t.Errorf("%s = %+v, want %+v", what, got, want)
	}
}

// wantBody checks the whole response as an admin receives it, so a figure that should not be there fails the test.
func wantBody(t *testing.T, got cvstats.Statistics, want string) {
	t.Helper()

	if b := body(t, got); b != want {
		t.Errorf("response:\n got %s\nwant %s", b, want)
	}
}

// wantHiddenJobs checks a window's job figures are hidden as a whole: {lt: 20} for all three counts, no rates.
func wantHiddenJobs(t *testing.T, what string, j cvstats.Jobs) {
	t.Helper()

	hidden := usage.Cell{Lt: 20}
	if j.Applied != hidden || j.Interview != hidden || j.Offer != hidden || j.InterviewRate != nil ||
		j.OfferRate != nil {
		t.Errorf("%s = %+v, want every figure hidden", what, j)
	}
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

func pgText(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }

func goPerson(consent []bool) person {
	return person{consent: consent, skills: []string{"Go"}, statuses: []string{"applied"}}
}

// mixed is 25 people, all consented 30 days ago, with two jobs each: ten whose first job (tailored) is applied and
// whose second is an offer, fifteen whose first (tailored) is an interview and whose second is applied; plus five more
// who got an offer 20 days ago, outside a 7-day range. Everyone lists Go and is a senior data person.
func (r *rig) mixed(t *testing.T) {
	t.Helper()

	long := []time.Duration{30 * day}
	base := person{
		consent: granted, consentAgo: long, skills: []string{"Go"}, roles: []string{"data"}, seniority: "senior",
		tailored: true,
	}

	a, b, c := base, base, base
	a.statuses = []string{"applied", "offer"}
	b.statuses = []string{"interview", "applied"}
	c.statuses, c.ago, c.tailored = []string{"offer"}, 20*day, false

	r.add(t, 10, a)
	r.add(t, 15, b)
	r.add(t, 5, c)
}

// SC-001: the figures are the hand count for 7 and 90 days; the response has no applicants and no per-person figure.
// Mutation: counting by the status now instead of applied_at, or per person instead of per application, changes them.
func TestCompute_HandCountFor7And90Days(t *testing.T) {
	r := newRig(t)
	r.mixed(t)

	at := now.Format(time.RFC3339)
	hidden := `{"applied":{"lt":20},"interview":{"lt":20},"offer":{"lt":20}}`

	wantBody(t, r.compute(t, 7), fmt.Sprintf(`{"generated_at":%q,"days":7,"min_group":20,"consenting_users":30,`+
		`"previous_consenting_users":30,"users":30,`+
		`"current":{"applied":50,"interview":25,"offer":10,"interview_rate":0.5,"offer_rate":0.2},"previous":%s,`+
		`"tailored":{"key":"tailored","people":25,"applied":25,"interview_rate":0.6,"offer_rate":0},`+
		`"not_tailored":{"key":"not_tailored","people":25,"applied":25,"interview_rate":0.4,"offer_rate":0.4},`+
		`"by_skill":[{"key":"go","people":25,"applied":50,"interview_rate":0.5}],`+
		`"by_role_seniority":[{"key":"data|senior","people":25,"applied":50,"interview_rate":0.5,"offer_rate":0.2}]}`,
		at, hidden))

	got := r.compute(t, 90)
	wantCell(t, "90 days: consenting", got.ConsentingUsers, usage.Cell{N: 30})
	wantCell(t, "90 days: consenting at the start (30 now, 0 then)", got.PreviousConsentingUsers, usage.Cell{Lt: 20})
	wantCell(t, "90 days: applied", got.Current.Applied, usage.Cell{N: 55})
	wantCell(t, "90 days: interview", got.Current.Interview, usage.Cell{N: 30})
	wantCell(t, "90 days: offer", got.Current.Offer, usage.Cell{N: 15})
	wantHiddenJobs(t, "90 days: previous", got.Previous)

	for _, banned := range []string{`"applicants"`, `"by_role_family"`, `"by_seniority"`, `"person"`, `"user_id"`} {
		if strings.Contains(body(t, got), banned) {
			t.Errorf("the response has %s", banned)
		}
	}
}

// The previous window has its own gate (FR-006): with 22 applicants in it, its figures and rates show and the current
// window's change can be read; with 19 they are hidden whatever the current window shows. Mutation: reading the gate
// off the current window alone shows the 19.
func TestCompute_PreviousWindowHasItsOwnGate(t *testing.T) {
	r := newRig(t)
	r.add(t, 25, person{consent: granted, statuses: []string{"applied"}})
	r.add(t, 22, person{consent: granted, statuses: []string{"interview", "offer"}, ago: 10 * day})

	got := r.compute(t, 7)
	wantCell(t, "current applied", got.Current.Applied, usage.Cell{N: 25})
	wantCell(t, "previous applied", got.Previous.Applied, usage.Cell{N: 44})
	wantCell(t, "previous interview", got.Previous.Interview, usage.Cell{N: 44})
	wantCell(t, "previous offer", got.Previous.Offer, usage.Cell{N: 22})

	if got.Previous.OfferRate == nil || *got.Previous.OfferRate != 0.5 {
		t.Errorf("previous offer rate = %v, want 0.5", got.Previous.OfferRate)
	}

	r = newRig(t)
	r.add(t, 25, person{consent: granted, statuses: []string{"applied"}})
	r.add(t, 19, person{consent: granted, statuses: []string{"interview", "offer"}, ago: 10 * day})

	got = r.compute(t, 7)
	wantCell(t, "current applied", got.Current.Applied, usage.Cell{N: 25})
	wantHiddenJobs(t, "previous with 19 applicants", got.Previous)
	assertNone(t, got, "38", "19")

	// 25 applicants in the previous window, but one makes up more than half of its applications.
	r = newRig(t)
	r.add(t, 25, person{consent: granted, statuses: []string{"applied"}})
	r.add(t, 24, person{consent: granted, statuses: []string{"applied"}, ago: 10 * day})
	r.add(t, 1, person{consent: granted, statuses: applied(40), ago: 10 * day})

	got = r.compute(t, 7)
	wantCell(t, "current applied", got.Current.Applied, usage.Cell{N: 25})
	wantHiddenJobs(t, "previous dominated", got.Previous)
}

// The applicant gate (FR-006): fewer than k people applied in the window, so no job figure, rate or row shows, though
// 31 people consented. 20 applicants show. The applicant count never appears. Mutation: removing the gate (or using
// > k) shows figures for 19 applicants (or hides 20).
func TestCompute_ApplicantGate(t *testing.T) {
	r := newRig(t)
	r.add(t, 19, person{consent: granted, skills: []string{"Go"}, roles: []string{"data"}, seniority: "senior",
		statuses: []string{"applied"}, tailored: true})
	r.add(t, 12, person{consent: granted, skills: []string{"Go"}})

	got := r.compute(t, 30)
	wantCell(t, "consenting", got.ConsentingUsers, usage.Cell{N: 31})
	wantHiddenJobs(t, "current", got.Current)
	wantCell(t, "tailored people", got.Tailored.People, usage.Cell{Lt: 20})
	wantCell(t, "tailored applied", got.Tailored.Applied, usage.Cell{Lt: 20})
	wantCell(t, "not tailored people", got.NotTailored.People, usage.Cell{Lt: 20})

	if got.Tailored.InterviewRate != nil || len(got.BySkill) != 0 || len(got.ByRoleSeniority) != 0 {
		t.Errorf("rates or rows with 19 applicants: %s", body(t, got))
	}

	assertNone(t, got, "19")

	r.add(t, 1, person{consent: granted, skills: []string{"Go"}, statuses: []string{"applied"}})
	wantCell(t, "20 applicants: applied", r.compute(t, 30).Current.Applied, usage.Cell{N: 20})
}

// assertNone fails when the response carries any of the numbers as a bare value: they are counts the response must not
// give (the applicants, a hidden row's figures).
func assertNone(t *testing.T, got cvstats.Statistics, numbers ...string) {
	t.Helper()

	b := body(t, got)
	for _, n := range numbers {
		if regexp.MustCompile(`[:\[,]` + n + `[,\]}]`).MatchString(b) {
			t.Errorf("the response gives %s: %s", n, b)
		}
	}
}

// Fewer than k people consented (US2): the consenting people are {lt: 20}, with no exact number anywhere, and nothing
// below it is shown. 0 consenting gives the same.
func TestCompute_NotEnoughConsentingPeople(t *testing.T) {
	r := newRig(t)
	r.add(t, 19, person{consent: granted, skills: []string{"Go"}, roles: []string{"data"}, seniority: "senior",
		statuses: []string{"applied", "offer"}, tailored: true})

	got := r.compute(t, 90)
	wantCell(t, "consenting", got.ConsentingUsers, usage.Cell{Lt: 20})
	wantHiddenJobs(t, "current", got.Current)
	assertNone(t, got, "38")

	if len(got.BySkill) != 0 || len(got.ByRoleSeniority) != 0 || got.Users != 19 {
		t.Errorf("rows or users = %s", body(t, got))
	}

	r = newRig(t)
	empty := r.compute(t, 7)
	wantCell(t, "nobody: consenting", empty.ConsentingUsers, usage.Cell{Lt: 20})

	if empty.BySkill == nil || empty.ByRoleSeniority == nil {
		t.Error("the lists are null, want empty")
	}
}

// The net change of consent (FR-004): the previous consenting people are hidden when they differ from the people now by
// 1 to k-1, in both directions, and shown at 0 and at k or more. Mutations: removing the rule shows the previous 25
// when
// 29 consent now (the change of 4 would be a count under k); `<=` hides a change of exactly 20.
func TestCompute_ConsentNetChange(t *testing.T) {
	week := []time.Duration{30 * day}
	recent := []time.Duration{day}

	for _, tc := range []struct {
		name         string
		before, join int // consenting at the start of the week, and who joined since
		leave        int // consenting at the start, who withdrew since
		want         usage.Cell
	}{
		{"no change", 25, 0, 0, usage.Cell{N: 25}},
		{"4 joined", 25, 4, 0, usage.Cell{Lt: 20}},
		{"19 joined", 25, 19, 0, usage.Cell{Lt: 20}},
		{"20 joined", 25, 20, 0, usage.Cell{N: 25}},
		{"5 withdrew", 25, 0, 5, usage.Cell{Lt: 20}},
		{"1 withdrew, joined 1", 25, 1, 1, usage.Cell{N: 25}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			r.add(t, tc.before-tc.leave, person{consent: granted, consentAgo: week})
			r.add(t, tc.leave, person{consent: withdrawn, consentAgo: []time.Duration{30 * day, day}})
			r.add(t, tc.join, person{consent: granted, consentAgo: recent})

			wantCell(t, tc.name, r.compute(t, 7).PreviousConsentingUsers, tc.want)
		})
	}
}

// The k cut (privacy): a count of people under k is {lt: k} and a row under k is left out, in every list, and a
// group of
// exactly k shows. A k from the settings above 20 cuts the 20-person group. Mutation: `n < k` to `n <= k` hides the 20,
// and dropping the comparison shows the 19-person groups.
func TestCompute_CutsGroupsUnderK(t *testing.T) {
	r := newRig(t)
	r.add(t, 20, person{consent: granted, skills: []string{"Go"}, roles: []string{"data"}, seniority: "senior",
		statuses: []string{"interview"}})
	r.add(t, 19, person{consent: granted, skills: []string{"Figma"}, roles: []string{"design"}, seniority: "junior",
		statuses: []string{"applied"}})
	r.add(t, 21, person{consent: granted, roles: []string{"astronaut"}, statuses: []string{"applied"}}) // in no row

	got := r.compute(t, 7)

	if _, ok := find(got.BySkill, "go"); !ok {
		t.Fatalf("a group of exactly 20 is hidden: %s", body(t, got))
	}

	if _, ok := find(got.BySkill, "figma"); ok {
		t.Errorf("a 19-person skill is listed: %s", body(t, got))
	}

	if len(got.ByRoleSeniority) != 1 || got.ByRoleSeniority[0].Key != "data|senior" {
		t.Errorf("role rows = %+v, want data|senior alone", got.ByRoleSeniority)
	}

	r.k = 21
	if got := r.compute(t, 7); len(got.BySkill) != 0 || got.MinGroup != 21 {
		t.Errorf("k = 21: %s", body(t, got))
	}
}

// The floor of 20 (privacy): a k below 20 is raised to 20 even if a caller asks for less. Mutation: removing the floor
// in Compute fails here.
func TestCompute_KNeverGoesBelow20(t *testing.T) {
	r := newRig(t)
	r.add(
		t,
		19,
		person{consent: granted, skills: []string{"Go"}, roles: []string{"data"}, statuses: []string{"applied"}},
	)

	for _, k := range []int{1, 5, 19, 0, -3} {
		r.k = k
		got := r.compute(t, 7)

		if got.MinGroup != 20 || len(got.BySkill) != 0 || got.ConsentingUsers.Lt != 20 || got.Current.Applied.Lt != 20 {
			t.Errorf("k=%d: %s, want min_group 20 and everything hidden", k, body(t, got))
		}
	}
}

// Tailored both-or-neither (FR-007): with a tailored row of 5 people, neither row shows job figures, the untailored row
// keeps its people and says "paired", and nothing in the response lets the 5 be got by subtraction. Mutations:
// showing a
// row's figures on its own shows the untailored 25; dropping the pairing reason loses it.
func TestCompute_TailoredBothOrNeither(t *testing.T) {
	r := newRig(t)
	r.add(t, 5, person{consent: granted, statuses: []string{"applied", "offer"}, tailored: true})
	r.add(t, 20, person{consent: granted, statuses: []string{"applied", "offer"}})

	got := r.compute(t, 7)
	wantCell(t, "overall applied", got.Current.Applied, usage.Cell{N: 50})

	tailored := cvstats.Row{Key: "tailored", People: usage.Cell{Lt: 20}, Applied: usage.Cell{Lt: 20}}
	untailored := cvstats.Row{
		Key: "not_tailored", People: usage.Cell{N: 25}, Applied: usage.Cell{Lt: 20}, HiddenReason: cvstats.ReasonPaired,
	}

	if got.Tailored != tailored || got.NotTailored != untailored {
		t.Errorf("rows = %+v and %+v, want %+v and %+v", got.Tailored, got.NotTailored, tailored, untailored)
	}

	// Both rows have people, but one is dominated by a person: neither shows, and the other says paired.
	r = newRig(t)
	r.add(t, 24, person{consent: granted, statuses: []string{"applied"}, tailored: true})
	r.add(t, 24, person{consent: granted, statuses: []string{"applied"}})
	r.add(t, 1, person{consent: granted, statuses: applied(41), tailorN: 40})

	got = r.compute(t, 7)

	if got.Tailored.HiddenReason != cvstats.ReasonDominated || got.NotTailored.HiddenReason != cvstats.ReasonPaired {
		t.Errorf(
			"reasons = %q and %q, want dominated and paired",
			got.Tailored.HiddenReason,
			got.NotTailored.HiddenReason,
		)
	}

	if got.Tailored.Applied.Lt == 0 || got.NotTailored.Applied.Lt == 0 {
		t.Errorf("a row's figures show beside a dominated one: %s", body(t, got))
	}
}

// Dominance (FR-006, FR-008): in a skill of 20 people, one person with 20 of 39 applications (51 %) hides the row's job
// figures and keeps its people, while 19 of 38 (exactly half) shows them. The overall window is fine at 79. Mutations:
// `>=` hides the half; removing the rule shows the 51 % row's 39.
func TestCompute_DominatedSkillKeepsItsPeople(t *testing.T) {
	for _, tc := range []struct {
		heavy       int
		dominated   bool
		wantApplied int
	}{{20, true, 0}, {19, false, 38}} {
		r := newRig(t)
		r.add(t, 40, person{consent: granted, skills: []string{"Go"}, statuses: []string{"applied"}})
		r.add(t, 19, person{consent: granted, skills: []string{"Go", "Rare"}, statuses: []string{"applied"}})
		r.add(t, 1, person{consent: granted, skills: []string{"Go", "Rare"}, statuses: applied(tc.heavy)})

		got := r.compute(t, 7)
		rare, ok := find(got.BySkill, "rare")

		if !ok || rare.People != (usage.Cell{N: 20}) {
			t.Fatalf("heavy %d: rare = %+v (%v), want its 20 people", tc.heavy, rare, ok)
		}

		if tc.dominated {
			if rare.Applied.Lt == 0 || rare.InterviewRate != nil || rare.HiddenReason != cvstats.ReasonDominated {
				t.Errorf("heavy %d: rare = %+v, want its job figures hidden as dominated", tc.heavy, rare)
			}

			continue
		}

		if rare.Applied != (usage.Cell{N: tc.wantApplied}) || rare.HiddenReason != "" {
			t.Errorf("heavy %d: rare = %+v, want %d applied", tc.heavy, rare, tc.wantApplied)
		}
	}
}

// applied is n applied jobs.
func applied(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "applied"
	}

	return out
}

// Dominance of the whole window (FR-006): one person with more than half of every application hides the window's job
// figures, though 25 people applied. Mutation: removing the check on the overall group shows them.
func TestCompute_DominatedWindowHidesItsJobFigures(t *testing.T) {
	r := newRig(t)
	r.add(t, 24, person{consent: granted, statuses: []string{"applied"}})
	r.add(t, 1, person{consent: granted, statuses: applied(40)})

	got := r.compute(t, 7)
	wantHiddenJobs(t, "current", got.Current)
	assertNone(t, got, "64")
}

// The clamp on X (FR-010): a setting of 80 is used as 50, so a person with 60 % of a group's applications is still
// dominated, and 0 or a negative value never turns the rule off; a tighter share is kept (30 of 70 applications is
// 43 %).
// Mutation: removing the clamp in Compute shows the 60 %.
func TestCompute_MaxShareIsClampedTo50(t *testing.T) {
	r := newRig(t)
	r.add(t, 20, person{consent: granted, statuses: []string{"applied"}})
	r.add(t, 1, person{consent: granted, statuses: applied(30)}) // 30 of 50 applications: 60 %

	for _, x := range []int{80, 100, 51} {
		r.x = x

		wantHiddenJobs(t, fmt.Sprintf("a share of %d, clamped to 50", x), r.compute(t, 7).Current)
	}

	for _, x := range []int{0, -4} {
		r.x = x // clamped to the 1 floor: still hides

		wantHiddenJobs(t, fmt.Sprintf("a share of %d", x), r.compute(t, 7).Current)
	}

	r.add(t, 20, person{consent: granted, statuses: []string{"applied"}}) // 30 of 70: 42.9 %

	for x, hidden := range map[int]bool{50: false, 80: false, 43: false, 42: true, 30: true} {
		r.x = x

		if got := r.compute(t, 7); (got.Current.Applied.Lt != 0) != hidden {
			t.Errorf("a share of %d: hidden = %v, want %v", x, got.Current.Applied.Lt != 0, hidden)
		}
	}
}

// Role left-over (FR-009): 25 senior and 20 junior data people are in rows of their own, and 3 applicants are in no row
// (a role outside the taxonomy), which is fewer than k. The smallest visible row goes too, so 3 is not a count a reader
// can get from the rows; with none or k left over the rows stay. Mutations: not calling LeftOver keeps both rows;
// picking
// the largest drops data|senior.
func TestCompute_RoleLeftOver(t *testing.T) {
	for _, tc := range []struct {
		left int
		want []string
	}{
		{3, []string{"data|senior"}},
		{0, []string{"data|junior", "data|senior"}},
		{20, []string{"data|junior", "data|senior"}},
	} {
		t.Run(fmt.Sprintf("%d left over", tc.left), func(t *testing.T) {
			r := newRig(t)
			r.add(t, 25, person{consent: granted, roles: []string{"data"}, seniority: "senior", statuses: applied(1)})
			r.add(t, 20, person{consent: granted, roles: []string{"data"}, seniority: "junior", statuses: applied(1)})
			r.add(t, tc.left, person{consent: granted, roles: []string{"astronaut"}, seniority: "senior",
				statuses: applied(1)})

			rows := r.compute(t, 7).ByRoleSeniority
			keys := make([]string, 0, len(rows))

			for _, row := range rows {
				keys = append(keys, row.Key)
			}

			if strings.Join(keys, ",") != strings.Join(tc.want, ",") {
				t.Errorf("rows %v, want %v", keys, tc.want)
			}
		})
	}
}

// The role rows' job figures cannot be rebuilt from the funnel total (review round 1). Three rows of 20 people with 5
// applications each, but one person in data|senior has 150 (90 of them interviews): that row is dominated (150 of 245),
// the window is not (150 of 445), so the total is shown, and the total minus the other two rows would give the row
// back. The smallest row still showing its figures (the last of the tie) hides them too, so what the total leaves is
// 40 people and 345 applications. Mutations: removing the rule shows the row's 245 by subtraction; stopping after one
// drop or picking the largest row fails the second case.
func TestCompute_RoleRowsLeaveNoDominatedRemainder(t *testing.T) {
	row := func(statuses []string) person {
		return person{consent: granted, roles: []string{"data"}, seniority: "junior", statuses: statuses}
	}
	five := append([]string{"interview"}, applied(4)...)

	t.Run("a dominated row", func(t *testing.T) {
		r := newRig(t)
		junior, senior, design := row(five), row(five), row(five)
		senior.seniority, design.roles = "senior", []string{"design"}
		design.seniority = "senior"

		heavy := senior
		heavy.statuses = append(slices.Repeat([]string{"interview"}, 90), applied(60)...)

		r.add(t, 20, junior)
		r.add(t, 19, senior)
		r.add(t, 1, heavy)
		r.add(t, 20, design)

		got := r.compute(t, 7)
		wantCell(t, "applied", got.Current.Applied, usage.Cell{N: 445})
		wantCell(t, "interview", got.Current.Interview, usage.Cell{N: 149})

		hidden, people := usage.Cell{Lt: 20}, usage.Cell{N: 20}
		want := []cvstats.Row{
			{Key: "data|junior", People: people, Applied: usage.Cell{N: 100}},
			{Key: "data|senior", People: people, Applied: hidden, HiddenReason: cvstats.ReasonDominated},
			{Key: "design|senior", People: people, Applied: hidden, HiddenReason: cvstats.ReasonPaired},
		}

		for i, w := range want {
			g := got.ByRoleSeniority[i]
			if g.Key != w.Key || g.People != w.People || g.Applied != w.Applied || g.HiddenReason != w.HiddenReason ||
				(w.HiddenReason != "") != (g.InterviewRate == nil) {
				t.Errorf("row %d = %+v, want %+v", i, g, w)
			}
		}

		if len(got.ByRoleSeniority) != 3 {
			t.Errorf("%d rows, want 3: %s", len(got.ByRoleSeniority), body(t, got))
		}
	})

	t.Run("applicants in no row are dominated", func(t *testing.T) {
		r := newRig(t)
		r.add(t, 20, row(applied(5)))

		senior := row(applied(5))
		senior.seniority = "senior"
		r.add(t, 20, senior)

		outside := person{consent: granted, roles: []string{"astronaut"}, statuses: applied(5)}
		r.add(t, 24, outside)
		outside.statuses = applied(200)
		r.add(t, 1, outside)

		got := r.compute(t, 7)
		wantCell(t, "applied", got.Current.Applied, usage.Cell{N: 520})

		if len(got.ByRoleSeniority) != 2 || got.ByRoleSeniority[0].Applied != (usage.Cell{N: 100}) ||
			got.ByRoleSeniority[1].HiddenReason != cvstats.ReasonPaired || got.ByRoleSeniority[1].Applied.Lt == 0 {
			t.Errorf("rows = %s, want data|junior shown and data|senior paired", body(t, got))
		}
	})
}

// A shown row's applied count taken from the shown total gives back the applicants outside it (review round 2).
// 100 applicants have 2 applications each and 90 list Python: the 10 outside Python are under k, so Python hides its
// job figures and keeps its 90 people; with 70 on Python the 30 outside are enough and it shows. Mutation: removing the
// single-row check shows Python's 180 and leaves 200 - 180 = 20 applications of 10 people.
func TestCompute_SkillRowLeavesNoSmallOutside(t *testing.T) {
	build := func(withPython int) *rig {
		r := newRig(t)
		r.add(t, withPython, person{consent: granted, skills: []string{"Python"}, statuses: applied(2)})
		r.add(t, 100-withPython, person{consent: granted, skills: []string{"Rust"}, statuses: applied(2)})

		return r
	}

	got := build(90).compute(t, 7)
	wantCell(t, "applied", got.Current.Applied, usage.Cell{N: 200})

	py, ok := find(got.BySkill, "python")
	if !ok || py.People != (usage.Cell{N: 90}) || py.Applied.Lt == 0 || py.InterviewRate != nil ||
		py.HiddenReason != cvstats.ReasonPaired {
		t.Errorf("python = %+v (%v), want its people and no job figures, paired", py, ok)
	}

	got = build(70).compute(t, 7)

	if py, _ := find(got.BySkill, "python"); py.Applied != (usage.Cell{N: 140}) || py.HiddenReason != "" {
		t.Errorf("python with 30 outside = %+v, want its figures", py)
	}

	if rust, _ := find(got.BySkill, "rust"); rust.Applied != (usage.Cell{N: 60}) {
		t.Errorf("rust with 70 outside = %+v, want its figures", rust)
	}
}

// The same for overlapping role rows: engineering|senior has 95 people and data|senior 30 (25 are in both), so 5 people
// are outside engineering. Engineering hides its job figures (paired) and data|senior, with 70 outside, shows.
func TestCompute_RoleRowLeavesNoSmallOutside(t *testing.T) {
	r := newRig(t)
	base := person{consent: granted, seniority: "senior", statuses: applied(2)}

	both, eng, data := base, base, base
	both.roles, eng.roles, data.roles = []string{"engineering", "data"}, []string{"engineering"}, []string{"data"}

	r.add(t, 25, both)
	r.add(t, 70, eng)
	r.add(t, 5, data)

	got := r.compute(t, 7)
	wantCell(t, "applied", got.Current.Applied, usage.Cell{N: 200})

	if len(got.ByRoleSeniority) != 2 {
		t.Fatalf("rows = %s, want two", body(t, got))
	}

	d, e := got.ByRoleSeniority[0], got.ByRoleSeniority[1]
	if d.Key != "data|senior" || d.People != (usage.Cell{N: 30}) || d.Applied != (usage.Cell{N: 60}) ||
		d.HiddenReason != "" {
		t.Errorf("data|senior = %+v, want 30 people and 60 applied", d)
	}

	if e.Key != "engineering|senior" || e.People != (usage.Cell{N: 95}) || e.Applied.Lt == 0 ||
		e.InterviewRate != nil ||
		e.OfferRate != nil ||
		e.HiddenReason != cvstats.ReasonPaired {
		t.Errorf("engineering|senior = %+v, want its people and no job figures, paired", e)
	}
}

// Two rows that share no one leave the applicants in neither (review round 2): 45 people list alpha, 45 beta (nobody
// both) and 10 neither, so total - alpha - beta is 10 people. The smaller row of the pair (the last key of a tie) hides
// its figures; with 25 in neither both show. Mutations: removing the pair check shows both; picking the larger row
// hides alpha instead.
func TestCompute_DisjointSkillsLeaveNoSmallRemainder(t *testing.T) {
	build := func(neither int) cvstats.Statistics {
		r := newRig(t)
		r.add(t, 45, person{consent: granted, skills: []string{"Alpha"}, statuses: applied(2)})
		r.add(t, 45, person{consent: granted, skills: []string{"Beta"}, statuses: applied(2)})
		r.add(t, neither, person{consent: granted, skills: []string{"Gamma"}, statuses: applied(2)})

		return r.compute(t, 7)
	}

	got := build(10)
	alpha, beta := got.BySkill[0], got.BySkill[1]

	if alpha.Key != "alpha" || alpha.Applied != (usage.Cell{N: 90}) || alpha.HiddenReason != "" {
		t.Errorf("alpha = %+v, want its figures", alpha)
	}

	if beta.Key != "beta" || beta.People != (usage.Cell{N: 45}) || beta.Applied.Lt == 0 || beta.InterviewRate != nil ||
		beta.HiddenReason != cvstats.ReasonPaired {
		t.Errorf("beta = %+v, want no job figures, paired", beta)
	}

	got = build(25)
	if got.BySkill[0].Applied != (usage.Cell{N: 90}) || got.BySkill[1].Applied != (usage.Cell{N: 90}) {
		t.Errorf("rows with 25 in neither = %+v, want both to show", got.BySkill)
	}
}

// one is the row with that key, or fails the test.
func one(t *testing.T, rows []cvstats.Row, key string) cvstats.Row {
	t.Helper()

	row, ok := find(rows, key)
	if !ok {
		t.Fatalf("no row %q in %+v", key, rows)
	}

	return row
}

// wantPaired checks a row keeps its people and its job figures are hidden as paired.
func wantPaired(t *testing.T, row cvstats.Row, people int) {
	t.Helper()

	if row.People != (usage.Cell{N: people}) || row.Applied.Lt == 0 || row.InterviewRate != nil ||
		row.OfferRate != nil ||
		row.HiddenReason != cvstats.ReasonPaired {
		t.Errorf("%s = %+v, want %d people and no job figures, paired", row.Key, row, people)
	}
}

// A row inside another gives the people in the bigger one only when it is taken from it (review round 3): docker is
// listed by people 1-30 and kubernetes by 1-25, so docker - kubernetes is 5 people. The inner row goes (kubernetes);
// docker, with 70 outside it, shows. Mutation: removing the nested check shows both.
func TestCompute_NestedSkillRows(t *testing.T) {
	r := newRig(t)
	r.add(t, 25, person{consent: granted, skills: []string{"Docker", "Kubernetes"}, statuses: applied(2)})
	r.add(t, 5, person{consent: granted, skills: []string{"Docker"}, statuses: applied(2)})
	r.add(t, 70, person{consent: granted, statuses: applied(2)})

	got := r.compute(t, 7)
	wantPaired(t, one(t, got.BySkill, "kubernetes"), 25)

	if d := one(t, got.BySkill, "docker"); d.Applied != (usage.Cell{N: 60}) || d.HiddenReason != "" {
		t.Errorf("docker = %+v, want its figures", d)
	}
}

// Rows of two tables give a difference too: go (people 1-70, skills), engineering|senior (1-75, roles) and design|mid
// (76-100), with interviews on 71-75. Engineering minus go is the 5 people 71-75, and so is the total minus go minus
// design. Each pair hides its smaller row, so go and design hide and engineering shows. Mutation: checking pairs only
// inside one table shows go and design.
func TestCompute_CrossTablePairs(t *testing.T) {
	r := newRig(t)
	eng := person{consent: granted, roles: []string{"engineering"}, seniority: "senior", statuses: applied(2)}

	goers, interviewing := eng, eng
	goers.skills = []string{"Go"}
	interviewing.statuses = []string{"interview", "interview"}

	r.add(t, 70, goers)
	r.add(t, 5, interviewing)
	r.add(t, 25, person{consent: granted, roles: []string{"design"}, seniority: "mid", statuses: applied(2)})

	got := r.compute(t, 7)
	wantPaired(t, one(t, got.BySkill, "go"), 70)
	wantPaired(t, one(t, got.ByRoleSeniority, "design|mid"), 25)

	if row := one(
		t,
		got.ByRoleSeniority,
		"engineering|senior",
	); row.Applied != (usage.Cell{N: 150}) ||
		row.HiddenReason != "" {
		t.Errorf("engineering|senior = %+v, want 150 applied", row)
	}
}

// The tailored rows join the pairs, and stay both-or-neither: docker is listed by people 1-30, the untailored row is
// people 1-25 (every job untailored) and the tailored row is people 26-100, so docker - not_tailored is the 5 people
// 26-30. The smaller of the pair, the untailored row, hides, and so does the tailored row. Docker shows. Mutation:
// leaving the tailored rows out of the pairs shows both rows.
func TestCompute_TailoredRowsJoinThePairs(t *testing.T) {
	r := newRig(t)
	r.add(t, 25, person{consent: granted, skills: []string{"Docker"}, statuses: applied(2)})
	r.add(t, 5, person{consent: granted, skills: []string{"Docker"}, statuses: applied(2), tailorN: 2})
	r.add(t, 70, person{consent: granted, statuses: applied(2), tailorN: 2})

	got := r.compute(t, 7)
	wantPaired(t, got.NotTailored, 25)
	wantPaired(t, got.Tailored, 75)

	if d := one(t, got.BySkill, "docker"); d.Applied != (usage.Cell{N: 60}) || d.HiddenReason != "" {
		t.Errorf("docker = %+v, want its figures", d)
	}
}

// The role rows together leave applicants of their own: three disjoint rows of 30 people and 25 applicants in no row,
// one of whom has 40 applications. Each pair of rows leaves 94 applications of which 40 is under half, and each row
// alone leaves 124, but the 25 outside every row are dominated (40 of 64), so the last smallest row also hides.
// Mutation: removing the union rule shows all three.
func TestCompute_RoleUnionLeavesNoDominatedRemainder(t *testing.T) {
	r := newRig(t)
	row := func(family string) person {
		return person{consent: granted, roles: []string{family}, seniority: "senior", statuses: applied(1)}
	}

	r.add(t, 30, row("data"))
	r.add(t, 30, row("design"))
	r.add(t, 30, row("engineering"))

	outside := person{consent: granted, roles: []string{"astronaut"}, statuses: applied(1)}
	r.add(t, 24, outside)
	outside.statuses = applied(40)
	r.add(t, 1, outside)

	got := r.compute(t, 7)

	for _, key := range []string{"data|senior", "design|senior"} {
		if row := one(t, got.ByRoleSeniority, key); row.Applied != (usage.Cell{N: 30}) || row.HiddenReason != "" {
			t.Errorf("%s = %+v, want its figures", key, row)
		}
	}

	wantPaired(t, one(t, got.ByRoleSeniority, "engineering|senior"), 30)
}

// The pair rule repeats until stable. Role rows a (data, people 1-60), b (design, 50-85) and c (engineering, 76-100) of
// 100 applicants: a and c share no one and leave people 61-75, which are 15, so c hides. Then the union of a and b
// leaves 86-100, again 15 people, so b hides on the second pass. Mutation: stopping after one pass leaves b showing.
func TestCompute_PairRuleRepeats(t *testing.T) {
	r := newRig(t)
	add := func(n int, families ...string) {
		r.add(t, n, person{consent: granted, roles: families, seniority: "senior", statuses: applied(1)})
	}

	add(49, "data")
	add(11, "data", "design")
	add(15, "design")
	add(10, "design", "engineering")
	add(15, "engineering")

	got := r.compute(t, 7)
	if len(got.ByRoleSeniority) != 3 {
		t.Fatalf("rows = %s, want three", body(t, got))
	}

	if a := one(t, got.ByRoleSeniority, "data|senior"); a.Applied != (usage.Cell{N: 60}) || a.HiddenReason != "" {
		t.Errorf("data|senior = %+v, want its 60 applied", a)
	}

	wantPaired(t, one(t, got.ByRoleSeniority, "design|senior"), 36)
	wantPaired(t, one(t, got.ByRoleSeniority, "engineering|senior"), 25)
}

// With 3 applicants in no role row (fewer than k) the smallest row is left out of the list altogether (the last of a
// tie), and the other two show: each pair of the three leaves at least 20 outside.
func TestCompute_RoleRowsLeaveOutOneWhenAFewAreUncovered(t *testing.T) {
	r := newRig(t)

	for _, family := range []string{"data", "design", "engineering"} {
		r.add(t, 30, person{consent: granted, roles: []string{family}, seniority: "senior", statuses: applied(1)})
	}

	r.add(t, 3, person{consent: granted, roles: []string{"astronaut"}, statuses: applied(1)})

	got := r.compute(t, 7)
	if len(got.ByRoleSeniority) != 2 || got.ByRoleSeniority[0].Key != "data|senior" ||
		got.ByRoleSeniority[1].Key != "design|senior" || got.ByRoleSeniority[1].Applied.Lt != 0 {
		t.Errorf("role rows = %+v, want data|senior and design|senior with their figures", got.ByRoleSeniority)
	}
}

// Role rows (FR-009): a person counts in each of their role families at their one level, only the taxonomy's families
// and levels make rows (case-folded and trimmed), and free text forms none even at k.
func TestCompute_RoleRowsAreTheTaxonomyOnly(t *testing.T) {
	r := newRig(t)
	r.add(
		t,
		12,
		person{consent: granted, roles: []string{"Data "}, seniority: " Senior", statuses: []string{"applied"}},
	)
	r.add(t, 12, person{consent: granted, roles: []string{"data"}, seniority: "senior", statuses: []string{"applied"}})
	r.add(t, 25, person{consent: granted, roles: []string{"astronaut"}, seniority: "Principal Wizard",
		statuses: []string{"applied"}})

	got := r.compute(t, 7)

	if len(got.ByRoleSeniority) != 1 || got.ByRoleSeniority[0].Key != "data|senior" ||
		got.ByRoleSeniority[0].People.N != 24 {
		t.Errorf("role rows = %s, want one data|senior row of 24", body(t, got))
	}
}

// Applications (FR-005): one that was later rejected or closed still counts as applied in its window, and an interview
// later closed loses its interview. Mutation: counting only the statuses applied, interview and offer drops the 20
// rejected ones from applied.
func TestCompute_AnApplicationCountsWhateverBecameOfIt(t *testing.T) {
	r := newRig(t)
	r.add(t, 20, person{consent: granted, statuses: []string{"rejected"}})
	r.add(t, 2, person{consent: granted, statuses: []string{"closed"}})
	r.add(t, 2, person{consent: granted, statuses: []string{"saved"}})

	got := r.compute(t, 7)
	wantCell(t, "applied", got.Current.Applied, usage.Cell{N: 22})
	wantCell(t, "interview", got.Current.Interview, usage.Cell{N: 0})
}

// Windows (FR-003): an application with no applied time is in no window, one at the window's start is in it, and one at
// the end is not (the window is [from, to)).
func TestCompute_WindowEdges(t *testing.T) {
	r := newRig(t)
	r.add(t, 20, person{consent: granted, statuses: []string{"applied"}, ago: 7 * day})
	r.add(t, 8, person{consent: granted, statuses: []string{"applied"}, ago: -1}) // exactly the end of the window
	r.add(t, 10, person{consent: granted, statuses: []string{"applied"}, noDate: true})

	got := r.compute(t, 7)
	wantCell(t, "current applied", got.Current.Applied, usage.Cell{N: 20})
	wantHiddenJobs(t, "previous", got.Previous)
}

// Added jobs are never read (C-001): 19 people applied to shared jobs and 5 more have an added job at applied, so there
// are 19 applicants, not 24. Mutation: reading added_jobs shows the figures.
func TestCompute_NeverReadsAddedJobs(t *testing.T) {
	r := newRig(t)
	r.add(t, 19, person{consent: granted, statuses: []string{"applied"}, addedStatus: "applied"})
	r.add(t, 5, person{consent: granted, addedStatus: "offer"})

	wantHiddenJobs(t, "current", r.compute(t, 7).Current)
}

// Excluded accounts (privacy): an admin and a test account that consented and applied are not counted, whatever the
// case of their email, in the people, the users or the applicants. Mutation: not passing the list counts them.
func TestCompute_LeavesOutExcludedAccounts(t *testing.T) {
	r := newRig(t)
	r.add(t, 18, goPerson(granted))

	for _, e := range []string{adminEmail, "QA-Tester@Example.test"} {
		r.addOne(t, person{email: e, consent: granted, skills: []string{"Go"}, statuses: []string{"applied"}})
	}

	got := r.compute(t, 7)
	wantCell(t, "consenting", got.ConsentingUsers, usage.Cell{Lt: 20})
	wantHiddenJobs(t, "current", got.Current)

	if got.Users != 18 {
		t.Errorf("users = %d, want 18", got.Users)
	}

	if got, _ := r.svc.Compute(
		context.Background(),
		cvstats.Query{K: 20, MaxShare: 50, Days: 7, Now: now},
	); got.ConsentingUsers.N != 20 {
		t.Errorf("with no exclusion list: %+v, want the 20 accounts", got.ConsentingUsers)
	}
}

// Consent gating (privacy): a person counts only when the LATEST consent row is a grant. 20 consenting, 5 who never
// consented, 5 whose latest row is a withdrawal, 5 who withdrew and granted again, 5 who only ever refused: 25 people.
func TestCompute_CountsOnlyThoseWhoseLatestConsentIsAGrant(t *testing.T) {
	r := newRig(t)
	r.add(t, 20, goPerson(granted))
	r.add(t, 5, goPerson(never))
	r.add(t, 5, goPerson(withdrawn))
	r.add(t, 5, goPerson(regranted))
	r.add(t, 5, goPerson(onlyRefused))

	got := r.compute(t, 7)
	wantCell(t, "consenting users", got.ConsentingUsers, usage.Cell{N: 25})
	wantCell(t, "applied", got.Current.Applied, usage.Cell{N: 25})
	wantCell(t, "go people", got.BySkill[0].People, usage.Cell{N: 25})

	if got.Users != 40 {
		t.Errorf("users = %d, want every account, 40", got.Users)
	}
}

// Skills are grouped by lower(trim(name)), empty names are skipped, an application counts once per skill however often
// the profile lists it, and the list is sorted by people (most first), then key.
func TestCompute_SkillGroupingAndOrder(t *testing.T) {
	r := newRig(t)
	r.add(t, 20, person{consent: granted, skills: []string{"Go", " go ", "GO", ""}, statuses: []string{"applied"}})
	r.add(t, 5, person{consent: granted, skills: []string{"Rust"}, statuses: []string{"applied"}})
	r.add(t, 21, person{consent: granted, skills: []string{"Python"}, statuses: []string{"applied"}})
	r.add(t, 25, person{consent: granted, skills: []string{"Java"}, statuses: []string{"applied"}})

	got := r.compute(t, 7)

	keys := make([]string, 0, len(got.BySkill))
	for _, g := range got.BySkill {
		keys = append(keys, g.Key)
	}

	if strings.Join(keys, ",") != "java,python,go" {
		t.Errorf("by_skill = %v, want java, python then go (rust is under k)", keys)
	}

	if g, _ := find(got.BySkill, "go"); g.People != (usage.Cell{N: 20}) || g.Applied != (usage.Cell{N: 20}) {
		t.Errorf("go = %+v, want one count per person and per application", g)
	}
}

// Withdrawal (privacy): a person is counted, calls Withdraw, and the next computation no longer counts them. It needs
// no text version, and nothing but the consent row is written.
func TestWithdraw_LeavesThePersonOutOfTheNextComputation(t *testing.T) {
	r := newRig(t)
	ids := r.add(t, 20, goPerson(granted))

	wantCell(t, "before", r.compute(t, 7).ConsentingUsers, usage.Cell{N: 20})

	r.ver = "" // withdrawing works even when the consent is unavailable
	if err := r.svc.Withdraw(context.Background(), ids[0]); err != nil {
		t.Fatal(err)
	}

	got := r.compute(t, 7)
	wantCell(t, "after", got.ConsentingUsers, usage.Cell{Lt: 20})
	wantHiddenJobs(t, "after", got.Current)

	var granted bool
	latest := `SELECT granted FROM consents WHERE user_id = $1 AND purpose = 'cv_statistics'
		ORDER BY created_at DESC LIMIT 1`
	if err := r.pool.QueryRow(context.Background(), latest, ids[0]).Scan(&granted); err != nil || granted {
		t.Errorf("latest consent granted = %v (%v), want a withdrawal", granted, err)
	}

	var profiles, jobs int

	_ = r.pool.QueryRow(context.Background(), "SELECT count(*) FROM profiles WHERE user_id = $1", ids[0]).
		Scan(&profiles)
	_ = r.pool.QueryRow(context.Background(), "SELECT count(*) FROM user_jobs WHERE user_id = $1", ids[0]).Scan(&jobs)

	if profiles != 1 || jobs != 1 {
		t.Errorf("a withdrawal deleted data: %d profiles, %d jobs", profiles, jobs)
	}
}

// Report checks the range, then writes the audit row of the view before any figure is read. A bad range reads nothing
// and writes nothing; a failed audit refuses the view. Mutation: moving the audit after the reads fails here.
func TestReport_ChecksTheRangeAndAuditsBeforeReading(t *testing.T) {
	r := newRig(t)
	admin := r.addOne(t, person{email: adminEmail})

	for _, days := range []int{0, 1, 14, 91} {
		if _, err := r.svc.Report(context.Background(), admin, days); !errors.Is(err, usage.ErrInvalidRange) {
			t.Errorf("days %d: err = %v, want ErrInvalidRange", days, err)
		}
	}

	if r.rec.audits != 0 || r.rec.reads != 0 {
		t.Errorf("a bad range audited %d and read %d times", r.rec.audits, r.rec.reads)
	}

	r.rec.auditErr = errAudit

	if _, err := r.svc.Report(context.Background(), admin, 30); err == nil {
		t.Fatal("a failed audit still gave a report")
	}

	if r.rec.reads != 0 {
		t.Errorf("%d figure reads after a failed audit, want 0", r.rec.reads)
	}

	r.rec.auditErr = nil

	got, err := r.svc.Report(context.Background(), admin, 30)
	if err != nil {
		t.Fatal(err)
	}

	if r.rec.audits != 2 || r.rec.reads != 5 || got.MinGroup != 20 || got.Days != 30 || !got.GeneratedAt.Equal(now) {
		t.Errorf("audits %d, reads %d, %+v", r.rec.audits, r.rec.reads, got)
	}

	var n int
	if err = r.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM admin_audit WHERE action = 'usage.view' AND target_type = 'usage'
		 AND reason = 'admin usage dashboard' AND details_json->>'tab' = 'cv_statistics'
		 AND (details_json->>'days')::int = 30`,
	).Scan(&n); err != nil || n != 1 {
		t.Errorf("%d audit rows (%v), want 1", n, err)
	}
}

// applied_at (FR-002): stamped the first time a job is applied, interview or offer and never moved after that, so a
// later rejection keeps its date; a job only saved has none, and is stamped when it is first applied. Mutation:
// dropping the COALESCE moves the date on every change.
func TestUpsertUserJobStatus_StampsAppliedAtOnce(t *testing.T) {
	r := newRig(t)
	user := r.addOne(t, person{})
	q := store.New(r.pool)
	set := func(job uuid.UUID, status string) {
		t.Helper()

		err := q.UpsertUserJobStatus(context.Background(), store.UpsertUserJobStatusParams{
			UserID: pgUUID(user), JobID: pgUUID(job), Status: pgText(status),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	appliedAt := func(job uuid.UUID) *time.Time {
		t.Helper()

		var at *time.Time
		if err := r.pool.QueryRow(context.Background(),
			"SELECT applied_at FROM user_jobs WHERE user_id = $1 AND job_id = $2", user, job).Scan(&at); err != nil {
			t.Fatal(err)
		}

		return at
	}

	first, saved, direct := r.job, r.newJob(t), r.newJob(t)

	set(first, "applied")
	stamped := appliedAt(first)

	if stamped == nil {
		t.Fatal("applied left applied_at empty")
	}

	time.Sleep(10 * time.Millisecond)

	for _, status := range []string{"interview", "offer", "rejected", "applied"} {
		set(first, status)

		if got := appliedAt(first); got == nil || !got.Equal(*stamped) {
			t.Errorf("after %s applied_at = %v, want the first stamp %v", status, got, stamped)
		}
	}

	set(saved, "saved")

	if appliedAt(saved) != nil {
		t.Error("saved alone stamped applied_at")
	}

	set(saved, "applied")

	if appliedAt(saved) == nil {
		t.Error("applying a saved job left applied_at empty")
	}

	set(direct, "interview")

	if appliedAt(direct) == nil {
		t.Error("a first status of interview left applied_at empty")
	}
}

// NFR-003: 1,000 consenting people with applications and profiles are computed in under two seconds. Reported, and
// only failing past 10 s, which no machine should take.
func TestCompute_ThousandUsers(t *testing.T) {
	r := newRig(t)

	r.exec(t, `INSERT INTO users (id, email)
		SELECT gen_random_uuid(), 'bulk-' || g || '@example.test' FROM generate_series(1, 1000) g`)
	r.exec(t, `INSERT INTO consents (id, user_id, purpose, granted, text_version, created_at)
		SELECT gen_random_uuid(), id, 'cv_statistics', true, 'v', now() - interval '40 days' FROM users`)
	r.exec(t, `INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version)
		SELECT id, jsonb_build_object('skills', jsonb_build_array(
		                                  jsonb_build_object('name', 'Skill' || (abs(hashtext(id::text)) % 50)),
		                                  jsonb_build_object('name', 'Go')),
		                              'role_families', jsonb_build_array('data'),
		                              'seniority', (ARRAY['junior','senior'])[1 + abs(hashtext(id::text)) % 2]),
		       '{}', 'x' FROM users`)

	for i := range 5 {
		job := r.job
		if i > 0 {
			job = r.newJob(t)
		}

		r.exec(t, `INSERT INTO user_jobs (user_id, job_id, status, applied_at)
			SELECT id, $1, (ARRAY['applied','interview','offer'])[1 + abs(hashtext(id::text || $2::text)) % 3],
			       $3::timestamptz - interval '1 day' * (1 + abs(hashtext(id::text || $2::text)) % 50) FROM users`,
			job, fmt.Sprint(i), now)
	}

	r.exec(
		t,
		`INSERT INTO tailorings (id, user_id, job_id, content_hash) SELECT gen_random_uuid(), id, $1, 'h' FROM users
		WHERE abs(hashtext(id::text)) % 2 = 0`,
		r.job,
	)
	r.exec(t, "ANALYZE")

	start := time.Now()
	got := r.compute(t, 90)
	took := time.Since(start)

	t.Logf("NFR-003: Compute over 1,000 consenting users took %v", took)

	wantCell(t, "consenting users", got.ConsentingUsers, usage.Cell{N: 1000})
	wantCell(t, "applied", got.Current.Applied, usage.Cell{N: 5000})

	if g, ok := find(got.BySkill, "go"); !ok || g.People != (usage.Cell{N: 1000}) {
		t.Errorf("go = %+v (%v)", g, ok)
	}

	if took > 10*time.Second {
		t.Errorf("Compute took %v", took)
	}
}

// NFR-003 with pairs: 1,000 people with 6 of 200 skills each (about 30 people per skill row, so thousands of pairs of
// rows to check) are computed in under two seconds. Reported, and only failing past 10 s.
func TestCompute_ManySkillRows(t *testing.T) {
	r := newRig(t)

	r.exec(t, `INSERT INTO users (id, email)
		SELECT gen_random_uuid(), 'bulk-' || g || '@example.test' FROM generate_series(1, 1000) g`)
	r.exec(t, `INSERT INTO consents (id, user_id, purpose, granted, text_version, created_at)
		SELECT gen_random_uuid(), id, 'cv_statistics', true, 'v', now() - interval '40 days' FROM users`)
	r.exec(t, `INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version)
		SELECT id, jsonb_build_object('skills', (
		    SELECT jsonb_agg(jsonb_build_object('name', 'Skill' || ((abs(hashtext(id::text)) + j * 37) % 200)))
		    FROM generate_series(1, 6) j)), '{}', 'x' FROM users`)

	for i := range 2 {
		job := r.newJob(t)
		r.exec(t, `INSERT INTO user_jobs (user_id, job_id, status, applied_at)
			SELECT id, $1, 'applied', $2::timestamptz - interval '1 day' * $3 FROM users`, job, now, i+1)
	}

	r.exec(t, "ANALYZE")

	start := time.Now()
	got := r.compute(t, 30)
	took := time.Since(start)

	t.Logf("NFR-003 with pairs: %d skill rows over 1,000 people took %v", len(got.BySkill), took)

	if len(got.BySkill) < 150 {
		t.Errorf("%d skill rows, want about 200", len(got.BySkill))
	}

	if took > 10*time.Second {
		t.Errorf("Compute took %v", took)
	}
}
