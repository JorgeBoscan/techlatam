package sourcesadmin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// maxTargetChars is the contract's maxLength of AdminSourceFailure.target (the ingest run already cut it; this is the
// read-side guard for a row written by anything else).
const maxTargetChars = 64

// The fixed kinds of a failure (AdminSourceFailure.kind), as the ingest run stores them.
var failureKinds = map[string]bool{
	"bot_challenge": true, "cap": true, "http_status": true, "timeout": true, "bad_shape": true, "other": true,
}

// Failure is one failed board or company of a source's latest run.
type Failure struct {
	Target string    `json:"target"`
	Kind   string    `json:"kind"`
	Status int       `json:"status"`
	At     time.Time `json:"at"`
}

// Failures is a source's failed targets of its latest run.
type Failures struct {
	Source       string
	RunStartedAt *time.Time
	// Recorded is false for a run recorded before the list existed, or a source that never ran.
	Recorded bool
	Failures []Failure
	// More counts the failures beyond the ones kept.
	More int
	// NotStarted, Unsaved and Crashed say why a run with no failed target is still Partial: tasks the run never
	// started, jobs it could not store, jobs it stored with unknown features.
	NotStarted, Unsaved, Crashed int
}

// Failures writes the audit row of this view, then reads the failed targets of the source's latest run. The source
// must be in the active settings set (an unknown key is ErrUnknownSource and is not audited: nothing was viewed). The
// audit comes first and a failed audit refuses the view, as for List (ARCHITECTURE §16).
func (s *Service) Failures(ctx context.Context, admin uuid.UUID, key string) (Failures, error) {
	_, lim, err := s.active(ctx)
	if err != nil {
		return Failures{}, err
	}

	if _, known := enabledSource(lim, key); !known {
		return Failures{}, ErrUnknownSource
	}

	q := store.New(s.cfg.Pool)

	if _, err = q.CreateAdminAuditEntry(
		ctx,
		auditEntry(admin, actionFailures, targetSource, key, reasonFailures),
	); err != nil {
		return Failures{}, fmt.Errorf("sourcesadmin: audit the failures view: %w", err)
	}

	row, err := q.GetSourceRunFailures(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return Failures{Source: key, Failures: []Failure{}}, nil
	}

	if err != nil {
		return Failures{}, fmt.Errorf("sourcesadmin: reading the failures: %w", err)
	}

	return failuresOf(key, row)
}

// failuresOf maps the stored row. The list is read back through the fixed shape: an unknown kind is "other" and a
// target is cut, so nothing outside the contract can leave through this view.
func failuresOf(key string, row store.GetSourceRunFailuresRow) (Failures, error) {
	out := Failures{
		Source: key, Failures: []Failure{}, More: int(row.TargetFailuresMore),
		NotStarted: int(row.TasksNotStarted), Unsaved: int(row.JobsUnsaved), Crashed: int(row.JobsCrashed),
	}

	if row.StartedAt.Valid {
		at := row.StartedAt.Time.UTC()
		out.RunStartedAt = &at
	}

	if row.TargetFailures == nil {
		return out, nil
	}

	if err := json.Unmarshal(row.TargetFailures, &out.Failures); err != nil {
		return Failures{}, fmt.Errorf("sourcesadmin: decoding the failures: %w", err)
	}

	out.Recorded = true

	for i, f := range out.Failures {
		if !failureKinds[f.Kind] {
			out.Failures[i].Kind = "other"
		}

		if r := []rune(f.Target); len(r) > maxTargetChars {
			out.Failures[i].Target = string(r[:maxTargetChars])
		}

		out.Failures[i].At = f.At.UTC()
	}

	return out, nil
}
