package main

import (
	"bytes"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The kinds, as printed and as --expect names them; the apply steps carry the same names.
const (
	kindDeletions          = "deletions"
	kindResets             = "resets"
	kindAccountRows        = "account_rows"
	kindConsents           = "consents"
	kindAiUsage            = "ai_usage"
	kindAdminAudit         = "admin_audit"
	kindConsentReceipts    = "consent_receipts"
	kindTombstones         = "tombstones"
	kindWithdrawalEffects  = "withdrawal_effects"
	kindBans               = "bans"
	kindPauses             = "pauses"
	kindTokenRevocations   = "token_revocations"
	kindOauthRotations     = "oauth_rotations"
	kindOverrides          = "overrides"
	kindSecondFactors      = "second_factors"
	kindAiGrantRevocations = "ai_grant_revocations"
)

// withdrawalEffects maps every consent purpose the schema allows to the product's statement that deletes the data the
// purpose stored; nil means the purpose stores no data, so only its consent record is copied (cvstats/consent.go).
// TestReplay_EveryConsentPurposeHasAWithdrawalEffect fails when the schema gets a purpose that is not here.
var withdrawalEffects = map[string]func(*store.Queries, context.Context, pgtype.UUID) error{
	"ai_run":        (*store.Queries).DeleteCVContents, // rank/consent.go withdraw
	"tailoring":     (*store.Queries).DeleteTailorings, // tailor/state.go withdraw
	"cv_statistics": nil,
}

type withdrawal struct {
	user    pgtype.UUID
	purpose string
}

// replayPlan is everything one run would change on the restored database, by kind. It holds ids, times and the rows
// that are copied back; none of it is ever printed (only the lengths are).
type replayPlan struct {
	deletions        []pgtype.UUID
	resets           []pgtype.UUID
	accountRows      []store.ReplayUsersCreatedAfterRow
	consents         []store.Consent
	aiUsage          []store.ReplayInsertAIUsageParams
	audit            []store.AdminAudit
	receipts         []store.ConsentReceipt
	tombstones       []store.DeletedSubject
	withdrawals      []withdrawal
	bans             []pgtype.UUID
	pauses           []pgtype.UUID
	revocations      []store.ReplayRevokedRow
	oauth            []store.ReplayOAuthHashesRow
	companyWrites    []store.CompanyOverride
	companyDeletes   []store.CompanyOverride
	sourceWrites     []store.SourceOverride
	sourceDeletes    []store.SourceOverride
	factorWrites     []store.AdminSecondFactor
	factorDeletes    []pgtype.UUID
	grantRevocations []pgtype.UUID
}

type userState struct {
	status  string
	created time.Time
}

// planner reads both sides and decides each kind. OLD is only ever read through oldQ; restored through newQ.
type planner struct {
	ctx        context.Context //nolint:containedctx // a short-lived value object for one run, never stored
	oldQ, newQ *store.Queries
	since      time.Time
	from       time.Time // since minus the margin: copies start here and select by id, never by time alone

	oldUsers, newUsers map[pgtype.UUID]userState
	survivors          map[pgtype.UUID]bool // accounts on the restored side that stay after the deletions
	plan               replayPlan
}

// receiptKey is the whole row: consent_receipts has no primary key, so two rows are the same when every column is.
type receiptKey struct {
	subject, fingerprint, purpose, version string
	granted                                bool
	consented, kept                        int64
}

// replayKindNames is the kinds the command prints, in order.
func replayKindNames() []string {
	var p replayPlan

	counts := p.counts()
	names := make([]string, len(counts))

	for i, c := range counts {
		names[i] = c.kind
	}

	return names
}

// counts is one number per kind, in the order the command prints them.
func (p *replayPlan) counts() []kindCount {
	return []kindCount{
		{kindDeletions, int64(len(p.deletions))},
		{kindResets, int64(len(p.resets))},
		{kindAccountRows, int64(len(p.accountRows))},
		{kindConsents, int64(len(p.consents))},
		{kindAiUsage, int64(len(p.aiUsage))},
		{kindAdminAudit, int64(len(p.audit))},
		{kindConsentReceipts, int64(len(p.receipts))},
		{kindTombstones, int64(len(p.tombstones))},
		{kindWithdrawalEffects, int64(len(p.withdrawals))},
		{kindBans, int64(len(p.bans))},
		{kindPauses, int64(len(p.pauses))},
		{kindTokenRevocations, int64(len(p.revocations))},
		{kindOauthRotations, int64(len(p.oauth))},
		{
			kindOverrides,
			int64(len(p.companyWrites) + len(p.companyDeletes) + len(p.sourceWrites) + len(p.sourceDeletes)),
		},
		{kindSecondFactors, int64(len(p.factorWrites) + len(p.factorDeletes))},
		{kindAiGrantRevocations, int64(len(p.grantRevocations))},
	}
}

// buildPlan reads both sides and returns what a run would change.
func buildPlan(ctx context.Context, oldQ, newQ *store.Queries, since time.Time) (*replayPlan, error) {
	p := &planner{ctx: ctx, oldQ: oldQ, newQ: newQ, since: since, from: since.Add(-replayMargin)}

	for _, step := range []func() error{
		p.loadUsers, p.planDeletions, p.planAudit, p.planAccountRows, p.planConsents, p.planAIUsage, p.planReceipts,
		p.planTombstones, p.planBans, p.planPauses, p.planRevocations, p.planOAuth, p.planOverrides, p.planFactors,
		p.planGrants,
	} {
		if err := step(); err != nil {
			return nil, err
		}
	}

	return &p.plan, nil
}

func (p *planner) fromTS() pgtype.Timestamptz { return tstz(p.from) }

func (p *planner) loadUsers() error {
	var err error

	if p.oldUsers, err = userStates(p.ctx, p.oldQ); err != nil {
		return err
	}

	p.newUsers, err = userStates(p.ctx, p.newQ)

	return err
}

func userStates(ctx context.Context, q *store.Queries) (map[pgtype.UUID]userState, error) {
	rows, err := q.ReplayUserStates(ctx)
	if err != nil {
		return nil, err
	}

	out := make(map[pgtype.UUID]userState, len(rows))
	for _, r := range rows {
		out[r.ID] = userState{r.Status, r.CreatedAt.Time}
	}

	return out, nil
}

// planDeletions: accounts on the restored side, created at or before T, that the backup lacks (FR-006). An account
// created after T, which can only be a sign-up after the promotion, is never a candidate.
func (p *planner) planDeletions() error {
	p.survivors = map[pgtype.UUID]bool{}

	for id, st := range p.newUsers {
		if _, onOld := p.oldUsers[id]; !onOld && !st.created.After(p.since) {
			p.plan.deletions = append(p.plan.deletions, id)
			continue
		}

		p.survivors[id] = true
	}

	sortUUIDs(p.plan.deletions)

	return nil
}

// planAudit: the audit rows the restored side lacks, and from them the accounts an admin reset after T (FR-007).
func (p *planner) planAudit() error {
	old, err := p.oldQ.ReplayAuditAfter(p.ctx, p.fromTS())
	if err != nil {
		return err
	}

	have, err := p.newQ.ReplayAuditAfter(p.ctx, p.fromTS())
	if err != nil {
		return err
	}

	onNew := map[pgtype.UUID]bool{}
	for _, r := range have {
		onNew[r.ID] = true
	}

	reset := map[pgtype.UUID]bool{}

	for _, r := range old {
		if onNew[r.ID] {
			continue
		}

		p.plan.audit = append(p.plan.audit, r)

		if target, ok := parseTarget(
			r.TargetID.String,
		); ok && r.Action == "user.reset" && p.survivors[target] &&
			!reset[target] {
			reset[target] = true
			p.plan.resets = append(p.plan.resets, target)
		}
	}

	sortUUIDs(p.plan.resets)

	return nil
}

// parseTarget reads an audit row's target id as an account id.
func parseTarget(s string) (pgtype.UUID, bool) {
	id, err := uuid.Parse(s)

	return pgtype.UUID{Bytes: id, Valid: err == nil}, err == nil
}

// planAccountRows (FR-014): accounts created after T that were banned after T, or are the admin of an audit row that
// will be copied, and that the restored side lacks. Only their minimal row comes back.
func (p *planner) planAccountRows() error {
	created, err := p.oldQ.ReplayUsersCreatedAfter(p.ctx, p.fromTS())
	if err != nil {
		return err
	}

	admins := map[pgtype.UUID]bool{}
	for _, r := range p.plan.audit {
		if r.AdminUserID.Valid {
			admins[r.AdminUserID] = true
		}
	}

	for _, u := range created {
		if _, onNew := p.newUsers[u.ID]; onNew {
			continue
		}

		if admins[u.ID] || (u.BannedAt.Valid && u.BannedAt.Time.After(p.from)) {
			p.plan.accountRows = append(p.plan.accountRows, u)
		}
	}

	return nil
}

// planConsents: the consent rows the restored side lacks, for accounts that stay; and for every withdrawal among them
// the purpose's data to delete. Any withdrawal after T counts, not only the latest consent row (research finding 2).
func (p *planner) planConsents() error {
	old, err := p.oldQ.ReplayConsentsAfter(p.ctx, p.fromTS())
	if err != nil {
		return err
	}

	have, err := p.newQ.ReplayConsentsAfter(p.ctx, p.fromTS())
	if err != nil {
		return err
	}

	onNew := map[pgtype.UUID]bool{}
	for _, r := range have {
		onNew[r.ID] = true
	}

	seen := map[withdrawal]bool{}

	for _, r := range old {
		if onNew[r.ID] || !p.survivors[r.UserID] {
			continue
		}

		p.plan.consents = append(p.plan.consents, r)

		w := withdrawal{r.UserID, r.Purpose}
		if effect := withdrawalEffects[r.Purpose]; !r.Granted && effect != nil && !seen[w] {
			seen[w] = true
			p.plan.withdrawals = append(p.plan.withdrawals, w)
		}
	}

	return nil
}

// planAIUsage: the ledger rows the restored side lacks. A user or an AI ranking it lacks is cleared, the way the
// schema's own ON DELETE SET NULL rule clears it.
func (p *planner) planAIUsage() error {
	missing, rankings, err := p.missingAIUsage()
	if err != nil {
		return err
	}

	existing, err := p.newQ.ReplayExistingRankingIDs(p.ctx, rankings)
	if err != nil {
		return err
	}

	rankingOnNew := idSet(existing)
	minimal := p.minimalRowIDs() // their rows are inserted before the copies (step account_rows)

	for _, r := range missing {
		params := store.ReplayInsertAIUsageParams(r)
		if !p.survivors[r.UserID] && !minimal[r.UserID] {
			params.UserID = pgtype.UUID{}
		}

		if !rankingOnNew[r.AiRankingID] {
			params.AiRankingID = pgtype.UUID{}
		}

		p.plan.aiUsage = append(p.plan.aiUsage, params)
	}

	return nil
}

// minimalRowIDs is the accounts whose minimal row (FR-014) the apply brings back before it copies any record.
func (p *planner) minimalRowIDs() map[pgtype.UUID]bool {
	out := make(map[pgtype.UUID]bool, len(p.plan.accountRows))
	for _, r := range p.plan.accountRows {
		out[r.ID] = true
	}

	return out
}

// missingAIUsage is the backup's ledger rows after T that the restored side lacks, and the AI rankings they name.
func (p *planner) missingAIUsage() (missing []store.AiUsage, rankings []pgtype.UUID, err error) {
	old, err := p.oldQ.ReplayAIUsageAfter(p.ctx, p.fromTS())
	if err != nil {
		return nil, nil, err
	}

	have, err := p.newQ.ReplayAIUsageAfter(p.ctx, p.fromTS())
	if err != nil {
		return nil, nil, err
	}

	onNew := map[pgtype.UUID]bool{}
	for _, r := range have {
		onNew[r.ID] = true
	}

	for _, r := range old {
		if onNew[r.ID] {
			continue
		}

		missing = append(missing, r)

		if r.AiRankingID.Valid {
			rankings = append(rankings, r.AiRankingID)
		}
	}

	return missing, rankings, nil
}

func keyOf(r store.ConsentReceipt) receiptKey {
	return receiptKey{string(r.SubjectKey), r.KeyFingerprint, r.Purpose, r.TextVersion, r.Granted,
		r.ConsentedAt.Time.UnixMicro(), r.KeptAt.Time.UnixMicro()}
}

func (p *planner) planReceipts() error {
	old, err := p.oldQ.ReplayReceiptsAfter(p.ctx, p.fromTS())
	if err != nil {
		return err
	}

	have, err := p.newQ.ReplayReceiptsAfter(p.ctx, p.fromTS())
	if err != nil {
		return err
	}

	onNew := map[receiptKey]bool{}
	for _, r := range have {
		onNew[keyOf(r)] = true
	}

	for _, r := range old {
		if !onNew[keyOf(r)] {
			p.plan.receipts = append(p.plan.receipts, r)
		}
	}

	return nil
}

// planTombstones: the deletion tombstones the restored side lacks, or holds with an earlier time.
func (p *planner) planTombstones() error {
	old, err := p.oldQ.ReplayTombstonesAfter(p.ctx, p.fromTS())
	if err != nil {
		return err
	}

	have, err := p.newQ.ReplayTombstonesAfter(p.ctx, tstz(time.Unix(0, 0)))
	if err != nil {
		return err
	}

	at := map[string]time.Time{}
	for _, r := range have {
		at[r.CognitoSub] = r.DeletedAt.Time
	}

	for _, r := range old {
		if t, ok := at[r.CognitoSub]; !ok || t.Before(r.DeletedAt.Time) {
			p.plan.tombstones = append(p.plan.tombstones, r)
		}
	}

	return nil
}

// planBans (FR-010): banned on the backup, not banned on the restored side. Decided by state, never by the time of the
// ban, so a ban whose transaction began long before T is still redone.
func (p *planner) planBans() error {
	ids, err := p.oldQ.ReplayBannedUserIDs(p.ctx)
	if err != nil {
		return err
	}

	for _, id := range ids {
		st, onNew := p.newUsers[id]
		if onNew && p.survivors[id] && st.status != "banned" && st.status != "deleted" {
			p.plan.bans = append(p.plan.bans, id)
		}
	}

	sortUUIDs(p.plan.bans)

	return nil
}

// planPauses (FR-015): an account paused by its owner on the backup and active on the restored side.
func (p *planner) planPauses() error {
	ids, err := p.oldQ.ReplayPausedUserIDs(p.ctx)
	if err != nil {
		return err
	}

	for _, id := range ids {
		if st, onNew := p.newUsers[id]; onNew && p.survivors[id] && st.status == "active" {
			p.plan.pauses = append(p.plan.pauses, id)
		}
	}

	sortUUIDs(p.plan.pauses)

	return nil
}

// planRevocations (FR-011): tokens revoked on the backup and live on the restored side, by state like the bans.
func (p *planner) planRevocations() error {
	rows, err := p.oldQ.ReplayRevoked(p.ctx)
	if err != nil {
		return err
	}

	ids := make([]pgtype.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}

	states, err := p.newQ.ReplayTokenStates(p.ctx, ids)
	if err != nil {
		return err
	}

	live := map[pgtype.UUID]bool{}

	for _, s := range states {
		if !s.RevokedAt.Valid {
			live[s.ID] = true
		}
	}

	for _, r := range rows {
		if live[r.ID] {
			p.plan.revocations = append(p.plan.revocations, r)
		}
	}

	return nil
}

// planOAuth (FR-011): OAuth connections on both sides whose access or refresh hash differ: a rotation after T.
func (p *planner) planOAuth() error {
	old, err := p.oldQ.ReplayOAuthHashes(p.ctx)
	if err != nil {
		return err
	}

	cur, err := p.newQ.ReplayOAuthHashes(p.ctx)
	if err != nil {
		return err
	}

	onNew := map[pgtype.UUID]store.ReplayOAuthHashesRow{}
	for _, r := range cur {
		onNew[r.ID] = r
	}

	for _, r := range old {
		if n, ok := onNew[r.ID]; ok && (n.Hash != r.Hash || n.RefreshHash != r.RefreshHash) {
			p.plan.oauth = append(p.plan.oauth, r)
		}
	}

	return nil
}

// planOverrides (FR-012): the backup's source and company overrides replace the restored side's.
func (p *planner) planOverrides() error {
	oldC, err := p.oldQ.ListCompanyOverrides(p.ctx)
	if err != nil {
		return err
	}

	newC, err := p.newQ.ListCompanyOverrides(p.ctx)
	if err != nil {
		return err
	}

	oldS, err := p.oldQ.ListSourceOverrides(p.ctx)
	if err != nil {
		return err
	}

	newS, err := p.newQ.ListSourceOverrides(p.ctx)
	if err != nil {
		return err
	}

	p.plan.companyWrites, p.plan.companyDeletes = diffOverrides(oldC, newC,
		func(r store.CompanyOverride) string { return r.Source + "\x00" + r.Board },
		func(a, b store.CompanyOverride) bool { return a.Enabled == b.Enabled && a.Name == b.Name })
	p.plan.sourceWrites, p.plan.sourceDeletes = diffOverrides(oldS, newS,
		func(r store.SourceOverride) string { return r.Source },
		func(a, b store.SourceOverride) bool { return a.Enabled == b.Enabled })

	return nil
}

// diffOverrides is the rows of old that cur lacks or holds differently (to write) and the rows only cur has (to
// delete).
func diffOverrides[T any](old, cur []T, key func(T) string, same func(a, b T) bool) (writes, deletes []T) {
	onNew := map[string]T{}
	for _, r := range cur {
		onNew[key(r)] = r
	}

	onOld := map[string]bool{}

	for _, r := range old {
		onOld[key(r)] = true

		if n, ok := onNew[key(r)]; !ok || !same(r, n) {
			writes = append(writes, r)
		}
	}

	for _, r := range cur {
		if !onOld[key(r)] {
			deletes = append(deletes, r)
		}
	}

	return writes, deletes
}

// planFactors (FR-012): for accounts on both sides, the backup's second-factor row wins; a row only the restored side
// has is deleted.
func (p *planner) planFactors() error {
	old, err := p.oldQ.ReplaySecondFactors(p.ctx)
	if err != nil {
		return err
	}

	cur, err := p.newQ.ReplaySecondFactors(p.ctx)
	if err != nil {
		return err
	}

	onNew := map[pgtype.UUID]store.AdminSecondFactor{}
	for _, r := range cur {
		onNew[r.UserID] = r
	}

	onOld := map[pgtype.UUID]bool{}

	for _, r := range old {
		onOld[r.UserID] = true

		if n, ok := onNew[r.UserID]; p.survivors[r.UserID] && (!ok || !sameFactor(r, n)) {
			p.plan.factorWrites = append(p.plan.factorWrites, r)
		}
	}

	p.plan.factorDeletes = p.factorsOnlyOnNew(cur, onOld)

	return nil
}

// factorsOnlyOnNew is the accounts that exist on both sides, have a second factor on the restored side and none on the
// backup.
func (p *planner) factorsOnlyOnNew(cur []store.AdminSecondFactor, onOld map[pgtype.UUID]bool) []pgtype.UUID {
	var out []pgtype.UUID

	for _, r := range cur {
		if _, userOnOld := p.oldUsers[r.UserID]; userOnOld && !onOld[r.UserID] && p.survivors[r.UserID] {
			out = append(out, r.UserID)
		}
	}

	sortUUIDs(out)

	return out
}

func sameFactor(old, cur store.AdminSecondFactor) bool {
	if !bytes.Equal(old.SecretSealed, cur.SecretSealed) {
		return false // another secret: a re-enrolment, the backup's row wins whole
	}

	// the same secret: the restored side is up to date when it is at least as far along (the upsert keeps the greater)
	return (cur.ConfirmedAt.Valid || !old.ConfirmedAt.Valid) && cur.LastStep >= old.LastStep &&
		cur.FailedCount >= old.FailedCount && !laterTime(old.LockedUntil, cur.LockedUntil)
}

// laterTime says whether a is a time and b is not or is earlier.
func laterTime(a, b pgtype.Timestamptz) bool { return a.Valid && (!b.Valid || a.Time.After(b.Time)) }

func tstz(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// planGrants (FR-012): AI grants the restored side has and the backup lacks are revoked. A grant the backup has and the
// restored side lacks is never added.
func (p *planner) planGrants() error {
	old, err := p.oldQ.ReplayAIGrantUserIDs(p.ctx)
	if err != nil {
		return err
	}

	cur, err := p.newQ.ReplayAIGrantUserIDs(p.ctx)
	if err != nil {
		return err
	}

	onOld := idSet(old)

	for _, id := range cur {
		if !onOld[id] && p.survivors[id] {
			p.plan.grantRevocations = append(p.plan.grantRevocations, id)
		}
	}

	sortUUIDs(p.plan.grantRevocations)

	return nil
}

func idSet(ids []pgtype.UUID) map[pgtype.UUID]bool {
	out := make(map[pgtype.UUID]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}

	return out
}

// sortUUIDs orders ids so a run's steps do not depend on map order.
func sortUUIDs(ids []pgtype.UUID) {
	slices.SortFunc(ids, func(a, b pgtype.UUID) int { return bytes.Compare(a.Bytes[:], b.Bytes[:]) })
}
