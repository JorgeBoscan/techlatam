package airun

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
)

// MaxUnionParameters is the most union-typed parameters (a `type` array, or anyOf/oneOf) one schema may hold: Anthropic
// models through Vertex and Bedrock refuse a schema over it with a 400 ("limit: 16 parameters with unions").
const MaxUnionParameters = 16

// StrictSchemaProblems lists where a JSON Schema breaks the provider's strict structured-output rules (OpenAI and
// Azure, reached through OpenRouter with require_parameters): every object lists all of its properties in `required`
// and sets additionalProperties to false. An optional value is a nullable type or an empty sentinel, never a missing
// key, and a schema holds at most MaxUnionParameters unions. Empty means the schema is fine; an unparsable one is one
// problem.
func StrictSchemaProblems(schema []byte) []string {
	var root any
	if err := json.Unmarshal(schema, &root); err != nil {
		return []string{"the schema is not valid JSON"}
	}

	var problems []string

	walkStrict(root, "$", &problems)

	if n := countUnions(root); n > MaxUnionParameters {
		problems = append(
			problems,
			fmt.Sprintf("$: %d union-typed parameters, the provider allows %d", n, MaxUnionParameters),
		)
	}

	return problems
}

// countUnions counts every node whose type is an array, or that uses anyOf or oneOf, as one union.
func countUnions(node any) int {
	n := 0

	switch v := node.(type) {
	case map[string]any:
		if _, isArray := v["type"].([]any); isArray || v["anyOf"] != nil || v["oneOf"] != nil {
			n++
		}

		for _, child := range v {
			n += countUnions(child)
		}
	case []any:
		for _, child := range v {
			n += countUnions(child)
		}
	}

	return n
}

func walkStrict(node any, path string, problems *[]string) {
	obj, ok := node.(map[string]any)
	if !ok {
		return
	}

	if props, isObject := obj["properties"].(map[string]any); isObject {
		checkObject(obj, props, path, problems)
	}

	walkStrict(obj["items"], path+"[]", problems)

	for _, key := range []string{"anyOf", "oneOf", "allOf"} {
		list, _ := obj[key].([]any)
		for _, branch := range list {
			walkStrict(branch, path, problems)
		}
	}
}

// checkObject checks one object's own rules and walks into its properties.
func checkObject(obj, props map[string]any, path string, problems *[]string) {
	if obj["additionalProperties"] != false {
		*problems = append(*problems, path+": additionalProperties is not false")
	}

	required, _ := obj["required"].([]any)

	names := make([]string, 0, len(props))
	for name := range props {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		if !slices.Contains(required, any(name)) {
			*problems = append(*problems, fmt.Sprintf("%s: %s is not required", path, name))
		}

		walkStrict(props[name], path+"."+name, problems)
	}
}
