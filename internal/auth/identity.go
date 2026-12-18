// Package auth holds the request identity, the sign-in seams, the dev login
// and the one admin guard. It reads no tokens itself: the middleware that
// does lives in internal/httpapi, the Cognito verifier in its own package.
package auth

import (
	"context"

	"github.com/google/uuid"
)

// The ways to authenticate.
const (
	MethodSession Method = iota + 1
	MethodPersonalToken
)

// Account states.
const (
	StatusActive   Status = "active"
	StatusWaitlist Status = "waitlist"
	StatusPaused   Status = "paused"
	StatusBanned   Status = "banned"
)

// Method is how a request proved who it is. The zero value is invalid on
// purpose, so an empty Identity is never mistaken for a session.
type Method int

// Status mirrors users.status for the states a signed-in account can be in.
type Status string

// Identity is who is calling. It carries no email and no token.
type Identity struct {
	UserID  uuid.UUID
	Subject string // Cognito sub, or "dev:admin" / "dev:user"
	// Username is the sign-in provider's user name (cognito:username); only set for sessions.
	Username string
	// ExternalID is the person's id at the sign-in provider (Claims.ExternalID); only set for sessions. Use it only
	// to make the AI run's subject key, never to log or store.
	ExternalID string
	// SessionID is the sign-in session id (Claims.SessionID); only set for sessions. The admin guard keys the second
	// factor on it. Never log it.
	SessionID string
	// TokenID is the api_tokens row of a token identity (personal token or OAuth connection); empty for sessions.
	TokenID uuid.UUID
	// Deleted is true only on DELETE /v1/me for an account that is already gone but whose sign-in token is still
	// valid: the caller is retrying a deletion whose identity step failed. UserID is empty then.
	Deleted bool
	Method  Method
	Admin   bool // only ever true when Method == MethodSession
	// OAuth is true for an OAuth connection's access token (the token row has a client id); never a website session.
	OAuth  bool
	Status Status
}

// ctxKey is unexported so no other package can forge an identity.
type ctxKey struct{}

// WithIdentity stores id in the context. Admin and SessionID are cleared unless the identity came from a session, so a
// personal token can never be admin or borrow a session's verification.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	if id.Method != MethodSession {
		id.Admin = false
		id.SessionID = ""
	}

	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext returns the identity stored by WithIdentity.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(ctxKey{}).(Identity)

	return id, ok
}
