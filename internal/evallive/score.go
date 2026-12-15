package main

import (
	"math"
	"sort"

	"github.com/google/uuid"
)

// overlapAtN is how many of the model's first n jobs the labels call relevant, over the most a perfect list could hold.
func overlapAtN(ranked []uuid.UUID, relevant map[uuid.UUID]bool, n int) float64 {
	total := 0

	for _, ok := range relevant {
		if ok {
			total++
		}
	}

	if total == 0 {
		return 0
	}

	hit := 0

	for i := 0; i < n && i < len(ranked); i++ {
		if relevant[ranked[i]] {
			hit++
		}
	}

	return float64(hit) / float64(min(n, total))
}

// spearman is the rank correlation between the model's order and the labels (relevant above not relevant), over every
// job in the pool: of every (relevant, not relevant) pair, the share the model puts in the right order minus the share
// in the wrong order, so 1 is every relevant job above every other and -1 the reverse. (For a full order this is the
// Spearman correlation divided by its best case, which is how it was first defined; computing it from the pairs keeps
// it inside [-1, 1] whatever the list holds.) A job the model left out shares the last place, so it counts as a tie
// with the other left-out jobs; ids outside the pool and repeats are ignored. It is 0 when a side has no jobs.
func spearman(ranked []uuid.UUID, pool []uuid.UUID, relevant map[uuid.UUID]bool) float64 {
	place := placesIn(ranked, pool)
	last := len(place) + 1 // where every job the model did not rank sits

	var good, bad, pairs float64

	for _, r := range pool {
		for _, o := range pool {
			if !relevant[r] || relevant[o] {
				continue
			}

			pairs++

			switch pr, po := placeOf(place, r, last), placeOf(place, o, last); {
			case pr < po:
				good++
			case pr > po:
				bad++
			}
		}
	}

	if pairs == 0 {
		return 0
	}

	return (good - bad) / pairs
}

// placesIn numbers the pool's jobs in the order the model first listed them, skipping repeats and strangers.
func placesIn(ranked []uuid.UUID, pool []uuid.UUID) map[uuid.UUID]int {
	inPool := make(map[uuid.UUID]bool, len(pool))
	for _, id := range pool {
		inPool[id] = true
	}

	place := map[uuid.UUID]int{}

	for _, id := range ranked {
		if _, seen := place[id]; !seen && inPool[id] {
			place[id] = len(place) + 1
		}
	}

	return place
}

func placeOf(place map[uuid.UUID]int, id uuid.UUID, last int) int {
	if p, ok := place[id]; ok {
		return p
	}

	return last
}

// percentile95 is the 95th percentile (nearest rank) of ms.
// median is the middle value of ms, the mean of the two middle ones for an even count; 0 for none.
func median(ms []float64) float64 {
	if len(ms) == 0 {
		return 0
	}

	s := append([]float64(nil), ms...)
	sort.Float64s(s)

	if n := len(s); n%2 == 0 {
		return (s[n/2-1] + s[n/2]) / 2
	}

	return s[len(s)/2]
}

func percentile95(ms []float64) float64 {
	if len(ms) == 0 {
		return 0
	}

	s := append([]float64(nil), ms...)
	sort.Float64s(s)

	return s[int(math.Ceil(0.95*float64(len(s))))-1]
}
