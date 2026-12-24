package cvstats

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// window is the applications of one date range, grouped by dimension and key.
type window map[string]map[string]*tally

// tally is one group in one window: how many applications each person has in it, and the totals. The people are the
// store's numbers, never ids, and none of this leaves the package.
type tally struct {
	byPerson                      map[int32]int
	applied, interviewed, offered int
	top                           int // the most applications one person has in the group
}

func (t *tally) add(person int32, applied, interviewed, offered int) {
	if t.byPerson == nil {
		t.byPerson = map[int32]int{}
	}

	t.byPerson[person] += applied
	t.top = max(t.top, t.byPerson[person])
	t.applied += applied
	t.interviewed += interviewed
	t.offered += offered
}

// people is the number of distinct people with an application in the group.
func (t *tally) people() int { return len(t.byPerson) }

// group is the tally of a group; a group nobody is in is empty.
func (w window) group(dimension, key string) *tally {
	if t := w[dimension][key]; t != nil {
		return t
	}

	return &tally{}
}

// applicants is the people with at least one application in the window.
func (w window) applicants() *tally { return w.group(dimAll, keyAll) }

// window counts the applications whose applied time is in [from, to), whatever their status is now.
func (s *Service) window(
	ctx context.Context, excluded []string, from, to time.Time, families, levels []string,
) (window, error) {
	rows, err := s.cfg.Store.CVStatisticsApplications(ctx, store.CVStatisticsApplicationsParams{
		Excluded: excluded,
		FromAt:   pgtype.Timestamptz{Time: from, Valid: true},
		ToAt:     pgtype.Timestamptz{Time: to, Valid: true},
		Families: lowered(families),
		Levels:   lowered(levels),
	})
	if err != nil {
		return nil, fmt.Errorf("cvstats: counting the applications: %w", err)
	}

	w := window{}

	for _, r := range rows {
		if w[r.Dimension] == nil {
			w[r.Dimension] = map[string]*tally{}
		}

		if w[r.Dimension][r.Key] == nil {
			w[r.Dimension][r.Key] = &tally{}
		}

		w[r.Dimension][r.Key].add(r.Person, int(r.Applied), int(r.Interviewed), int(r.Offered))
	}

	return w, nil
}
