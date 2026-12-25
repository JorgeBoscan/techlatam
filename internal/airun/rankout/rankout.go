// Package rankout checks a model's ai_ranking.v1 answer: the one validation the monthly AI run and the quality eval
// share. It imports only the schema validator and uuid, so the eval can replay and score recordings without the AI
// run's database, HTTP or AWS code (AGENTS.md: no AI call from `make eval`).
package rankout

import (
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const (
	schemaName = "ai_ranking.v1"
	// ReasonSchema is the reason for an answer that does not fit ai_ranking.v1.
	ReasonSchema = "schema"
)

// ErrInvalid is returned for an answer that is not a valid ranking. It never carries a value from the answer.
var ErrInvalid = errors.New("rank: the model's answer is not a valid ranking")

// Check is what checking one answer found, for the log: counts and a reason class, never a value or an id.
type Check struct {
	Returned, Duplicates, Unknown, Appended int
	// Reason is empty for a valid answer, else not_json, schema or no_valid_items.
	Reason string
}

// Item is one entry of the stored ai_ranking.v1 output.
type Item struct {
	JobID      string  `json:"job_id"`
	Reason     string  `json:"reason"`
	Concern    string  `json:"concern,omitempty"`
	Confidence float64 `json:"confidence"`
}

// Output is the stored ai_ranking.v1 output.
type Output struct {
	Items []Item `json:"items"`
}

// Validate checks the model's answer and repairs what is safe to repair: a repeated job keeps its first place,
// and an id that is not one of the input jobs is dropped (a job the model made up is never shown or stored). The rest
// must fit ai_ranking.v1 and keep at least one input job; every input job it left out is appended at the end, in input
// (regular ranking) order, with no reason, so the call already paid for is never wasted. It returns the ranking to
// store, with an empty concern left out. The error never carries a value from the answer.
func Validate(v *schema.Validator, raw json.RawMessage, input []uuid.UUID) (json.RawMessage, error) {
	out, c := Inspect(v, raw, input)
	if c.Reason != "" {
		return nil, ErrInvalid
	}

	return out, nil
}

// Inspect is Validate with what it found: the stored ranking and the Check, for the run log.
func Inspect(v *schema.Validator, raw json.RawMessage, input []uuid.UUID) (json.RawMessage, Check) {
	var c Check

	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		c.Reason = "not_json"

		return nil, c
	}

	if !repairItems(generic, input, &c) || v.Validate(schemaName, generic) != nil {
		c.Reason = ReasonSchema

		return nil, c
	}

	var out Output
	if repaired, err := json.Marshal(generic); err != nil || json.Unmarshal(repaired, &out) != nil {
		c.Reason = ReasonSchema

		return nil, c
	}

	if len(out.Items) == 0 {
		c.Reason = "no_valid_items"

		return nil, c
	}

	c.Appended = appendMissing(&out, input)

	stored, err := json.Marshal(out)
	if err != nil {
		c.Reason = ReasonSchema

		return nil, c
	}

	return stored, c
}

// appendMissing adds every input job the answer left out at its end, in input order, with an empty reason (the page
// shows "not ranked by the AI") and confidence 0, and returns how many it added.
func appendMissing(out *Output, input []uuid.UUID) int {
	ranked := make(map[string]bool, len(out.Items))
	for _, it := range out.Items {
		ranked[it.JobID] = true
	}

	n := 0

	for _, id := range input {
		if !ranked[id.String()] {
			out.Items = append(out.Items, Item{JobID: id.String()})
			n++
		}
	}

	return n
}

// repairItems keeps, in order, the first item for each input job and drops every other one (a repeat, or an id that
// was not sent), counting both in c. It also removes "concern": "" (absent in the provider's schema is an empty
// string), so ai_ranking.v1, where concern is optional and not empty by convention, validates the same data that is
// stored. It is false for an answer that is not an object.
func repairItems(generic any, input []uuid.UUID, c *Check) bool {
	obj, ok := generic.(map[string]any)
	if !ok {
		return false
	}

	items, ok := obj["items"].([]any)
	if !ok {
		return true // the schema check refuses it
	}

	c.Returned = len(items)

	pending := make(map[string]bool, len(input))
	for _, id := range input {
		pending[id.String()] = true
	}

	seen := make(map[string]bool, len(input))
	kept := make([]any, 0, len(input))

	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			kept = append(kept, it) // the schema check refuses it

			continue
		}

		id, _ := m["job_id"].(string)
		if !pending[id] {
			if seen[id] {
				c.Duplicates++
			} else {
				c.Unknown++
			}

			continue
		}

		delete(pending, id)
		seen[id] = true

		if m["concern"] == "" {
			delete(m, "concern")
		}

		kept = append(kept, m)
	}

	obj["items"] = kept

	return true
}
