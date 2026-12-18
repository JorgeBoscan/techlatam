package tailor

import (
	"regexp"
	"strconv"
)

// SchemaVersion is the schema of the stored and of the tailored CV content.
const SchemaVersion = "cv_content.v1"

// The cv_content.v1 limits Check cuts the AI's text to (schemas/cv_content.v1.json).
const (
	maxSummary     = 1000
	maxBullet      = 300
	maxDescription = 300
	maxChanges     = 100
	// The contract's limits of uncovered_requirements.
	maxRequirements = 30
	maxRequirement  = 100
	confirmMark     = " [confirm]"
)

// Change kinds. The model gives the first four; `confirm` is only ever added by Check, for text the model marked
// unsupported.
const (
	KindSummary   = "summary"
	KindRewritten = "rewritten"
	KindReordered = "reordered"
	KindRemoved   = "removed"
	KindConfirm   = "confirm"
)

// confirmNote is the description of a `confirm` change Check adds; the page words it in the person's language by kind.
const confirmNote = "The CV does not back this wording up; check it before you use it."

var (
	roleOrigin   = regexp.MustCompile(`^roles\[(\d{1,3})\](?:\.bullets\[(\d{1,3})\])?$`)
	eduOrigin    = regexp.MustCompile(`^education\[(\d{1,3})\]$`)
	certOrigin   = regexp.MustCompile(`^certifications\[(\d{1,3})\]$`)
	changeKindOK = map[string]bool{KindSummary: true, KindRewritten: true, KindReordered: true, KindRemoved: true}
)

// The cv_content.v1 shape. Decoding stored content into these types drops every field the schema does not have.
type (
	// CVContent is cv_content.v1: CV content with no personal field.
	CVContent struct {
		Schema         string          `json:"schema"`
		Summary        string          `json:"summary,omitempty"`
		Roles          []Role          `json:"roles,omitempty"`
		Education      []Education     `json:"education,omitempty"`
		Certifications []Certification `json:"certifications,omitempty"`
	}
	// Role is one job held. Everything but Bullets is a structural fact.
	Role struct {
		Title          string   `json:"title,omitempty"`
		Company        string   `json:"company,omitempty"`
		Industry       string   `json:"industry,omitempty"`
		CompanySize    string   `json:"company_size,omitempty"`
		StartYear      *int     `json:"start_year,omitempty"`
		DurationMonths *int     `json:"duration_months,omitempty"`
		Bullets        []string `json:"bullets,omitempty"`
	}
	// Education is one degree.
	Education struct {
		Degree string `json:"degree,omitempty"`
		Field  string `json:"field,omitempty"`
		Year   *int   `json:"year,omitempty"`
	}
	// Certification is one certificate.
	Certification struct {
		Name string `json:"name,omitempty"`
		Year *int   `json:"year,omitempty"`
	}
)

// The model's answer (schemas/tailoring_answer.v1.json). Every item names the original item it comes from.
type (
	// Answer is what the model returns before the trace-back check.
	Answer struct {
		Summary               AnswerSummary `json:"summary"`
		Roles                 []AnswerRole  `json:"roles"`
		Education             []AnswerRef   `json:"education"`
		Certifications        []AnswerRef   `json:"certifications"`
		Changes               []Change      `json:"changes"`
		UncoveredRequirements []string      `json:"uncovered_requirements"`
	}
	// AnswerSummary is the tailored summary and the original item it comes from.
	AnswerSummary struct {
		Text        string `json:"text"`
		Origin      string `json:"origin"`
		Unsupported bool   `json:"unsupported"`
	}
	// AnswerRole is a kept role (by origin) and its tailored bullets.
	AnswerRole struct {
		Origin  string         `json:"origin"`
		Bullets []AnswerBullet `json:"bullets"`
	}
	// AnswerBullet is one tailored bullet and the original bullet it comes from.
	AnswerBullet struct {
		Text        string `json:"text"`
		Origin      string `json:"origin"`
		Unsupported bool   `json:"unsupported"`
	}
	// AnswerRef keeps one education or certification item, by origin.
	AnswerRef struct {
		Origin string `json:"origin"`
	}
	// Change is one thing that differs from the original, with the original item it concerns.
	Change struct {
		Origin      string `json:"origin"`
		Kind        string `json:"kind"`
		Description string `json:"description"`
	}
)

// indexes reads the numbers an origin path holds: the role, then the bullet. Nil when the path is not of that form.
func indexes(re *regexp.Regexp, origin string) []int {
	m := re.FindStringSubmatch(origin)
	if m == nil {
		return nil
	}

	var out []int

	for _, g := range m[1:] {
		if g == "" {
			break
		}

		n, err := strconv.Atoi(g)
		if err != nil {
			return nil
		}

		out = append(out, n)
	}

	return out
}

// exists says whether origin names an item of the original content.
func (c CVContent) exists(origin string) bool {
	if origin == "summary" {
		return c.Summary != ""
	}

	if ix := indexes(roleOrigin, origin); ix != nil {
		return ix[0] < len(c.Roles) && (len(ix) == 1 || ix[1] < len(c.Roles[ix[0]].Bullets))
	}

	if ix := indexes(eduOrigin, origin); ix != nil {
		return ix[0] < len(c.Education)
	}

	if ix := indexes(certOrigin, origin); ix != nil {
		return ix[0] < len(c.Certifications)
	}

	return false
}
