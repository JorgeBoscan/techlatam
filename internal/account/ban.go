package account

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Admin user actions, as written to admin_audit.
const (
	actionBan        = "user.ban"
	actionUnban      = "user.unban"
	actionBanRefused = "user.ban.refused"
	actionList       = "users.list"
	actionSuggest    = "users.suggest"

	// MaxReasonLength is the longest ban or unban reason, in characters after trimming.
	MaxReasonLength = 500
	// ListPageSize is how many accounts one page of the admin list holds.
	ListPageSize = 50

	targetUser = "user"
	statusAll  = "all"
)

var (
	// ErrInvalidReason means the reason is empty after trimming or longer than MaxReasonLength (400).
	ErrInvalidReason = errors.New("reason must be 1 to 500 characters")
	// ErrUserNotFound means no such account (404).
	ErrUserNotFound = errors.New("no such user")
	// ErrCannotBanAdmin means the target is the acting admin or another admin (403 cannot_ban_admin).
	ErrCannotBanAdmin = errors.New("an admin cannot be banned")
	// ErrStateConflict means the account is not in a state the action applies to: ban of a banned or deleted
	// account, unban of one that is not banned (409).
	ErrStateConflict = errors.New("account state does not allow this")
	// ErrInvalidFilter means an unknown status or a malformed cursor (400).
	ErrInvalidFilter = errors.New("invalid list filter")
)

// IdentitySigner ends every session of a user at the identity provider (Cognito in AWS; a no-op for dev
// sign-in). *identity.Cognito and identity.Noop implement it.
type IdentitySigner interface {
	SignOut(ctx context.Context, username string) error
}

// Identity is what the account services need of the identity provider: sign-out (ban) and removal (deletion).
type Identity interface {
	IdentityDeleter
	IdentitySigner
}

// AdminUsersConfig is what AdminUsers needs.
type AdminUsersConfig struct {
	Pool *pgxpool.Pool
	// Admins is the same source the sign-in middleware uses, so "who is an admin" is decided in one place.
	Admins auth.AdminSource
	Signer IdentitySigner
	// SubjectSecret is Config.SubjectSecret: the reset keeps consent receipts with it.
	SubjectSecret func(ctx context.Context) (string, error)
	Log           *slog.Logger
}

// AdminUsers is what admins do with accounts: list, search by email, ban and unban. Lists return emails, statuses,
// dates and counts only; a profile is returned only by OpenProfile, with a reason and an audit row (F11). Every action
// is audited.
type AdminUsers struct {
	cfg AdminUsersConfig
}

// BanResult is the outcome of a ban. SignedOut is false when the identity provider sign-out did not happen (no user
// name recorded yet, or the provider failed): the ban holds either way.
type BanResult struct {
	User          store.AdminGetUserRow
	TokensRevoked int
	SignedOut     bool
}

// ListResult is one page of the admin user list and the per-tab counts.
type ListResult struct {
	Rows       []store.AdminListUsersRow
	NextCursor string
	Counts     store.AdminUserStatusCountsRow
}

// NewAdminUsers builds an AdminUsers.
func NewAdminUsers(cfg AdminUsersConfig) *AdminUsers { return &AdminUsers{cfg: cfg} }

// Ban bans targetID for reason. It refuses the acting admin and any admin (audited), flips the status, revokes every
// token and audits in one transaction, then signs the user out at the identity provider. A sign-out failure is
// logged and reported, never rolled back: the status check alone refuses every request.
func (s *AdminUsers) Ban(
	ctx context.Context,
	actor auth.Identity,
	targetID uuid.UUID,
	reason string,
) (BanResult, error) {
	reason, err := cleanReason(reason)
	if err != nil {
		return BanResult{}, err
	}

	target, err := store.New(s.cfg.Pool).GetUserByID(ctx, toPG(targetID))
	if errors.Is(err, pgx.ErrNoRows) {
		return BanResult{}, ErrUserNotFound
	}

	if err != nil {
		return BanResult{}, fmt.Errorf("ban: load target: %w", err)
	}

	if err = s.refuseProtected(ctx, actor, target, reason); err != nil {
		return BanResult{}, err
	}

	banned, revoked, err := s.banInTx(ctx, actor, targetID, reason)
	if err != nil {
		return BanResult{}, err
	}

	row, err := store.New(s.cfg.Pool).AdminGetUser(ctx, banned.ID)
	if err != nil {
		return BanResult{}, fmt.Errorf("ban: reload user: %w", err)
	}

	return BanResult{User: row, TokensRevoked: revoked, SignedOut: s.signOut(ctx, banned)}, nil
}

// refuseProtected is the target check: the acting admin and every admin are never banned. A refusal is audited.
func (s *AdminUsers) refuseProtected(ctx context.Context, actor auth.Identity, target store.User, reason string) error {
	why := ""

	switch {
	case toUUID(target.ID) == actor.UserID:
		why = "self"
	default:
		admin, err := s.cfg.Admins.IsAdmin(ctx, auth.Claims{Email: target.Email, EmailVerified: true})
		if err != nil {
			// The admin list cannot be read: refuse rather than risk banning an admin.
			return fmt.Errorf("ban: admin check: %w", err)
		}

		if admin {
			why = "admin"
		}
	}

	if why == "" {
		return nil
	}

	if err := s.audit(ctx, store.New(s.cfg.Pool), actor.UserID, actionBanRefused, target.ID, reason,
		map[string]any{"why": why}); err != nil {
		return err
	}

	return ErrCannotBanAdmin
}

func (s *AdminUsers) banInTx(
	ctx context.Context, actor auth.Identity, targetID uuid.UUID, reason string,
) (store.User, int, error) {
	tx, err := s.cfg.Pool.Begin(ctx)
	if err != nil {
		return store.User{}, 0, fmt.Errorf("ban: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	q := store.New(tx)

	locked, err := q.GetUserForUpdate(ctx, toPG(targetID))
	if errors.Is(err, pgx.ErrNoRows) {
		return store.User{}, 0, ErrUserNotFound
	}

	if err != nil {
		return store.User{}, 0, fmt.Errorf("ban: lock user: %w", err)
	}

	banned, err := q.BanUser(ctx, locked.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.User{}, 0, ErrStateConflict
	}

	if err != nil {
		return store.User{}, 0, fmt.Errorf("ban: set status: %w", err)
	}

	revoked, err := q.RevokeAllTokensForUser(ctx, banned.ID)
	if err != nil {
		return store.User{}, 0, fmt.Errorf("ban: revoke tokens: %w", err)
	}

	details := map[string]any{"previous_status": banned.StatusBeforeBan.String, "tokens_revoked": revoked}
	if err = s.audit(ctx, q, actor.UserID, actionBan, banned.ID, reason, details); err != nil {
		return store.User{}, 0, err
	}

	if err = tx.Commit(ctx); err != nil {
		return store.User{}, 0, fmt.Errorf("ban: commit: %w", err)
	}

	return banned, int(revoked), nil
}

// signOut ends the user's sessions at the identity provider, with the user name recorded at their own sign-in. It
// reports whether that happened; the log holds the user id only.
func (s *AdminUsers) signOut(ctx context.Context, u store.User) bool {
	if u.CognitoUsername.String == "" {
		s.cfg.Log.WarnContext(ctx, "ban: no identity user name recorded, sign-out skipped", "user_id", toUUID(u.ID))

		return false
	}

	if err := s.cfg.Signer.SignOut(ctx, u.CognitoUsername.String); err != nil {
		// The error text is left out: an adapter may put the user name in it, and the log holds the user id only.
		s.cfg.Log.WarnContext(ctx, "ban: identity sign-out failed", "user_id", toUUID(u.ID))

		return false
	}

	return true
}

// Unban returns a banned account to the status it had before, with a reason. Revoked tokens stay revoked.
func (s *AdminUsers) Unban(
	ctx context.Context, actor auth.Identity, targetID uuid.UUID, reason string,
) (store.AdminGetUserRow, error) {
	reason, err := cleanReason(reason)
	if err != nil {
		return store.AdminGetUserRow{}, err
	}

	tx, err := s.cfg.Pool.Begin(ctx)
	if err != nil {
		return store.AdminGetUserRow{}, fmt.Errorf("unban: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	q := store.New(tx)

	if _, err = q.GetUserForUpdate(ctx, toPG(targetID)); errors.Is(err, pgx.ErrNoRows) {
		return store.AdminGetUserRow{}, ErrUserNotFound
	} else if err != nil {
		return store.AdminGetUserRow{}, fmt.Errorf("unban: lock user: %w", err)
	}

	restored, err := q.UnbanUser(ctx, toPG(targetID))
	if errors.Is(err, pgx.ErrNoRows) {
		return store.AdminGetUserRow{}, ErrStateConflict
	}

	if err != nil {
		return store.AdminGetUserRow{}, fmt.Errorf("unban: set status: %w", err)
	}

	if err = s.audit(ctx, q, actor.UserID, actionUnban, restored.ID, reason,
		map[string]any{"restored_status": restored.Status}); err != nil {
		return store.AdminGetUserRow{}, err
	}

	if err = tx.Commit(ctx); err != nil {
		return store.AdminGetUserRow{}, fmt.Errorf("unban: commit: %w", err)
	}

	return store.New(s.cfg.Pool).AdminGetUser(ctx, restored.ID)
}

// List returns a page of accounts, newest first, filtered by status ("all" or one status), an email prefix and, when
// createdToday, by sign-up day (UTC), and audits the view. cursor is what a previous page returned, or "".
func (s *AdminUsers) List(
	ctx context.Context, admin uuid.UUID, status, prefix, cursor string, createdToday bool,
) (ListResult, error) {
	arg, err := listArgs(status, prefix, cursor)
	if err != nil {
		return ListResult{}, err
	}

	arg.CreatedToday = createdToday

	q := store.New(s.cfg.Pool)
	if err = s.audit(ctx, q, admin, actionList, pgtype.UUID{}, "list users",
		map[string]any{"status": arg.Status}); err != nil {
		return ListResult{}, err
	}

	rows, err := q.AdminListUsers(ctx, arg)
	if err != nil {
		return ListResult{}, fmt.Errorf("list users: %w", err)
	}

	counts, err := q.AdminUserStatusCounts(ctx)
	if err != nil {
		return ListResult{}, fmt.Errorf("count users: %w", err)
	}

	res := ListResult{Rows: rows, Counts: counts}
	if len(rows) > ListPageSize {
		res.Rows = rows[:ListPageSize]
		last := res.Rows[ListPageSize-1]
		res.NextCursor = encodeCursor(last.CreatedAt.Time, toUUID(last.ID))
	}

	return res, nil
}

// listArgs validates the filters of a list request. One more row than a page is asked for, to know if there is a next.
func listArgs(status, prefix, cursor string) (store.AdminListUsersParams, error) {
	if status == "" {
		status = statusAll
	}

	switch status {
	case statusAll, "active", "waitlist", "paused", "banned":
	default:
		return store.AdminListUsersParams{}, ErrInvalidFilter
	}

	arg := store.AdminListUsersParams{Status: status, Prefix: likePrefix(prefix), RowLimit: ListPageSize + 1}
	if cursor == "" {
		return arg, nil
	}

	at, id, err := decodeCursor(cursor)
	if err != nil {
		return store.AdminListUsersParams{}, ErrInvalidFilter
	}

	arg.HasCursor, arg.CursorCreatedAt, arg.CursorID = true, pgtype.Timestamptz{Time: at, Valid: true}, toPG(id)

	return arg, nil
}

// Suggest returns at most limit accounts whose email starts with prefix (case-insensitive), as id and email only, and
// audits the call. The caller enforces the minimum prefix length and the rate.
func (s *AdminUsers) Suggest(
	ctx context.Context, admin uuid.UUID, prefix string, limit int,
) ([]store.SuggestUserEmailsRow, error) {
	q := store.New(s.cfg.Pool)
	if err := s.audit(ctx, q, admin, actionSuggest, pgtype.UUID{}, "suggest emails", nil); err != nil {
		return nil, err
	}

	rowLimit := int32(limit) //nolint:gosec // ADMIN_SUGGEST_LIMIT is validated to 1 to 50

	lower := strings.ToLower(strings.TrimSpace(prefix))

	upper, ok := prefixSuccessor(lower)
	if !ok {
		return nil, nil
	}

	rows, err := q.SuggestUserEmails(
		ctx, store.SuggestUserEmailsParams{LowerBound: lower, UpperBound: upper, RowLimit: rowLimit},
	)
	if err != nil {
		return nil, fmt.Errorf("suggest emails: %w", err)
	}

	return rows, nil
}

// audit writes one admin_audit row. A failure fails the action: nothing happens without its record.
func (s *AdminUsers) audit(
	ctx context.Context, q *store.Queries, admin uuid.UUID, action string, target pgtype.UUID, reason string,
	details map[string]any,
) error {
	arg := store.CreateAdminAuditEntryParams{
		ID: toPG(uuid.New()), AdminUserID: toPG(admin), Action: action, TargetType: targetUser, Reason: reason,
	}

	if target.Valid {
		arg.TargetID = pgtype.Text{String: toUUID(target).String(), Valid: true}
	}

	if details != nil {
		raw, err := json.Marshal(details)
		if err != nil {
			return fmt.Errorf("audit %s: %w", action, err)
		}

		arg.DetailsJson = raw
	}

	if _, err := q.CreateAdminAuditEntry(ctx, arg); err != nil {
		return fmt.Errorf("audit %s: %w", action, err)
	}

	return nil
}

func cleanReason(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n == 0 || n > MaxReasonLength {
		return "", ErrInvalidReason
	}

	return reason, nil
}

// likePrefix turns what an admin typed into a lowercase LIKE pattern that matches emails starting with it: the LIKE
// wildcards and the escape character are escaped so they match themselves. An empty prefix is "" (no filter).
func likePrefix(prefix string) string {
	prefix = strings.ToLower(strings.TrimSpace(prefix))
	if prefix == "" {
		return ""
	}

	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(prefix) + "%"
}

// prefixSuccessor is the smallest string greater than every string that starts with prefix, in byte order: the last
// rune that can grow is incremented and what follows it dropped. ok is false when no such string exists (empty prefix,
// or only U+10FFFF, a noncharacter no email contains), and then nothing can match.
func prefixSuccessor(prefix string) (string, bool) {
	runes := []rune(prefix)
	for i := len(runes) - 1; i >= 0; i-- {
		next := runes[i] + 1
		if next == 0xD800 { // skip the surrogates, which are not valid in UTF-8
			next = 0xE000
		}

		if next <= unicode.MaxRune {
			return string(append(runes[:i], next)), true
		}
	}

	return "", false
}

func encodeCursor(at time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "|" + id.String()))
}

func decodeCursor(c string) (time.Time, uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}

	ts, idText, ok := strings.Cut(string(raw), "|")
	if !ok {
		return time.Time{}, uuid.Nil, ErrInvalidFilter
	}

	at, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}

	id, err := uuid.Parse(idText)

	return at, id, err
}

func toPG(u uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: u, Valid: true} }

func toUUID(p pgtype.UUID) uuid.UUID { return uuid.UUID(p.Bytes) }
