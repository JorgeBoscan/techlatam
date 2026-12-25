package auth

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

const redacted = "Claims{redacted}"

var (
	// ErrUnauthenticated covers any token problem (maps to 401).
	ErrUnauthenticated = errors.New("unauthenticated")
	// ErrUnavailable means the signing keys cannot be fetched (maps to 503).
	ErrUnavailable = errors.New("auth unavailable")
)

// Claims is what a Verifier extracts from a bearer token. It holds an email,
// so it never prints: String and LogValue both answer "Claims{redacted}".
type Claims struct {
	Subject  string
	Username string // cognito:username, what the identity provider's delete call needs; may be empty
	// ExternalID is the person's id at the sign-in provider (the Google account id, from the ID token's identities
	// claim, or `Google_<id>` in cognito:username), or the dev subject in dev mode. The monthly AI run keys its
	// allowance on an HMAC of it (FR-017). Empty when the provider gave none. Never logged or stored as is.
	ExternalID    string
	Email         string
	EmailVerified bool
	// Name is the person's cleaned Google name (CleanDisplayName), empty when the token has none. Held only for the
	// request; never logged or stored (the struct is redacted in every print form).
	Name   string
	Groups []string
	// SessionID is the sign-in session the token belongs to (the ID token's origin_jti): the same across silent
	// renewals, new on every sign-in. The admin second factor binds to it. Empty when the token has none, and a token
	// without one can never be verified. Never logged or stored as is.
	SessionID string
}

// Verifier turns a bearer token into claims, or an error wrapping
// ErrUnauthenticated or ErrUnavailable.
type Verifier interface {
	Verify(ctx context.Context, bearer string) (Claims, error)
}

// AdminSource decides whether verified claims belong to an admin.
type AdminSource interface {
	IsAdmin(ctx context.Context, c Claims) (bool, error)
}

// UserCap says how many active users are allowed; capped is false for no limit.
type UserCap interface {
	MaxActiveUsers(ctx context.Context) (n int, capped bool, err error)
}

// WebActivity records that an account used the website. *store.Queries implements it; it stamps at most once an
// hour per user, so calling it on every request is cheap.
type WebActivity interface {
	TouchWebActivity(ctx context.Context, userID pgtype.UUID) error
}

// DenyAll is an AdminSource that never says yes.
type DenyAll struct{}

// Uncapped is a UserCap with no limit.
type Uncapped struct{}

// EmailAdmins is an AdminSource over a set of lowercased emails. For dev
// mode and tests.
type EmailAdmins struct{ set map[string]struct{} }

// String keeps fmt verbs (%v, %+v, %s) from leaking the email.
func (Claims) String() string { return redacted }

// GoString keeps %#v from leaking it too.
func (Claims) GoString() string { return redacted }

// LogValue keeps slog from leaking it.
func (Claims) LogValue() slog.Value { return slog.StringValue(redacted) }

// IsAdmin always answers false.
func (DenyAll) IsAdmin(context.Context, Claims) (bool, error) { return false, nil }

// MaxActiveUsers answers 0, false.
func (Uncapped) MaxActiveUsers(context.Context) (int, bool, error) { return 0, false, nil }

// NewEmailAdmins builds the set, normalising each email.
func NewEmailAdmins(emails ...string) EmailAdmins {
	set := make(map[string]struct{}, len(emails))
	for _, e := range emails {
		set[normalizeEmail(e)] = struct{}{}
	}

	return EmailAdmins{set: set}
}

// IsAdmin is true only for a verified email in the set.
func (a EmailAdmins) IsAdmin(_ context.Context, c Claims) (bool, error) {
	if !c.EmailVerified {
		return false, nil
	}

	_, ok := a.set[normalizeEmail(c.Email)]

	return ok, nil
}

func normalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }
