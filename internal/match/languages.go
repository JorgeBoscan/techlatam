package match

import "slices"

// languagesFit scores the languages the job requires against the profile's (params.languages). Only a required
// language counts. A job that requires none, or a profile that lists none, leaves the part unknown. A required
// language the profile does not have at all is missing: the job is filtered. Otherwise the part is the worst
// language's share: 1 less level_step_share for each level the profile is below the required one, never below 0.
// A required language with no level asked is met.
func (c *Config) languagesFit(p Profile, j Job) (part, bool) {
	cfg := c.Params.Languages
	if cfg == nil || len(p.Languages) == 0 {
		return c.neutral(), false
	}

	share, any := 1.0, false

	for _, want := range j.Features.Languages {
		if !want.Required {
			continue
		}

		any = true

		i := slices.IndexFunc(p.Languages, func(l Language) bool { return normalize(l.Code) == normalize(want.Lang) })
		if i < 0 {
			return c.neutral(), true
		}

		share = min(share, c.languageShare(p.Languages[i].Level, want.Level))
	}

	switch {
	case !any:
		return c.neutral(), false
	case share >= 1:
		return part{1, StateYes}, false
	}

	return part{share, StatePartial}, false
}

// languageShare is how much of the language's points a level earns against the required one.
func (c *Config) languageShare(have, need string) float64 {
	cfg := c.Params.Languages
	haveAt := slices.IndexFunc(cfg.Levels, func(l string) bool { return normalize(l) == normalize(have) })
	needAt := slices.IndexFunc(cfg.Levels, func(l string) bool { return normalize(l) == normalize(need) })

	if haveAt < 0 || needAt < 0 {
		return 1 // a level that is not stated, or not on the ladder, asks for nothing
	}

	return max(0, 1-cfg.LevelStepShare*float64(max(0, needAt-haveAt)))
}
