package match

import (
	"math"
	"slices"
)

// Multipliers is the user's multiplier on each component, from how many jobs they discarded per reason
// (params personalization): 1 less step for each discard of a reason that maps to the component, kept between
// floor and cap. A reason the data does not map changes nothing. Without the personalization block every
// multiplier is 1.
func (c *Config) Multipliers(counts map[string]int) map[string]float64 {
	out := make(map[string]float64, len(ComponentKeys))
	for _, k := range ComponentKeys {
		out[k] = 1
	}

	pz := c.Personalization
	if pz == nil {
		return out
	}

	discards := map[string]int{}

	for reason, n := range counts {
		if key, ok := pz.Reasons[reason]; ok {
			discards[key] += n
		}
	}

	for key, n := range discards {
		out[key] = math.Min(pz.Cap, math.Max(pz.Floor, 1-pz.Step*float64(n)))
	}

	return out
}

// personalized scales the family's maxima by the user's multipliers and brings them back to a total of 100 with
// the largest remainder, so no point is lost or made up; a tie goes to the earlier component. With nothing to
// change it returns the family's maxima untouched.
func (c *Config) personalized(base map[string]int, counts map[string]int) map[string]int {
	if c.Personalization == nil || len(counts) == 0 {
		return base
	}

	mult := c.Multipliers(counts)
	scaled := make([]float64, len(ComponentKeys))
	total, moved := 0.0, false

	for i, key := range ComponentKeys {
		scaled[i] = float64(base[key]) * mult[key]
		total += scaled[i]
		moved = moved || mult[key] != 1
	}

	if !moved || total <= 0 {
		return base
	}

	return largestRemainder(scaled, total)
}

// largestRemainder gives each component the whole part of its share of maxTotal and hands the points left over,
// one each, to the largest fractions.
func largestRemainder(weights []float64, total float64) map[string]int {
	whole := make([]int, len(weights))
	frac := make([]float64, len(weights))
	given := 0

	for i, w := range weights {
		exact := w * maxTotal / total
		whole[i] = int(math.Floor(exact + epsilon))
		frac[i] = exact - float64(whole[i])
		given += whole[i]
	}

	order := make([]int, len(weights))
	for i := range order {
		order[i] = i
	}

	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case frac[a] > frac[b]:
			return -1
		case frac[a] < frac[b]:
			return 1
		}

		return 0
	})

	for _, i := range order[:max(0, min(maxTotal-given, len(order)))] {
		whole[i]++
	}

	out := make(map[string]int, len(whole))
	for i, key := range ComponentKeys {
		out[key] = whole[i]
	}

	return out
}
