package main

import (
	"slices"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// scoreFacts scores what a job says about its skills, languages, hiring and requirements against the label. A part
// the label leaves out is "nothing stated": an empty list or unknown.
func (s *scorer) scoreFacts(o outcome, e expectation) {
	f, r := o.features, o.result.Eligibility
	s.skills.add(slices.Equal(skillNames(f.Skills.Required), sorted(e.Skills.Required)), len(f.Skills.Required) == 0)
	s.niceToHave.add(
		slices.Equal(skillNames(f.Skills.NiceToHave), sorted(e.Skills.NiceToHave)), len(f.Skills.NiceToHave) == 0)
	s.langFacts.add(slices.Equal(languageKeys(f.Languages), e.languageKeys()), len(f.Languages) == 0)
	h := f.HiringModel
	s.hiring.add(
		h == e.hiring(f.HiringModel.Origin),
		h.Engagement == unknownValue && !h.EOR && h.PayCurrency == unknownValue,
	)
	s.employment.add(f.EmploymentType.Value == orUnknown(e.EmploymentType), f.EmploymentType.Value == unknownValue)
	s.tz.add(sameWindow(r.TZWindow, e.TZWindow), r.TZWindow == nil)
	s.authorization.add(
		slices.Equal(r.AuthorizationRequired, sorted(e.Authorization)),
		len(r.AuthorizationRequired) == 0,
	)
}

func skillNames(fields []parse.Field) []string {
	names := make([]string, 0, len(fields))
	for _, f := range fields {
		names = append(names, f.Value)
	}
	return sorted(names)
}

// languageKeys is one text per language (code, level, required), sorted.
func languageKeys(langs []parse.Language) []string {
	keys := make([]string, 0, len(langs))
	for _, l := range langs {
		keys = append(keys, languageKey(l.Lang, l.Level, l.Required))
	}
	return sorted(keys)
}

func languageKey(lang, level string, required bool) string {
	if required {
		return lang + "/" + level + "/required"
	}
	return lang + "/" + level
}

func (e expectation) languageKeys() []string {
	keys := make([]string, 0, len(e.Languages))
	for _, l := range e.Languages {
		keys = append(keys, languageKey(l.Lang, l.Level, l.Required == nil || *l.Required))
	}
	return sorted(keys)
}

// hiring is the label in the parser's shape. The origin is not scored, so it is copied from the answer.
func (e expectation) hiring(origin string) parse.HiringModel {
	return parse.HiringModel{
		Engagement: orUnknown(e.HiringModel.Engagement), EOR: e.HiringModel.EOR,
		PayCurrency: orUnknown(e.HiringModel.PayCurrency), Origin: origin,
	}
}

func orUnknown(s string) string {
	if s == "" {
		return unknownValue
	}
	return s
}

// sameWindow is true when both are absent, or both hold the same offsets.
func sameWindow(got *geo.TZWindow, want *tzLabel) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	return got.MinUTCOffset == want.Min && got.MaxUTCOffset == want.Max
}
