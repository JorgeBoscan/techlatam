package tailor

import (
	"encoding/json"
	"fmt"

	"github.com/JorgeBoscan/techlatam/schemas"
)

// AnswerSchema is schemas/tailoring_answer.v1.json as the provider's strict structured output takes it: the same
// schema without its identifying and documentation keywords.
func AnswerSchema() (json.RawMessage, error) {
	raw, err := schemas.FS.ReadFile("tailoring_answer.v1.json")
	if err != nil {
		return nil, fmt.Errorf("tailor: reading the answer schema: %w", err)
	}

	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("tailor: decoding the answer schema: %w", err)
	}

	for _, k := range []string{"$schema", "$id", "title", "description"} {
		delete(doc, k)
	}

	out, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("tailor: encoding the answer schema: %w", err)
	}

	return out, nil
}
