package settings

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// Two defaults the maintainer confirmed on 2026-12-05 (docs/DECISIONS.md).
const (
	// activeSetCheckInterval is how often the source asks which set is active
	// (NFR-004: at most one query a minute when nothing changed). A new
	// activation can therefore take up to this long to reach sign-in.
	activeSetCheckInterval = 60 * time.Second

	// capFailsClosed makes a cap read error refuse new sign-ups (they go to the
	// waitlist) instead of letting them past the cap. Existing users are
	// unaffected: auth asks the cap only when it creates an account.
	capFailsClosed = true
)

// AuthSource answers sign-in's two questions from the active settings set: who
// is an admin (FR-024, `admin_emails`) and how many users may be active
// (FR-023, `max_active_users`). It implements auth.AdminSource and
// auth.UserCap.
//
// It keeps the parsed active set, keyed by the set's id. At most once per
// activeSetCheckInterval it asks the database for the active id (one small
// query) and reads and validates the whole set again only when the id changed.
//
// It fails closed. With no active set nobody is an admin (and, as everywhere
// else, the cap is off, and the absence is never cached). When the check or the
// reload fails, the cached set is dropped, so no stale list is ever served after
// an error; nobody is an admin, and the cap answers as capFailsClosed says. It
// never logs or returns an email.
type AuthSource struct {
	store *Store
	now   func() time.Time

	mu      sync.Mutex
	set     *Set
	id      pgtype.UUID
	checked time.Time
}

// NewAuthSource builds the source over store.
func NewAuthSource(store *Store) *AuthSource { return &AuthSource{store: store, now: time.Now} }

// IsAdmin is true only for a verified email listed in admin_emails.
func (a *AuthSource) IsAdmin(ctx context.Context, c auth.Claims) (bool, error) {
	if !c.EmailVerified || c.Email == "" {
		return false, nil
	}
	set, err := a.current(ctx)
	if errors.Is(err, ErrNoActiveSet) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("settings: reading the active set for the admin check: %w", err)
	}

	return set.IsAdminEmail(c.Email), nil
}

// MaxActiveUsers is the cap of the active set, capped false when it has none.
// No active set means uncapped (DECISIONS, v0-10). A read error is capped at
// zero, so a new sign-up waits, when capFailsClosed (auth's account creation is
// the only caller and compares the active-user count with this number).
func (a *AuthSource) MaxActiveUsers(ctx context.Context) (n int, capped bool, err error) {
	set, err := a.current(ctx)
	if errors.Is(err, ErrNoActiveSet) {
		return 0, false, nil
	}
	if err != nil && capFailsClosed {
		slog.WarnContext(ctx, "settings: the user cap could not be read; new sign-ups wait")

		return 0, true, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("settings: reading the active set for the user cap: %w", err)
	}
	n, capped = set.MaxActiveUsers()

	return n, capped, nil
}

// Paused says whether the active set has the manual pause on (ARCHITECTURE §16). No active set, or a read that
// fails, is not paused: a settings failure must not take the service down (the provider-side caps remain the
// hard stop), so it only logs a warning.
func (a *AuthSource) Paused(ctx context.Context) bool {
	set, err := a.current(ctx)
	if err != nil {
		if !errors.Is(err, ErrNoActiveSet) {
			slog.WarnContext(ctx, "settings: the pause flag could not be read; treating the service as not paused")
		}

		return false
	}

	return set.Paused()
}

// current is the active set, from the cache while the last check is younger
// than activeSetCheckInterval. The mutex guards the cache only, never a query:
// callers that find it stale each ask the database, and the last answer wins.
func (a *AuthSource) current(ctx context.Context) (*Set, error) {
	a.mu.Lock()
	cached, cachedID, fresh := a.set, a.id, a.set != nil && a.now().Sub(a.checked) < activeSetCheckInterval
	a.mu.Unlock()
	if fresh {
		return cached, nil
	}
	set, id, err := a.refresh(ctx, cached, cachedID)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		a.set = nil // never serve the old list after an error
		return nil, err
	}
	a.set, a.id, a.checked = set, id, a.now()
	return set, nil
}

// refresh asks for the active id and reloads the set only if it changed from
// the cached one. It takes no lock.
func (a *AuthSource) refresh(ctx context.Context, cached *Set, cachedID pgtype.UUID) (*Set, pgtype.UUID, error) {
	id, err := store.New(a.store.pool).GetActiveSettingsSetID(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, pgtype.UUID{}, ErrNoActiveSet
	}
	if err != nil {
		return nil, pgtype.UUID{}, fmt.Errorf("settings: checking the active set: %w", err)
	}
	if cached != nil && id == cachedID {
		return cached, cachedID, nil
	}
	return a.store.Active(ctx)
}
