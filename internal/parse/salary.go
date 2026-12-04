package parse

import (
	"math"
	"strings"
)

// sourceIntervals maps the interval a source sends (lower case) to a salary
// period. Only known intervals are mapped; anything else is unknown.
var sourceIntervals = map[string]string{
	"per-year-salary":  "year",
	"per-month-salary": "month",
	"per-week-salary":  "week",
	"per-day-salary":   "day",
	"per-hour-salary":  "hour",
	"1 year":           "year",
	"1 month":          "month",
	"1 week":           "week",
	"1 day":            "day",
	"1 hour":           "hour",
}

func unknownSalary() Salary {
	return Salary{Currency: unknown, Period: unknown, Basis: unknown}
}

// parseSalary uses the source's fields only, never the text, and converts
// nothing. A salary whose amounts are missing, not above zero, or in the wrong
// order is unknown as a whole. Basis is never sent, so it is always unknown.
func parseSalary(in *SalaryFact) Salary {
	if in == nil || !validAmounts(in.Min, in.Max) {
		return unknownSalary()
	}
	s := unknownSalary()
	s.Min, s.Max, s.Origin = copyAmount(in.Min), copyAmount(in.Max), originAPI
	if validCurrency(in.Currency) {
		s.Currency = in.Currency
	}
	if period, ok := sourceIntervals[strings.ToLower(strings.TrimSpace(in.Interval))]; ok {
		s.Period = period
	}
	return s
}

// validAmounts accepts at least one amount, each finite and above zero, and
// min not above max.
func validAmounts(lo, hi *float64) bool {
	if (lo == nil && hi == nil) || !validAmount(lo) || !validAmount(hi) {
		return false
	}
	return lo == nil || hi == nil || *lo <= *hi
}

// validAmount accepts nil (not sent) or a finite number above zero.
func validAmount(v *float64) bool {
	return v == nil || (*v > 0 && !math.IsInf(*v, 0))
}

func copyAmount(v *float64) *float64 {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

// validCurrency accepts exactly three capital ASCII letters ("USD").
func validCurrency(c string) bool {
	if len(c) != 3 {
		return false
	}
	for i := range len(c) {
		if c[i] < 'A' || c[i] > 'Z' {
			return false
		}
	}
	return true
}
