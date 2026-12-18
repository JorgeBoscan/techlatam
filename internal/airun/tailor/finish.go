package tailor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// finish stores the tailoring record (a hash, never the content) and builds the response. The record is a convenience:
// a failure to write it is logged by class and does not take the answer away from someone whose allowance is spent.
func (s *Service) finish(
	ctx context.Context, user airun.User, jobID uuid.UUID, added bool, cv CVContent, res result,
) httpapi.TailorCVResponseObject {
	params := store.InsertTailoringParams{ID: pgUUID(uuid.New()), UserID: pgUUID(user.ID), ContentHash: res.contentHash}
	if added {
		params.AddedJobID = pgUUID(jobID)
	} else {
		params.JobID = pgUUID(jobID)
	}

	if err := s.Queries.InsertTailoring(ctx, params); err != nil {
		s.log().ErrorContext(ctx, "tailor: the tailoring record could not be saved", "class", "record")
	}

	allowance, err := s.allowance(ctx, user)
	if err != nil {
		s.log().ErrorContext(ctx, "tailor: the allowance could not be read", "class", "allowance")

		return tailorRefusal(reasonUnavailable)
	}

	content, err := toContent(res.content)
	if err != nil {
		return tailorRefusal(reasonUnavailable)
	}

	// The original is the snapshot read once for this request, the one the prompt and the trace-back check used. It
	// goes to its owner in the response and nowhere else.
	original, err := toContent(cv)
	if err != nil {
		return tailorRefusal(reasonUnavailable)
	}

	return httpapi.TailorCV200JSONResponse{
		Content: content, Original: original, Changes: toChanges(res.changes), UncoveredRequirements: res.uncovered,
		Allowance: allowance,
	}
}

// toContent is the contract's CVContent of a checked content.
func toContent(c CVContent) (httpapi.CVContent, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return httpapi.CVContent{}, err //nolint:wrapcheck // the caller refuses on any error
	}

	var out httpapi.CVContent

	return out, json.Unmarshal(raw, &out) //nolint:wrapcheck // as above
}

func toChanges(in []Change) []httpapi.TailoringChange {
	out := make([]httpapi.TailoringChange, 0, len(in))
	for _, c := range in {
		out = append(out, httpapi.TailoringChange{
			Origin: c.Origin, Kind: httpapi.TailoringChangeKind(c.Kind), Description: c.Description,
		})
	}

	return out
}

// hashOf is the sha256 of the canonical JSON of the tailored content, the only trace of it that is stored.
func hashOf(canonical []byte) string {
	sum := sha256.Sum256(canonical)

	return hex.EncodeToString(sum[:])
}

// failureClass says why a model call gave no usable answer, never what it said: the provider adapter's own class (an
// HTTP status and OpenRouter's error code, or a timeout), an answer that did not fit the schemas or trace back, or
// unknown.
func failureClass(err error) string {
	var classed interface{ FailureClass() string }

	switch {
	case errors.As(err, &classed):
		return classed.FailureClass()
	case errors.Is(err, errUntraceable):
		return "untraceable"
	case errors.Is(err, errInvalidOutput):
		return "schema_invalid"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	default:
		return "unknown"
	}
}

// schemaDetail is the schema, field pointers and rules an invalid answer broke (schema.ValidationError holds no value),
// or empty for any other failure.
func schemaDetail(err error) string {
	var verr *schema.ValidationError
	if errors.As(err, &verr) {
		return verr.Error()
	}

	return ""
}
