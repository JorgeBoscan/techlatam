package kcut

import "testing"

// Total is the one complementary-suppression rule: a total over weekly cells is hidden when what is left after the
// visible cells could be (or equal) a group under k.
func TestTotal(t *testing.T) {
	const k = 5

	for _, tc := range []struct {
		name    string
		total   int
		covered []int
		want    Cell
	}{
		{"all visible, nothing left", 20, []int{8, 12}, Cell{N: 20}},
		{"one hidden, leftover under k", 12, []int{8, 4}, Cell{Lt: k}},
		{"one hidden zero, nothing left", 8, []int{8, 0}, Cell{N: 8}},
		{"no hidden cell, a partial week of 2 left", 22, []int{8, 12}, Cell{Lt: k}},
		{"no hidden cell, a partial week of k left", 25, []int{8, 12}, Cell{N: 25}},
		{"one hidden, leftover over what it could hold", 20, []int{8, 4}, Cell{N: 20}},
		{"two hidden, leftover is both at their most", 16, []int{8, 4, 4}, Cell{Lt: k}},
		{"two hidden, leftover under k", 11, []int{8, 2, 1}, Cell{Lt: k}},
		{"two hidden, leftover over what they could hold", 17, []int{8, 4, 4}, Cell{N: 17}},
		{"the total itself under k", 3, []int{3}, Cell{Lt: k}},
		{"nothing covered", 9, nil, Cell{N: 9}},
	} {
		if got := Total(tc.total, Parts(tc.covered, k), k); got != tc.want {
			t.Errorf("%s: Total(%d, %v) = %+v, want %+v", tc.name, tc.total, tc.covered, got, tc.want)
		}
	}

	// With k = 1 nothing is ever hidden, and an empty leftover is never a reason to hide.
	if got := Total(7, Parts([]int{3, 4}, 1), 1); got != (Cell{N: 7}) {
		t.Errorf("k=1: %+v, want 7", got)
	}
}

// UnionPinned hides the any-channel count when it, with a hidden channel and the other channel's most, pins the hidden
// channel to k-1.
func TestUnionPinned(t *testing.T) {
	const k = 5

	for _, tc := range []struct {
		name          string
		a, web, mcp   int
		wantPinnedOut bool
	}{
		{"both channels visible", 12, 7, 6, false},
		{"web hidden, mcp visible, a minus mcp reaches k-1", 12, 4, 8, true},
		{"web hidden, mcp visible, a minus mcp short of k-1", 10, 4, 8, false},
		{"both hidden, a at most 2(k-1)", 8, 4, 4, true},
		{"both hidden, a below 2(k-1)", 7, 4, 3, false},
		{"any-channel itself under k", 3, 2, 1, false},
	} {
		if got := UnionPinned(tc.a, tc.web, tc.mcp, k); got != tc.wantPinnedOut {
			t.Errorf("%s: UnionPinned(%d, %d, %d) = %v, want %v", tc.name, tc.a, tc.web, tc.mcp, got, tc.wantPinnedOut)
		}
	}
}

func TestUnionPinnedNeverHidesWhenKIsOne(t *testing.T) {
	if UnionPinned(3, 0, 0, 1) {
		t.Error("k=1: nothing is hidden, so nothing is pinned")
	}
}

// Totals hides a total when any family of cells inside it would give a group of 1 to k-1 people back.
func TestTotals(t *testing.T) {
	const k = 5

	for _, tc := range []struct {
		name     string
		total    int
		families [][]int
		want     Cell
	}{
		{"no family", 9, nil, Cell{N: 9}},
		{"weeks leave nothing, the recent days leave 3", 8, [][]int{{8}, {5, 3}}, Cell{Lt: k}},
		{"the weeks alone hide it", 12, [][]int{{8, 4}, {6, 6}}, Cell{Lt: k}},
		{"both families leave enough", 18, [][]int{{6, 6, 6}, {6, 6}}, Cell{N: 18}},
		{"the total itself under k", 3, [][]int{{3}}, Cell{Lt: k}},
	} {
		families := make([][]Part, 0, len(tc.families))
		for _, f := range tc.families {
			families = append(families, Parts(f, k))
		}

		if got := Totals(tc.total, k, families...); got != tc.want {
			t.Errorf("%s: Totals(%d, %v) = %+v, want %+v", tc.name, tc.total, tc.families, got, tc.want)
		}
	}
}

// A cell hidden while its count is at least k (by UnionPinned, or by the recent days inside a week) hides every total
// over it, however much is left over: the total minus the visible cells would give the cell back.
func TestTotalHidesWhenACoveredCellIsHiddenAboveK(t *testing.T) {
	const k = 5

	derived := Part{N: 8, Shown: Hidden(k)}
	visible := Parts([]int{5, 5, 5}, k)

	if got := Total(23, append(visible, derived), k); got != Hidden(k) {
		t.Errorf("a hidden cell of 8 under a total of 23 with 15 visible: %+v, want hidden", got)
	}

	// The same cell shown as its count: 23 - 15 = 8 is more than a hidden cell could hold, so the total is shown.
	if got := Total(23, append(visible, Part{N: 8, Shown: Cell{N: 8}}), k); got != (Cell{N: 23}) {
		t.Errorf("control: %+v, want 23", got)
	}
}
