package jobs

import (
	"time"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// Limits of the job facts' lists (api/openapi.yaml, schemas/mcp/list_new_jobs.output.json). Third-party text is
// bounded when it leaves the service.
const (
	MaxFactItems = 100
	MaxFactRunes = 100
)

// Facts are the parsed facts of a job that both the HTTP API and the MCP tools return, in the shape both send:
// the one mapping from the stored parse. Lists are never nil and unknown values read "unknown".
type Facts struct {
	PostedAt         *time.Time  `json:"posted_at,omitempty"`
	SkillsRequired   []string    `json:"skills_required"`
	SkillsNiceToHave []string    `json:"skills_nice_to_have"`
	Languages        []Language  `json:"languages"`
	HiringModel      HiringModel `json:"hiring_model"`
	EmploymentType   string      `json:"employment_type"`
	RoleFamily       string      `json:"role_family"`
}

// Language is one language a posting names; Level is left out when it states none.
type Language struct {
	Lang     string `json:"lang"`
	Level    string `json:"level,omitempty"`
	Required bool   `json:"required"`
}

// HiringModel is how the posting hires.
type HiringModel struct {
	Engagement  string `json:"engagement"`
	EOR         bool   `json:"eor"`
	PayCurrency string `json:"pay_currency"`
}

// Facts returns the item's facts.
func (it Item) Facts() Facts { return FactsOf(it.Features, it.PostedAt) }

// FactsOf maps a stored parse and the posting date to Facts.
func FactsOf(f parse.Features, postedAt *time.Time) Facts {
	if postedAt != nil {
		utc := postedAt.UTC() // the database driver hands back the server's zone
		postedAt = &utc
	}

	out := Facts{
		PostedAt:         postedAt,
		SkillsRequired:   skillNames(f.Skills.Required),
		SkillsNiceToHave: skillNames(f.Skills.NiceToHave),
		Languages:        make([]Language, 0, min(len(f.Languages), MaxFactItems)),
		HiringModel: HiringModel{
			Engagement:  known(f.HiringModel.Engagement),
			EOR:         f.HiringModel.EOR,
			PayCurrency: known(f.HiringModel.PayCurrency),
		},
		EmploymentType: known(f.EmploymentType.Value),
		RoleFamily:     known(f.RoleFamily.Value),
	}

	for _, l := range f.Languages[:min(len(f.Languages), MaxFactItems)] {
		out.Languages = append(out.Languages, Language{Lang: l.Lang, Level: l.Level, Required: l.Required})
	}

	return out
}

func skillNames(fields []parse.Field) []string {
	out := make([]string, 0, min(len(fields), MaxFactItems))

	for _, f := range fields[:min(len(fields), MaxFactItems)] {
		out = append(out, truncateRunes(f.Value, MaxFactRunes))
	}

	return out
}

// known gives "unknown" for a value the parser left empty.
func known(v string) string {
	if v == "" {
		return "unknown"
	}

	return v
}

func truncateRunes(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit])
	}

	return s
}
