package main

import "testing"

func yearsJob(text string, years map[string]int) job {
	return job{
		Lang: "en", Title: "x", Text: text,
		Expect: expectation{WorkMode: unknownValue, Seniority: unknownValue, Skills: skillsLabel{
			Required: []string{"Go"}, Years: years,
		}},
	}
}

// A job counts for skill_years when its label or its answer has years; it is right when every skill and number match.
func TestReport_SkillYearsScoresSkillAndNumber(t *testing.T) {
	jobs := []job{
		yearsJob("5 years of Go", map[string]int{"Go": 5}),                     // right
		yearsJob("3 years of Go", map[string]int{"Go": 5}),                     // wrong number
		yearsJob("Go", map[string]int{"Go": 5}),                                // label has years, answer none
		yearsJob("2 years of Go", nil),                                         // answer has years, label none
		yearsJob("Go", nil),                                                    // neither: not counted
		yearsJob("Go", map[string]int{}),                                       // neither: not counted
		yearsJob("5 years of Go. 3 years of Go", map[string]int{"Go": 5}),      // conflict: unknown, wrong
		yearsJob("5 years of Go. 5 years in Go", map[string]int{"Go": 5}),      // right
		yearsJob("5 years of Go", map[string]int{"Go": 5, "Rust": 2}),          // a skill missing
		yearsJob("5 years of Go and 2 years in Rust", map[string]int{"Go": 5}), // Rust has years the label does not
	}
	got := smallReport(t, jobs, lookup(nil)).Features.SkillYears
	if a := accuracy(t, got); a != 2.0/8 {
		t.Errorf("accuracy = %v, want 2/8", a)
	}
	if got.UnknownShare == nil || *got.UnknownShare != 2.0/8 {
		t.Errorf("unknown share = %v, want 2/8", got.UnknownShare)
	}
}

func TestReport_SkillYearsIsNullWithNoYears(t *testing.T) {
	if got := smallReport(t, []job{yearsJob("Go", nil)}, lookup(nil)).Features.SkillYears; got.Accuracy != nil {
		t.Errorf("accuracy = %v, want null", *got.Accuracy)
	}
}

// The test set has years in every language, and the sample rules read them all.
func TestTestSet_SkillYearsInEveryLanguage(t *testing.T) {
	seen := map[string]bool{}
	for _, j := range testJobs(t) {
		if len(j.Expect.Skills.Years) > 0 {
			seen[j.Lang] = true
		}
	}
	for _, lang := range []string{"en", "es", "pt"} {
		if !seen[lang] {
			t.Errorf("no job with years in %s", lang)
		}
	}
	if got := accuracy(t, reportFor(t, sampleData, lookup(nil)).Features.SkillYears); got != 1 {
		t.Errorf("skill_years accuracy = %v, want 1", got)
	}
}

func TestReport_DeletingASkillYearsRuleLowersItsField(t *testing.T) {
	base := reportFor(t, sampleData, lookup(nil))
	dir := copyData(t)
	edit(t, dir, "parsing/rules.yaml", "[ \\\\t]+years?[ \\\\t]+", "[ \\\\t]+yearz?[ \\\\t]+")
	after := reportFor(t, dir, lookup(nil))
	if accuracy(t, after.Features.SkillYears) >= accuracy(t, base.Features.SkillYears) {
		t.Error("accuracy did not fall after the rule was broken")
	}
}
