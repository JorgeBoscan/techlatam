package airun_test

import (
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/airun"
)

func TestStrictSchemaProblems(t *testing.T) {
	cases := []struct {
		name, schema, want string // want is a fragment of a problem, "" for none
	}{
		{
			"all required",
			`{"type":"object","properties":{"a":{"type":"string"}},"required":["a"],"additionalProperties":false}`,
			"",
		},
		{
			"missing required",
			`{"type":"object","properties":{"a":{"type":"string"},"b":{"type":"string"}},` +
				`"required":["a"],"additionalProperties":false}`,
			"$: b is not required",
		},
		{
			"no additionalProperties",
			`{"type":"object","properties":{"a":{"type":"string"}},"required":["a"]}`,
			"$: additionalProperties is not false",
		},
		{
			"nested in items",
			`{"type":"object","properties":{"l":{"type":"array","items":{"type":"object",` +
				`"properties":{"x":{"type":"integer"}},"additionalProperties":false}}},"required":["l"],` +
				`"additionalProperties":false}`,
			"$.l[]: x is not required",
		},
		{
			"nullable union is fine",
			`{"type":"object","properties":{"a":{"type":["string","null"]}},` +
				`"required":["a"],"additionalProperties":false}`,
			"",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := strings.Join(airun.StrictSchemaProblems([]byte(c.schema)), "; ")
			if c.want == "" && got != "" || !strings.Contains(got, c.want) {
				t.Errorf("problems = %q, want %q", got, c.want)
			}
		})
	}
}

// A `type` array, anyOf and oneOf each count as one union; over the provider's limit is a problem.
func TestStrictSchemaProblems_UnionLimit(t *testing.T) {
	build := func(n int, union string) []byte {
		props := make([]string, 0, n)
		names := make([]string, 0, n)

		for i := range n {
			name := `"p` + strings.Repeat("x", i) + `"`
			props = append(props, name+":"+union)
			names = append(names, name)
		}

		return []byte(`{"type":"object","properties":{` + strings.Join(props, ",") + `},"required":[` +
			strings.Join(names, ",") + `],"additionalProperties":false}`)
	}

	unions := map[string]string{
		"type array": `{"type":["string","null"]}`,
		"anyOf":      `{"anyOf":[{"type":"string"},{"type":"null"}]}`,
		"oneOf":      `{"oneOf":[{"type":"string"},{"type":"null"}]}`,
	}

	for name, union := range unions {
		t.Run(name, func(t *testing.T) {
			if got := airun.StrictSchemaProblems(build(airun.MaxUnionParameters, union)); len(got) > 0 {
				t.Errorf("at the limit: %v", got)
			}

			got := strings.Join(airun.StrictSchemaProblems(build(airun.MaxUnionParameters+1, union)), "; ")
			if !strings.Contains(got, "union-typed parameters") {
				t.Errorf("over the limit: problems = %q", got)
			}
		})
	}
}
