package greenhouse

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/JorgeBoscan/techlatam/internal/source"
)

// questionsTemplate is Greenhouse's public per-job endpoint with the posting's
// application questions. Read-only GET on the configured host; never an
// application endpoint (spec C-001).
const questionsTemplate = "https://boards-api.greenhouse.io/v1/boards/%s/jobs/%s?questions=true"

// questionsReply is the part of the per-job reply this adapter keeps: each
// question's label and required flag. Field definitions, location_questions and
// compliance blocks are ignored; an absent "questions" key means none.
type questionsReply struct {
	Questions []source.Question `json:"questions"`
}

// Questions implements source.QuestionFetcher with one GET through the shared
// client. The text is third-party content: it is sanitized and limited by
// source.SanitizeQuestions and stays data.
func (a *Adapter) Questions(ctx context.Context, target, externalID string) ([]source.Question, error) {
	body, err := a.client.Get(
		ctx,
		sourceKey,
		fmt.Sprintf(questionsTemplate, url.PathEscape(target), url.PathEscape(externalID)),
	)
	if err != nil {
		return nil, fmt.Errorf("greenhouse %q job %s questions: %w", target, externalID, err)
	}
	var r questionsReply
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("greenhouse %q job %s questions: decode reply: %w", target, externalID, err)
	}
	return source.SanitizeQuestions(r.Questions), nil
}
