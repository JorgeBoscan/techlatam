package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JorgeBoscan/techlatam/internal/account"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

var replaySteps = []replayStep{
	{kindDeletions, stepDeletions},
	{kindResets, stepResets},
	{kindAccountRows, stepAccountRows},
	{"copies", stepCopies},
	{kindWithdrawalEffects, stepWithdrawals},
	{kindBans, stepBans},
	{kindPauses, stepPauses},
	{kindTokenRevocations, stepRevocations},
	{kindOauthRotations, stepOAuth},
	{kindOverrides, stepOverrides},
	{kindSecondFactors, stepFactors},
	{kindAiGrantRevocations, stepGrants},
}

// replayStep is one kind of re-applied change. The order matters and is the runbook's: deletions first (so an email
// is free for a minimal row), resets before the consent copies (a reset deletes every consent of the account), the
// minimal account rows before the audit rows that name them, and the withdrawal effects after the copies.
type replayStep struct {
	name string
	run  func(context.Context, *store.Queries, *replayPlan) error
}

// stepError names the step that failed. Its text is fixed; the cause is kept only for its SQLSTATE.
type stepError struct {
	step  string
	cause error
}

func (e *stepError) Error() string { return "step " + e.step + " failed" }

func (e *stepError) Unwrap() error { return e.cause }

// printStep prints which step failed and the SQLSTATE of its cause, never the cause's text.
func printStep(err error) {
	var se *stepError
	if errors.As(err, &se) {
		say(stderr, "restore-replay: step %s", se.step)
	}

	printSQLState(err)
}

// applyReplay runs every step and the replay record on tx, the restored side's transaction. The caller has checked the
// counts; any error rolls the whole transaction back (the caller's deferred rollback) and nothing is written.
func applyReplay(ctx context.Context, tx pgx.Tx, plan *replayPlan, since time.Time) error {
	q := store.New(tx)

	for _, s := range replaySteps {
		if err := s.run(ctx, q, plan); err != nil {
			return &stepError{s.name, err}
		}
	}

	err := q.InsertCLIAudit(ctx, store.InsertCLIAuditParams{
		Actor: "cli:" + osUser(), Action: replayAction, TargetType: "database", TargetID: text(replayTarget(since)),
		Reason: replayReason,
	})
	if err != nil {
		return &stepError{"record", err}
	}

	if err = tx.Commit(ctx); err != nil {
		return &stepError{"commit", err}
	}

	return nil
}

// stepDeletions (FR-006): DeleteUser, the statement the product's account deletion runs, which cascades. No identity
// provider call: the sign-in user was deleted there and is not restored. An account an audit row names cannot be
// deleted (RESTRICT) and aborts the whole apply.
func stepDeletions(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, id := range p.deletions {
		if _, err := q.DeleteUser(ctx, id); err != nil {
			return err //nolint:wrapcheck // the step's name is added by the caller; the text is never printed
		}
	}

	return nil
}

// stepResets (FR-007): the reset's own two statements through the shared function.
func stepResets(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, id := range p.resets {
		if err := account.ResetData(ctx, q, id); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

// stepAccountRows (FR-014): the minimal account row only, after the deletions.
func stepAccountRows(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, r := range p.accountRows {
		if err := q.ReplayInsertUserRow(ctx, store.ReplayInsertUserRowParams(r)); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

// stepCopies (FR-008): the records written after T, each at most once (ON CONFLICT or NOT EXISTS in the statements).
func stepCopies(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, copyKind := range []func(context.Context, *store.Queries, *replayPlan) error{
		copyConsents, copyAIUsage, copyAudit, copyReceipts, copyTombstones,
	} {
		if err := copyKind(ctx, q, p); err != nil {
			return err
		}
	}

	return nil
}

func copyConsents(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, r := range p.consents {
		if err := q.ReplayInsertConsent(ctx, store.ReplayInsertConsentParams(r)); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

func copyAIUsage(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, r := range p.aiUsage {
		if err := q.ReplayInsertAIUsage(ctx, r); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

func copyAudit(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, r := range p.audit {
		if err := q.ReplayInsertAudit(ctx, store.ReplayInsertAuditParams(r)); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

func copyReceipts(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, r := range p.receipts {
		if err := q.ReplayInsertReceipt(ctx, store.ReplayInsertReceiptParams(r)); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

func copyTombstones(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, r := range p.tombstones {
		if err := q.ReplayUpsertTombstone(ctx, store.ReplayUpsertTombstoneParams(r)); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

// stepWithdrawals (FR-009): the statement that deletes the purpose's stored data, for any withdrawal after T.
func stepWithdrawals(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, w := range p.withdrawals {
		if err := withdrawalEffects[w.purpose](q, ctx, w.user); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

// stepBans (FR-010): BanUser (status, status before the ban, ban time) and RevokeAllTokensForUser, the two statements
// of the product's ban. A banned or deleted account returns no row, which is not an error.
func stepBans(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, id := range p.bans {
		if _, err := q.BanUser(ctx, id); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err //nolint:wrapcheck // as above
		}

		if _, err := q.RevokeAllTokensForUser(ctx, id); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

// stepPauses (FR-015): SetOwnStatus active to paused, the owner's pause. No row (the status moved) is not an error.
func stepPauses(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, id := range p.pauses {
		_, err := q.SetOwnStatus(ctx, store.SetOwnStatusParams{ID: id, FromStatus: "active", ToStatus: "paused"})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

// stepRevocations (FR-011): RevokeTokenByID with the time the backup recorded.
func stepRevocations(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, r := range p.revocations {
		if err := q.RevokeTokenByID(ctx, store.RevokeTokenByIDParams(r)); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

// stepOAuth (FR-011): the five values a refresh rotation rewrites. A rotation cannot be redone without the raw token,
// so the hashes are copied; they are never shown.
func stepOAuth(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, r := range p.oauth {
		if err := q.ReplaySetOAuthHashes(ctx, store.ReplaySetOAuthHashesParams{
			ID: r.ID, Hash: r.Hash, ExpiresAt: r.ExpiresAt, PreviousRefreshHash: r.PreviousRefreshHash,
			RefreshHash: r.RefreshHash, RefreshExpiresAt: r.RefreshExpiresAt,
		}); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

// stepOverrides (FR-012): the backup's overrides replace the restored side's, with the overlay's own statements. A row
// held differently is deleted first, so a name the backup lacks does not survive the upsert's COALESCE.
func stepOverrides(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, r := range p.companyDeletes {
		if err := q.DeleteCompanyOverride(
			ctx,
			store.DeleteCompanyOverrideParams{Source: r.Source, Board: r.Board},
		); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	for _, r := range p.companyWrites {
		if err := q.DeleteCompanyOverride(
			ctx,
			store.DeleteCompanyOverrideParams{Source: r.Source, Board: r.Board},
		); err != nil {
			return err //nolint:wrapcheck // as above
		}

		if err := q.UpsertCompanyOverride(ctx, store.UpsertCompanyOverrideParams{
			Source: r.Source, Board: r.Board, Name: r.Name, Enabled: r.Enabled, UpdatedBy: r.UpdatedBy,
		}); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return stepSourceOverrides(ctx, q, p)
}

func stepSourceOverrides(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, r := range p.sourceDeletes {
		if err := q.DeleteSourceOverride(ctx, r.Source); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	for _, r := range p.sourceWrites {
		if err := q.UpsertSourceOverride(ctx, store.UpsertSourceOverrideParams{
			Source: r.Source, Enabled: r.Enabled, UpdatedBy: r.UpdatedBy,
		}); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

// stepFactors (FR-012): the backup's second-factor row for admins on both sides; a row only the restored side has is
// deleted. The sealed secret is copied as bytes and never shown.
func stepFactors(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, id := range p.factorDeletes {
		if err := q.ReplayDeleteSecondFactor(ctx, id); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	for _, r := range p.factorWrites {
		if err := q.ReplayUpsertSecondFactor(ctx, store.ReplayUpsertSecondFactorParams(r)); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}

// stepGrants (FR-012): DeleteAIGrant for a grant the backup lacks. A grant given after T is not added back.
func stepGrants(ctx context.Context, q *store.Queries, p *replayPlan) error {
	for _, id := range p.grantRevocations {
		if _, err := q.DeleteAIGrant(ctx, id); err != nil {
			return err //nolint:wrapcheck // as above
		}
	}

	return nil
}
