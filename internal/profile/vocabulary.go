package profile

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// dropKey is the context key of WithVocabularyDrop.
type dropKey struct{}

// Vocabulary returns the role-family keys and the seniority levels a profile may take. Both come from the active
// settings set (taxonomy and scoring data, ARCHITECTURE §19); an empty list means the data has none, and that
// dimension is not checked.
type Vocabulary func(ctx context.Context) (families, seniority []string, err error)

// WithVocabulary makes every write refuse a role family or seniority that is not in the vocabulary and is not
// already stored on the profile (v1-46). Without one the check is skipped.
func (s *Service) WithVocabulary(v Vocabulary) *Service {
	s.vocab = v

	return s
}

// WithVocabularyDrop makes a write drop the role families that are outside the vocabulary (and not already stored)
// instead of refusing them, and keep the stored seniority when the new one is outside the vocabulary or blank. It is
// for values a model produced (the CV read, F12): the model is not held to the taxonomy, so the write must not fail on
// them, and a CV never wipes a seniority the person has (v1-63). The website and MCP writes never use it.
func WithVocabularyDrop(ctx context.Context) context.Context {
	return context.WithValue(ctx, dropKey{}, true)
}

// canonicalRoleFamilies is the role families trimmed and lower-cased, one canonical form like CanonicalSeniority.
func canonicalRoleFamilies(list []string) []string {
	if list == nil {
		return nil
	}

	out := make([]string, len(list))
	for i, f := range list {
		out[i] = strings.ToLower(strings.TrimSpace(f))
	}

	return out
}

// applyVocabulary refuses the new values outside the vocabulary, or handles them under WithVocabularyDrop: the role
// families are dropped, and the seniority, when outside the vocabulary or blank, becomes the stored one, raw as
// stored, so the save sees no change (v1-63). A value the profile already stores is accepted back unchanged: the
// seniority is compared after canonicalization, the role families element by element (st.cv is canonical already).
// Nothing is stored when it refuses. rename gives the pointers the shape the caller sent (wirePointer for
// preferences).
func (s *Service) applyVocabulary(ctx context.Context, st stored, cv CV, rename func(string) string) (CV, error) {
	if s.vocab == nil {
		return cv, nil
	}

	families, levels, err := s.vocab(ctx)
	if err != nil {
		return cv, fmt.Errorf("profile: vocabulary: %w", err)
	}

	drop, _ := ctx.Value(dropKey{}).(bool)

	kept, fields, hints := checkFamilies(cv.RoleFamilies, families, st.cv.RoleFamilies, rename)

	badSeniority := outside(cv.Seniority, levels, []string{CanonicalSeniority(st.cv.Seniority)})
	if badSeniority {
		fields = append(fields, "/seniority")
		hints = append(hints, "Allowed seniority levels: "+strings.Join(levels, ", ")+".")
	}

	if drop && (badSeniority || cv.Seniority == "") {
		cv.Seniority = st.cv.Seniority
	}

	if len(fields) == 0 {
		return cv, nil
	}

	if drop {
		cv.RoleFamilies = kept

		return cv, nil
	}

	bad := invalid(fields)
	bad.Hint = strings.Join(hints, " ")

	return cv, bad
}

// checkFamilies splits the role families into those the vocabulary or the stored profile allows (kept) and the
// pointers of those it does not, with the hint that lists the allowed ones.
func checkFamilies(sent, families, stored []string, rename func(string) string) (kept, fields, hints []string) {
	kept = sent[:0:0]

	for i, f := range sent {
		if !outside(f, families, stored) {
			kept = append(kept, f)

			continue
		}

		fields = append(fields, rename(fmt.Sprintf("/role_families/%d", i)))
	}

	if len(fields) > 0 {
		hints = append(hints, "Allowed role families: "+strings.Join(families, ", ")+".")
	}

	return kept, fields, hints
}

// outside reports whether v is a new value the list does not allow: not empty, the list is not empty, and v is
// neither in it nor among the stored values.
func outside(v string, allowed, stored []string) bool {
	return v != "" && len(allowed) > 0 && !slices.Contains(allowed, v) && !slices.Contains(stored, v)
}
