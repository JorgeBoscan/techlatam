package parse

import (
	"maps"
	"slices"
	"strings"
)

// Skills are the skills a job names: required ones, and nice-to-have ones (after the job's optional-skills
// marker). A skill is in one list only. Both are never nil.
type Skills struct {
	Required   []Field `json:"required"`
	NiceToHave []Field `json:"nice_to_have"`
}

// Language is a language a job asks for. Level is a CEFR level, empty (and left out) when the posting does not
// state one, or when its rules disagree.
type Language struct {
	Lang     string `json:"lang"`
	Level    string `json:"level,omitempty"`
	Required bool   `json:"required"`
	Origin   string `json:"origin"`
}

// HiringModel is how a person is hired and paid. Engagement and PayCurrency are "unknown" when not stated or when
// rules disagree. Origin is the rule behind the first known part (engagement, then employer of record, then pay
// currency); it is empty when all three are unknown.
type HiringModel struct {
	Engagement  string `json:"engagement"`
	EOR         bool   `json:"eor"`
	PayCurrency string `json:"pay_currency"`
	Origin      string `json:"origin,omitempty"`
}

// TZWindow is the range of UTC offsets, in hours, a job asks its worker to overlap with.
type TZWindow struct {
	MinUTCOffset float64 `json:"min_utc_offset"`
	MaxUTCOffset float64 `json:"max_utc_offset"`
}

// matching is the rules whose pattern matches any of the texts, in file order.
func matching(rules []rule, texts ...haystack) []rule {
	var out []rule
	for _, r := range rules {
		if slices.ContainsFunc(texts, r.pat.matches) {
			out = append(out, r)
		}
	}
	return out
}

// pick is the one output the matched rules give, with the first of those rules as its origin; unknown when they
// give none or disagree. found is false only when no rule matched.
func pick(matched []rule) (f Field, found bool) {
	if len(matched) == 0 {
		return Field{Value: unknown}, false
	}
	for _, r := range matched[1:] {
		if r.output != matched[0].output {
			return Field{Value: unknown}, true
		}
	}
	return Field{Value: matched[0].output, Origin: "rule:" + matched[0].id}, true
}

// kind is the rules of one kind that match the title or the text.
func (p *Parser) kind(name string, doc document) []rule {
	return matching(p.ruleSet().kinds[name], doc.title, doc.text)
}

func (p *Parser) employmentType(in Input, doc document) Field {
	sent := strings.ToLower(strings.TrimSpace(employmentSeparators.Replace(in.EmploymentType)))
	if v, ok := sourceEmploymentTypes[sent]; ok {
		return Field{Value: v, Origin: originAPI}
	}
	f, _ := pick(p.kind(kindEmployment, doc))
	return f
}

// languages gives one entry per language, sorted by language. The level is the one every matching rule that states
// a level agrees on; a language is required when any matching rule says so.
func (p *Parser) languages(doc document) []Language {
	byLang := map[string][]rule{}
	for _, r := range p.kind(kindLanguage, doc) {
		byLang[r.output] = append(byLang[r.output], r)
	}
	out := make([]Language, 0, len(byLang))
	for _, lang := range slices.Sorted(maps.Keys(byLang)) {
		rules := byLang[lang]
		out = append(out, Language{
			Lang: lang, Level: sharedLevel(rules), Origin: "rule:" + rules[0].id,
			Required: slices.ContainsFunc(rules, func(r rule) bool { return r.required }),
		})
	}
	return out
}

func sharedLevel(rules []rule) string {
	level := ""
	for _, r := range rules {
		switch {
		case r.level == "":
		case level == "":
			level = r.level
		case level != r.level:
			return ""
		}
	}
	return level
}

// hiringModel: two engagements, or two pay currencies, are a conflict and give unknown; the employer of record is
// true when any eor rule matches.
func (p *Parser) hiringModel(doc document) HiringModel {
	h := HiringModel{Engagement: unknown, PayCurrency: unknown}
	if f, _ := pick(p.kind(kindHiring, doc)); f.Origin != "" {
		h.Engagement, h.Origin = f.Value, f.Origin
	}
	if eor := p.kind(kindEOR, doc); len(eor) > 0 {
		h.EOR = true
		if h.Origin == "" {
			h.Origin = "rule:" + eor[0].id
		}
	}
	if f, _ := pick(p.kind(kindCurrency, doc)); f.Origin != "" {
		h.PayCurrency = f.Value
		if h.Origin == "" {
			h.Origin = f.Origin
		}
	}
	return h
}

// tzWindow is the overlap of every window the text states, nil when it states none or they do not overlap
// (unknown, never guessed).
func (p *Parser) tzWindow(doc document) *TZWindow {
	rules := p.kind(kindTZWindow, doc)
	if len(rules) == 0 {
		return nil
	}
	w := TZWindow{MinUTCOffset: rules[0].min, MaxUTCOffset: rules[0].max}
	for _, r := range rules[1:] {
		w.MinUTCOffset, w.MaxUTCOffset = max(w.MinUTCOffset, r.min), min(w.MaxUTCOffset, r.max)
	}
	if w.MinUTCOffset > w.MaxUTCOffset {
		return nil
	}
	return &w
}

// authorization is the countries the text asks work authorization for: sorted, unique, nil when none.
func (p *Parser) authorization(doc document) []string {
	rules := p.kind(kindAuth, doc)
	out := make([]string, 0, len(rules))
	for _, r := range rules {
		out = append(out, r.output)
	}
	slices.Sort(out)
	return slices.Compact(out)
}
