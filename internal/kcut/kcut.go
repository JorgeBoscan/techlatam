// Package kcut is the one small-group cut every admin figure that counts people goes through: a count under the
// threshold k is never shown, and a total or union that would let a hidden count be recovered by subtraction is hidden
// with it (complementary suppression).
package kcut

import (
	"encoding/json"
	"slices"
)

// DefaultMinGroup is the threshold when the settings give none.
const DefaultMinGroup = 5

// Cell is a count of people, or "fewer than Lt" when it is under the small-group threshold. It encodes as an integer
// or as {"lt": k}.
type Cell struct{ N, Lt int }

// Derived is a group of applications that no shown row covers: the people in it, the most applications one of them has,
// and all of its applications. Its figures are what the total gives back once the shown rows are subtracted.
type Derived struct{ People, Top, Total int }

// Rows are the groups that show job figures, for Paired, in one order (the last of a tie is the one that goes): the
// tailored rows, every skill row and every role row. People is each row's people.
//
// Left is what two rows leave of the applications, as exact differences the funnel total (shown beside them) lets a
// reader compute: with b < 0, the applicants outside row a; otherwise, when one row is inside the other, the people in
// one only, and when they share no one, the people in neither. Rows that only partly overlap leave no exact difference,
// so Left gives none for them. Rest says what the applicants in none of the given rows have. Unions lists sets of rows
// that together nearly cover the applicants (the role rows), whose Rest must be safe too.
type Rows struct {
	People []int
	Left   func(a, b int) []Derived
	Rest   func(rows []int) Derived
	Unions [][]int
}

// Part is a cell that a total covers: its true count and the cell shown for it. Visibility is always read from the
// shown cell, never from the count: a cell can be hidden by a rule of its own (UnionPinned, the recent days inside a
// week) while its count is at least k.
type Part struct {
	N     int
	Shown Cell
}

// MarshalJSON writes the count, or {"lt": k} for a small group.
func (c Cell) MarshalJSON() ([]byte, error) {
	if c.Lt > 0 {
		return json.Marshal(struct {
			Lt int `json:"lt"`
		}{c.Lt})
	}

	return json.Marshal(c.N)
}

// Hidden is the cell of a count that is not shown.
func Hidden(k int) Cell { return Cell{Lt: k} }

// Of hides n when it is under the minimum group size.
func Of(n, minGroup int) Cell {
	if n < minGroup {
		return Hidden(minGroup)
	}

	return Cell{N: n}
}

// Parts are raw counts, each shown through Of.
func Parts(counts []int, minGroup int) []Part {
	out := make([]Part, len(counts))
	for i, n := range counts {
		out[i] = Part{N: n, Shown: Of(n, minGroup)}
	}

	return out
}

// Total is a total of people shown beside cells that cover some of the same people. A hidden cell must not be
// recoverable by subtracting the visible cells from the total, so the total is itself "fewer than k" (complementary
// suppression) whenever what is left over could hide a group under k: the leftover is not zero and is at most what the
// hidden cells (each under k, at least one slot for the people no cell covers, such as a partial first week) could
// hold. A leftover above that reveals no cell, and zero means every hidden cell is empty. A total is shown when its
// hidden cells are exactly 0, so a 0 can be inferred, which reveals no group.
// A cell hidden while its count is at least k hides the total too: the total minus the visible cells would give it
// back. This is the one place the rule lives; every total over cells uses it.
func Total(total int, parts []Part, minGroup int) Cell {
	c := Of(total, minGroup)
	if c.Lt > 0 {
		return c
	}

	visible, hiddenCells := 0, 0

	for _, p := range parts {
		switch {
		case p.Shown.Lt == 0:
			visible += p.Shown.N
		case p.N >= minGroup:
			return Hidden(minGroup)
		default:
			hiddenCells++
		}
	}

	if left := total - visible; left > 0 && left <= max(hiddenCells, 1)*(minGroup-1) {
		return Hidden(minGroup)
	}

	return c
}

// Totals is a total that sits beside several families of cells, each covering part of the same people (the weekly
// cells, and the days of the same weeks shown on another tab). It is hidden when any family would let a group of 1 to
// k-1 people be computed from it (Total).
func Totals(total, minGroup int, families ...[]Part) Cell {
	for _, parts := range families {
		if c := Total(total, parts, minGroup); c.Lt > 0 {
			return c
		}
	}

	return Of(total, minGroup)
}

// UnionPinned says whether the cell of the people active on either channel (any) must be hidden. They are at most the
// web's plus the MCP's, so a visible any-channel count a, a hidden channel x and the other channel at most u (its own
// count if visible, k-1 if hidden) give x >= a-u; when that reaches k-1, x is pinned to k-1. Hiding the any-channel
// cell then leaves nothing to subtract. With k = 1 nothing is ever hidden, so nothing is pinned.
func UnionPinned(anyChannel, web, mcp, minGroup int) bool {
	upper := func(n int) int {
		if n < minGroup {
			return minGroup - 1
		}

		return n
	}

	pins := func(x, other int) bool { return x < minGroup && anyChannel-upper(other) >= minGroup-1 }

	return minGroup > 1 && anyChannel >= minGroup && (pins(web, mcp) || pins(mcp, web))
}

// Dominated says whether one person makes up too much of a group: top is the most applications any one person has in
// it, total is all of them, and maxSharePct is the share allowed, in percent. A group where one person has more than
// that share has its job figures hidden, because they would describe that one person (v1-60). An empty group is not
// dominated. Exactly the share is allowed.
func Dominated(top, total, maxSharePct int) bool {
	return total > 0 && top*100 > total*maxSharePct
}

// LeftOver is the complementary suppression over rows that each cover some of the same people (role × seniority rows
// over the applicants): while the people that no kept row covers number 1 to k-1, the kept row with the fewest people
// is dropped (the last of a tie, so rows must come in key order) and the count is taken again. It returns the indexes
// of the rows that stay, in order. people holds each row's people; uncovered is told the indexes that are kept and
// says how many people none of them covers. Nothing but counts goes in or out.
func LeftOver(people []int, uncovered func(kept []int) int, k int) []int {
	kept := make([]int, len(people))
	for i := range kept {
		kept[i] = i
	}

	for len(kept) > 0 {
		if left := uncovered(kept); left == 0 || left >= k {
			break
		}

		kept = dropSmallest(kept, people)
	}

	return kept
}

// smallestOf is the row of rows with the fewest people, the last of a tie (rows come in key order).
func smallestOf(rows, people []int) int {
	smallest := rows[0]

	for _, row := range rows {
		if people[row] <= people[smallest] {
			smallest = row
		}
	}

	return smallest
}

// dropSmallest removes from kept the row with the fewest people (the last of a tie, so rows must come in key order).
func dropSmallest(kept, people []int) []int {
	smallest := smallestOf(kept, people)

	return slices.DeleteFunc(kept, func(row int) bool { return row == smallest })
}

// Paired is the complementary suppression over job figures. Any shown figure that can be subtracted from another shown
// figure gives back the difference: a row from the total gives the applicants outside it, two rows that share no one
// give the applicants in neither, a row inside another gives the people in the bigger one only, and the union of the
// role rows gives the applicants outside them all. Each such group must be empty, or have at least k people and not be
// Dominated. Otherwise a row stops showing its job figures (never the total), and the check repeats until nothing
// changes:
//   - for a single row, it is that row;
//   - for a pair, it is the row with fewer people (the last of a tie);
//   - for a union, it is the row with the fewest people.
//
// shown holds the indexes of the rows that show their figures to begin with. It returns the indexes that still show.
// Three or more shown groups combined are not checked (an accepted residual).
func Paired(rows Rows, shown []int, k, maxSharePct int) []int {
	shown = slices.Clone(shown)
	safe := func(groups []Derived) bool {
		return !slices.ContainsFunc(groups, func(d Derived) bool {
			return d.People != 0 && (d.People < k || Dominated(d.Top, d.Total, maxSharePct))
		})
	}

	for changed := true; changed; {
		before := len(shown)

		shown = dropUnsafeUnions(rows, shown, safe)
		shown = slices.DeleteFunc(shown, func(i int) bool { return !safe(rows.Left(i, -1)) })
		shown = dropUnsafePairs(rows, shown, safe)
		changed = len(shown) != before
	}

	return shown
}

// dropUnsafeUnions drops, from each set of rows, the row with the fewest people while the applicants outside the shown
// rows of the set are not safe.
func dropUnsafeUnions(rows Rows, shown []int, safe func([]Derived) bool) []int {
	for _, union := range rows.Unions {
		for {
			in := slices.DeleteFunc(slices.Clone(shown), func(i int) bool { return !slices.Contains(union, i) })
			if len(in) == 0 || safe([]Derived{rows.Rest(in)}) {
				break
			}

			victim := smallestOf(in, rows.People)
			shown = slices.DeleteFunc(shown, func(i int) bool { return i == victim })
		}
	}

	return shown
}

// dropUnsafePairs goes through every pair of shown rows, in any table, and drops the row with fewer people (the later
// of a tie) when the pair leaves a group that is not safe. A row dropped here is out of the later pairs.
func dropUnsafePairs(rows Rows, shown []int, safe func([]Derived) bool) []int {
	gone := map[int]bool{}

	for a, i := range shown {
		for _, j := range shown[a+1:] {
			if gone[i] || gone[j] || safe(rows.Left(i, j)) {
				continue
			}

			if rows.People[j] <= rows.People[i] {
				gone[j] = true
			} else {
				gone[i] = true
			}
		}
	}

	return slices.DeleteFunc(shown, func(i int) bool { return gone[i] })
}
