package main

import (
	"fmt"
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
	s.scoreYears(f, e)
	s.langFacts.add(slices.Equal(languageKeys(f.Languages), e.languageKeys()), len(f.Languages) == 0)
	h := f.HiringModel
	s.hiring.add(
		h == e.hiring(f.HiringModel.Origin),
		h.Engagement == unknownValue && !h.EOR && h.PayCurrency == unknownValue,
	)
	s.employment.add(f.EmploymentType.Value == orUnknown(e.EmploymentType), f.EmploymentType.Value == unknownValue)
	s.roleFamily.add(f.RoleFamily.Value == orUnknown(e.RoleFamily), f.RoleFamily.Value == unknownValue)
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

// scoreYears scores the years asked per skill. A job counts only when its label or its answer has years, so a
// report with no such job says null, and a number the parser invents costs accuracy.
func (s *scorer) scoreYears(f parse.Features, e expectation) {
	got, want := yearKeys(f.Skills.Required, f.Skills.NiceToHave), e.yearKeys()
	if len(got) > 0 || len(want) > 0 {
		s.skillYears.add(slices.Equal(got, want), len(got) == 0)
	}
}

// yearKeys is "skill=years" for every skill with years, sorted. It holds skill names and numbers only.
func yearKeys(lists ...[]parse.Field) []string {
	keys := []string{}
	for _, fields := range lists {
		for _, f := range fields {
			if f.Years > 0 {
				keys = append(keys, fmt.Sprintf("%s=%d", f.Value, f.Years))
			}
		}
	}
	return sorted(keys)
}

func (e expectation) yearKeys() []string {
	keys := make([]string, 0, len(e.Skills.Years))
	for skill, years := range e.Skills.Years {
		keys = append(keys, fmt.Sprintf("%s=%d", skill, years))
	}
	return sorted(keys)
}
