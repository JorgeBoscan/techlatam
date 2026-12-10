package match

import (
	"math"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// Component states. A filtered job's components are all StateNo.
const (
	StateYes     = "yes"
	StateNear    = "near"
	StateNo      = "no"
	StateUnknown = "unknown"
	StatePartial = "partial"
)

// Confidence values.
const (
	ConfidenceHigh   = "high"
	ConfidenceMedium = "medium"
	ConfidenceLow    = "low"
)

// maxWhyRunes is the longest "why" the API contract allows (analysis.v1).
const maxWhyRunes = 300

// epsilon keeps floor(fraction x max) from losing a point to float error
// (2/3 x 30 must be 20).
const epsilon = 1e-9

// Profile is what the scorer reads of a person's profile. It has no contact
// details and no protected attribute.
type Profile struct {
	RoleFamilies, TargetTitles, Skills, WorkModes, ExcludeKeywords []string
	Seniority, Country                                             string
	// Locale is the language of the why line; unknown or empty: en.
	Locale    string
	MinSalary *Salary // nil: no minimum
	// Languages are the languages the profile speaks, with levels; EmploymentTypes the types of hiring it accepts
	// (empty: any). DiscardCounts is how many jobs the user discarded per reason, for personalization.
	Languages       []Language
	EmploymentTypes []string
	// SkillYears are the years of experience the profile states per skill (a skill with no stated years is
	// left out).
	SkillYears    map[string]int
	DiscardCounts map[string]int
}

// Language is a language of the profile and its level (CEFR, or native).
type Language struct{ Code, Level string }

// Salary is a minimum or a published pay. Period and Basis may be empty
// (unknown).
type Salary struct {
	Amount                  float64
	Currency, Period, Basis string
}

// Job is what the scorer reads of a job. Title and Summary are third-party
// text: they are only searched, never copied into the result.
type Job struct {
	ID                uuid.UUID
	Title, Summary    string
	Features          parse.Features
	Eligibility       geo.Eligibility
	Discarded, Closed bool
}

// Component is one of the six parts of a score.
type Component struct {
	Key         string
	Points, Max int
	State       string
}

// Analysis is the scorer's whole answer for one profile and one job.
type Analysis struct {
	Excluded   string // "" or the filter that excluded the job
	Score      int
	Components []Component // always six, in ComponentKeys order
	Confidence string
	Why        string // at most 300 characters; built from profile terms and counts, never job text
	// Skills summarizes the job's required skills; nil when the job lists none, or the data has no skills block.
	Skills *SkillsSummary
}

// SkillsSummary counts the job's required skills the profile holds exactly (related skills do not count), and
// names the ones it lacks, in the posting's order.
type SkillsSummary struct {
	Matched, Total int
	Missing        []string
}

// Rank filters and scores one job for one profile. It is pure: the same
// inputs give the same result. A value that is unknown never excludes a job, except an unknown eligibility for a
// profile with a country (v0-33).
func (c *Config) Rank(p Profile, j Job) Analysis {
	maxima := c.personalized(c.weights(p), p.DiscardCounts)
	txt := newText(j.Title, j.Summary)
	ev := c.evaluate(p, j, txt)
	confidence := c.confidence(ev)

	if reason := c.excluded(p, j, txt, ev); reason != "" {
		return Analysis{
			Excluded:   reason,
			Components: zeroComponents(maxima),
			Confidence: confidence,
			Why:        c.filteredWhy(p.Locale, reason),
		}
	}

	comps := ev.components(maxima)
	score := 0

	for _, comp := range comps {
		score += comp.Points
	}

	return Analysis{
		Score: score, Components: comps, Confidence: confidence, Why: c.why(p, ev), Skills: ev.summary(),
	}
}

// weights returns the component maxima of the profile's family: the first of
// its role families the file lists, else the default family.
func (c *Config) weights(p Profile) map[string]int {
	for _, family := range p.RoleFamilies {
		if w, ok := c.Families[normalize(family)]; ok {
			return w
		}
	}

	return c.Families[c.DefaultFamily]
}

func zeroComponents(maxima map[string]int) []Component {
	out := make([]Component, len(ComponentKeys))
	for i, key := range ComponentKeys {
		out[i] = Component{Key: key, Max: maxima[key], State: StateNo}
	}

	return out
}

// points turns a fraction of a maximum into whole points, rounding down.
func points(fraction float64, maximum int) int {
	fraction = math.Min(1, math.Max(0, fraction))

	return int(math.Floor(fraction*float64(maximum) + epsilon))
}

// summary is the skills summary of the analysis: the job's required skills, when it lists any.
func (ev evaluation) summary() *SkillsSummary {
	if !ev.fromJob || ev.total == 0 {
		return nil
	}

	return &SkillsSummary{Matched: ev.matched, Total: ev.total, Missing: ev.missing}
}
