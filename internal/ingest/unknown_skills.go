package ingest

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/JorgeBoscan/techlatam/internal/taxonomy"
)

// Limits of a skill term worth reviewing, and of what one job can add (FR-002). A longer item is prose, not a name.
const (
	minSkillTermChars = 2
	maxSkillTermChars = 40
	maxSkillTermWords = 3
	maxSkillTerms     = 50 // per job, so one long list cannot flood the review queue
)

// skillLine splits a posting into the lines that hold a list. The text reaches ingestion with its line breaks
// collapsed, so a sentence end counts as one; "Node.js" has no space after its dot and stays whole.
var skillLine = regexp.MustCompile(`\n|[.!?]\s+`)

// skillSeparator splits a list line into items: commas, semicolons, bullets, slashes and "and", "y", "e".
var skillSeparator = regexp.MustCompile(`(?i)[,;•/]|\s(?:and|y|e)\s`)

// UnknownSkillTerms are the items of a posting's list lines that look like skills but that the vocabulary does
// not know, lower-cased, without repeats and in order, for the maintainer to review. It reads only lines that
// already name a known skill ("Requirements: Go, PostgreSQL, Temporal" gives "temporal"); a term listed only
// on lines with no known skill is missed, which a review queue can bear. tags are the source's own tags, cleaned
// the same way and kept when unknown. text and tags are the posting's own, never user data.
func UnknownSkillTerms(text string, tags []string, voc *taxonomy.Vocabulary) []string {
	if voc == nil {
		return nil
	}

	var out []string

	add := func(item string) {
		term := cleanSkillTerm(item)
		if term == "" || slices.Contains(out, term) {
			return
		}

		// An item that names a known skill ("We use Go") is a sentence, not a gap in the vocabulary.
		if voc.Mentions(term) || len(out) >= maxSkillTerms {
			return
		}

		out = append(out, term)
	}

	for _, line := range skillLine.Split(text, -1) {
		if !voc.Mentions(line) {
			continue
		}

		for _, item := range skillSeparator.Split(line, -1) {
			add(item)
		}
	}

	// A source's tags are a list on their own: no known skill is needed beside them.
	for _, tag := range tags {
		add(tag)
	}

	slices.Sort(out)

	return out
}

// cleanSkillTerm is the lower-cased item after the last label colon, without edge punctuation, or "" when it is
// too short, too long, has too many words or has no letter.
func cleanSkillTerm(item string) string {
	if i := strings.LastIndex(item, ":"); i >= 0 {
		item = item[i+1:]
	}

	item = strings.ToLower(strings.TrimFunc(item, isEdgeNoise))

	if n := utf8.RuneCountInString(item); n < minSkillTermChars || n > maxSkillTermChars ||
		len(strings.Fields(item)) > maxSkillTermWords || strings.IndexFunc(item, unicode.IsLetter) < 0 {
		return ""
	}

	return item
}

// isEdgeNoise is what is trimmed from the edges of an item: spaces, punctuation and symbols, except the "+" and "#"
// that end names like "C++" and "C#".
func isEdgeNoise(r rune) bool {
	if r == '+' || r == '#' {
		return false
	}

	return unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r)
}
