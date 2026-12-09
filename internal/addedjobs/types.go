// Package addedjobs is F18, "add a job from anywhere": a signed-in user stores one job found elsewhere in their own
// private list. This file holds the types the HTTP handlers and the service share; it has no logic.
package addedjobs

import "time"

// Field codes of an InvalidError, and the limit names of a LimitError. They are the contract's values
// (api/openapi.yaml, addJob).
const (
	CodeInvalidURL = "invalid_url"
	CodeRequired   = "required"
	CodeTooLong    = "too_long"

	LimitDaily = "daily"
	LimitTotal = "total"
)

// Input is the six fields of the add-a-job dialog. The URL is stored as text and never fetched.
type Input struct {
	URL, Company, Title, Location, Salary, Notes string
}

// Usage is the counter the dialog shows. A nil limit means there is none (an admin).
type Usage struct {
	Today, Total           int
	DailyLimit, TotalLimit *int
}

// InvalidError says which field failed and why: Field is the JSON name ("url", "company", ...), Code one of the
// Code* constants. It never carries the value.
type InvalidError struct{ Field, Code string }

// LimitError says which limit was reached (LimitDaily or LimitTotal) and, for the daily one, when it resets.
type LimitError struct {
	Limit    string
	ResetsAt *time.Time
}

func (e *InvalidError) Error() string { return "added job: " + e.Field + ": " + e.Code }

func (e *LimitError) Error() string { return "added job: " + e.Limit + " limit reached" }
