package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/store"
)

// createLockKey names the advisory lock that serialises account creation, so
// the cap count and the insert see the same world. Returning users never take it.
const createLockKey int64 = 0x7465636c6174616d // arbitrary; unique to this lock

// DefaultTombstoneTTLMinutes is the sign-in token lifetime assumed when WithTombstoneTTL is not used; it is the
// default of ID_TOKEN_TTL_MINUTES.
const DefaultTombstoneTTLMinutes = 60

// ErrAccountConflict means the verified email already belongs to another
// sign-in identity. Accounts are never merged (maps to 409).
var ErrAccountConflict = errors.New("email already used by another account")

// ErrNoEmail means the token has no email and no account exists yet, so none
// can be created (users.email is required). Maps to 401.
var ErrNoEmail = errors.New("no email claim")

// ErrAccountDeleted means the account behind a still-valid token was deleted and its subject is still
// remembered, so it must not be re-created (maps to 401 account_deleted).
var ErrAccountDeleted = errors.New("account deleted")

// ErrAccountSuspended means the verified email belongs to a banned account, so no new account is created for it
// (maps to 403 account_suspended).
var ErrAccountSuspended = errors.New("account suspended")

// Accounts finds or creates the users row behind a verified token.
type Accounts struct {
	pool         *pgxpool.Pool
	cap          UserCap
	newID        func() uuid.UUID
	log          *slog.Logger
	tombstoneTTL int32 // minutes
}

// AccountsOption changes one setting of Accounts.
type AccountsOption func(*Accounts)

// WithTombstoneTTL sets how long, in minutes, a deleted account's subject is remembered: the lifetime of the
// sign-in (ID) token, ID_TOKEN_TTL_MINUTES. A value below 1 is ignored.
func WithTombstoneTTL(minutes int) AccountsOption {
	return func(a *Accounts) {
		if minutes >= 1 {
			a.tombstoneTTL = int32(minutes) //nolint:gosec // config bounds it to 1440
		}
	}
}

// NewAccounts builds Accounts with random ids.
func NewAccounts(pool *pgxpool.Pool, userCap UserCap, log *slog.Logger, opts ...AccountsOption) *Accounts {
	a := &Accounts{pool: pool, cap: userCap, newID: uuid.New, log: log, tombstoneTTL: DefaultTombstoneTTLMinutes}
	for _, o := range opts {
		o(a)
	}

	return a
}

// Resolve returns the account for c.Subject, creating it on first sight as
// active, or as waitlist when the active-user cap is full. An unverified
// email still creates the account: verification only gates admin.
func (a *Accounts) Resolve(ctx context.Context, c Claims) (store.User, error) {
	u, err := store.New(a.pool).GetUserByCognitoSub(ctx, pgtype.Text{String: c.Subject, Valid: true})
	if err == nil {
		return a.stampUsername(ctx, u, c), nil
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		return store.User{}, fmt.Errorf("select user: %w", err)
	}

	// A token issued before the account was deleted must not bring it back.
	deleted, err := store.New(a.pool).IsSubjectDeleted(
		ctx, store.IsSubjectDeletedParams{CognitoSub: c.Subject, TtlMinutes: a.tombstoneTTL})
	if err != nil {
		return store.User{}, fmt.Errorf("check deleted subject: %w", err)
	}

	if deleted {
		return store.User{}, ErrAccountDeleted
	}

	if strings.TrimSpace(c.Email) == "" {
		return store.User{}, ErrNoEmail
	}

	u, err = a.create(ctx, c)
	if err != nil {
		return store.User{}, err
	}

	return a.stampUsername(ctx, u, c), nil
}

// stampUsername records the identity provider user name from the verified claims, which the ban sign-out needs
// (for a Google sign-in it is not the subject). It writes only when the name changed, never from a request value,
// and a failure is a warning that never fails the request.
func (a *Accounts) stampUsername(ctx context.Context, u store.User, c Claims) store.User {
	if c.Username == "" || u.CognitoUsername.String == c.Username {
		return u
	}

	err := store.New(a.pool).SetCognitoUsername(ctx,
		store.SetCognitoUsernameParams{ID: u.ID, CognitoUsername: pgtype.Text{String: c.Username, Valid: true}})
	if err != nil {
		a.log.WarnContext(ctx, "identity user name not recorded")

		return u
	}

	u.CognitoUsername = pgtype.Text{String: c.Username, Valid: true}

	return u
}

func (a *Accounts) create(ctx context.Context, c Claims) (store.User, error) {
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return store.User{}, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	if _, lockErr := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", createLockKey); lockErr != nil {
		return store.User{}, fmt.Errorf("lock: %w", lockErr)
	}

	q := store.New(tx)
	sub := pgtype.Text{String: c.Subject, Valid: true}

	// Expired tombstones go on every creation; no scheduler exists in v0.
	if err = q.PurgeDeletedSubjects(ctx, a.tombstoneTTL); err != nil {
		return store.User{}, fmt.Errorf("purge deleted subjects: %w", err)
	}

	// Another request may have created it while we waited for the lock.
	u, err := q.GetUserByCognitoSub(ctx, sub)
	if err == nil {
		return u, tx.Commit(ctx)
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		return store.User{}, fmt.Errorf("reselect user: %w", err)
	}

	status, err := a.newStatus(ctx, q)
	if err != nil {
		return store.User{}, err
	}

	u, err = q.CreateUser(
		ctx,
		store.CreateUserParams{ID: toPG(a.newID()), CognitoSub: sub, Email: c.Email, Status: status},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		// The sub is new (we checked under the lock), so the email is taken: by a banned account, which says so,
		// or by another sign-in identity.
		return store.User{}, a.emailClash(ctx, q, c.Email)
	}

	if err != nil {
		return store.User{}, fmt.Errorf("create user: %w", err)
	}

	return u, tx.Commit(ctx)
}

// emailClash says why a new account could not take c's email.
func (a *Accounts) emailClash(ctx context.Context, q *store.Queries, email string) error {
	status, err := q.GetUserStatusByEmail(ctx, email)
	if err == nil && status == string(StatusBanned) {
		return ErrAccountSuspended
	}

	return ErrAccountConflict
}

// newStatus is waitlist when the cap is reached, active otherwise. A seam
// error means uncapped, with a warning that carries no values.
func (a *Accounts) newStatus(ctx context.Context, q *store.Queries) (string, error) {
	n, capped, err := a.cap.MaxActiveUsers(ctx)
	if err != nil {
		a.log.WarnContext(ctx, "user cap unavailable; treating as uncapped")

		return string(StatusActive), nil
	}

	if !capped {
		return string(StatusActive), nil
	}

	count, err := q.CountActiveUsers(ctx)
	if err != nil {
		return "", fmt.Errorf("count active users: %w", err)
	}

	if count >= int64(n) {
		return string(StatusWaitlist), nil
	}

	return string(StatusActive), nil
}

// toUUID and toPG convert at the store boundary: sqlc gives pgtype.UUID,
// the rest of the code uses uuid.UUID.
func toUUID(p pgtype.UUID) uuid.UUID { return uuid.UUID(p.Bytes) }

func toPG(u uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: u, Valid: true} }
