package recording

import (
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/airun/rankout"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const (
	// MaxAttempts is the first call and one retry, as the service makes.
	MaxAttempts = 2
	// ErrInvalidOutput is the error class recorded for an answer that is not a valid ranking.
	ErrInvalidOutput = "invalid output"
)

// ErrNoMoreAnswers is a replay asked for an answer the recording does not hold.
var ErrNoMoreAnswers = errors.New("recording: no more answers")

// Outcome is one ranking run: every attempt made and the validated ranking to store; Stored is nil for a failed run.
type Outcome struct {
	Attempts   []Attempt
	Stored     json.RawMessage
	FirstValid bool
}

// Replay answers from a recorded run's attempts, in order.
type Replay struct {
	atts []Attempt
	next int
}

// Failed is true when no attempt gave a valid ranking.
func (o Outcome) Failed() bool { return o.Stored == nil }

// Sequence is the monthly AI run's own: one call, and one more only when the answer is not a valid ranking
// (internal/airun/rank/run.go). A provider error or timeout (call returns an error) ends the run as failed with no
// retry. ids are the jobs sent, in order.
func Sequence(call func() (Attempt, error), v *schema.Validator, ids []uuid.UUID) Outcome {
	var out Outcome

	for n := 0; n < MaxAttempts; n++ {
		a, err := call()
		if err != nil {
			a.Error = err.Error()
			out.Attempts = append(out.Attempts, a)

			return out
		}

		stored, verr := rankout.Validate(v, a.JSON, ids)
		if verr != nil {
			a.Error = ErrInvalidOutput
			out.Attempts = append(out.Attempts, a)

			continue
		}

		a.Error = ""
		out.Attempts = append(out.Attempts, a)
		out.Stored, out.FirstValid = stored, n == 0

		return out
	}

	return out
}

// NewReplay serves the attempts of one recorded run.
func NewReplay(atts []Attempt) *Replay { return &Replay{atts: atts} }

// Next is the next recorded attempt. An attempt recorded as a provider error (any error but "invalid output") comes
// back as an error; one recorded as an invalid answer comes back as the answer, and is judged again by Sequence.
func (r *Replay) Next() (Attempt, error) {
	if r.next >= len(r.atts) {
		return Attempt{}, ErrNoMoreAnswers
	}

	a := r.atts[r.next]
	r.next++

	if a.Error != "" && a.Error != ErrInvalidOutput {
		return a, errors.New(a.Error)
	}

	return a, nil
}
