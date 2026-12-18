package tailor

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

// errUntraceable means nothing of the answer traces back to the original CV content: the answer is refused and asked
// for again, never returned. It holds no part of the answer.
var errUntraceable = errors.New("tailor: the answer does not trace back to the CV")

// Check is the facts-only rule (FR-004): every item of the answer must name an origin that exists in the original CV
// content. What it returns is built from the original: a role's title, company, industry, size, year and duration, and
// an education or certification item, are copied from the origin and never read from the answer. Only the summary text
// and the bullet texts come from the answer, and a bullet must come from a bullet of the same role. An item with an
// unknown origin is dropped, and so is a change. Text the answer marks unsupported gets " [confirm]" and a `confirm`
// change. An answer that keeps nothing of an original that has content is errUntraceable.
func Check(original CVContent, a Answer) (CVContent, []Change, error) {
	out := CVContent{Schema: SchemaVersion}

	var confirms []Change

	out.Summary = checkSummary(original, a.Summary, &confirms)
	out.Roles = checkRoles(original, a.Roles, &confirms)
	out.Education = keep(original.Education, a.Education, eduOrigin)
	out.Certifications = keep(original.Certifications, a.Certifications, certOrigin)

	if untraceable(original, out) {
		return CVContent{}, nil, errUntraceable
	}

	return out, append(checkChanges(original, a.Changes), confirms...), nil
}

// untraceable is true when the original has roles and none was kept, or has content and nothing at all was kept.
func untraceable(original, out CVContent) bool {
	if len(original.Roles) > 0 && len(out.Roles) == 0 {
		return true
	}

	empty := func(c CVContent) bool {
		return c.Summary == "" && len(c.Roles) == 0 && len(c.Education) == 0 && len(c.Certifications) == 0
	}

	return empty(out) && !empty(original)
}

// checkSummary keeps the summary text when its origin exists in the original.
func checkSummary(original CVContent, s AnswerSummary, confirms *[]Change) string {
	text := strings.TrimSpace(s.Text)
	if text == "" || !original.exists(s.Origin) {
		return ""
	}

	return mark(text, maxSummary, s.Unsupported, s.Origin, confirms)
}

// checkRoles keeps each role whose origin exists, once, as a copy of the original role with the answer's traceable
// bullets: a bullet counts only when its origin is a bullet of that same role.
func checkRoles(original CVContent, answers []AnswerRole, confirms *[]Change) []Role {
	var out []Role

	seen := map[int]bool{}

	for _, ar := range answers {
		ix := indexes(roleOrigin, ar.Origin)
		if len(ix) != 1 || ix[0] >= len(original.Roles) || seen[ix[0]] {
			continue
		}

		seen[ix[0]] = true
		role := original.Roles[ix[0]]
		role.Bullets = checkBullets(original, ix[0], ar.Bullets, confirms)
		out = append(out, role)
	}

	return out
}

func checkBullets(original CVContent, roleIdx int, answers []AnswerBullet, confirms *[]Change) []string {
	var out []string

	seen := map[int]bool{}

	for _, b := range answers {
		ix := indexes(roleOrigin, b.Origin)
		text := strings.TrimSpace(b.Text)

		if len(ix) != 2 || ix[0] != roleIdx || !original.exists(b.Origin) || seen[ix[1]] || text == "" {
			continue
		}

		seen[ix[1]] = true
		out = append(out, mark(text, maxBullet, b.Unsupported, b.Origin, confirms))
	}

	return out
}

// keep returns the original items the answer names, once each, copied from the original, in the answer's order.
func keep[T any](items []T, refs []AnswerRef, re *regexp.Regexp) []T {
	var out []T

	seen := map[int]bool{}

	for _, r := range refs {
		ix := indexes(re, r.Origin)
		if len(ix) != 1 || ix[0] >= len(items) || seen[ix[0]] {
			continue
		}

		seen[ix[0]] = true
		out = append(out, items[ix[0]])
	}

	return out
}

// checkChanges keeps the changes the model gave whose origin exists in the original and whose kind is one it may give.
func checkChanges(original CVContent, in []Change) []Change {
	var out []Change

	for _, c := range in {
		desc := strings.TrimSpace(c.Description)
		if !changeKindOK[c.Kind] || !original.exists(c.Origin) || desc == "" || len(out) >= maxChanges {
			continue
		}

		out = append(out, Change{Origin: c.Origin, Kind: c.Kind, Description: cut(desc, maxDescription)})
	}

	return out
}

// mark cuts text to max runes and, for unsupported text, appends the confirm mark (inside max) and records a change.
func mark(text string, max int, unsupported bool, origin string, confirms *[]Change) string {
	if !unsupported {
		return cut(text, max)
	}

	*confirms = append(*confirms, Change{Origin: origin, Kind: KindConfirm, Description: confirmNote})

	return cut(text, max-utf8.RuneCountInString(confirmMark)) + confirmMark
}

func cut(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}

	return string([]rune(s)[:max])
}
