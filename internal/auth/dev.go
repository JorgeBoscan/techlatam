package auth

import "context"

// Dev login emails, exported so config can build NewEmailAdmins(DevAdminEmail).
const (
	// The dev identities' subject, user name and external id are all the same text.
	devAdminName = "dev:admin"
	devUserName  = "dev:user"
	// A dev token is one fixed sign-in session each.
	devAdminSession = "dev-session:admin"
	devUserSession  = "dev-session:user"

	DevAdminEmail = "dev-admin@example.test"
	DevUserEmail  = "dev-user@example.test"
	// DevUserDisplayName is the dev user's name; the dev admin has none, so both states run locally.
	DevUserDisplayName = "Dev User"
)

// DevVerifier accepts the bearers "dev-admin" and "dev-user" and nothing else.
// Local and CI only; config refuses AUTH_MODE=dev on AWS (WP05).
type DevVerifier struct{}

// Verify maps the two fixed bearers to fixed claims.
func (DevVerifier) Verify(_ context.Context, bearer string) (Claims, error) {
	switch bearer {
	case "dev-admin":
		return Claims{
			Subject:       devAdminName,
			Username:      devAdminName,
			ExternalID:    devAdminName,
			SessionID:     devAdminSession,
			Email:         DevAdminEmail,
			EmailVerified: true,
		}, nil
	case "dev-user":
		return Claims{
			Subject:       devUserName,
			Username:      devUserName,
			ExternalID:    devUserName,
			SessionID:     devUserSession,
			Email:         DevUserEmail,
			EmailVerified: true,
			Name:          DevUserDisplayName,
		}, nil
	default:
		return Claims{}, ErrUnauthenticated
	}
}
