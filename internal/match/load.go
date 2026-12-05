package match

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const (
	weightsFile   = "scoring/weights.yaml"
	weightsSchema = "data/scoring/weights"
	maxTotal      = 100
	englishLocale = "en"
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
}

// Params are the scorer's tunable numbers.
type Params struct {
	NeutralShare         float64            `json:"neutral_share"`
	WorkModeShare        float64            `json:"work_mode_share"`
	SalaryNearShare      float64            `json:"salary_near_share"`
	PeriodFactors        map[string]float64 `json:"period_factors"`
	SeniorityMaxDistance int                `json:"seniority_max_distance"`
	Confidence           struct {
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

	for _, locale := range whyLocales {
		for _, key := range whyKeys {
			if strings.TrimSpace(c.Why[locale][key]) == "" {
				return fmt.Errorf("why.%s: template %q is missing", locale, key)
			}
		}
	}

	return nil
}
