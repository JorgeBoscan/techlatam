package jobs

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

func withFamily(v string) func(*parse.Features) {
	return func(f *parse.Features) {
		f.RoleFamily = parse.Field{Value: v}
		if v != "" && v != "unknown" {
			f.RoleFamily.Origin = "api"
		}
	}
}

// The feed's role-family filter keeps the requested families and the jobs whose family is unknown (US1).
func TestList_RoleFamilyFilter(t *testing.T) {
	e := newEnv(t)
	e.saveProfile(defaultProfile)

	design := e.seed(jobSpec{title: "Designer", features: withFamily("design")})
	eng := e.seed(jobSpec{title: "Engineer", features: withFamily("engineering")})
	unknown := e.seed(jobSpec{title: "Wizard", features: withFamily("unknown")})
	unparsed := e.seed(jobSpec{title: "Old row"}) // stored before role families existed: the field is empty

	tests := []struct {
		name string
		q    Query
		want []uuid.UUID
	}{
		{"no filter", Query{}, []uuid.UUID{design, eng, unknown, unparsed}},
		{"design keeps unknown", Query{RoleFamilies: []string{"design"}}, []uuid.UUID{design, unknown, unparsed}},
		{
			"two families",
			Query{RoleFamilies: []string{"design", "engineering"}},
			[]uuid.UUID{design, eng, unknown, unparsed},
		},
		{
			"not a taxonomy key matches only unknown",
			Query{RoleFamilies: []string{"nope"}},
			[]uuid.UUID{unknown, unparsed},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, want := ids(e.list(tc.q)), slices.Clone(tc.want)
			byBytes := func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) }
			slices.SortFunc(got, byBytes)
			slices.SortFunc(want, byBytes)

			if !slices.Equal(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestFactsOf_RoleFamily(t *testing.T) {
	if got := FactsOf(
		parse.Features{RoleFamily: parse.Field{Value: "design", Origin: "api"}},
		nil,
	).RoleFamily; got != "design" {
		t.Errorf("role family = %q, want design", got)
	}

	for _, v := range []string{"", "unknown"} {
		if got := FactsOf(parse.Features{RoleFamily: parse.Field{Value: v}}, nil).RoleFamily; got != "unknown" {
			t.Errorf("role family of %q = %q, want unknown", v, got)
		}
	}
}
