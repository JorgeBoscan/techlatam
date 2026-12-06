package match

import "slices"

// eorKey is the hiring_model_map key of a job posted through an employer of record.
const eorKey = "eor"

// employmentHalf scores the employment-type half of work_mode_type (params.employment): the job's hiring model
// (employer of record first, else the engagement) is mapped to an employment type through data. A model that is
// unknown or not in the map leaves the half neutral; a known one gives the full half, and excludes the job when
// the profile lists the types it accepts and this is not one of them.
func (c *Config) employmentHalf(p Profile, j Job) (half float64, known, excluded bool) {
	cfg := c.Params.Employment
	if cfg == nil {
		return c.neutralFraction(), false, false
	}

	key := normalize(j.Features.HiringModel.Engagement)
	if j.Features.HiringModel.EOR {
		key = eorKey
	}

	kind, ok := cfg.HiringModelMap[key]
	if !ok {
		return c.neutralFraction(), false, false
	}

	accepted := len(p.EmploymentTypes) == 0 ||
		slices.ContainsFunc(p.EmploymentTypes, func(t string) bool { return normalize(t) == normalize(kind) })

	return 1, true, !accepted
}
