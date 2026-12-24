package cvstats

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/JorgeBoscan/techlatam/internal/kcut"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// rules are the privacy rules of one computation (spec FR-004..FR-010). The cuts themselves are kcut's; this is where
// they are applied to the response, in one place.
type rules struct {
	k        int // fewest people a figure may cover
	maxShare int // most one person may make up of a group's applications, in percent
}

// group is a row and the people in it.
type group struct {
	row *Row
	t   *tally
}

func (r rules) hidden() usage.Cell { return kcut.Hidden(r.k) }

func (r rules) dominated(t *tally) bool { return kcut.Dominated(t.top, t.applied, r.maxShare) }

// enough says whether the window has at least k applicants: under it no job figure, row or change is shown.
func (r rules) enough(w window) bool { return w.applicants().people() >= r.k }

// previousPeople is the consenting people at the window's start. It is also hidden when it differs from the people
// now (n) by 1 to k-1: the difference is a count of people under k (the net change of consents), and the current figure
// minus the visible previous one would give it back.
func (r rules) previousPeople(n, then int) usage.Cell {
	if d := n - then; d != 0 && max(d, -d) < r.k {
		return r.hidden()
	}

	return kcut.Of(then, r.k)
}

// jobs is a window's job figures, shown only when it has at least k applicants and no one person makes up more than the
// share of its applications; otherwise all three counts are {lt: k} and the rates are absent.
func (r rules) jobs(w window) Jobs {
	all := w.applicants()
	if !r.enough(w) || r.dominated(all) {
		return Jobs{Applied: r.hidden(), Interview: r.hidden(), Offer: r.hidden()}
	}

	interview, offer := rate(all.interviewed, all.applied), rate(all.offered, all.applied)

	return Jobs{
		Applied: usage.Cell{
			N: all.applied,
		},
		Interview:     usage.Cell{N: all.interviewed},
		Offer:         usage.Cell{N: all.offered},
		InterviewRate: &interview,
		OfferRate:     &offer,
	}
}

// rate is n over of, rounded to three decimals.
func rate(n, of int) float64 { return math.Round(float64(n)/float64(of)*1000) / 1000 }

// row is one skill or role row: its people cut at k, and its job figures unless its people are cut or one person makes
// up too much of its applications (it then keeps its people and says why). Skills show the interview rate alone.
func (r rules) row(key string, t *tally, withOffer bool) Row {
	row := Row{Key: key, People: kcut.Of(t.people(), r.k), Applied: r.hidden()}
	if row.People.Lt > 0 {
		return row
	}

	if r.dominated(t) {
		row.HiddenReason = ReasonDominated

		return row
	}

	return fill(row, t, withOffer)
}

// fill shows a row's job figures.
func fill(row Row, t *tally, withOffer bool) Row {
	interview := rate(t.interviewed, t.applied)
	row.Applied, row.InterviewRate = usage.Cell{N: t.applied}, &interview

	if withOffer {
		offer := rate(t.offered, t.applied)
		row.OfferRate = &offer
	}

	return row
}

// With fewer than k applicants in the window no row has k people, so the applicant gate needs no check of its own on
// the rows: they come back hidden or left out.

// tailored is the two tailored rows. Together they cover every application, so job figures show in both or in neither:
// neither when either row has under k people or fails the dominance rule (one row's figures would give the other's back
// by subtraction). A row that shows its people but not its figures says why.
func (r rules) tailored(w window) (Row, Row) {
	a, b := w.group(dimTailored, keyTailored), w.group(dimTailored, keyNotTailored)
	ra := Row{Key: keyTailored, People: kcut.Of(a.people(), r.k), Applied: r.hidden()}
	rb := Row{Key: keyNotTailored, People: kcut.Of(b.people(), r.k), Applied: r.hidden()}

	if ra.People.Lt == 0 && rb.People.Lt == 0 && !r.dominated(a) && !r.dominated(b) {
		return fill(ra, a, true), fill(rb, b, true)
	}

	return r.explain(ra, a), r.explain(rb, b)
}

// explain says why a tailored row with shown people has no job figures.
func (r rules) explain(row Row, t *tally) Row {
	switch {
	case row.People.Lt > 0:
	case r.dominated(t):
		row.HiddenReason = ReasonDominated
	default:
		row.HiddenReason = ReasonPaired
	}

	return row
}

// sortedKeys are the keys of a dimension with at least k people, in key order.
func (r rules) sortedKeys(w window, dimension string) []string {
	keys := make([]string, 0, len(w[dimension]))

	for key, t := range w[dimension] {
		if t.people() >= r.k {
			keys = append(keys, key)
		}
	}

	slices.Sort(keys)

	return keys
}

// roleKeys are the role × seniority rows of at least k people, in key order. The applicants that no listed row covers
// are people too: while 1 to k-1 of them are left, the smallest row is left out as well (kcut.LeftOver).
func (r rules) roleKeys(w window) []string {
	keys := r.sortedKeys(w, dimRole)
	people := make([]int, len(keys))

	for i, key := range keys {
		people[i] = w[dimRole][key].people()
	}

	applicants := w.applicants()
	kept := kcut.LeftOver(people, func(kept []int) int {
		return applicants.people() - len(coveredBy(w, keys, kept))
	}, r.k)

	out := make([]string, len(kept))
	for n, i := range kept {
		out[n] = keys[i]
	}

	return out
}

// coveredBy is the people in any of the rows (keys at the given indexes).
func coveredBy(w window, keys []string, rows []int) map[int32]bool {
	covered := map[int32]bool{}

	for _, i := range rows {
		for person := range w[dimRole][keys[i]].byPerson {
			covered[person] = true
		}
	}

	return covered
}

// tables are the tailored rows, the skill rows (most people first) and the role × seniority rows, with every rule
// applied. Each row first follows its own rules (k, dominance, the tailored pair); then kcut.Paired checks every pair
// of rows that still show their figures, in any table (see universe), and the rows it hides keep their people and say
// paired. The tailored rows stay both-or-neither.
func (r rules) tables(w window) (Row, Row, []Row, []Row) {
	tailored, notTailored := r.tailored(w)
	skillKeys, roleKeys := r.sortedKeys(w, dimSkill), r.roleKeys(w)
	groups := make([]group, 0, 2+len(skillKeys)+len(roleKeys))
	groups = append(groups, group{&tailored, w.group(dimTailored, keyTailored)},
		group{&notTailored, w.group(dimTailored, keyNotTailored)})
	skills, roles := make([]Row, len(skillKeys)), make([]Row, len(roleKeys))

	for i, key := range skillKeys {
		skills[i] = r.row(key, w[dimSkill][key], false)
		groups = append(groups, group{&skills[i], w[dimSkill][key]})
	}

	for i, key := range roleKeys {
		roles[i] = r.row(key, w[dimRole][key], true)
		groups = append(groups, group{&roles[i], w[dimRole][key]})
	}

	bothShown := tailored.Applied.Lt == 0 && notTailored.Applied.Lt == 0

	r.pair(w, groups, len(skills), len(roles))

	if bothShown && (tailored.Applied.Lt > 0 || notTailored.Applied.Lt > 0) {
		tailored, notTailored = hideAs(tailored, ReasonPaired, r), hideAs(notTailored, ReasonPaired, r)
	}

	slices.SortFunc(skills, func(a, b Row) int {
		return cmp.Or(cmp.Compare(b.People.N, a.People.N), strings.Compare(a.Key, b.Key))
	})

	return tailored, notTailored, skills, roles
}

// hideAs is the row without its job figures, keeping its people when they are shown.
func hideAs(row Row, reason string, r rules) Row {
	row = Row{Key: row.Key, People: row.People, Applied: r.hidden(), HiddenReason: reason}
	if row.People.Lt > 0 {
		row.HiddenReason = ""
	}

	return row
}

// pair hides the job figures of the rows that kcut.Paired takes out. groups hold the two tailored rows, then skills
// skill rows and roles role rows.
func (r rules) pair(w window, groups []group, skills, roles int) {
	u := newUniverse(w.applicants(), groups)
	showing := []int{}

	for i, g := range groups {
		if g.row.People.Lt == 0 && g.row.Applied.Lt == 0 {
			showing = append(showing, i)
		}
	}

	roleRows := make([]int, roles)
	for i := range roleRows {
		roleRows[i] = 2 + skills + i
	}

	people := make([]int, len(groups))
	for i, g := range groups {
		people[i] = g.t.people()
	}

	kept := kcut.Paired(kcut.Rows{
		People: people, Left: u.left, Rest: u.rest, Unions: [][]int{roleRows},
	}, showing, r.k, r.maxShare)

	for _, i := range showing {
		if !slices.Contains(kept, i) {
			*groups[i].row = hideAs(*groups[i].row, ReasonPaired, r)
		}
	}
}
