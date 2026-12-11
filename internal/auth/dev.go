package auth

import "context"

// Dev login emails, exported so config can build NewEmailAdmins(DevAdminEmail).
const (
	// The dev identities' subject, user name and external id are all the same text.
	devAdminName = "dev:admin"
	devUserName  = "dev:user"

	DevAdminEmail = "dev-admin@example.test"
	DevUserEmail  = "dev-user@example.test"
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
			Email:         DevAdminEmail,
			EmailVerified: true,
		}, nil
	case "dev-user":
		return Claims{
			Subject:       devUserName,
			Username:      devUserName,
			ExternalID:    devUserName,
			Email:         DevUserEmail,
			EmailVerified: true,
		}, nil
	default:
		return Claims{}, ErrUnauthenticated
	}
}
