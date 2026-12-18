package tailor

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/JorgeBoscan/techlatam/internal/jobs"
)

// maxTitleRunes cuts the job title, third-party text that goes into the prompt as data.
const maxTitleRunes = 200

// The input of the model: the CV content with an origin path on every item, and the job's parsed features. The job's
// summary and description are never sent: they are untrusted third-party text, and the features already say what the
// job asks for.
type (
	promptInput struct {
		CV  promptCV  `json:"cv"`
		Job promptJob `json:"job"`
	}
	promptCV struct {
		Summary        *promptSummary `json:"summary,omitempty"`
		Roles          []promptRole   `json:"roles"`
		Education      []promptEdu    `json:"education"`
		Certifications []promptCert   `json:"certifications"`
	}
	promptSummary struct {
		Origin string `json:"origin"`
		Text   string `json:"text"`
	}
	promptRole struct {
		Origin         string         `json:"origin"`
		Title          string         `json:"title"`
		Company        string         `json:"company"`
		StartYear      *int           `json:"start_year,omitempty"`
		DurationMonths *int           `json:"duration_months,omitempty"`
		Bullets        []promptBullet `json:"bullets"`
	}
	promptBullet struct {
		Origin string `json:"origin"`
		Text   string `json:"text"`
	}
	promptEdu struct {
		Origin string `json:"origin"`
		Degree string `json:"degree"`
		Field  string `json:"field,omitempty"`
		Year   *int   `json:"year,omitempty"`
	}
	promptCert struct {
		Origin string `json:"origin"`
		Name   string `json:"name"`
		Year   *int   `json:"year,omitempty"`
	}
	promptJob struct {
		Title            string       `json:"title"`
		Seniority        string       `json:"seniority,omitempty"`
		SkillsRequired   []string     `json:"skills_required"`
		SkillsNiceToHave []string     `json:"skills_nice_to_have"`
		Languages        []promptLang `json:"languages"`
	}
	promptLang struct {
		Code     string `json:"code"`
		Level    string `json:"level,omitempty"`
		Required bool   `json:"required"`
	}
)

// buildPrompt is the user message: the input as JSON (its strings are escaped, so no text can close the tag) and the
// names of the job's requirements, which the answer's uncovered requirements are filtered to.
func buildPrompt(cv CVContent, job jobs.Item) (user string, requirements []string, err error) {
	in := promptInput{CV: promptCVOf(cv), Job: promptJobOf(job)}

	raw, err := json.Marshal(in)
	if err != nil {
		return "", nil, fmt.Errorf("tailor: encoding the prompt: %w", err)
	}

	names := slices.Concat(in.Job.SkillsRequired, in.Job.SkillsNiceToHave)
	for _, l := range in.Job.Languages {
		names = append(names, l.Code)
	}

	return "<input>\n" + string(raw) + "\n</input>", names, nil
}

func promptCVOf(cv CVContent) promptCV {
	out := promptCV{Roles: []promptRole{}, Education: []promptEdu{}, Certifications: []promptCert{}}

	if cv.Summary != "" {
		out.Summary = &promptSummary{Origin: "summary", Text: cv.Summary}
	}

	for i, r := range cv.Roles {
		pr := promptRole{
			Origin: fmt.Sprintf("roles[%d]", i), Title: r.Title, Company: r.Company, StartYear: r.StartYear,
			DurationMonths: r.DurationMonths, Bullets: []promptBullet{},
		}
		for j, b := range r.Bullets {
			pr.Bullets = append(pr.Bullets, promptBullet{Origin: fmt.Sprintf("roles[%d].bullets[%d]", i, j), Text: b})
		}

		out.Roles = append(out.Roles, pr)
	}

	for i, e := range cv.Education {
		out.Education = append(out.Education,
			promptEdu{Origin: fmt.Sprintf("education[%d]", i), Degree: e.Degree, Field: e.Field, Year: e.Year})
	}

	for i, c := range cv.Certifications {
		out.Certifications = append(out.Certifications,
			promptCert{Origin: fmt.Sprintf("certifications[%d]", i), Name: c.Name, Year: c.Year})
	}

	return out
}

// promptJobOf is the job's title and parsed features: skill names (the taxonomy's own canonical names), seniority and
// languages. Nothing else of the posting.
func promptJobOf(job jobs.Item) promptJob {
	f := job.Features
	out := promptJob{
		Title: cut(strings.TrimSpace(job.Title), maxTitleRunes), SkillsRequired: []string{},
		SkillsNiceToHave: []string{}, Languages: []promptLang{},
	}

	if f.Seniority.Value != "" && f.Seniority.Value != "unknown" {
		out.Seniority = f.Seniority.Value
	}

	for _, s := range f.Skills.Required {
		out.SkillsRequired = append(out.SkillsRequired, s.Value)
	}

	for _, s := range f.Skills.NiceToHave {
		out.SkillsNiceToHave = append(out.SkillsNiceToHave, s.Value)
	}

	for _, l := range f.Languages {
		out.Languages = append(out.Languages, promptLang{Code: l.Lang, Level: l.Level, Required: l.Required})
	}

	return out
}

// filterRequirements keeps the answer's uncovered requirements that are a requirement name of the job input (compared
// without case), once each, and cuts them to the limits of the contract. Anything else the model wrote is dropped.
func filterRequirements(answer, names []string) []string {
	out := []string{}

	for _, a := range answer {
		a = strings.TrimSpace(a)
		i := slices.IndexFunc(names, func(n string) bool { return strings.EqualFold(n, a) })

		if i < 0 || slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, a) }) {
			continue
		}

		if utf8.RuneCountInString(names[i]) <= maxRequirement && len(out) < maxRequirements {
			out = append(out, names[i])
		}
	}

	return out
}
