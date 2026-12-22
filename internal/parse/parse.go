package parse

import (
	"regexp"
	"strings"
)

const (
	unknown   = "unknown"
	originAPI = "api"

	remote = "remote"
	hybrid = "hybrid"
	onsite = "onsite"

	empContract   = "contract"
	empInternship = "internship"
	empTemporary  = "temporary"
)

// brackets finds the text inside round or square brackets, without nesting.
var brackets = regexp.MustCompile(`\(([^()]*)\)|\[([^\[\]]*)\]`)

// sourceWorkModes maps the work mode a source sends (lower case) to ours.
// Anything else, including "unspecified", falls to the text rules.
var sourceWorkModes = map[string]string{
	"remote":       remote,
	"remote_local": remote,
	"fully_remote": remote,
	"no_remote":    onsite,
	"hybrid":       hybrid,
	"onsite":       onsite,
	"on-site":      onsite,
}

// sourceEmploymentTypes maps the employment type a source sends (lower case,
// "_" and "-" read as a space) to ours. Anything else falls to the text rules.
var sourceEmploymentTypes = map[string]string{
	"full time":  "full_time",
	"fulltime":   "full_time",
	"part time":  "part_time",
	"parttime":   "part_time",
	"contract":   empContract,
	"contractor": empContract,
	"freelance":  empContract,
	"intern":     empInternship,
	"internship": empInternship,
	"temporary":  empTemporary,
	"temp":       empTemporary,
	"seasonal":   empTemporary,
}

var employmentSeparators = strings.NewReplacer("_", " ", "-", " ")

// Input is one job as the parser sees it. Text is the full plain text,
// already including any extra text a source sent. Locations are the places as
// sent; the parser reads a work-mode word from them, in brackets first.
type Input struct {
	Title    string
	Text     string
	WorkMode string
	// Department is the source's own department or category (RawJob Facts.Department). Role-family rules read it
	// before the title.
	Department string
	// EmploymentType is the source's own value (RawJob Facts.EmploymentType); a mapped one wins over the text rules.
	EmploymentType string
	Locations      []string
	Salary         *SalaryFact
	// Settings are the choices of the job's site or company; nil means none.
	Settings *Settings
}

// Settings are the work-type choices of one job site or company (FR-006). The
// values are modes (remote, hybrid, onsite); the code only looks them up.
type Settings struct {
	// WorkModeMap maps a value the source sends to a mode. A key matches the
	// source's value exactly after both are trimmed and case-folded.
	WorkModeMap map[string]string
	// DefaultWorkMode is the mode of a value the source sent that no map names.
	DefaultWorkMode string
}

// SalaryFact is the salary a source sent, unchanged. It has the same fields as
// source.Salary, so a conversion between them compiles.
type SalaryFact struct {
	Min, Max *float64
	Currency string
	Interval string
}

// Field is one text feature: a value and where it came from. Origin is empty
// (and left out of the JSON) when the value is unknown.
type Field struct {
	Value  string `json:"value"`
	Origin string `json:"origin,omitempty"`
	// Years is for a skill only: the years of experience in it the text asks for, 1 to 40. It is 0 (and left out of
	// the JSON) when the text states none, or when two phrases state different numbers.
	Years int `json:"years,omitempty"`
}

// Salary is the published salary. Missing parts are null or "unknown". Origin
// is "api" when min or max is known, and empty otherwise.
type Salary struct {
	Min      *float64 `json:"min"`
	Max      *float64 `json:"max"`
	Currency string   `json:"currency"`
	Period   string   `json:"period"`
	Basis    string   `json:"basis"`
	Origin   string   `json:"origin,omitempty"`
}

// RedFlag names a matched phrase by rule id and language, never by its text.
type RedFlag struct {
	ID   string `json:"id"`
	Lang string `json:"lang"`
}

// Features is stored as job_features.features_json (schemas/job_features.v1.json). Parse always fills every part:
// an unknown one is "unknown" or an empty list, never nil. TZWindow and Authorization are requirements the text
// states; the eligibility carries them too (geo.Input).
type Features struct {
	WorkMode       Field       `json:"work_mode"`
	Seniority      Field       `json:"seniority"`
	Salary         Salary      `json:"salary"`
	RedFlags       []RedFlag   `json:"red_flags"`
	Skills         Skills      `json:"skills"`
	Languages      []Language  `json:"languages"`
	HiringModel    HiringModel `json:"hiring_model"`
	EmploymentType Field       `json:"employment_type"`
	RoleFamily     Field       `json:"role_family"`
	TZWindow       *TZWindow   `json:"tz_window,omitempty"`
	Authorization  []string    `json:"authorization,omitempty"`
}

// document is the title and the text of one job, each with its folded copy.
type document struct {
	hidden
	title, text haystack
}

// SeniorityFromTitle is true when a rule read the seniority: the rules read the title only (ARCHITECTURE §7).
func (f Features) SeniorityFromTitle() bool { return strings.HasPrefix(f.Seniority.Origin, "rule:") }

// Parse reads the features of one job. It is pure and safe for concurrent use.
func (p *Parser) Parse(in Input) Features {
	doc := newDocument(in)
	return Features{
		WorkMode:       p.workMode(in, doc),
		Seniority:      p.seniority(doc.title),
		Salary:         parseSalary(in.Salary),
		RedFlags:       p.redFlags(doc),
		Skills:         p.skills(doc),
		Languages:      p.languages(doc),
		HiringModel:    p.hiringModel(doc),
		EmploymentType: p.employmentType(in, doc),
		RoleFamily:     p.roleFamily(in, doc.title),
		TZWindow:       p.tzWindow(doc),
		Authorization:  p.authorization(doc),
	}
}

func newDocument(in Input) document {
	return document{title: newHaystack(in.Title), text: newHaystack(in.Text)}
}

// matchesAny reports whether the pattern matches the title or the text.
func (d document) matchesAny(p pattern) bool {
	return p.matches(d.title) || p.matches(d.text)
}

// workMode: the source field wins; then a work-mode word in brackets in a
// location ("Chile (Hybrid)"); then one step over the locations as a whole
// ("Remote, Chile") and the text rules, so a location that says remote and a
// text that says hybrid are a conflict (FR-006). In each step two different
// outputs are a conflict, so unknown.
func (p *Parser) workMode(in Input, doc document) Field {
	sent := strings.ToLower(strings.TrimSpace(in.WorkMode))
	if mode, ok := in.Settings.modeFor(sent); ok {
		return Field{Value: mode, Origin: originAPI}
	}
	if mode, ok := sourceWorkModes[sent]; ok {
		return Field{Value: mode, Origin: originAPI}
	}
	if sent != "" && in.Settings != nil && in.Settings.DefaultWorkMode != "" {
		return Field{Value: in.Settings.DefaultWorkMode, Origin: "rule:default_work_mode"}
	}
	if f, found := p.modeFrom(bracketTexts(in.Locations)...); found {
		return f
	}
	f, _ := p.modeFrom(append(locationTexts(in.Locations), doc.title, doc.text)...)
	return f
}

// modeFor looks the folded value the source sent up in the site's own map. A
// nil Settings has none.
func (s *Settings) modeFor(sent string) (string, bool) {
	if s == nil || sent == "" {
		return "", false
	}
	for key, mode := range s.WorkModeMap {
		if strings.ToLower(strings.TrimSpace(key)) == sent {
			return mode, true
		}
	}
	return "", false
}

// modeFrom applies the work-mode rules to the texts. found is false when no rule
// matched; a conflict is found, with the value unknown.
func (p *Parser) modeFrom(texts ...haystack) (f Field, found bool) {
	return pick(matching(p.ruleSet().workModeRules, texts...))
}

// bracketTexts is the text inside the brackets of the locations; text outside
// a bracket is left out.
func bracketTexts(locations []string) []haystack {
	var out []haystack
	for _, loc := range locations {
		for _, m := range brackets.FindAllString(loc, -1) {
			out = append(out, newHaystack(m[1:len(m)-1]))
		}
	}
	return out
}

// locationTexts is each location string as sent.
func locationTexts(locations []string) []haystack {
	out := make([]haystack, 0, len(locations))
	for _, loc := range locations {
		out = append(out, newHaystack(loc))
	}
	return out
}

// seniority reads the title only. The match that starts earliest wins; rules
// starting at the same place with different outputs are a conflict, and equal
// outputs use the first of those rules in the file.
func (p *Parser) seniority(title haystack) Field {
	best := -1
	var winner rule
	conflict := false
	for _, r := range p.ruleSet().seniorityRules {
		at := r.pat.index(title)
		switch {
		case at < 0:
		case best == -1 || at < best:
			best, winner, conflict = at, r, false
		case at == best && r.output != winner.output:
			conflict = true
		}
	}
	if best == -1 || conflict {
		return Field{Value: unknown}
	}
	return Field{Value: winner.output, Origin: "rule:" + winner.id}
}

// redFlags finds every flag in the title or the text, in every language. The
// flags are already sorted by id and free of duplicates.
func (p *Parser) redFlags(doc document) []RedFlag {
	found := []RedFlag{}
	for _, f := range p.ruleSet().flags {
		if doc.matchesAny(f.pat) {
			found = append(found, RedFlag{ID: f.id, Lang: f.lang})
		}
	}
	return found
}
