package jobs

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Added jobs (F18) join a user's list here and only here: the owner's rows are read next to the shared ones, in the
// shape the ranking already takes, so Today, My applications, the detail page and the MCP tools need no code of
// their own. Every added-job query filters on the owner; nothing reads another user's rows, and the shared query
// is not touched.

// candidate is one stored job to rank: a shared job, or one of the caller's own added jobs.
type candidate struct {
	row   store.ListRankableJobsRow
	added bool
	// slim marks a shared job read from the cached set: its place, company, sources and the origins of its features are
	// not in the row; fillDetails reads them for the jobs of the page (T019).
	slim bool
}

// sharedExtras is what only a shared job carries: its stored application questions and when the caller reported it.
type sharedExtras struct {
	questions  []byte
	reportedAt pgtype.Timestamptz
}

// candidates are the shared jobs (read again only when the set changed) with the caller's own state on each, and the
// caller's added jobs. states are the caller's own rows, read for this call; the hidden jobs and the added jobs are
// read on every call too, filtered on the caller.
func (s *Service) candidates(
	ctx context.Context, userID uuid.UUID, states []store.ListUserJobStatesRow,
) ([]candidate, error) {
	uid := pgtype.UUID{Bytes: userID, Valid: true}

	shared, err := s.shared.get(ctx, s.q, s.cacheNow())
	if err != nil {
		return nil, err
	}

	hiddenIDs, err := s.q.ListUserHiddenJobs(ctx, uid)
	if err != nil {
		return nil, err //nolint:wrapcheck // List wraps it
	}

	added, err := s.q.ListRankableAddedJobs(ctx, uid)
	if err != nil {
		return nil, err //nolint:wrapcheck // List wraps it
	}

	out := merge(shared, states, hiddenIDs)
	out = slices.Grow(out, len(added))

	for _, r := range added {
		out = append(out, candidate{row: store.ListRankableJobsRow(r), added: true})
	}

	return out, nil
}

// merge is the shared jobs the caller has not reported as closed or wrong-place, each with the caller's status. It
// builds new rows: the cached ones are never written to.
func merge(
	shared []store.ListSharedRankableJobsRow, states []store.ListUserJobStatesRow, hiddenIDs []pgtype.UUID,
) []candidate {
	stateOf := make(map[pgtype.UUID]store.ListUserJobStatesRow, len(states))
	for _, st := range states {
		stateOf[st.JobID] = st
	}

	hidden := make(map[pgtype.UUID]struct{}, len(hiddenIDs))
	for _, id := range hiddenIDs {
		hidden[id] = struct{}{}
	}

	out := make([]candidate, 0, len(shared))

	for _, r := range shared {
		if _, gone := hidden[r.ID]; gone {
			continue
		}

		row := store.ListRankableJobsRow{
			ID: r.ID, Title: r.Title, Summary: r.Summary, PostedAt: r.PostedAt,
			FirstSeenAt: r.FirstSeenAt, FeaturesJson: r.FeaturesJson, EligibilityJson: r.EligibilityJson,
		}

		if st, ok := stateOf[r.ID]; ok {
			row.UserStatus, row.DiscardReason, row.HasUserRow = st.Status, st.DiscardReason, true
		}

		out = append(out, candidate{row: row, slim: true})
	}

	return out
}

// rankableRow reads one job for the caller: a shared open job with its extras, or else one of their own added
// jobs (which have none). A job that is neither is ErrNotFound, whoever owns it.
func (s *Service) rankableRow(
	ctx context.Context, userID, jobID uuid.UUID,
) (store.ListRankableJobsRow, sharedExtras, error) {
	uid, jid := pgtype.UUID{Bytes: userID, Valid: true}, pgtype.UUID{Bytes: jobID, Valid: true}

	row, err := s.q.GetRankableJob(ctx, store.GetRankableJobParams{UserID: uid, ID: jid})

	switch {
	case err == nil && row.JobStatus == "open":
		return store.ListRankableJobsRow{
			ID: row.ID, Title: row.Title, Summary: row.Summary, Location: row.Location, PostedAt: row.PostedAt,
			FirstSeenAt: row.FirstSeenAt, CompanyName: row.CompanyName, FeaturesJson: row.FeaturesJson,
			EligibilityJson: row.EligibilityJson, SourcesJson: row.SourcesJson, UserStatus: row.UserStatus,
			DiscardReason: row.DiscardReason, HasUserRow: row.HasUserRow,
		}, sharedExtras{questions: row.ApplicationQuestionsJson, reportedAt: row.ReportedAt}, nil
	case err == nil:
		return store.ListRankableJobsRow{}, sharedExtras{}, ErrNotFound // a closed job
	case errors.Is(err, pgx.ErrNoRows):
		added, addErr := s.addedRow(ctx, userID, jobID)

		return added, sharedExtras{}, addErr
	}

	return store.ListRankableJobsRow{}, sharedExtras{}, fmt.Errorf("jobs: get: %w", err)
}

// addedRow reads one of the caller's added jobs.
func (s *Service) addedRow(ctx context.Context, userID, jobID uuid.UUID) (store.ListRankableJobsRow, error) {
	row, err := s.q.GetRankableAddedJob(ctx, store.GetRankableAddedJobParams{
		UserID: pgtype.UUID{Bytes: userID, Valid: true}, ID: pgtype.UUID{Bytes: jobID, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.ListRankableJobsRow{}, ErrNotFound
	}

	if err != nil {
		return store.ListRankableJobsRow{}, fmt.Errorf("jobs: get added job: %w", err)
	}

	return store.ListRankableJobsRow(row), nil
}

// UnrankedAdded returns one of the caller's added jobs without a score: its stored facts and complete source, an
// empty analysis. The add path uses it when the user has no profile yet (or no scoring data is loaded), so the add
// still answers. Another user's job is ErrNotFound.
func (s *Service) UnrankedAdded(ctx context.Context, userID, jobID uuid.UUID) (Item, error) {
	row, err := s.addedRow(ctx, userID, jobID)
	if err != nil {
		return Item{}, err
	}

	r, _, ok := decodeRow(row, false)
	if !ok {
		return Item{}, fmt.Errorf("jobs: stored data of job %s is unreadable", jobID)
	}

	return r.item, nil
}

// setAddedStatus stores the caller's status on one of their added jobs, with the rules of a shared job: new clears
// it, and the reason is kept only with discarded. Zero rows changed means the job is not theirs.
func (s *Service) setAddedStatus(ctx context.Context, userID, jobID uuid.UUID, status string, reason *string) error {
	var stored, keep pgtype.Text

	if status != StatusNew {
		stored = pgtype.Text{String: status, Valid: true}
	}

	if status == StatusDiscarded {
		keep = cleanReason(reason)
	}

	n, err := s.q.SetAddedJobStatus(ctx, store.SetAddedJobStatusParams{
		UserID: pgtype.UUID{Bytes: userID, Valid: true}, ID: pgtype.UUID{Bytes: jobID, Valid: true},
		Status: stored, DiscardReason: keep,
	})
	if err != nil {
		return fmt.Errorf("jobs: set added job status: %w", err)
	}

	if n != 1 {
		return ErrNotFound
	}

	return nil
}
