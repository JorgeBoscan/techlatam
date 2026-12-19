package settings

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Outcomes of an activation attempt, as written to Result and to the audit row.
const (
	OutcomeActivated = "activated"
	OutcomeUnchanged = "unchanged"
	OutcomeFailed    = "failed"

	errorSummaryLines = 10 // lines of a validation error kept in the audit row
)

// ErrNoActiveSet means no settings set has been activated yet.
var ErrNoActiveSet = errors.New("settings: no active settings set")

// Result is what an activation reports (contracts/admin-refresh.md, 200 body).
type Result struct {
	Outcome       string   `json:"outcome"`
	SetID         string   `json:"-"`
	Origin        string   `json:"origin"`
	Files         int      `json:"files"`
	JobsSkipped   int      `json:"jobs_skipped"`
	JobsUnskipped int      `json:"jobs_unskipped"`
	UnusedJobIDs  []string `json:"unused_job_ids"`
}

// RecheckResult is what re-checking the open jobs against a new set found.
type RecheckResult struct {
	JobsSkipped   int
	JobsUnskipped int
	UnusedJobIDs  []string
}

// activation is one validated set on its way in.
type activation struct {
	set                         *Set
	raw                         []byte
	hash, origin, actor, action string
}

// auditDetail is the audit row's details (data-model.md "Admin audit rows"):
// counts and the outcome, never a token and never file content.
type auditDetail struct {
	Outcome       string   `json:"outcome"`
	Files         int      `json:"files"`
	JobsSkipped   int      `json:"jobs_skipped"`
	JobsUnskipped int      `json:"jobs_unskipped"`
	UnusedJobIDs  []string `json:"unused_job_ids"`
	ErrorSummary  string   `json:"error_summary"`
	// MatchedActive is true when the attempt had the active set's content.
	MatchedActive bool `json:"matched_active_set"`
}

// Store keeps settings sets in Postgres, exactly one of them active.
type Store struct {
	pool *pgxpool.Pool
	v    *schema.Validator
}

// NewStore returns a Store that validates new sets with v.
func NewStore(pool *pgxpool.Pool, v *schema.Validator) *Store { return &Store{pool: pool, v: v} }

// Active returns the active set and its id, or ErrNoActiveSet. The set was
// valid when it was stored, so it is decoded again but not re-validated. That is relied on across schema versions: a
// set stored under an older, stricter or looser schema must still decode here, and a key a newer schema added comes
// back absent (nil), never as a zero value that looks like a setting.
func (s *Store) Active(ctx context.Context) (*Set, pgtype.UUID, error) {
	row, err := store.New(s.pool).GetActiveSettingsSet(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, pgtype.UUID{}, ErrNoActiveSet
	}
	if err != nil {
		return nil, pgtype.UUID{}, fmt.Errorf("settings: reading the active set: %w", err)
	}
	var files map[string]json.RawMessage
	if err := json.Unmarshal(row.Files, &files); err != nil {
		return nil, pgtype.UUID{}, errors.New("settings: the stored set cannot be read")
	}
	fsys := fstest.MapFS{}
	for p, raw := range files {
		fsys[p] = &fstest.MapFile{Data: raw}
	}
	set, probs := decode(fsys)
	if len(probs) > 0 {
		return nil, pgtype.UUID{}, errors.New("settings: the stored set cannot be decoded")
	}
	set.LoadedAt = row.LoadedAt.Time
	return set, row.ID, nil
}

// Activate validates files and makes them the active set in one transaction.
// action is the audit action ("settings.load" or "settings.refresh"). A set
// that fails validation changes nothing but the audit log, which is written in
// its own transaction so that nothing can roll it back. The same content as
// the active set is reported as unchanged and stores nothing new.
func (s *Store) Activate(ctx context.Context, files fs.FS, origin, actor, action string) (Result, error) {
	set, err := Load(files, s.v)
	if err != nil {
		return s.recordFailure(ctx, err, origin, actor, action)
	}
	raw, err := json.Marshal(set.Files) // map keys are sorted: canonical
	if err != nil {
		return Result{}, fmt.Errorf("settings: encoding the set: %w", err)
	}
	sum := sha256.Sum256(raw)
	a := activation{set: set, raw: raw, hash: hex.EncodeToString(sum[:]), origin: origin, actor: actor, action: action}
	return s.activate(ctx, a)
}

func (s *Store) activate(ctx context.Context, a activation) (Result, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("settings: starting the transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // a no-op after Commit

	q := store.New(tx)
	// One activation at a time: the second waits here, then sees the first's result.
	if err = q.LockSettingsActivation(ctx); err != nil {
		return Result{}, fmt.Errorf("settings: locking activation: %w", err)
	}
	res := Result{Outcome: OutcomeActivated, Origin: a.origin, Files: len(a.set.Files), UnusedJobIDs: []string{}}
	cur, err := q.GetSettingsSetByHash(ctx, a.hash)
	switch {
	case err == nil:
		// FR-018: the audit names the attempt's origin; the stored set keeps its own.
		res.Outcome, res.SetID = OutcomeUnchanged, cur.ID.String()
	case errors.Is(err, pgx.ErrNoRows):
		if res, err = s.install(ctx, tx, q, a, res); err != nil {
			return Result{}, err
		}
	default:
		return Result{}, fmt.Errorf("settings: looking for the same content: %w", err)
	}
	if err := writeAudit(ctx, q, a.action, a.actor, res, ""); err != nil {
		return Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("settings: committing: %w", err)
	}
	return res, nil
}

// install stores the set and makes it the only active one.
func (s *Store) install(ctx context.Context, tx pgx.Tx, q *store.Queries, a activation, res Result) (Result, error) {
	id, err := q.InsertSettingsSet(ctx, store.InsertSettingsSetParams{
		Origin: a.origin, Files: a.raw, LoadedBy: a.actor, ContentHash: a.hash,
	})
	if err != nil {
		return res, fmt.Errorf("settings: storing the set: %w", err)
	}
	if err = q.DeactivateSettingsSets(ctx); err != nil {
		return res, fmt.Errorf("settings: deactivating the old set: %w", err)
	}
	if err = q.ActivateSettingsSet(ctx, id); err != nil {
		return res, fmt.Errorf("settings: activating the set: %w", err)
	}
	rc, err := recheckJobs(ctx, tx, a.set, id)
	if err != nil {
		return res, err
	}
	// Overrides the new set already matches are settled: delete them here, in this transaction (v1-41).
	if err = deleteSettledOverrides(ctx, q, a.set); err != nil {
		return res, err
	}
	res.SetID, res.JobsSkipped, res.JobsUnskipped = id.String(), rc.JobsSkipped, rc.JobsUnskipped
	if rc.UnusedJobIDs != nil {
		res.UnusedJobIDs = rc.UnusedJobIDs
	}
	return res, nil
}

// recheckJobs re-judges the open jobs against a newly activated set, inside the
// activation transaction: a failure here rolls the activation back.
func recheckJobs(ctx context.Context, tx pgx.Tx, set *Set, id pgtype.UUID) (RecheckResult, error) {
	return Recheck(ctx, tx, set, id, time.Now().UTC())
}

// actorUserID is the user id of an HTTP actor "user:<uuid>". A CLI actor, or
// anything that is not a uuid, has none: it is never written as an id, and the
// row keeps the actor text.
func actorUserID(actor string) pgtype.UUID {
	text, ok := strings.CutPrefix(actor, "user:")
	if !ok {
		return pgtype.UUID{}
	}
	id, err := uuid.Parse(text)
	if err != nil {
		return pgtype.UUID{}
	}

	return pgtype.UUID{Bytes: id, Valid: true}
}

// recordFailure audits a failed validation. Anything that is not a validation
// error is returned as it is. A database failure after validation is not
// audited: with the database unreachable there is nowhere to write the row.
func (s *Store) recordFailure(ctx context.Context, err error, origin, actor, action string) (Result, error) {
	var verr *ValidationError
	if !errors.As(err, &verr) {
		return Result{}, err
	}
	res := Result{Outcome: OutcomeFailed, Origin: origin, UnusedJobIDs: []string{}}
	// One statement on the pool is its own transaction, apart from any other.
	if auditErr := writeAudit(ctx, store.New(s.pool), action, actor, res, firstLines(verr.Error())); auditErr != nil {
		// %v, not %w: the result is an operational failure, never a *ValidationError.
		return res, fmt.Errorf("%w\nthe validation also failed:\n%s", auditErr, verr.Error())
	}
	return res, err
}

func firstLines(text string) string {
	lines := strings.SplitN(text, "\n", errorSummaryLines+1)
	return strings.Join(lines[:min(len(lines), errorSummaryLines)], "\n")
}

// writeAudit adds the audit row for res. A CLI actor has no user id; "user:<uuid>" gives the admin's.
func writeAudit(ctx context.Context, q *store.Queries, action, actor string, res Result, summary string) error {
	detail, err := json.Marshal(auditDetail{
		Outcome: res.Outcome, Files: res.Files, JobsSkipped: res.JobsSkipped,
		JobsUnskipped: res.JobsUnskipped, UnusedJobIDs: res.UnusedJobIDs, ErrorSummary: summary,
		MatchedActive: res.Outcome == OutcomeUnchanged,
	})
	if err != nil {
		return fmt.Errorf("settings: encoding the audit details: %w", err)
	}
	_, err = q.InsertSettingsAudit(ctx, store.InsertSettingsAuditParams{
		AdminUserID: actorUserID(
			actor,
		),
		Actor:       actor,
		Action:      action,
		TargetID:    pgtype.Text{String: res.Origin, Valid: true},
		Reason:      res.Outcome,
		DetailsJson: detail,
	})
	if err != nil {
		return fmt.Errorf("settings: writing the audit row: %w", err)
	}
	return nil
}
