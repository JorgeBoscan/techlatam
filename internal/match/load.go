package match

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/fx"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/taxonomy"
)

const (
	weightsFile   = "scoring/weights.yaml"
	weightsSchema = "data/scoring/weights"
	maxTotal      = 100
	englishLocale = "en"

	// shareTolerance is how far two shares that must add up to 1 may be from it (float text in a data file).
	shareTolerance = 1e-9
)

// Component keys, in the fixed order of every Analysis. They match the six
// components of the job detail screen and the keys of each family in the
// weights file.
const (
	KeyRoleTitle    = "role_title"
	KeySkills       = "skills"
	KeySeniority    = "seniority"
	KeySalary       = "salary"
	KeyLanguages    = "languages"
	KeyWorkModeType = "work_mode_type"
)

// ComponentKeys lists the six component keys in their fixed order.
var ComponentKeys = []string{KeyRoleTitle, KeySkills, KeySeniority, KeySalary, KeyLanguages, KeyWorkModeType}

// whyLocales are the languages every why template must exist in. Optional term keys (mode_*, level_*,
// country_*) may be left out of a locale.
var whyLocales = []string{englishLocale, "es", "pt"}

// whyKeys are the templates the scorer needs in every locale it can answer in.
var whyKeys = []string{
	"skills", "missing", "seniority_ok", "seniority_off", "salary_yes", "salary_near", "salary_unknown",
	"work_mode", "filtered",
	"reason_" + FilterClosed, "reason_" + FilterDiscarded, "reason_" + FilterEligibility,
	"reason_" + FilterWorkMode, "reason_" + FilterSalary, "reason_" + FilterSeniority,
	"reason_" + FilterExcludedKeyword,
}

// Config is the scoring data (scoring/weights.yaml): everything the scorer
// needs to know that is not in the profile or the job. It never changes after
// Load, so one Config is safe for concurrent use.
type Config struct {
	DefaultFamily   string                       `json:"default_family"`
	Families        map[string]map[string]int    `json:"families"`
	SeniorityLevels []string                     `json:"seniority_levels"`
	Params          Params                       `json:"params"`
	Why             map[string]map[string]string `json:"why"`
	// Personalization is optional: nil means the maxima are the family's for every user.
	Personalization *Personalization `json:"personalization"`
	// Vocab is the skills vocabulary (taxonomy/*.yaml); empty when the data has none. Never nil after Load.
	Vocab *taxonomy.Vocabulary `json:"-"`
	// Rates are the stored exchange rates a request loaded (internal/fx); the zero value has none, so a salary in
	// another currency than the minimum is unknown. Load never sets it: a request takes a shallow copy of the shared
	// Config and sets it there.
	Rates fx.Rates `json:"-"`
}

// Personalization turns a user's discards into component multipliers (FR-009): each discard of a reason lowers
// the multiplier of the component the reason maps to by Step, kept between Floor and Cap.
type Personalization struct {
	Step    float64           `json:"step"`
	Floor   float64           `json:"floor"`
	Cap     float64           `json:"cap"`
	Reasons map[string]string `json:"reasons"` // discard reason -> component key
}

// SkillsParams are the shares of skills coverage that the required and the nice-to-have skills decide.
type SkillsParams struct {
	RequiredShare float64 `json:"required_share"`
	NiceShare     float64 `json:"nice_share"`
	// YearsStepShare is the share of a required skill's credit lost per year the profile has fewer than the
	// job asks; absent: years are not compared.
	YearsStepShare *float64 `json:"years_step_share"`
}

// LanguagesParams: how much one level below the required one costs, and the levels in order.
type LanguagesParams struct {
	LevelStepShare float64  `json:"level_step_share"`
	Levels         []string `json:"levels"`
}

// EmploymentParams maps a job's hiring model (employee, contractor, eor) to a profile employment type.
type EmploymentParams struct {
	HiringModelMap map[string]string `json:"hiring_model_map"`
}

// Params are the scorer's tunable numbers.
type Params struct {
	NeutralShare         float64            `json:"neutral_share"`
	WorkModeShare        float64            `json:"work_mode_share"`
	SalaryNearShare      float64            `json:"salary_near_share"`
	PeriodFactors        map[string]float64 `json:"period_factors"`
	SeniorityMaxDistance int                `json:"seniority_max_distance"`
	// FxMaxAgeDays is how old the stored exchange rates may be and still convert a salary; absent: none converts.
	FxMaxAgeDays *int `json:"fx_max_age_days"`
	// Skills, Languages and Employment are optional blocks; nil switches the feature off (today's behaviour).
	Skills     *SkillsParams     `json:"skills"`
	Languages  *LanguagesParams  `json:"languages"`
	Employment *EmploymentParams `json:"employment"`
	Confidence struct {
		High   float64 `json:"high"`
		Medium float64 `json:"medium"`
	} `json:"confidence"`
}

// Load reads and validates scoring/weights.yaml from fsys. An invalid file is
// an error, never a default, so a deployment with a bad file does not start.
// Errors name files, families and template keys, never the file's values.
func Load(fsys fs.FS, v *schema.Validator) (*Config, error) {
	raw, err := fs.ReadFile(fsys, weightsFile)
	if err != nil {
		return nil, fmt.Errorf("%s: read: %w", weightsFile, err)
	}

	var doc any
	if err = yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: invalid YAML", weightsFile) // never the library's message: it names keys
	}

	// Round-trip through JSON so the validator sees exactly what json.Unmarshal gives.
	body, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("%s: not representable as JSON", weightsFile)
	}

	var payload any
	if err = json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("%s: not representable as JSON", weightsFile)
	}

	if err = v.Validate(weightsSchema, payload); err != nil {
		return nil, fmt.Errorf("%s: %w", weightsFile, err)
	}

	var c Config
	if err = json.Unmarshal(body, &c); err != nil {
		return nil, fmt.Errorf("%s: invalid structure", weightsFile)
	}

	if err = c.check(); err != nil {
		return nil, fmt.Errorf("%s: %w", weightsFile, err)
	}

	if c.Vocab, err = taxonomy.Load(fsys, v); err != nil {
		return nil, err
	}

	return &c, nil
}

// check holds the rules JSON Schema cannot express.
func (c *Config) check() error {
	if _, ok := c.Families[c.DefaultFamily]; !ok {
		return errors.New("default_family is not one of the families")
	}

	names := make([]string, 0, len(c.Families))
	for name := range c.Families {
		names = append(names, name)
	}

	slices.Sort(names) // a stable message when several families are wrong

	for _, name := range names {
		total := 0
		for _, key := range ComponentKeys {
			total += c.Families[name][key]
		}

		if total != maxTotal {
			return fmt.Errorf("family %q: component maxima add up to %d, not %d", name, total, maxTotal)
		}
	}

	if c.Params.Confidence.Medium > c.Params.Confidence.High {
		return errors.New("params.confidence: medium is above high")
	}

	return c.checkBlocks()
}

// checkBlocks holds the rules of the optional blocks and of the templates that JSON Schema cannot express.
func (c *Config) checkBlocks() error {
	if sk := c.Params.Skills; sk != nil && math.Abs(sk.RequiredShare+sk.NiceShare-1) > shareTolerance {
		return errors.New("params.skills: required_share and nice_share do not add up to 1")
	}

	if pz := c.Personalization; pz != nil && (pz.Floor > 1 || pz.Cap < 1) {
		return errors.New("personalization: floor must be at most 1 and cap at least 1")
	}

	return c.checkTemplates()
}

// checkTemplates asks every locale for the templates the scorer needs, including the filter reasons of the
// optional blocks that are present.
func (c *Config) checkTemplates() error {
	keys := slices.Clone(whyKeys)
	if c.Params.Languages != nil {
		keys = append(keys, "reason_"+FilterLanguage)
	}

	if c.Params.Employment != nil {
		keys = append(keys, "reason_"+FilterEmploymentType)
	}

	for _, locale := range whyLocales {
		for _, key := range keys {
			if strings.TrimSpace(c.Why[locale][key]) == "" {
				return fmt.Errorf("why.%s: template %q is missing", locale, key)
			}
		}
	}

	return nil
}
