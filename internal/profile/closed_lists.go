package profile

import (
	_ "embed" // salary_periods.json
	"encoding/json"
	"regexp"
	"strings"
)

// Closed lists whose values the website's selects offer and ranking reads: one canonical spelling per value, applied on
// every profile write (Service.write), like CanonicalWorkMode (v0-36).

var (
	spaces         = regexp.MustCompile(`\s+`)
	slashSpaces    = regexp.MustCompile(`\s*/\s*`)
	salaryPeriods  map[string][]string
	periodSynonyms map[string]string

	//go:embed salary_periods.json
	salaryPeriodsJSON []byte
)

// periodSynonyms maps each synonym (lowercase, single spaces) to month, year or hour. It is input normalization of a
// profile field, like CanonicalWorkMode, not curated engine data (ARCHITECTURE §19): the list is data, in
// salary_periods.json, and migration 00023 repeats it in SQL (a test keeps the two equal).
func init() {
	if err := json.Unmarshal(salaryPeriodsJSON, &salaryPeriods); err != nil {
		panic("profile: salary_periods.json: " + err.Error())
	}

	periodSynonyms = map[string]string{}

	for canon, syns := range salaryPeriods {
		for _, s := range syns {
			periodSynonyms[s] = canon
		}
	}
}

// canonSpace trims, lowercases and collapses every run of whitespace to one space.
func canonSpace(s string) string {
	return spaces.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), " ")
}

// CanonicalSeniority is the form's value for a stored seniority: trimmed, lowercase, single spaces. "Lead / Staff"
// (the label of the Today filter, either order and any spacing) is staff. Any other value comes back as that
// only, never dropped.
func CanonicalSeniority(s string) string {
	s = slashSpaces.ReplaceAllString(canonSpace(s), "/")
	if s == "lead/staff" || s == "staff/lead" {
		return "staff"
	}

	return s
}

// CanonicalPeriod is month, year or hour for a stored salary period, whatever its case, spacing or wording in English,
// Spanish or Portuguese (salary_periods.json). Any other value comes back trimmed and lowercased only.
func CanonicalPeriod(s string) string {
	s = canonSpace(s)
	if c, ok := periodSynonyms[s]; ok {
		return c
	}

	return s
}
