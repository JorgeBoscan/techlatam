package match

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// inputsTotal is how many scorer inputs a job's data can settle: the six components.
const inputsTotal = 6

// confidence is the share of the scorer's inputs that are known for this job. With any of the full scorer's
// blocks (params.skills, params.languages, params.employment) it counts the six inputs: the profile's target
// titles, the job's skills, seniority, salary, required languages, and the work mode and employment type (half
// each). Without them it counts what it did before: work mode, seniority, salary and eligibility.
func (c *Config) confidence(ev evaluation) string {
	known := 0.0

	if c.Params.Skills != nil || c.Params.Languages != nil || c.Params.Employment != nil {
		for _, ok := range []bool{
			ev.role.state != StateUnknown, ev.skills.state != StateUnknown, ev.seniorityKnown,
			ev.salary.state != StateUnknown, ev.languages.state != StateUnknown,
		} {
			known += b2f(ok)
		}

		known += (b2f(ev.modeKnown) + b2f(ev.employmentKnown)) / 2 //nolint:mnd // two halves of one input
	} else {
		for _, ok := range []bool{ev.modeKnown, ev.seniorityKnown, ev.salary.state != StateUnknown, ev.eligKnown} {
			known += b2f(ok)
		}
	}

	share := known / inputsTotal

	switch {
	case share >= c.Params.Confidence.High:
		return ConfidenceHigh
	case share >= c.Params.Confidence.Medium:
		return ConfidenceMedium
	}

	return ConfidenceLow
}

func b2f(b bool) float64 {
	if b {
		return 1
	}

	return 0
}

// why builds the one-line reason from the templates. It uses counts and the profile's own terms; nothing from
// the job's text ever reaches it. The skills of a job come from the vocabulary's own labels.
func (c *Config) why(p Profile, ev evaluation) string {
	t := c.templates(p.Locale)

	var parts []string

	if ev.total > 0 {
		parts = append(parts, c.skillsLine(t, p.Locale, ev))
	}

	if ev.seniorityKnown {
		if ev.distance == 0 {
			level := term(t, "level_", p.Seniority, capitalize(p.Seniority))
			parts = append(parts, fill(t["seniority_ok"], "level", level))
		} else {
			parts = append(parts, fill(t["seniority_off"], "distance", strconv.Itoa(ev.distance)))
		}
	}

	if p.MinSalary != nil {
		parts = append(parts, t["salary_"+ev.salary.state])
	}

	if line := t[c.languagesTemplate(ev)]; line != "" {
		parts = append(parts, line)
	}

	if ev.modeTerm != "" && strings.TrimSpace(p.Country) != "" {
		mode := term(t, "mode_", strings.ToLower(ev.modeTerm), capitalize(ev.modeTerm))
		country := term(t, "country_", strings.ToUpper(p.Country), p.Country)
		parts = append(parts, fill(t["work_mode"], "mode", mode, "country", country))
	}

	return truncate(strings.Join(parts, " "), maxWhyRunes)
}

// skillsLine is "Matches N/M required skills (missing: A, B)." for a job's own skills list (skills_required),
// else the older "Matches N/M skills" line of the profile's skills.
func (c *Config) skillsLine(t map[string]string, locale string, ev evaluation) string {
	missing := ""

	if len(ev.missing) > 0 {
		names := strings.Join(ev.missing, ", ")
		if ev.fromJob {
			names = c.labels(ev.missing, locale)
		}

		missing = fill(t["missing"], "list", names)
	}

	template := t["skills"]
	if ev.fromJob && t["skills_required"] != "" {
		template = t["skills_required"]
	}

	return fill(template, "matched", strconv.Itoa(ev.matched), "total", strconv.Itoa(ev.total), "missing", missing)
}

// languagesTemplate is the key of the languages line: met, or below the required level. A job whose languages
// are unknown has none.
func (c *Config) languagesTemplate(ev evaluation) string {
	switch ev.languages.state {
	case StateYes:
		return "languages_ok"
	case StatePartial:
		return "languages_partial"
	}

	return ""
}

// filteredWhy names the filter that excluded a job, in plain words from the
// templates.
func (c *Config) filteredWhy(locale, reason string) string {
	t := c.templates(locale)

	return truncate(fill(t["filtered"], "reason", t["reason_"+reason]), maxWhyRunes)
}

// templates are the why templates of a locale; a locale the data does not cover gives English.
func (c *Config) templates(locale string) map[string]string {
	if t, ok := c.Why[locale]; ok {
		return t
	}

	return c.Why[englishLocale]
}

// term is the locale's own word for a value (level_senior, mode_remote, country_CL), or fallback when the
// data has none.
func term(t map[string]string, prefix, value, fallback string) string {
	if w := t[prefix+value]; w != "" {
		return w
	}

	return fallback
}

// fill replaces {name} placeholders. Pairs are name, value, name, value...
func fill(template string, pairs ...string) string {
	for i := 0; i+1 < len(pairs); i += 2 {
		template = strings.ReplaceAll(template, "{"+pairs[i]+"}", pairs[i+1])
	}

	return template
}

func capitalize(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}

	return string(unicode.ToUpper(r)) + s[size:]
}

// truncate cuts s to at most limit characters, at a word boundary when it can.
func truncate(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}

	cut := string([]rune(s)[:limit])
	if i := strings.LastIndexByte(cut, ' '); i > 0 {
		cut = cut[:i]
	}

	return strings.TrimRight(cut, " ,;:")
}
