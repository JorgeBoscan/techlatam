package companiesadmin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Check fetches one company now, in one transaction: lock the source, check the target, the source's state and the
// cooldown, start, write the audit row, commit. A start that fails rolls everything back, so a Check that did not
// start leaves no audit row and uses no cooldown. The target must be an enabled target of the settings set with the
// admin's pending changes applied, and a row of the companies table; nothing else is ever handed to the starter
// (AGENTS.md exception 7). It returns when the next Check of the company is allowed (nil with no cooldown).
func (s *Service) Check(ctx context.Context, admin uuid.UUID, site, board string) (*time.Time, error) {
	st, err := s.load(ctx)
	if err != nil {
		return nil, err
	}

	q := store.New(s.cfg.Pool)

	if _, err = q.AdminCompanyByTarget(
		ctx, store.AdminCompanyByTargetParams{Source: site, Board: board},
	); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, fmt.Errorf("companiesadmin: reading the company: %w", err)
	}

	if !isTarget(st.set, site, board) {
		return nil, &ConflictError{Reason: ReasonDisabled}
	}

	cooldown := st.set.Global.Admin.SourceRerunCooldown()
	entry := auditEntry(admin, actionCheck, targetCompany, targetID(site, board), reasonCheck)
	entry.DetailsJson = []byte(fmt.Sprintf(`{"cooldown_hours":%d}`, int(cooldown/time.Hour)))

	at, err := s.inTx(ctx, entry, func(q *store.Queries) error {
		return s.refuseOrStart(ctx, q, site, board, cooldown)
	})
	if err != nil {
		return nil, err
	}

	if cooldown == 0 {
		return nil, nil //nolint:nilnil // no cooldown means no next time: the caller reports null
	}

	next := at.Add(cooldown).UTC()

	return &next, nil
}

// isTarget says whether the set reads board on site: an enabled company of an ATS site.
func isTarget(set *settings.Set, site, board string) bool {
	return slices.ContainsFunc(set.Targets(site), func(t settings.Target) bool { return t.ID == board })
}

// refuseOrStart takes the source's lock (the one a source re-run takes too), refuses a source whose run is going or a
// Check of this company that is still queued or cooling down, and otherwise starts the fetch.
func (s *Service) refuseOrStart(
	ctx context.Context,
	q *store.Queries,
	site, board string,
	cooldown time.Duration,
) error {
	if err := q.LockSourceRerun(ctx, site); err != nil {
		return fmt.Errorf("companiesadmin: lock: %w", err)
	}

	now := s.cfg.Now()

	last, found, err := lastCheck(ctx, q, site, board)
	if err != nil {
		return err
	}

	if err = s.refuseRunning(ctx, q, site, board, now, found, last); err != nil {
		return err
	}

	if next := cooldownEnd(last, cooldown, now); found && next != nil {
		return &ConflictError{Reason: ReasonCooldown, NextAt: next}
	}

	if err = s.cfg.Starter.Start(ctx, site, board); err != nil {
		s.cfg.Log.ErrorContext(ctx, "company check: the run could not be started", "source", site, "err", err)

		return ErrUnavailable
	}

	return nil
}

// refuseRunning is a conflict when the source's own run is unfinished and not interrupted (it would fetch the company
// anyway) or the company's previous Check has not been answered yet.
func (s *Service) refuseRunning(
	ctx context.Context, q *store.Queries, site, board string, now time.Time, found bool, last time.Time,
) error {
	runs, err := q.AdminSourceRuns(ctx)
	if err != nil {
		return fmt.Errorf("companiesadmin: reading the runs: %w", err)
	}

	for _, r := range runs {
		if r.Source == site && !r.FinishedAt.Valid && !metrics.Interrupted(r, now, s.cfg.IngestTimeout) {
			return &ConflictError{Reason: ReasonRunning}
		}
	}

	if !found {
		return nil
	}

	row, err := q.AdminCompanyByTarget(ctx, store.AdminCompanyByTargetParams{Source: site, Board: board})
	if err != nil {
		return fmt.Errorf("companiesadmin: reading the company: %w", err)
	}

	b := &rowBuilder{now: now, maxAge: s.cfg.MaxEventAge}
	if c := b.checkState(last, row.LastOkAt, row.LastFailedAt); c != nil && c.State == CheckStarting {
		return &ConflictError{Reason: ReasonRunning}
	}

	return nil
}

// lastCheck is when the company was last checked by hand; found is false when it never was.
func lastCheck(ctx context.Context, q *store.Queries, site, board string) (at time.Time, found bool, err error) {
	got, err := q.LastCompanyCheck(ctx, targetID(site, board))
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}

	if err != nil {
		return time.Time{}, false, fmt.Errorf("companiesadmin: reading the last check: %w", err)
	}

	return got.Time, true, nil
}
