package match

import (
	"slices"
	"strings"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// maxMissing is the most missing skills reported: the limit of analysis.v1's skills.missing.
const maxMissing = 10

// parsedSkills scores skills coverage from the skills the job names (params.skills): each required skill is
// held (1), related to one the profile holds (the relation's weight) or missing (0); the nice-to-have ones
// the same way. The shares come from data; when one list is empty the other decides alone. A job that lists
// no skills is unknown. matched counts only skills held exactly; related credit gives points, not a match.
func (c *Config) parsedSkills(p Profile, j Job) (part, int, int, []string) {
	required, nice := j.Features.Skills.Required, j.Features.Skills.NiceToHave
	if len(required)+len(nice) == 0 {
		return c.neutral(), 0, 0, nil
	}

	held := c.heldSkills(p)
	reqAvg, matched, missing := c.coverage(held, required, c.yearsPenalty(p))
	niceAvg, _, _ := c.coverage(held, nice, nil)

	reqShare, niceShare := c.Params.Skills.RequiredShare, c.Params.Skills.NiceShare

	switch {
	case len(required) == 0:
		reqShare, niceShare = 0, 1
	case len(nice) == 0:
		reqShare, niceShare = 1, 0
	}

	f := reqShare*reqAvg + niceShare*niceAvg

	return part{f, shareState(f)}, matched, len(required), missing[:min(len(missing), maxMissing)]
}

// yearsPenalty is the credit factor for a held skill the job asks more years of than the profile has:
// max(0, 1 - years_step_share * the years short). Nil when params.skills.years_step_share is absent. It gives
// 1 when either side leaves the years unstated.
func (c *Config) yearsPenalty(p Profile) func(name string, wanted int) float64 {
	sk := c.Params.Skills
	if sk == nil || sk.YearsStepShare == nil {
		return nil
	}

	have := make(map[string]int, len(p.SkillYears))
	for name, years := range p.SkillYears {
		have[c.skillKey(name)] = years
	}

	return func(name string, wanted int) float64 {
		got, ok := have[c.skillKey(name)]
		if !ok || wanted <= 0 || got >= wanted {
			return 1
		}

		return max(0, 1-*sk.YearsStepShare*float64(wanted-got))
	}
}

// skillKey is a skill's canonical name, folded.
func (c *Config) skillKey(name string) string {
	if canonical, ok := c.Vocab.Canonical(name); ok {
		return normalize(canonical)
	}

	return normalize(name)
}

// heldSkills are the profile's skills by canonical name, folded and without repeats.
func (c *Config) heldSkills(p Profile) []string {
	out := make([]string, 0, len(p.Skills))

	for _, s := range p.Skills {
		name := normalize(s)
		if canonical, ok := c.Vocab.Canonical(s); ok {
			name = normalize(canonical)
		}

		if name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}

	return out
}

// coverage is the average credit of the wanted skills, how many are held exactly, and the ones that are not.
// A held skill keeps its matched count but loses credit through the years penalty, when there is one.
func (c *Config) coverage(
	held []string,
	wanted []parse.Field,
	penalty func(string, int) float64,
) (avg float64, matched int, missing []string) {
	if len(wanted) == 0 {
		return 0, 0, nil
	}

	sum := 0.0

	for _, w := range wanted {
		credit, exact := c.credit(held, w.Value)
		if exact && penalty != nil {
			credit *= penalty(w.Value, w.Years)
		}

		sum += credit

		if exact {
			matched++
		} else {
			missing = append(missing, w.Value)
		}
	}

	return sum / float64(len(wanted)), matched, missing
}

// credit is 1 for a skill held, else the best relation to a held skill, else 0.
func (c *Config) credit(held []string, skill string) (float64, bool) {
	name := normalize(skill)
	if canonical, ok := c.Vocab.Canonical(skill); ok {
		name = normalize(canonical)
	}

	if slices.Contains(held, name) {
		return 1, true
	}

	best := 0.0

	for _, h := range held {
		best = max(best, c.Vocab.Related(h, name))
	}

	return min(best, 1), false
}

// labels names skills for a person reading in locale.
func (c *Config) labels(skills []string, locale string) string {
	names := make([]string, len(skills))
	for i, s := range skills {
		names[i] = c.Vocab.Label(s, locale)
	}

	return strings.Join(names, ", ")
}
