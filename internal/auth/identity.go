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
	Method  Method
	Admin   bool // only ever true when Method == MethodSession
	Status  Status
}

// ctxKey is unexported so no other package can forge an identity.
type ctxKey struct{}

// WithIdentity stores id in the context. Admin is cleared unless the identity
// came from a session, so a personal token can never be admin.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	if id.Method != MethodSession {
		id.Admin = false
	}

	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext returns the identity stored by WithIdentity.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(ctxKey{}).(Identity)

	return id, ok
}
