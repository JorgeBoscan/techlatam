package match

import (
	"slices"
)

// part is one component before it is turned into whole points: a fraction of
// the component's maximum, and its state.
type part struct {
	fraction float64
	state    string
}

// evaluation is everything the scorer works out about one profile and one
// job. Filters, components, confidence and the "why" all read it, so each fact
// is computed once.
type evaluation struct {
	role, skills, seniority, salary, languages, workMode part

	matched, total int      // profile skills found in the job, and counted
	missing        []string // profile skills not found, in profile order

	seniorityKnown bool // both the profile's level and the job's are on the ladder
	distance       int  // levels apart, when seniorityKnown

	modeKnown bool   // the job states a work mode
	modeTerm  string // the profile's own work-mode term that equals it; empty when none does
	eligKnown bool   // the job's eligibility is known
}

func (c *Config) evaluate(p Profile, j Job, txt text) evaluation {
	ev := evaluation{
		role:      c.roleTitle(p, txt),
		languages: c.neutral(), // v0 job data carries no languages
		eligKnown: j.Eligibility.Status != "" && j.Eligibility.Status != unknownValue,
	}
	ev.skills, ev.matched, ev.total, ev.missing = c.skillsCoverage(p, txt)
	ev.seniority, ev.seniorityKnown, ev.distance = c.seniorityFit(p, j)

	ev.salary = part{c.neutralFraction(), StateUnknown}

	switch c.compareSalary(p, j) {
	case StateYes:
		ev.salary = part{1, StateYes}
	case StateNear:
		ev.salary = part{c.Params.SalaryNearShare, StateNear}
	case StateNo:
		ev.salary = part{0, StateNo}
	}

	ev.workMode, ev.modeKnown, ev.modeTerm = c.workModeFit(p, j)

	return ev
}

func (c *Config) neutralFraction() float64 { return c.Params.NeutralShare }

func (c *Config) neutral() part { return part{c.neutralFraction(), StateUnknown} }

// components turns the evaluation into the six components, in fixed order.
func (ev evaluation) components(maxima map[string]int) []Component {
	parts := map[string]part{
		KeyRoleTitle: ev.role, KeySkills: ev.skills, KeySeniority: ev.seniority,
		KeySalary: ev.salary, KeyLanguages: ev.languages, KeyWorkModeType: ev.workMode,
	}
	out := make([]Component, len(ComponentKeys))

	for i, key := range ComponentKeys {
		out[i] = Component{
			Key: key, Max: maxima[key], Points: points(parts[key].fraction, maxima[key]), State: parts[key].state,
		}
	}

	return out
}

// roleTitle: the best share of a target title's words found in the job title.
func (c *Config) roleTitle(p Profile, txt text) part {
	best, usable := 0.0, false

	for _, title := range p.TargetTitles {
		words := distinct(tokens(title))
		if len(words) == 0 {
			continue
		}

		usable = true
		found := 0

		for _, w := range words {
			if slices.Contains(txt.title, w) {
				found++
			}
		}

		best = max(best, float64(found)/float64(len(words)))
	}

	if !usable {
		return c.neutral()
	}

	return part{best, shareState(best)}
}

// skillsCoverage: the share of the profile's skills found as whole words in
// the job's title or summary.
func (c *Config) skillsCoverage(p Profile, txt text) (part, int, int, []string) {
	matched, total := 0, 0

	var missing []string

	for _, skill := range p.Skills {
		if len(tokens(skill)) == 0 {
			continue
		}

		total++

		if txt.contains(skill) {
			matched++
		} else {
			missing = append(missing, skill)
		}
	}

	if total == 0 {
		return c.neutral(), 0, 0, nil
	}

	f := float64(matched) / float64(total)

	return part{f, shareState(f)}, matched, total, missing
}

// seniorityFit: 1 - distance / (max distance + 1) on the ordered levels.
func (c *Config) seniorityFit(p Profile, j Job) (part, bool, int) {
	want := c.level(p.Seniority)

	have := c.level(j.Features.Seniority.Value)
	if want < 0 || have < 0 {
		return c.neutral(), false, 0
	}

	dist := max(want-have, have-want)
	f := 1 - float64(dist)/float64(c.Params.SeniorityMaxDistance+1)

	return part{f, shareState(f)}, true, dist
}

// workModeFit: the work-mode half of work_mode_type; the employment-type half
// is neutral in v0.
func (c *Config) workModeFit(p Profile, j Job) (part, bool, string) {
	mode := normalize(j.Features.WorkMode.Value)
	known := mode != "" && mode != unknownValue
	term := ""
	state := StateUnknown
	half := c.neutralFraction()

	if known && len(p.WorkModes) > 0 {
		if i := slices.IndexFunc(p.WorkModes, func(m string) bool { return normalize(m) == mode }); i >= 0 {
			term, half, state = p.WorkModes[i], 1, StatePartial
		} else {
			half, state = 0, StateNo
		}
	}

	share := c.Params.WorkModeShare

	return part{share*half + (1-share)*c.neutralFraction(), state}, known, term
}

// level is the position of a seniority on the ladder, or -1.
func (c *Config) level(s string) int {
	return slices.Index(c.SeniorityLevels, normalize(s))
}

// shareState names a fraction: all of it, some of it, none of it.
func shareState(f float64) string {
	switch {
	case f >= 1:
		return StateYes
	case f > 0:
		return StatePartial
	}

	return StateNo
}

func distinct(words []string) []string {
	var out []string

	for _, w := range words {
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}

	return out
}
