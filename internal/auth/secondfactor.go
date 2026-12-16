package auth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/auth/totp"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// The second-factor states.
const (
	FactorNone     FactorState = "none"     // no factor: enrol
	FactorPending  FactorState = "pending"  // a secret was issued, not yet confirmed
	FactorRequired FactorState = "required" // enrolled; this session has not presented a current code
	FactorVerified FactorState = "verified" // this session presented one, less than SessionLifetime ago
	FactorLocked   FactorState = "locked"   // too many wrong codes; codes are refused until LockedUntil
)

// The second factor's fixed policy. They are security policy, not curated data: the reason for each value is in
// docs/DECISIONS.md.
const (
	// SessionLifetime is how long a code verifies a sign-in session.
	SessionLifetime = 12 * time.Hour
	// MaxFailures is how many wrong codes in a row lock the factor.
	MaxFailures = 5
	// LockFor is how long the factor stays locked.
	LockFor = 15 * time.Minute
	// Issuer is the name an authenticator app shows beside the account.
	Issuer = "TechLatam"
)

// Audit actions and their fixed reasons (admin_audit). The details never hold a code, a secret or a session id.
const (
	auditTarget       = "admin_second_factor"
	ActionEnrolStart  = "second_factor.enrol_start"
	ActionEnrolled    = "second_factor.enrolled"
	ActionVerified    = "second_factor.verified"
	ActionCodeRefused = "second_factor.code_refused"
	ActionLocked      = "second_factor.locked"
	ActionReset       = "second_factor.reset"
)

// Refusals the HTTP layer maps to answers.
var (
	// ErrInvalidCode is one answer for a wrong, a replayed and an out-of-window code, and for a sign-in token with no
	// session id: nothing says which.
	ErrInvalidCode = errors.New("auth: invalid code")
	// ErrNotPending means there is no unconfirmed enrolment to confirm.
	ErrNotPending = errors.New("auth: no pending second-factor enrolment")
	// ErrEnrolmentRequired means the admin has no confirmed factor to present a code for.
	ErrEnrolmentRequired = errors.New("auth: second-factor enrolment required")
	// ErrAlreadyEnrolled means the admin already has a confirmed factor: replacing it is the maintainer's reset.
	ErrAlreadyEnrolled = errors.New("auth: second factor already enrolled")
)

// errRefusedCommit commits what the transaction wrote (the audit row) and then reports a refused code.
var errRefusedCommit = errors.New("auth: refused, commit the audit row")

// FactorState is where an admin stands with the second factor, in one sign-in session. The names are the contract's
// (api/openapi.yaml AdminSecondFactor).
type FactorState string

// LockedError means the factor is locked: the code was not checked.
type LockedError struct{ Until time.Time }

// FactorStatus is an admin's state in one session; LockedUntil is set only when State is FactorLocked.
type FactorStatus struct {
	State       FactorState
	LockedUntil time.Time
}

// FactorStates reads one admin's state in one session. The admin guard calls it once per admin request.
type FactorStates interface {
	State(ctx context.Context, userID uuid.UUID, sessionID string) (FactorStatus, error)
}

// DB is what the service needs from the database; *pgxpool.Pool implements it.
type DB interface {
	store.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// SecondFactor enrols, confirms and verifies the admin's TOTP factor. Each change and its admin_audit row are one
// transaction.
type SecondFactor struct {
	db  DB
	q   *store.Queries
	key []byte
	now func() time.Time
}

func (*LockedError) Error() string { return "auth: second factor locked" }

// NewSecondFactor builds the service. key is the 32-byte secret-sealing key (ADMIN_TOTP_KEY).
func NewSecondFactor(db DB, key []byte) (*SecondFactor, error) {
	if len(key) != totp.KeyBytes {
		return nil, fmt.Errorf("auth: the second-factor key must be %d bytes", totp.KeyBytes)
	}

	return &SecondFactor{db: db, q: store.New(db), key: key, now: time.Now}, nil
}

// WithClock replaces the service's clock, for tests that move time.
func (s *SecondFactor) WithClock(now func() time.Time) *SecondFactor {
	s.now = now

	return s
}

func timestamp(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// sessionHash is what is stored for a session id. An empty id has no hash: it is never verifiable.
func sessionHash(sessionID string) []byte {
	if sessionID == "" {
		return nil
	}

	sum := sha256.Sum256([]byte(sessionID))

	return sum[:]
}

// State is the admin's state in this session, in one query. A session without an id is never verified.
func (s *SecondFactor) State(ctx context.Context, userID uuid.UUID, sessionID string) (FactorStatus, error) {
	now := s.now()

	row, err := s.q.GetSecondFactorState(ctx, store.GetSecondFactorStateParams{
		UserID: toPG(userID), SessionHash: sessionHash(sessionID), Now: timestamp(now),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return FactorStatus{State: FactorNone}, nil
	}

	if err != nil {
		return FactorStatus{}, fmt.Errorf("auth: second-factor state: %w", err)
	}

	switch {
	case row.LockedUntil.Valid && row.LockedUntil.Time.After(now):
		return FactorStatus{State: FactorLocked, LockedUntil: row.LockedUntil.Time}, nil
	case !row.ConfirmedAt.Valid:
		return FactorStatus{State: FactorPending}, nil
	case sessionID != "" && row.SessionLive:
		return FactorStatus{State: FactorVerified}, nil
	default:
		return FactorStatus{State: FactorRequired}, nil
	}
}

// StartEnrolment issues a new secret (replacing a pending one) and returns it as base32 text and as an otpauth
// address labelled with the admin's email. The factor stays inactive until Confirm. A restart keeps the wrong-code
// count and any lock.
func (s *SecondFactor) StartEnrolment(ctx context.Context, who Identity, email string) (b32, uri string, err error) {
	secret, err := totp.NewSecret()
	if err != nil {
		return "", "", err
	}

	sealed, err := totp.Seal(s.key, who.UserID.String(), secret)
	if err != nil {
		return "", "", fmt.Errorf("auth: seal secret: %w", err)
	}

	err = s.inTx(ctx, func(q *store.Queries) error {
		_, upErr := q.UpsertPendingFactor(ctx, store.UpsertPendingFactorParams{
			UserID: toPG(who.UserID), SecretSealed: sealed,
		})
		if errors.Is(upErr, pgx.ErrNoRows) {
			return ErrAlreadyEnrolled
		} else if upErr != nil {
			return fmt.Errorf("auth: store pending factor: %w", upErr)
		}

		return audit(ctx, q, who.UserID, ActionEnrolStart, "Admin started second-factor enrolment.", nil)
	})
	if err != nil {
		return "", "", err
	}

	return totp.Encode(secret), totp.URI(Issuer, email, secret), nil
}

// Confirm activates the pending factor with a current code for its secret and verifies this session.
func (s *SecondFactor) Confirm(ctx context.Context, who Identity, code string) error {
	return s.present(ctx, who, code, true)
}

// Verify verifies this session with a current code for the active factor.
func (s *SecondFactor) Verify(ctx context.Context, who Identity, code string) error {
	return s.present(ctx, who, code, false)
}

// present is Confirm and Verify. Order matters: a locked factor refuses without looking at the code; a miss counts
// toward the lock; a hit is taken once, so a replay (even a concurrent one) finds nothing to take.
func (s *SecondFactor) present(ctx context.Context, who Identity, code string, confirm bool) error {
	if who.SessionID == "" {
		return ErrInvalidCode // a token with no session id can never be verified
	}

	row, err := s.q.GetSecondFactor(ctx, toPG(who.UserID))
	if err = checkable(row, err, confirm); err != nil {
		return err
	}

	now := s.now()
	if row.LockedUntil.Valid && row.LockedUntil.Time.After(now) {
		return &LockedError{Until: row.LockedUntil.Time}
	}

	secret, err := totp.Open(s.key, who.UserID.String(), row.SecretSealed)
	if err != nil {
		return fmt.Errorf("auth: second-factor secret does not open: %w", err)
	}

	step, ok := totp.Check(secret, code, now)
	if !ok {
		return s.refuse(ctx, who, now)
	}

	return s.accept(ctx, who, step, now, confirm)
}

// checkable maps a missing or wrongly-staged factor to its refusal.
func checkable(row store.AdminSecondFactor, err error, confirm bool) error {
	noRow := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !noRow {
		return fmt.Errorf("auth: read second factor: %w", err)
	}

	pending := !noRow && !row.ConfirmedAt.Valid

	switch {
	case confirm && (noRow || !pending):
		return ErrNotPending
	case !confirm && (noRow || pending):
		return ErrEnrolmentRequired
	}

	return nil
}

// refuse counts one wrong code, audits it, and audits the lock when this one made it.
func (s *SecondFactor) refuse(ctx context.Context, who Identity, now time.Time) error {
	err := s.inTx(ctx, func(q *store.Queries) error {
		fail, err := q.RecordFailure(ctx, store.RecordFailureParams{
			UserID: toPG(who.UserID), Now: timestamp(now), MaxFailures: MaxFailures,
			LockFor: pgtype.Interval{Microseconds: LockFor.Microseconds(), Valid: true},
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // locked in the meantime, or reset: still a refused code
		}

		if err != nil {
			return fmt.Errorf("auth: record wrong code: %w", err)
		}

		if err = audit(ctx, q, who.UserID, ActionCodeRefused, "A second-factor code was refused.", nil); err != nil {
			return err
		}

		if fail.LockedUntil.Valid && fail.LockedUntil.Time.After(now) {
			return audit(ctx, q, who.UserID, ActionLocked, "The second factor was locked after wrong codes.",
				map[string]int{"minutes": int(LockFor / time.Minute)})
		}

		return nil
	})
	if err != nil {
		return err
	}

	// The wrong code that makes the lock is still answered as a wrong code; the next attempt sees the lock.
	return ErrInvalidCode
}

// accept takes the step once, verifies the session and audits, in one transaction. No row to take is a replay.
func (s *SecondFactor) accept(ctx context.Context, who Identity, step int64, now time.Time, confirm bool) error {
	return s.inTx(ctx, func(q *store.Queries) error {
		_, err := q.AcceptStep(ctx, store.AcceptStepParams{
			UserID: toPG(who.UserID), Step: step, Now: timestamp(now), Confirm: confirm,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			// A replay, or the lock or a reset got in first. Audited, not counted: replaying a seen code is no
			// guess.
			if aerr := audit(
				ctx,
				q,
				who.UserID,
				ActionCodeRefused,
				"A second-factor code was refused.",
				nil,
			); aerr != nil {
				return aerr
			}

			return errRefusedCommit
		}

		if err != nil {
			return fmt.Errorf("auth: accept step: %w", err)
		}

		if err = q.DeleteExpiredVerifiedSessions(ctx, store.DeleteExpiredVerifiedSessionsParams{
			UserID: toPG(who.UserID), ExpiresAt: timestamp(now),
		}); err != nil {
			return fmt.Errorf("auth: purge verified sessions: %w", err)
		}

		if err = q.InsertVerifiedSession(ctx, store.InsertVerifiedSessionParams{
			UserID: toPG(
				who.UserID,
			),
			SessionHash: sessionHash(who.SessionID),
			ExpiresAt:   timestamp(now.Add(SessionLifetime)),
		}); err != nil {
			return fmt.Errorf("auth: verify session: %w", err)
		}

		if confirm {
			return audit(ctx, q, who.UserID, ActionEnrolled, "Admin confirmed second-factor enrolment.", nil)
		}

		return audit(ctx, q, who.UserID, ActionVerified, "Admin verified a sign-in session with a code.", nil)
	})
}

// inTx runs fn in a transaction. errRefusedCommit commits and returns ErrInvalidCode; any other error rolls back.
func (s *SecondFactor) inTx(ctx context.Context, fn func(q *store.Queries) error) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("auth: begin: %w", err)
	}

	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }() // a no-op after the commit

	err = fn(s.q.WithTx(tx))
	refused := errors.Is(err, errRefusedCommit)

	if err != nil && !refused {
		return err
	}

	if cerr := tx.Commit(ctx); cerr != nil {
		return fmt.Errorf("auth: commit: %w", cerr)
	}

	if refused {
		return ErrInvalidCode
	}

	return nil
}

// audit writes one admin_audit row for the admin's own second-factor change.
func audit(ctx context.Context, q *store.Queries, userID uuid.UUID, action, reason string, details any) error {
	var raw []byte

	if details != nil {
		var err error
		if raw, err = json.Marshal(details); err != nil {
			return fmt.Errorf("auth: audit details: %w", err)
		}
	}

	if err := q.InsertSecondFactorAudit(ctx, store.InsertSecondFactorAuditParams{
		AdminUserID: toPG(userID), Action: action, TargetID: pgtype.Text{String: userID.String(), Valid: true},
		Reason: reason, DetailsJson: raw,
	}); err != nil {
		return fmt.Errorf("auth: audit %s: %w", action, err)
	}

	return nil
}
