// Package applykit builds a job's Apply kit (F13): the official link, what the person meets, what is missing or
// to confirm, the source's application questions and a short checklist. It is computed from the ranked job on
// each request and stored nowhere. Nothing here calls a source: techlatam never submits an application.
package applykit

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// Kinds of a kit item.
const (
	KindSkill       = "skill"
	KindSeniority   = "seniority"
	KindLanguage    = "language"
	KindEligibility = "eligibility"
)

// maxLabelRunes bounds an item label; the labels come from our vocabulary and the parsed facts, never free text.
const maxLabelRunes = 100

// maxValueRunes is the contract's maxLength for a line's value (KitItem.value in api/openapi.yaml).
const maxValueRunes = 64

// Item is one line of the kit.
type Item struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	// Value and Level are the line's canonical vocabulary for the website to localize: a seniority value, a language
	// code and its level, or an eligibility code. Never job text. Not in the MCP output, which keeps the English label.
	Value string `json:"-"`
	Level string `json:"-"`
}

// Kit is the Apply kit. Job is the ranked job the kit was built from (the transports render it, with its
// source). Every list is non-nil.
type Kit struct {
	Job         jobs.Item       `json:"-"`
	OfficialURL string          `json:"official_url"`
	Meets       []Item          `json:"meets"`
	ToConfirm   []Item          `json:"to_confirm"`
	Questions   []jobs.Question `json:"questions"`
	Checklist   []string        `json:"checklist"`
}

// JobReader is the job read the kit starts from. *jobs.Service implements it.
type JobReader interface {
	Get(ctx context.Context, userID, jobID uuid.UUID, locale string) (jobs.Item, error)
}

// GlobalSource gives the active settings' global block. *settings.AuthSource implements it.
type GlobalSource interface {
	ActiveGlobal(ctx context.Context) (settings.Global, error)
}

// Service builds kits for the HTTP route and the MCP tool, so both give the same answer.
type Service struct {
	jobs     JobReader
	settings GlobalSource
}

// Build makes the kit of a ranked job. It is pure. A fact the analysis does not know produces no line, never a
// guess.
func Build(it jobs.Item, checklist []string) Kit {
	kit := Kit{
		Job: it, OfficialURL: officialURL(it.Source), Meets: []Item{}, ToConfirm: []Item{},
		Questions: it.Questions, Checklist: checklist,
	}

	if kit.Questions == nil {
		kit.Questions = []jobs.Question{}
	}

	if kit.Checklist == nil {
		kit.Checklist = []string{}
	}

	add := func(meets bool, item Item) {
		if meets {
			kit.Meets = append(kit.Meets, item)
		} else {
			kit.ToConfirm = append(kit.ToConfirm, item)
		}
	}

	addSkills(it, add)
	addSeniority(it, add)
	addLanguages(it, add)
	addEligibility(it, add)

	return kit
}

// officialURL is the url of the job's source object, "" when it cannot be read.
func officialURL(raw json.RawMessage) string {
	var src struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(raw, &src) != nil {
		return ""
	}

	return src.URL
}

// addSkills lists the job's required skills in the posting's order: the ones the analysis names as missing go to
// "to confirm", the rest are met. The analysis names at most ten missing skills, so when its counts do not add
// up some missing skill is unnamed and no skill is claimed as met.
func addSkills(it jobs.Item, add func(bool, Item)) {
	sk := it.Analysis.Skills
	if sk == nil {
		return
	}

	required := it.Features.Skills.Required
	missing := make(map[string]bool, len(sk.Missing))

	for _, m := range sk.Missing {
		missing[strings.ToLower(m)] = true
	}

	notMissing := len(required) - len(sk.Missing)
	complete := notMissing == sk.Matched // ponytail: a job with over ten missing skills lists only ten

	for _, f := range required {
		isMissing := missing[strings.ToLower(f.Value)]
		if isMissing || complete {
			add(!isMissing, Item{Kind: KindSkill, Label: clip(f.Value)})
		}
	}
}

// addSeniority adds the seniority line: met when the analysis says so, to confirm when it partly or not matches,
// nothing when the job's seniority or the match is unknown.
func addSeniority(it jobs.Item, add func(bool, Item)) {
	v, state := it.Features.Seniority.Value, componentState(it, match.KeySeniority)
	if v == "" || v == "unknown" || state == match.StateUnknown {
		return
	}

	add(
		state == match.StateYes,
		Item{
			Kind:  KindSeniority,
			Label: clip(cases.Title(language.English).String(v) + " level"),
			Value: clipTo(v, maxValueRunes),
		},
	)
}

// addLanguages adds a line for each language the posting requires, met or to confirm as the analysis says.
func addLanguages(it jobs.Item, add func(bool, Item)) {
	state := componentState(it, match.KeyLanguages)
	if state == match.StateUnknown {
		return
	}

	for _, l := range it.Features.Languages {
		if l.Required {
			add(
				state == match.StateYes,
				Item{Kind: KindLanguage, Label: languageLabel(l.Lang, l.Level), Value: l.Lang, Level: cefr(l.Level)},
			)
		}
	}
}

// componentState is the analysis state of a component; unknown when the analysis has none.
func componentState(it jobs.Item, key string) string {
	for _, c := range it.Analysis.Components {
		if c.Key == key {
			return c.State
		}
	}

	return match.StateUnknown
}

// addEligibility adds what the stored eligibility says, and a contractor arrangement to confirm.
func addEligibility(it jobs.Item, add func(bool, Item)) {
	switch it.Eligibility {
	case "eligible":
		add(true, Item{Kind: KindEligibility, Label: "Open to your location", Value: "eligible"})
	case "restricted":
		add(false, Item{Kind: KindEligibility, Label: "Location or work authorization to confirm", Value: "restricted"})
	}

	if it.Features.HiringModel.Engagement == "contractor" {
		add(false, Item{Kind: KindEligibility, Label: "Contractor arrangement", Value: "contractor"})
	}
}

// languageLabel is "English C1": the language's English name and the level the posting asks for.
func languageLabel(code, level string) string {
	name := strings.ToUpper(code)

	if tag, err := language.Parse(code); err == nil {
		if n := display.English.Languages().Name(tag); n != "" {
			name = n
		}
	}

	return clip(strings.TrimSpace(name + " " + cefr(level)))
}

// cefr is the level as shown: a CEFR level such as c1 in capitals, any other level (native) as the vocabulary has it.
func cefr(level string) string {
	if len(level) == 2 {
		return strings.ToUpper(level)
	}

	return level
}

func clip(s string) string { return clipTo(s, maxLabelRunes) }

func clipTo(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit])
	}

	return s
}

// NewService builds a Service.
func NewService(j JobReader, g GlobalSource) *Service { return &Service{jobs: j, settings: g} }

// Get returns the kit of one job for one user. whyLocale is the language of the job's analysis text and
// checklistLang the language of the checklist (en, es or pt; anything else gives en). A settings problem leaves
// the checklist empty rather than failing the kit.
func (s *Service) Get(ctx context.Context, userID, jobID uuid.UUID, whyLocale, checklistLang string) (Kit, error) {
	it, err := s.jobs.Get(ctx, userID, jobID, whyLocale)
	if err != nil {
		return Kit{}, err
	}

	var steps []string

	g, err := s.settings.ActiveGlobal(ctx)
	if err != nil {
		slog.WarnContext(ctx, "apply kit: the checklist could not be read", "err", err)
	} else {
		steps = g.Checklist(checklistLang)
	}

	return Build(it, steps), nil
}
