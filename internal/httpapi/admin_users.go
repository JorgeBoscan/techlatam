package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/time/rate"

	"github.com/JorgeBoscan/techlatam/internal/account"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

const (
	// maxBanBody holds a 500-character reason in any script, with room for the JSON around it.
	maxBanBody = 8 << 10
	// minSuggestChars is the shortest prefix the suggestion box searches for.
	minSuggestChars = 2
	// maxEmailChars is the longest email address.
	maxEmailChars = 254
)

// AdminUsersService is what the admin Users routes call. *account.AdminUsers implements it.
type AdminUsersService interface {
	List(
		ctx context.Context, admin uuid.UUID, status, prefix, cursor string, createdToday bool,
	) (account.ListResult, error)
	Suggest(ctx context.Context, admin uuid.UUID, prefix string, limit int) ([]store.SuggestUserEmailsRow, error)
	Ban(ctx context.Context, actor auth.Identity, target uuid.UUID, reason string) (account.BanResult, error)
	Unban(ctx context.Context, actor auth.Identity, target uuid.UUID, reason string) (store.AdminGetUserRow, error)
	Reset(ctx context.Context, actor auth.Identity, target uuid.UUID) (account.ResetResult, error)
	LetIn(ctx context.Context, actor auth.Identity, target uuid.UUID, note string) (store.AdminGetUserRow, error)
	OpenProfile(
		ctx context.Context,
		actor auth.Identity,
		target uuid.UUID,
		reason string,
	) (account.OpenProfileResult, error)
}

// AdminUsersLimits are the email suggestion limits: results per request and requests per admin per minute.
type AdminUsersLimits struct {
	SuggestLimit     int
	SuggestPerMinute int
}

// adminUsers is the service with its suggestion rate limiter.
// ponytail: per-instance limiter; move to a shared store if admins or abuse grow.
type adminUsers struct {
	svc    AdminUsersService
	limits AdminUsersLimits

	mu       sync.Mutex
	limiters map[uuid.UUID]*rate.Limiter
}

// WithAdminUsers turns on the admin Users routes: list, email suggestions, ban, unban, reset and let-in.
func WithAdminUsers(svc AdminUsersService, limits AdminUsersLimits) ServerOption {
	return func(s *Server) {
		s.users = &adminUsers{svc: svc, limits: limits, limiters: map[uuid.UUID]*rate.Limiter{}}
	}
}

// allow takes one suggestion request from the admin's budget: SuggestPerMinute a minute, spent at once or spread.
func (u *adminUsers) allow(admin uuid.UUID) bool {
	u.mu.Lock()
	defer u.mu.Unlock()

	lim, ok := u.limiters[admin]
	if !ok {
		lim = rate.NewLimiter(
			rate.Every(time.Minute/time.Duration(u.limits.SuggestPerMinute)),
			u.limits.SuggestPerMinute,
		)
		u.limiters[admin] = lim
	}

	return lim.Allow()
}

// retryAfter is how long until the next suggestion request is allowed, whole seconds.
func (u *adminUsers) retryAfter() string {
	return strconv.Itoa(int(math.Ceil((time.Minute / time.Duration(u.limits.SuggestPerMinute)).Seconds())))
}

// AdminListUsers serves the Users table: one page, filtered by status, email prefix and created today, with the tab
// counts.
func (s *Server) AdminListUsers(w http.ResponseWriter, r *http.Request, p AdminListUsersParams) {
	if s.users == nil {
		notImplemented(w)

		return
	}

	id, _ := auth.FromContext(r.Context())

	var status, prefix, cursor string
	if p.Status != nil {
		status = string(*p.Status)
	}

	if p.Q != nil {
		prefix = *p.Q
	}

	if p.Cursor != nil {
		cursor = *p.Cursor
	}

	if utf8.RuneCountInString(prefix) > maxEmailChars {
		writeBadRequest(w, "The search is too long.")

		return
	}

	if p.Created != nil && !p.Created.Valid() {
		writeBadRequest(w, "The created filter is not valid.")

		return
	}

	createdToday := p.Created != nil && *p.Created == AdminListUsersParamsCreatedToday

	res, err := s.users.svc.List(r.Context(), id.UserID, status, prefix, cursor, createdToday)
	if err != nil {
		writeUsersError(w, r, err)

		return
	}

	writeJSON(w, adminUserListBody(res))
}

// AdminSuggestUserEmails serves the search box: ids and emails only. A prefix under two characters is refused before
// it is counted against the rate; over the rate is a 429 with Retry-After.
func (s *Server) AdminSuggestUserEmails(w http.ResponseWriter, r *http.Request, p AdminSuggestUserEmailsParams) {
	if s.users == nil {
		notImplemented(w)

		return
	}

	var prefix string
	if p.Q != nil {
		prefix = strings.TrimSpace(*p.Q)
	}

	if n := utf8.RuneCountInString(prefix); n < minSuggestChars || n > maxEmailChars {
		writeBadRequest(w, "Type at least two characters of the email.")

		return
	}

	id, _ := auth.FromContext(r.Context())

	if !s.users.allow(id.UserID) {
		w.Header().Set("Retry-After", s.users.retryAfter())
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many searches. Wait a moment and try again.")

		return
	}

	rows, err := s.users.svc.Suggest(r.Context(), id.UserID, prefix, s.users.limits.SuggestLimit)
	if err != nil {
		writeUsersError(w, r, err)

		return
	}

	out := AdminUserSuggestions{Items: make([]struct {
		Email string    `json:"email"`
		Id    uuid.UUID `json:"id"`
	}, 0, len(rows))}
	for _, row := range rows {
		out.Items = append(out.Items, struct {
			Email string    `json:"email"`
			Id    uuid.UUID `json:"id"`
		}{Email: row.Email, Id: uuid.UUID(row.ID.Bytes)})
	}

	writeJSON(w, out)
}

// AdminBanUser bans an account with a reason.
func (s *Server) AdminBanUser(w http.ResponseWriter, r *http.Request, target uuid.UUID) {
	if s.users == nil {
		notImplemented(w)

		return
	}

	reason, ok := readReason(w, r)
	if !ok {
		return
	}

	actor, _ := auth.FromContext(r.Context())

	res, err := s.users.svc.Ban(r.Context(), actor, target, reason)
	if err != nil {
		writeUsersError(w, r, err)

		return
	}

	writeJSON(
		w,
		AdminBanResult{User: adminUserRowBody(res.User), TokensRevoked: res.TokensRevoked, SignedOut: res.SignedOut},
	)
}

// AdminOpenUserProfile returns a user's stored profile for support (F11): a reason is required and the open is
// audited in the same transaction as the read. The answer is never cached.
func (s *Server) AdminOpenUserProfile(w http.ResponseWriter, r *http.Request, target uuid.UUID) {
	w.Header().Set("Cache-Control", "no-store") // the success holds the person's profile; errors carry it too

	if s.users == nil {
		notImplemented(w)

		return
	}

	reason, ok := readReason(w, r)
	if !ok {
		return
	}

	actor, _ := auth.FromContext(r.Context())

	res, err := s.users.svc.OpenProfile(r.Context(), actor, target, reason)
	if err != nil {
		writeUsersError(w, r, err)

		return
	}

	body := AdminUserProfile{} // a nil Profile is written as null
	if res.Profile != nil {
		if body.Profile, err = json.Marshal(res.Profile); err != nil {
			writeUsersError(w, r, err)

			return
		}
	}

	writeJSON(w, body)
}

// AdminUnbanUser returns a banned account to its previous status.
func (s *Server) AdminUnbanUser(w http.ResponseWriter, r *http.Request, target uuid.UUID) {
	if s.users == nil {
		notImplemented(w)

		return
	}

	reason, ok := readReason(w, r)
	if !ok {
		return
	}

	actor, _ := auth.FromContext(r.Context())

	row, err := s.users.svc.Unban(r.Context(), actor, target, reason)
	if err != nil {
		writeUsersError(w, r, err)

		return
	}

	writeJSON(w, AdminUnbanResult{User: adminUserRowBody(row)})
}

// AdminLetInUser moves a waitlisted account to active, with an optional note. The user cap does not limit it.
func (s *Server) AdminLetInUser(w http.ResponseWriter, r *http.Request, target uuid.UUID) {
	if s.users == nil {
		notImplemented(w)

		return
	}

	note, ok := readGrantNote(w, r)
	if !ok {
		return
	}

	actor, _ := auth.FromContext(r.Context())

	row, err := s.users.svc.LetIn(r.Context(), actor, target, note)
	if err != nil {
		writeUsersError(w, r, err)

		return
	}

	writeJSON(w, AdminLetInResult{User: adminUserRowBody(row)})
}

// AdminResetUser deletes everything an account holds and keeps the account.
func (s *Server) AdminResetUser(w http.ResponseWriter, r *http.Request, target uuid.UUID) {
	if s.users == nil {
		notImplemented(w)

		return
	}

	actor, _ := auth.FromContext(r.Context())

	res, err := s.users.svc.Reset(r.Context(), actor, target)
	if err != nil {
		writeUsersError(w, r, err)

		return
	}

	writeJSON(w, AdminResetResult{User: adminUserRowBody(res.User)})
}

// readReason decodes {"reason": "..."} (no other field) and writes the 400 itself when it cannot.
func readReason(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body AdminUserReason

	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBanBody))
	dec.DisallowUnknownFields()

	if dec.Decode(&body) != nil {
		writeBadRequest(w, "The request body is not valid.")

		return "", false
	}

	return body.Reason, true
}

func writeUsersError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, account.ErrInvalidReason):
		writeBadRequest(w, "Give a reason of 1 to 500 characters.")
	case errors.Is(err, account.ErrInvalidFilter):
		writeBadRequest(w, "A filter or the cursor is not valid.")
	case errors.Is(err, account.ErrUserNotFound):
		writeError(w, http.StatusNotFound, "not_found", "There is no such user.")
	case errors.Is(err, account.ErrCannotBanAdmin):
		writeError(w, http.StatusForbidden, "cannot_ban_admin", "An admin account, or your own, cannot be banned.")
	case errors.Is(err, account.ErrStateConflict):
		writeError(w, http.StatusConflict, "conflict", "The account is not in a state this action applies to.")
	default:
		slog.ErrorContext(r.Context(), "admin users failed", "err", err) // driver errors hold no personal data
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

func writeBadRequest(w http.ResponseWriter, message string) {
	writeError(w, http.StatusBadRequest, "bad_request", message)
}

func writeJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body) // a fixed struct; the status is already sent
}

func adminUserListBody(res account.ListResult) AdminUserList {
	out := AdminUserList{Items: make([]AdminUserRow, 0, len(res.Rows))}

	for _, row := range res.Rows {
		out.Items = append(out.Items, adminUserRowBody(store.AdminGetUserRow(row)))
	}

	if res.NextCursor != "" {
		out.NextCursor = &res.NextCursor
	}

	c := res.Counts
	out.Counts.All, out.Counts.Active, out.Counts.Waitlist = int(c.AllUsers), int(c.ActiveUsers), int(c.WaitlistUsers)
	out.Counts.Paused, out.Counts.Banned = int(c.PausedUsers), int(c.BannedUsers)

	return out
}

func adminUserRowBody(r store.AdminGetUserRow) AdminUserRow {
	row := AdminUserRow{
		Id: uuid.UUID(r.ID.Bytes), Email: r.Email, Status: AdminUserRowStatus(r.Status), SignedUpAt: r.CreatedAt.Time,
		SavedCount: int(r.SavedCount), AppliedCount: int(r.AppliedCount), AiGrant: r.AiGrant,
	}

	if r.LastWebActiveAt.Valid {
		at := r.LastWebActiveAt.Time
		row.LastActiveAt = &at
	}

	return row
}
