package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// replayMargin is the window around T inside which a row can be dated before T and still be missing from the
	// restored database: created_at DEFAULT now() is the start time of the writing transaction, which can commit
	// minutes later. Guards ignore rows inside it, and copies select by id (absent on the restored side) from T
	// minus the margin, never by time alone.
	replayMargin = 2 * time.Minute
	// replayAction is the admin_audit action of an applied replay; any such row after T makes a later run a no-op.
	replayAction = "database.restore_replay"
	replayReason = "Maintainer re-applied the protective changes a database restore undid, from the backup branch."
	replayUsage  = "usage: admin restore-replay --since <RFC 3339 time> [--apply --expect <kind=count,...>]"
)

// Exit codes of restore-replay. 0 is a dry run or an apply that finished, or a replay already applied for this T. 1 is
// a database that could not be read or an apply that failed and was rolled back. 3 is a schema version that is not
// the newest this command knows. 64 is a usage error. Each guard that refuses has its own code, so a script and the
// maintainer can tell which pair or which T is wrong; a refusal never writes.
const (
	exitReplayLineage   = 5  // the append-only records written before T differ between the two databases, or are empty
	exitReplayNotBackup = 6  // the current database holds no audit record after T: it is not the backup branch
	exitReplayWrongT    = 7  // a row after T plus the margin is on both databases: T is wrong
	exitReplaySwapped   = 8  // the restored database holds records older than the current one's newest: sides swapped
	exitReplayOtherT    = 9  // a replay for another T was already applied
	exitReplayNotPaused = 10 // apply only: the restored database's active settings are not paused
	exitReplayExpect    = 11 // apply only: the counts passed with --expect are not the ones the plan has
)

// migrationName reads the version out of a migration file name.
var migrationName = regexp.MustCompile(`^(\d+)_.*\.sql$`)

// replaySides are the two databases: OLD is the backup branch (the variable RESTORE_CURRENT_DATABASE_URL, read-only
// at the connection and at every transaction) and restored is the promoted one (read-only too, except in an apply).
type replaySides struct {
	old, restored         *pgxpool.Pool
	oldSpec, restoredSpec sideSpec
}

// replayOptions are the parsed flags.
type replayOptions struct {
	since  time.Time
	apply  bool
	expect map[string]int64
}

// replayTxs are the two snapshot transactions of one run.
type replayTxs struct{ old, restored pgx.Tx }

// refusal is a guard that said no: its message is fixed text, never a value from either database.
type refusal struct {
	code int
	msg  string
}

func init() { commands["restore-replay"] = restoreReplay } // a command is one registration and its own file

func (s replaySides) close() {
	for _, p := range []*pgxpool.Pool{s.old, s.restored} {
		if p != nil {
			p.Close()
		}
	}
}

// restoreReplay is `admin restore-replay --since T [--apply --expect <counts>]`, the automatic form of the runbook's
// step 9 (infra/RUNBOOK.md "Restore the database"). After an in-place restore to T it reads the backup branch (OLD)
// and the restored branch (NEW), refuses unless the guards prove they are the right pair at the right T, prints one
// count per kind, and with --apply re-applies to NEW, in one transaction, the protective changes the restore undid
// (account deletions, consent withdrawals and their data, bans, admin resets, token revocations, OAuth rotations,
// source and company switch-offs, second-factor resets, AI grant revocations) through the product's own statements,
// and copies back the records (AI usage, admin audit, consent receipts, tombstones, consents). It never prints an
// address, an id, an email, a hash or a row value, and never calls the identity provider. See the exit codes above.
//
// Two behaviours to know before an apply:
//   - OAuth connections: the backup's hashes win even where the restored side rotated them after the promotion, so that
//     client has to connect again; a rotation cannot be redone without the raw token, and keeping the restored side's
//     value would leave a client holding a token the backup (and the person's other devices) no longer knows.
//   - A minimal account row (FR-014) whose email or sign-in subject collides with a sign-up made on the restored side
//     after the promotion fails with a unique violation: the whole apply rolls back, nothing is written, and the
//     command exits 1 naming the step and the SQLSTATE (23505) only.
//
// Second factors: with the same secret the restored side keeps its higher last step, failed count and lock; with
// another secret (a re-enrolment after T) the backup's row wins whole.
func restoreReplay(ctx context.Context, args []string) int {
	opts, reason := parseReplay(args)
	if reason != "" {
		say(stderr, "%s; %s", replayUsage, reason)
		return exitUsageError
	}

	ctx, cancel := context.WithTimeout(ctx, restoreTimeout)
	defer cancel()

	sides, code := openReplaySides(ctx, opts.apply)
	if code != exitOK {
		return code
	}
	defer sides.close()

	return replay(ctx, sides, opts)
}

// parseReplay reads the flags; a non-empty reason is a usage error.
func parseReplay(args []string) (replayOptions, string) {
	flags := flag.NewFlagSet("restore-replay", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	since := flags.String("since", "", "the restore point T (RFC 3339)")
	apply := flags.Bool("apply", false, "re-apply, with --expect")
	expect := flags.String("expect", "", "the counts of the dry run, every kind")

	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return replayOptions{}, "a flag or an argument is not valid"
	}

	at, err := time.Parse(time.RFC3339, *since)
	if err != nil {
		return replayOptions{}, "--since is required and must be an RFC 3339 time"
	}

	if *apply != (*expect != "") {
		return replayOptions{}, "--apply and --expect go together"
	}

	opts := replayOptions{since: at.UTC(), apply: *apply}
	if !*apply {
		return opts, ""
	}

	if opts.expect = parseExpect(*expect); opts.expect == nil {
		return replayOptions{}, "--expect needs every kind once, as kind=count with a count of 0 or more"
	}

	return opts, ""
}

// parseExpect reads kind=count,... and returns nil unless every kind is there exactly once and nothing else is.
func parseExpect(raw string) map[string]int64 {
	names := replayKindNames()
	out := map[string]int64{}

	for part := range strings.SplitSeq(raw, ",") {
		key, val, ok := strings.Cut(part, "=")
		if !ok {
			return nil
		}

		n, err := strconv.ParseInt(val, 10, 64)
		if _, dup := out[key]; err != nil || n < 0 || dup {
			return nil
		}

		out[key] = n
	}

	if len(out) != len(names) {
		return nil
	}

	for _, k := range names {
		if _, ok := out[k]; !ok {
			return nil
		}
	}

	return out
}

// openReplaySides opens both databases from the same variables restore-check uses. OLD is always read-only at the
// connection; the restored side is too, except when apply is set.
func openReplaySides(ctx context.Context, apply bool) (replaySides, int) {
	s := replaySides{oldSpec: newSide("current"), restoredSpec: newSide("restored")}

	var code int

	if s.old, code = openReplaySide(ctx, s.oldSpec, true); code != exitOK {
		return replaySides{}, code
	}

	if s.restored, code = openReplaySide(ctx, s.restoredSpec, !apply); code != exitOK {
		s.old.Close()
		return replaySides{}, code
	}

	return s, exitOK
}

func openReplaySide(ctx context.Context, sd sideSpec, runtimeGuard bool) (*pgxpool.Pool, int) {
	address, used, code := namedAddress(ctx, sd.urlKey, sd.paramKey)
	if code != exitOK {
		return nil, code
	}

	if isPooled(address) {
		say(stderr, "admin: the address in %s is a pooled address; use the direct address", used)
		return nil, exitUsageError
	}

	pool, err := openPool(ctx, address, runtimeGuard)
	if err != nil {
		return nil, failReplay(sd.urlKey, err)
	}

	return pool, exitOK
}

// beginSnapshot starts a repeatable-read transaction: one consistent view for the whole run. Without write it is also
// read-only (the second read-only guard, after the connection's own).
func beginSnapshot(ctx context.Context, pool *pgxpool.Pool, write bool) (pgx.Tx, error) {
	mode := pgx.ReadOnly
	if write {
		mode = pgx.ReadWrite
	}

	return pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: mode})
}

// failReplay prints the fixed message of a read that failed: the variable (when known) and, when the server gave one,
// the SQLSTATE code. The error's own text is never printed: the driver puts the host, user and database in it, and a
// constraint error carries a key value.
func failReplay(variable string, err error) int {
	if variable != "" {
		say(stderr, "restore-replay: cannot read the database (%s)", variable)
	} else {
		say(stderr, "restore-replay: a read failed")
	}

	printSQLState(err)

	return exitFailed
}

func printSQLState(err error) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		say(stderr, "restore-replay: SQLSTATE %s", pgErr.Code)
	}
}

// beginReplayTxs starts the two snapshot transactions: OLD's is always read-only, the restored side's only when the
// run is not an apply. An apply first takes the account-creation lock (session level, on a connection of its own, which
// then also carries the transaction), so the snapshot is taken after the lock is granted and no sign-up can slip
// between them. The returned function rolls both transactions back and releases the lock; it is safe to call after a
// commit and runs on every way out.
func beginReplayTxs(ctx context.Context, sides replaySides, apply bool) (replayTxs, func(), int) {
	oldTx, err := beginSnapshot(ctx, sides.old, false)
	if err != nil {
		return replayTxs{}, nil, failReplay(sides.oldSpec.urlKey, err)
	}

	newTx, release, err := beginRestored(ctx, sides.restored, apply)
	if err != nil {
		_ = oldTx.Rollback(context.WithoutCancel(ctx))
		return replayTxs{}, nil, failReplay(sides.restoredSpec.urlKey, err)
	}

	return replayTxs{old: oldTx, restored: newTx}, func() {
		_ = newTx.Rollback(context.WithoutCancel(ctx))
		_ = oldTx.Rollback(context.WithoutCancel(ctx))
		release()
	}, exitOK
}

// beginRestored starts the restored side's snapshot. For an apply it holds the creation lock (the same key as
// internal/auth/accounts.go) from before BEGIN until release.
func beginRestored(ctx context.Context, pool *pgxpool.Pool, apply bool) (pgx.Tx, func(), error) {
	if !apply {
		tx, err := beginSnapshot(ctx, pool, false)
		return tx, func() {}, err
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, nil, err
	}

	release := func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", auth.CreateLockKey)
		conn.Release()
	}

	if _, err = conn.Exec(ctx, "SELECT pg_advisory_lock($1)", auth.CreateLockKey); err != nil {
		release()
		return nil, nil, err
	}

	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadWrite})
	if err != nil {
		release()
		return nil, nil, err
	}

	return tx, release, nil
}

// replay runs the guards, the plan and, with apply, the changes, on one snapshot of each side.
func replay(ctx context.Context, sides replaySides, opts replayOptions) int {
	txs, rollback, code := beginReplayTxs(ctx, sides, opts.apply)
	if code != exitOK {
		return code
	}
	defer rollback()

	ref, applied, err := replayGuards(ctx, txs, opts.since)
	if err != nil {
		return failReplay("", err)
	}

	if ref != nil {
		say(stderr, "restore-replay: refused: %s", ref.msg)
		return ref.code
	}

	return replayRun(ctx, sides, txs, opts, applied)
}

// replayRun is the part after the guards passed: the pause check, the plan, the counts and the apply.
func replayRun(ctx context.Context, sides replaySides, txs replayTxs, opts replayOptions, applied bool) int {
	if applied && opts.apply {
		say(stdout, "already applied: a replay record for this T is on the restored database; nothing was written")
		return exitOK
	}

	paused := replayPaused(ctx, sides.restored)
	if opts.apply && !paused {
		say(stderr, "restore-replay: refused: the restored database's active settings are not paused")
		return exitReplayNotPaused
	}

	plan, err := buildPlan(ctx, store.New(txs.old), store.New(txs.restored), opts.since)
	if err != nil {
		return failReplay("", err)
	}

	counts := plan.counts()
	if !opts.apply {
		printReplayCounts(stdout, counts, applied, paused)
		return exitOK
	}

	if !countsMatch(counts, opts.expect) {
		say(stderr, "restore-replay: refused: the counts given with --expect are not the plan's; run the dry run again")
		return exitReplayExpect
	}

	if err = applyReplay(ctx, txs.restored, plan, opts.since); err != nil {
		say(stderr, "restore-replay: the apply failed and was rolled back; nothing was written")
		printStep(err)

		return exitFailed
	}

	say(stdout, "applied")
	printReplayCounts(stdout, counts, false, true)

	return exitOK
}

// replayPaused says whether the restored database's active settings set has the pause on, with the product's own
// settings reader. No set, or a read that fails, is not paused: the apply then refuses.
func replayPaused(ctx context.Context, pool *pgxpool.Pool) bool {
	set, _, err := settings.NewStore(pool, nil).Active(ctx)

	return err == nil && set.Paused()
}

func countsMatch(counts []kindCount, expect map[string]int64) bool {
	for _, c := range counts {
		if expect[c.kind] != c.n {
			return false
		}
	}

	return true
}

// printReplayCounts prints one line per kind, a count and never an id, then the --expect value an apply needs.
func printReplayCounts(w io.Writer, counts []kindCount, applied, paused bool) {
	if applied {
		say(w, "already applied: a replay record for this T is on the restored database")
	}

	say(w, "changes to re-apply to the restored database")

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	parts := make([]string, 0, len(counts))

	for _, c := range counts {
		_, _ = fmt.Fprintf(tw, "  %s\t%d\n", c.kind, c.n)
		parts = append(parts, fmt.Sprintf("%s=%d", c.kind, c.n))
	}

	_ = tw.Flush()

	say(w, "\nto apply: admin restore-replay --since <T> --apply --expect %s", strings.Join(parts, ","))

	if !applied && !paused {
		say(w, "an apply would be refused: the restored database's active settings are not paused")
	}
}

// schemaVersion is the newest applied goose version of a database.
func schemaVersion(ctx context.Context, tx pgx.Tx) (int64, error) {
	var v int64

	err := tx.QueryRow(ctx, `SELECT coalesce(max(version_id), 0) FROM `+pgx.Identifier{gooseTable}.Sanitize()+
		` WHERE is_applied`).Scan(&v)

	return v, err
}

// newestMigration is the highest version among the migrations compiled into the binary.
func newestMigration() (int64, error) {
	entries, err := store.Migrations.ReadDir("migrations")
	if err != nil {
		return 0, err
	}

	var newest int64

	for _, e := range entries {
		if m := migrationName.FindStringSubmatch(e.Name()); m != nil {
			v, _ := strconv.ParseInt(m[1], 10, 64)
			newest = max(newest, v)
		}
	}

	return newest, nil
}

// replayGuards are the checks that prove the pair of databases and T, in this order; the first that fails is the
// answer. A replay already applied for this T stops the checks that would now trip on its own copies, and is reported
// as applied.
func replayGuards(ctx context.Context, txs replayTxs, since time.Time) (ref *refusal, applied bool, err error) {
	oldQ, newQ := store.New(txs.old), store.New(txs.restored)

	for _, g := range []func() (*refusal, error){
		func() (*refusal, error) { return guardVersions(ctx, txs) },
		func() (*refusal, error) { return guardLineage(ctx, oldQ, newQ, since) },
		func() (*refusal, error) { return guardOldRowsOnNew(ctx, oldQ, newQ, since) },
		func() (*refusal, error) { return guardBackup(ctx, oldQ, since) },
	} {
		if ref, err = g(); ref != nil || err != nil {
			return ref, false, err
		}
	}

	if ref, applied, err = guardMarker(ctx, newQ, since); ref != nil || err != nil || applied {
		return ref, applied, err
	}

	for _, g := range []func() (*refusal, error){
		func() (*refusal, error) { return guardNoShared(ctx, oldQ, newQ, since) },
		func() (*refusal, error) { return guardDirection(ctx, oldQ, newQ, since) },
	} {
		if ref, err = g(); ref != nil || err != nil {
			return ref, false, err
		}
	}

	return nil, false, nil
}

// guardVersions: both schema versions equal the newest migration this command knows.
func guardVersions(ctx context.Context, txs replayTxs) (*refusal, error) {
	newest, err := newestMigration()
	if err != nil {
		return nil, err
	}

	for _, side := range []struct {
		name string
		tx   pgx.Tx
	}{{"current", txs.old}, {"restored", txs.restored}} {
		v, verr := schemaVersion(ctx, side.tx)
		if verr != nil {
			return nil, verr
		}

		if v != newest {
			return &refusal{exitSchemaDiffers, fmt.Sprintf(
				"the %s database is at schema version %d, not the newest this command knows (%d); migrate it first",
				side.name, v, newest)}, nil
		}
	}

	return nil, nil //nolint:nilnil // a guard that passes returns neither a refusal nor an error
}

// guardLineage: the append-only records written before T (minus the margin) are the same on both sides, and there are
// some. An empty or unrelated backup, or a T that is not the restore point, fails here, before anything is planned.
func guardLineage(ctx context.Context, oldQ, newQ *store.Queries, since time.Time) (*refusal, error) {
	before := tstz(since.Add(-replayMargin))

	oa, err := oldQ.ReplayAuditDigest(ctx, before)
	if err != nil {
		return nil, err
	}

	na, err := newQ.ReplayAuditDigest(ctx, before)
	if err != nil {
		return nil, err
	}

	ou, err := oldQ.ReplayAIUsageDigest(ctx, before)
	if err != nil {
		return nil, err
	}

	nu, err := newQ.ReplayAIUsageDigest(ctx, before)
	if err != nil {
		return nil, err
	}

	// The audit trail is never empty in a real environment (every settings activation writes a row); AI usage may be.
	if oa != na || ou != nu || oa.N == 0 {
		return &refusal{exitReplayLineage, "the audit and AI usage records written before T differ between the two " +
			"databases, or there are none: wrong backup, wrong restored database or wrong T"}, nil
	}

	return nil, nil //nolint:nilnil // a guard that passes returns neither a refusal nor an error
}

// guardOldRowsOnNew: every account and consent row the backup holds dated before T (minus the margin) is on the
// restored side. The backup only ever loses such rows (a deletion, a reset) and never gains them, so a row only the
// backup has means T is later than the restore point: whatever was written between the two would be neither restored
// nor replayed, and the other guards (which compare the audit and AI usage records) see no gap when nobody audited it.
func guardOldRowsOnNew(ctx context.Context, oldQ, newQ *store.Queries, since time.Time) (*refusal, error) {
	ids, err := oldQ.ReplayIDsUpTo(ctx, tstz(since.Add(-replayMargin)))
	if err != nil || len(ids) == 0 {
		return nil, err
	}

	onNew, err := newQ.ReplayExistingIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	if len(onNew) != len(ids) {
		return &refusal{exitReplayLineage, "accounts or consent records dated before T exist on the current database " +
			"but not on the restored one: T is later than the restore point"}, nil
	}

	return nil, nil //nolint:nilnil // a guard that passes returns neither a refusal nor an error
}

// guardBackup: a real backup holds at least one audit record after T (the pause activation of the runbook's step 2).
// The throwaway branch at T, or a copy of the restored database, has none.
func guardBackup(ctx context.Context, oldQ *store.Queries, since time.Time) (*refusal, error) {
	n, err := oldQ.ReplayAuditCountSince(ctx, tstz(since))
	if err != nil {
		return nil, err
	}

	if n == 0 {
		return &refusal{exitReplayNotBackup, "the current database holds no audit record after T: it is not the " +
			"backup branch"}, nil
	}

	return nil, nil //nolint:nilnil // a guard that passes returns neither a refusal nor an error
}

// guardMarker looks for a replay record after T on the restored database: for this T it is "already applied", for any
// other T a refusal.
func guardMarker(ctx context.Context, newQ *store.Queries, since time.Time) (*refusal, bool, error) {
	targets, err := newQ.ReplayMarkerTargets(ctx, tstz(since))
	if err != nil {
		return nil, false, err
	}

	for _, target := range targets {
		if target != replayTarget(since) {
			return &refusal{exitReplayOtherT, "a replay for another T was already applied to the restored database"},
				false, nil
		}
	}

	return nil, len(targets) > 0, nil
}

// replayTarget is T as the replay record keeps it.
func replayTarget(since time.Time) string { return since.UTC().Format(time.RFC3339) }

// guardNoShared: no row after T plus the margin is on both sides. A restore removes every write after T from the
// restored side, so a shared row means T is earlier than the real restore point.
func guardNoShared(ctx context.Context, oldQ, newQ *store.Queries, since time.Time) (*refusal, error) {
	ids, err := newQ.ReplayIDsAfter(ctx, tstz(since.Add(replayMargin)))
	if err != nil || len(ids) == 0 {
		return nil, err
	}

	shared, err := oldQ.ReplayExistingIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	if len(shared) > 0 {
		return &refusal{
			exitReplayWrongT,
			"records after T exist on both databases: T is earlier than the restore point",
		}, nil
	}

	return nil, nil //nolint:nilnil // a guard that passes returns neither a refusal nor an error
}

// guardDirection: every audit record only the restored side has is newer than the current side's newest, because the
// restored side's own writes (the settings refresh that put the pause back, admin sign-ins) all came after the
// restore, which came after the backup branch stopped changing. Swapped sides fail here.
func guardDirection(ctx context.Context, oldQ, newQ *store.Queries, since time.Time) (*refusal, error) {
	from := tstz(since.Add(-replayMargin))

	rows, err := newQ.ReplayAuditAfter(ctx, from)
	if err != nil || len(rows) == 0 {
		return nil, err
	}

	ids := make([]pgtype.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}

	onOld, err := oldQ.ReplayExistingIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	have := idSet(onOld)

	newest, err := oldQ.ReplayNewestAudit(ctx)
	if err != nil {
		return nil, err
	}

	for _, r := range rows {
		if !have[r.ID] && r.CreatedAt.Time.Before(newest.Time.Add(-replayMargin)) {
			return &refusal{exitReplaySwapped, "the restored database holds audit records older than the current " +
				"database's newest: the two addresses are swapped"}, nil
		}
	}

	return nil, nil //nolint:nilnil // a guard that passes returns neither a refusal nor an error
}
