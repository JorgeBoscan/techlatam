package source

import (
	"context"
	"html"
	"regexp"
	"strings"
	"unicode"
)

// Limits on the application questions kept for one job (NFR-002).
const (
	MaxQuestions     = 30
	MaxQuestionRunes = 300
)

var (
	htmlTag      = regexp.MustCompile(`<[^>]*>`)
	markdownLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	bareURL      = regexp.MustCompile(`(?i)^(https?://|www\.)\S*$`)
)

// Question is one application question a posting publishes: its label as plain
// text and whether the form requires an answer.
type Question struct {
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

// QuestionFetcher is implemented by an adapter whose source publishes a job's
// application questions on a public, read-only page. It is called once, for a
// job seen for the first time, and makes GET requests only.
type QuestionFetcher interface {
	// Questions returns the questions of one posting, sanitized with
	// SanitizeQuestions. Any failure (a 404, a refusal, a bad reply) is an error
	// and no questions.
	Questions(ctx context.Context, target, externalID string) ([]Question, error)
}

// SanitizeQuestions makes third-party question text safe to store: HTML entities decoded (Greenhouse sends
// escaped markup), then no HTML tags
// or markdown links, no control characters, whitespace collapsed, each label cut
// to MaxQuestionRunes, empty ones and bare links dropped, at most MaxQuestions kept. The result
// is never nil.
func SanitizeQuestions(in []Question) []Question {
	out := make([]Question, 0, min(len(in), MaxQuestions))
	for _, q := range in {
		label := htmlTag.ReplaceAllString(html.UnescapeString(q.Label), " ")
		label = markdownLink.ReplaceAllString(label, "$1")
		label = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && !unicode.IsSpace(r) {
				return -1
			}
			return r
		}, label)
		label = strings.Join(strings.Fields(label), " ")
		if r := []rune(label); len(r) > MaxQuestionRunes {
			label = strings.TrimSpace(string(r[:MaxQuestionRunes]))
		}
		if label == "" || bareURL.MatchString(label) {
			continue
		}
		out = append(out, Question{Label: label, Required: q.Required})
		if len(out) == MaxQuestions {
			break
		}
	}
	return out
}
