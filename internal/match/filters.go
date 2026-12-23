package match

import (
	"slices"
	"strings"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// Filter keys: the value of Analysis.Excluded and the suffix of the "why"
// template that names the reason.
const (
	FilterClosed          = "closed"
	FilterDiscarded       = "discarded"
	FilterEligibility     = "eligibility"
	FilterWorkMode        = "work_mode"
	FilterSalary          = "salary"
	FilterSeniority       = "seniority"
	FilterExcludedKeyword = "excluded_keyword"
	FilterLanguage        = "language"
	FilterEmploymentType  = "employment_type"
	unknownValue          = "unknown"
)

// excluded returns the key of the first filter that removes the job, or "". The
// order is fixed. A value that is unknown never excludes, with one exception the maintainer set for the feed
// (v0-33): an unknown eligibility when the profile has a country, because the job is not known to be open to the
// user. An unknown work mode never excludes, also for a Remote-only profile.
func (c *Config) excluded(p Profile, j Job, txt text, ev evaluation) string {
	steps := []struct {
		hit bool
		key string
	}{
		{j.Closed, FilterClosed},
		{j.Discarded, FilterDiscarded},
		{closedToCountry(p, j.Eligibility), FilterEligibility},
		{ev.modeKnown && len(p.WorkModes) > 0 && ev.modeTerm == "", FilterWorkMode},
		{ev.employmentExcluded, FilterEmploymentType},
		{ev.languageMissing, FilterLanguage},
		{ev.salary.state == StateNo, FilterSalary},
		{ev.seniorityKnown && ev.distance > c.Params.SeniorityMaxDistance, FilterSeniority},
		{hasExcludedKeyword(p, txt), FilterExcludedKeyword},
	}

	for _, s := range steps {
		if s.hit {
			return s.key
		}
	}

	return ""
}

// closedToCountry says whether the job is not open to the profile's country: restricted for everyone, eligible only
// in other countries, or (for a profile with a country) unknown. A profile without a country is excluded only by
// the restricted case.
func closedToCountry(p Profile, e geo.Eligibility) bool {
	switch e.Status {
	case geo.StatusRestricted:
		return true
	case geo.StatusEligible:
		country := strings.ToUpper(strings.TrimSpace(p.Country))

		return country != "" && len(e.Countries) > 0 && !slices.Contains(e.Countries, country)
	default: // unknown or empty
		return strings.TrimSpace(p.Country) != ""
	}
}

func hasExcludedKeyword(p Profile, txt text) bool {
	return slices.ContainsFunc(p.ExcludeKeywords, txt.contains)
}

// compareSalary compares the profile's minimum with the job's published pay
// in yearly terms: yes (the job pays at least the minimum), near (the range
// reaches it), no (the best the job pays is below it) or unknown (nothing to
// compare: no minimum, no pay, a different basis, a period without a factor, or
// a currency pair the stored exchange rates cannot convert). gross and net are
// never converted.
func (c *Config) compareSalary(p Profile, j Job) string {
	minimum, pay := p.MinSalary, j.Features.Salary
	if minimum == nil || !sameKnown(minimum.Basis, pay.Basis) {
		return StateUnknown
	}

	wanted, okWanted := c.yearly(minimum.Amount, minimum.Period)
	low, high, okPay := c.YearlyRange(pay)

	if !sameKnown(minimum.Currency, pay.Currency) {
		var okLow, okHigh bool

		low, okLow = c.Rates.Convert(low, pay.Currency, minimum.Currency)
		high, okHigh = c.Rates.Convert(high, pay.Currency, minimum.Currency)
		okPay = okPay && okLow && okHigh
	}

	switch {
	case !okWanted || !okPay:
		return StateUnknown
	case high < wanted:
		return StateNo
	case low >= wanted:
		return StateYes
	}

	return StateNear
}

// YearlyHighUSD is the best the job pays in a year, in US dollars. ok is false when nothing is published, a period has
// no factor, or the job's currency has no current rate; a job paid in USD needs no rate.
func (c *Config) YearlyHighUSD(pay parse.Salary) (float64, bool) {
	_, high, ok := c.YearlyRange(pay)
	if !ok {
		return 0, false
	}

	if normalize(pay.Currency) == "usd" {
		return high, true
	}

	return c.Rates.Convert(high, pay.Currency, "USD")
}

// YearlyRange is the job's published pay as a yearly low and high, with the
// file's period factors. One published bound stands for both. ok is false when
// nothing is published or a period has no factor.
func (c *Config) YearlyRange(pay parse.Salary) (float64, float64, bool) {
	low, high := pay.Min, pay.Max
	if low == nil {
		low = high
	}

	if high == nil {
		high = low
	}

	if low == nil {
		return 0, 0, false
	}

	lowYear, okLow := c.yearly(*low, pay.Period)
	highYear, okHigh := c.yearly(*high, pay.Period)

	return lowYear, highYear, okLow && okHigh
}

// yearly converts an amount per period to a year with the file's factors.
func (c *Config) yearly(amount float64, period string) (float64, bool) {
	factor, ok := c.Params.PeriodFactors[normalize(period)]

	return amount * factor, ok
}

// sameKnown reports whether two values are both known and equal, ignoring case.
func sameKnown(a, b string) bool {
	a, b = normalize(a), normalize(b)

	return a != "" && a != unknownValue && a == b
}

func normalize(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
