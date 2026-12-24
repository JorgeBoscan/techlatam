package cvstats

import (
	"math/bits"

	"github.com/JorgeBoscan/techlatam/internal/kcut"
)

// universe is the applicants of a window and, for each group, how many applications each of them has in it. It answers
// kcut.Paired's questions: what is left of the applications when a shown row is taken from the total, or one row from
// another. People are numbered 0..n-1 here, and nothing but counts leaves it.
type universe struct {
	all     []int32  // each applicant's applications in the window
	members []member // one per group
}

// member is one group: each applicant's applications in it (0 when not in it), and who is in it as a bitset.
type member struct {
	counts []int32
	bits   []uint64
	people int
}

func newUniverse(applicants *tally, groups []group) *universe {
	index := make(map[int32]int, len(applicants.byPerson))
	u := &universe{all: make([]int32, 0, len(applicants.byPerson))}

	for person, n := range applicants.byPerson {
		index[person] = len(u.all)
		u.all = append(u.all, int32(n)) //nolint:gosec // an application count is far below the int32 range
	}

	words := (len(u.all) + 63) / 64
	u.members = make([]member, len(groups))

	for g, group := range groups {
		m := member{counts: make([]int32, len(u.all)), bits: make([]uint64, words), people: group.t.people()}

		for person, n := range group.t.byPerson {
			i := index[person]
			m.counts[i] = int32(n) //nolint:gosec // an application count is far below the int32 range
			m.bits[i/64] |= 1 << (i % 64)
		}

		u.members[g] = m
	}

	return u
}

// left is kcut.Rows.Left: with b < 0, the applications of the applicants outside group a; otherwise the exact
// differences of the pair: one inside the other (the bigger one's applications less the smaller's, per applicant), and
// two that share no one (what is in neither).
func (u *universe) left(a, b int) []kcut.Derived {
	A := &u.members[a]
	if b < 0 {
		return []kcut.Derived{u.scan(func(p int) int32 { return u.all[p] - A.counts[p] })}
	}

	B := &u.members[b]
	inter := 0

	for w := range A.bits {
		inter += bits.OnesCount64(A.bits[w] & B.bits[w])
	}

	var out []kcut.Derived

	if inter == 0 {
		out = append(out, u.scan(func(p int) int32 { return u.all[p] - A.counts[p] - B.counts[p] }))
	}

	if inter == B.people && below(B.counts, A.counts) {
		out = append(out, u.scan(func(p int) int32 { return A.counts[p] - B.counts[p] }))
	}

	if inter == A.people && below(A.counts, B.counts) {
		out = append(out, u.scan(func(p int) int32 { return B.counts[p] - A.counts[p] }))
	}

	return out
}

// below says whether no applicant has more applications in small than in big.
func below(small, big []int32) bool {
	for p, n := range small {
		if n > big[p] {
			return false
		}
	}

	return true
}

// rest is kcut.Rows.Rest: the applicants in none of the groups, with their applications.
func (u *universe) rest(groups []int) kcut.Derived {
	return u.scan(func(p int) int32 {
		for _, g := range groups {
			if u.members[g].counts[p] > 0 {
				return 0
			}
		}

		return u.all[p]
	})
}

// scan is the group of applicants with applications left by remaining.
func (u *universe) scan(remaining func(p int) int32) kcut.Derived {
	var d kcut.Derived

	for p := range u.all {
		if n := int(remaining(p)); n > 0 {
			d.People++
			d.Total += n
			d.Top = max(d.Top, n)
		}
	}

	return d
}
