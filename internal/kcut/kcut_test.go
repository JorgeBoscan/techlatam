package kcut

import (
	"cmp"
	"testing"
)

// world is applicants 0..n-1 (each with one application, unless apps says more) and rows that are sets of them, as
// kcut.Paired's questions: what a row, a pair of rows, or a set of rows leaves.
type world struct {
	n    int
	apps map[int]int
	sets []map[int]bool
}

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

// One person above the share hides a group's job figures; exactly the share does not (v1-60). Dominated is the one
// place the rule lives.
func TestDominated(t *testing.T) {
	for _, tc := range []struct {
		name              string
		top, total, share int
		want              bool
	}{
		{"11 of 20 at 50", 11, 20, 50, true},
		{"10 of 20 at 50 is exactly the share", 10, 20, 50, false},
		{"60 percent single person", 6, 10, 50, true},
		{"a looser share lets it through", 6, 10, 60, false},
		{"empty group", 0, 0, 50, false},
		{"spread out", 2, 40, 50, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Dominated(tc.top, tc.total, tc.share); got != tc.want {
				t.Errorf("Dominated(%d, %d, %d) = %v, want %v", tc.top, tc.total, tc.share, got, tc.want)
			}
		})
	}
}

// LeftOver drops the smallest visible row while 1 to k-1 people are left uncovered, and repeats. Each row here is a set
// of person ids, so the uncovered count is the people in no kept row out of the all applicants.
func TestLeftOver(t *testing.T) {
	const k = 5

	rows := [][]int{{1, 2, 3, 4, 5, 6, 7, 8}, {5, 6, 7, 8, 9, 10}, {9, 10, 11, 12, 13, 14}} // people 1..14
	counts := []int{len(rows[0]), len(rows[1]), len(rows[2])}

	uncoveredOf := func(applicants int) func([]int) int {
		return func(kept []int) int {
			covered := map[int]bool{}

			for _, r := range kept {
				for _, p := range rows[r] {
					covered[p] = true
				}
			}

			return applicants - len(covered)
		}
	}

	for _, tc := range []struct {
		name       string
		applicants int
		people     []int
		want       []int
	}{
		{"nobody left over", 14, counts, []int{0, 1, 2}},
		{"left over of k or more is kept as it is", 20, counts, []int{0, 1, 2}},
		{"3 left over: the smallest row goes, then 6 are left", 17, counts, []int{0, 1}},
		{"a tie drops the last of the equal rows", 17, []int{6, 6, 6}, []int{0, 1}},
		{"never drops once 0 are left over", 14, []int{9, 1, 9}, []int{0, 1, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := LeftOver(tc.people, uncoveredOf(tc.applicants), k); !equalInts(got, tc.want) {
				t.Errorf("LeftOver = %v, want %v", got, tc.want)
			}
		})
	}
}

// The check repeats: dropping the smallest row can leave 1 to k-1 people uncovered again, and then the next goes.
func TestLeftOverRepeats(t *testing.T) {
	const k = 5

	rows := [][]int{{1, 2, 3, 4, 5, 6, 7, 8}, {9, 10, 11, 12}, {13, 14}} // 15 applicants: one person in no row

	uncovered := func(kept []int) int {
		covered := 0
		for _, r := range kept {
			covered += len(rows[r])
		}

		return 15 - covered
	}

	got := LeftOver([]int{8, 4, 2}, uncovered, k)
	if !equalInts(got, []int{0}) {
		t.Errorf("LeftOver = %v, want only the biggest row after two drops", got)
	}
}

func (w world) of(p int) int {
	if n, ok := w.apps[p]; ok {
		return n
	}

	return 1
}

func (w world) group(keep func(p int) bool) Derived {
	var d Derived

	for p := range w.n {
		if keep(p) {
			d.People++
			d.Total += w.of(p)
			d.Top = max(d.Top, w.of(p))
		}
	}

	return d
}

func (w world) subset(a, b int) bool { // set a is inside set b
	for p := range w.sets[a] {
		if !w.sets[b][p] {
			return false
		}
	}

	return true
}

func (w world) rows(unions ...[]int) Rows {
	people := make([]int, len(w.sets))
	for i, set := range w.sets {
		people[i] = len(set)
	}

	return Rows{
		People: people,
		Unions: unions,
		Rest: func(rows []int) Derived {
			return w.group(func(p int) bool {
				for _, r := range rows {
					if w.sets[r][p] {
						return false
					}
				}

				return true
			})
		},
		Left: func(a, b int) []Derived {
			if b < 0 {
				return []Derived{w.group(func(p int) bool { return !w.sets[a][p] })}
			}

			var out []Derived

			if w.subset(b, a) {
				out = append(out, w.group(func(p int) bool { return w.sets[a][p] && !w.sets[b][p] }))
			}

			if w.subset(a, b) {
				out = append(out, w.group(func(p int) bool { return w.sets[b][p] && !w.sets[a][p] }))
			}

			if !w.subset(a, b) && !w.subset(b, a) && !w.overlap(a, b) {
				out = append(out, w.group(func(p int) bool { return !w.sets[a][p] && !w.sets[b][p] }))
			}

			return out
		},
	}
}

func (w world) overlap(a, b int) bool {
	for p := range w.sets[a] {
		if w.sets[b][p] {
			return true
		}
	}

	return false
}

func span(from, to int) map[int]bool {
	m := map[int]bool{}
	for p := from; p < to; p++ {
		m[p] = true
	}

	return m
}

// Paired hides, among the shown rows, the ones whose figures could be subtracted from another shown figure to give back
// a small or a dominated group (k is 5 here): one row from the total (the people outside it), two rows that share no
// one (the people in neither), one row inside another (the people in the bigger one only), and the union of a set of
// rows. A failing single row hides itself; for a pair the smaller goes, the last of a tie. Rows that only partly
// overlap give no exact difference.
func TestPaired(t *testing.T) {
	const k = 5

	type pairCase struct {
		name   string
		n      int
		rows   [][2]int // each row is the applicants from..to-1
		apps   map[int]int
		unions [][]int
		want   []int
		k      int // 0 means the default
	}

	for _, tc := range []pairCase{
		{name: "a row that leaves 3 outside hides itself", n: 40, rows: [][2]int{{0, 37}, {0, 10}}, want: []int{1}},
		{name: "a row that leaves none or k is shown", n: 40, rows: [][2]int{{0, 40}, {0, 35}}, want: []int{0, 1}},
		{name: "disjoint rows leaving 4: the smaller hides", n: 40, rows: [][2]int{{0, 20}, {20, 36}}, want: []int{0}},
		{name: "a tie hides the last", n: 40, rows: [][2]int{{0, 18}, {18, 36}}, want: []int{0}},
		{name: "two disjoint rows leaving k are shown", n: 40, rows: [][2]int{{0, 20}, {20, 35}}, want: []int{0, 1}},
		{name: "a row inside another leaves 25: shown", n: 100, rows: [][2]int{{0, 50}, {0, 25}}, want: []int{0, 1}},
		{name: "nested leaving 5, k 6: inner hides", n: 100, rows: [][2]int{{0, 30}, {0, 25}}, want: []int{0}, k: 6},
		{name: "nested leaving 3: the inner row hides", n: 100, rows: [][2]int{{0, 28}, {0, 25}}, want: []int{0}},
		{name: "equal rows leave nobody", n: 100, rows: [][2]int{{0, 30}, {0, 30}}, want: []int{0, 1}},
		{name: "rows that partly overlap are not a pair", n: 40, rows: [][2]int{{0, 25}, {15, 36}}, want: []int{0, 1}},
		{
			name: "every unsafe pair is checked again after a row goes", n: 40,
			rows: [][2]int{{0, 18}, {18, 36}, {0, 18}, {18, 36}}, want: []int{0, 2},
		},
		{
			name: "the union of three rows leaves 3 outside: the last smallest goes", n: 33,
			rows: [][2]int{{0, 10}, {10, 20}, {20, 30}}, unions: [][]int{{0, 1, 2}}, want: []int{0, 1},
		},
		{name: "no union rule: rows stay", n: 33, rows: [][2]int{{0, 10}, {10, 20}, {20, 30}}, want: []int{0, 1, 2}},
		{name: "one person with most of what is outside", n: 40, apps: map[int]int{38: 30}, rows: [][2]int{{0, 30}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := world{n: tc.n, apps: tc.apps}
			for _, r := range tc.rows {
				w.sets = append(w.sets, span(r[0], r[1]))
			}

			shown := make([]int, len(w.sets))
			for i := range shown {
				shown[i] = i
			}

			if got := Paired(w.rows(tc.unions...), shown, cmp.Or(tc.k, k), 50); !equalInts(got, tc.want) {
				t.Errorf("Paired = %v, want %v", got, tc.want)
			}
		})
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}
