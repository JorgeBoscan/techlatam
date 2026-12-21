// Package kcut is the one small-group cut every admin figure that counts people goes through: a count under the
// threshold k is never shown, and a total or union that would let a hidden count be recovered by subtraction is hidden
// with it (complementary suppression).
package kcut

import "encoding/json"

// DefaultMinGroup is the threshold when the settings give none.
const DefaultMinGroup = 5

// Cell is a count of people, or "fewer than Lt" when it is under the small-group threshold. It encodes as an integer
// or as {"lt": k}.
type Cell struct{ N, Lt int }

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
