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
var ApplicationStatuses = []string{"new", "saved", "applied", "interview", "offer", "rejected", "discarded"}

// DiscardReasons are the values of the contract's DiscardReason enum (api/openapi.yaml), the only reasons a job can
// be discarded with (DECISIONS 2026-12-09). A test in internal/httpapi keeps this list equal to the generated type.
var DiscardReasons = []string{
	"salary",
	"role",
	"seniority",
	"skills",
	"location",
	"company",
	"applied_elsewhere",
	"other",
}

// ErrInvalidReason means the status is discarded and the reason is missing or not one of DiscardReasons.
var ErrInvalidReason = errors.New("jobs: discarded needs one of the discard reasons")

// ErrInvalidStatus means the status is not one of ApplicationStatuses.
var ErrInvalidStatus = errors.New("jobs: invalid status")

// SetStatus stores the user's application status for a job. `new` deletes the user's own row (no status); any
// other status upserts it. `discarded` needs one of DiscardReasons (else ErrInvalidReason); any other status clears
// the reason. It writes the user's own user_jobs row and nothing else: never a score (spec C-003).
// A closed job can still be given a status; an unknown or unparsed one is ErrNotFound. An id that is not a shared job
// is tried as one of the user's own added jobs (F18), whose status is stored on the added job itself.
func (s *Service) SetStatus(ctx context.Context, userID, jobID uuid.UUID, status string, reason *string) error {
	if !slices.Contains(ApplicationStatuses, status) {
		return ErrInvalidStatus
	}

	if status == StatusDiscarded && (reason == nil || !slices.Contains(DiscardReasons, *reason)) {
		return ErrInvalidReason
	}

	_, err := s.q.GetRankableJob(ctx, store.GetRankableJobParams{
		UserID: pgtype.UUID{Bytes: userID, Valid: true}, ID: pgtype.UUID{Bytes: jobID, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) { // not a shared job: one of the caller's own added jobs, or nothing
		return s.setAddedStatus(ctx, userID, jobID, status, reason)
	}

	if err != nil {
		return fmt.Errorf("jobs: set status: %w", err)
	}

	uid, jid := pgtype.UUID{Bytes: userID, Valid: true}, pgtype.UUID{Bytes: jobID, Valid: true}
	if status == StatusNew {
		err = s.q.DeleteUserJob(ctx, store.DeleteUserJobParams{UserID: uid, JobID: jid})
	} else {
		keep := pgtype.Text{}
		if status == StatusDiscarded {
			keep = cleanReason(reason)
		}

		err = s.q.UpsertUserJobStatus(ctx, store.UpsertUserJobStatusParams{
			UserID: uid, JobID: jid, Status: pgtype.Text{String: status, Valid: true}, DiscardReason: keep,
		})
	}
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
