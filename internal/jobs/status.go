package jobs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// maxReasonRunes is the longest discard reason stored (the update_job_status tool's own limit).
const maxReasonRunes = 500

// ApplicationStatuses are the values of the contract's ApplicationStatus enum (api/openapi.yaml). A test in
// internal/httpapi keeps this list equal to the generated type; this package cannot import it.
var ApplicationStatuses = []string{"saved", "applied", "interview", "offer", "closed"}

// ErrInvalidStatus means the status is not one of ApplicationStatuses.
var ErrInvalidStatus = errors.New("jobs: invalid status")

// SetStatus stores the user's application status for a job. A non-empty reason is stored as the discard
// reason, which removes the job from the user's lists; an empty or absent one clears it. It writes status,
// discard_reason and updated_at of the user's own user_jobs row and nothing else: never a score (spec C-003).
// A closed job can still be given a status; an unknown or unparsed one is ErrNotFound.
func (s *Service) SetStatus(ctx context.Context, userID, jobID uuid.UUID, status string, reason *string) error {
	if !slices.Contains(ApplicationStatuses, status) {
		return ErrInvalidStatus
	}

	_, err := s.q.GetRankableJob(ctx, store.GetRankableJobParams{
		UserID: pgtype.UUID{Bytes: userID, Valid: true}, ID: pgtype.UUID{Bytes: jobID, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}

	if err != nil {
		return fmt.Errorf("jobs: set status: %w", err)
	}

	err = s.q.UpsertUserJobStatus(ctx, store.UpsertUserJobStatusParams{
		UserID: pgtype.UUID{Bytes: userID, Valid: true}, JobID: pgtype.UUID{Bytes: jobID, Valid: true},
		Status: pgtype.Text{String: status, Valid: true}, DiscardReason: cleanReason(reason),
	})
	if err != nil {
		return fmt.Errorf("jobs: set status: %w", err)
	}

	return nil
}

// cleanReason drops control characters, trims, and cuts the text to maxReasonRunes. Empty is NULL.
func cleanReason(reason *string) pgtype.Text {
	if reason == nil {
		return pgtype.Text{}
	}

	text := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}

		return r
	}, *reason))

	if r := []rune(text); len(r) > maxReasonRunes {
		text = strings.TrimSpace(string(r[:maxReasonRunes]))
	}

	return pgtype.Text{String: text, Valid: text != ""}
}
