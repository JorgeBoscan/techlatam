package settings

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	settingEnabled = "enabled"
	valueFalse     = "false"
)

// SkipInput is what Skip knows about one job. Zero values mean unknown. Whether
// the site or company is enabled is not here: Resolve folds it into Effective.
type SkipInput struct {
	ExternalID, Title, Description, Department, Language string
	PostedAt                                             time.Time // zero = no date
	WorkMode                                             string    // remote, hybrid, onsite or "" (unknown)
	Countries                                            []string  // ISO codes the job is open to; empty = unknown
}

// Reason is the one setting that skipped a job: stored as jobs.skip_reason
// (the settings set id is added by the store).
type Reason struct {
	Setting string `json:"setting"`
	Layer   Layer  `json:"layer"`
	Value   string `json:"value"`
}

type skipRule struct {
	name  string
	check func(e Effective, in SkipInput, now time.Time) *Reason
}

// skipRules is the order of research R-6; the first match is the reason.
// SkipOrder exposes the names so a test pins it.
func skipRules() []skipRule {
	return []skipRule{
		{settingEnabled, checkEnabled},
		{"exclude_job_ids", checkJobIDs},
		{"max_age_days", checkMaxAge},
		{"allowed_work_modes", checkWorkMode},
		{"supported_countries / excluded_countries", checkCountries},
		{"exclude_departments", func(e Effective, in SkipInput, _ time.Time) *Reason {
			return keywordReason("exclude_departments", e.ExcludeDepartments, in.Department)
		}},
		{"languages", checkLanguage},
		{"include_title_keywords", checkIncludeTitle},
		{"exclude_title_keywords", func(e Effective, in SkipInput, _ time.Time) *Reason {
			return keywordReason("exclude_title_keywords", e.ExcludeTitleKeywords, in.Title)
		}},
		{"exclude_description_keywords", func(e Effective, in SkipInput, _ time.Time) *Reason {
			return keywordReason("exclude_description_keywords", e.ExcludeDescriptionKeywords, in.Description)
		}},
	}
}

// SkipOrder lists the names of the skip rules in the order they are checked.
func SkipOrder() []string {
	out := make([]string, len(skipRules()))
	for i, r := range skipRules() {
		out[i] = r.name
	}
	return out
}

// Skip says why a job is skipped under e, or nil when it is not. It is pure:
// the same e, in and now always give the same answer. Red flags are not here;
// they are v0-03's "restricted" status, and skipping never changes eligibility.
func (e Effective) Skip(in SkipInput, now time.Time) *Reason {
	for _, r := range skipRules() {
		if got := r.check(e, in, now); got != nil {
			return got
		}
	}
	return nil
}

func checkEnabled(e Effective, _ SkipInput, _ time.Time) *Reason {
	if !e.IsEnabled() {
		return &Reason{settingEnabled, e.Enabled.Layer, valueFalse}
	}
	return nil
}

func checkJobIDs(e Effective, in SkipInput, _ time.Time) *Reason {
	if in.ExternalID == "" {
		return nil
	}
	for _, it := range e.ExcludeJobIDs.Items {
		if it.Value == in.ExternalID {
			return &Reason{"exclude_job_ids", it.Layer, it.Value}
		}
	}
	return nil
}

func checkMaxAge(e Effective, in SkipInput, now time.Time) *Reason {
	if !e.MaxAgeDays.Set || in.PostedAt.IsZero() {
		return nil
	}
	if now.Sub(in.PostedAt) > time.Duration(e.MaxAgeDays.Value)*24*time.Hour {
		return &Reason{"max_age_days", e.MaxAgeDays.Layer, strconv.Itoa(e.MaxAgeDays.Value)}
	}
	return nil
}

// checkWorkMode: an empty list restricts nothing, like an absent one.
func checkWorkMode(e Effective, in SkipInput, _ time.Time) *Reason {
	l := e.AllowedWorkModes
	if len(l.Items) == 0 || in.WorkMode == "" || hasValue(l, in.WorkMode) {
		return nil
	}
	return &Reason{"allowed_work_modes", l.Layer, in.WorkMode}
}

func checkLanguage(e Effective, in SkipInput, _ time.Time) *Reason {
	l := e.Languages
	if len(l.Items) == 0 || in.Language == "" || hasValue(l, in.Language) {
		return nil
	}
	return &Reason{"languages", l.Layer, in.Language}
}

func hasValue(l List[string], v string) bool {
	return slices.ContainsFunc(l.Items, func(it Item[string]) bool { return strings.EqualFold(it.Value, v) })
}

// checkCountries skips only when every country the job is open to is excluded
// or unsupported; the reason is the first of them. Unknown places never skip.
func checkCountries(e Effective, in SkipInput, _ time.Time) *Reason {
	if len(in.Countries) == 0 {
		return nil
	}
	var first *Reason
	for _, c := range in.Countries {
		r := countryReason(e, c)
		if r == nil {
			return nil
		}
		if first == nil {
			first = r
		}
	}
	return first
}

func countryReason(e Effective, code string) *Reason {
	for _, it := range e.ExcludedCountries.Items {
		if strings.EqualFold(it.Value, code) {
			return &Reason{"excluded_countries", it.Layer, it.Value}
		}
	}
	if len(e.SupportedCountries.Items) > 0 && !hasValue(e.SupportedCountries, code) {
		return &Reason{"supported_countries", e.SupportedCountries.Layer, code}
	}
	return nil
}

func checkIncludeTitle(e Effective, in SkipInput, _ time.Time) *Reason {
	l := e.IncludeTitleKeywords
	if len(l.Items) == 0 || firstKeyword(l, in.Title) != nil {
		return nil
	}
	return &Reason{"include_title_keywords", l.Layer, ""}
}

func keywordReason(setting string, l List[string], text string) *Reason {
	if it := firstKeyword(l, text); it != nil {
		return &Reason{setting, it.Layer, it.Value}
	}
	return nil
}

// firstKeyword is the first item of l that matches text. The text is folded
// once per call; the list is small, so its items are folded as they are tried.
func firstKeyword(l List[string], text string) *Item[string] {
	folded := fold(text)
	for i := range l.Items {
		if wordIn(fold(l.Items[i].Value), folded) {
			return &l.Items[i]
		}
	}
	return nil
}
