// Package identity removes a user's sign-in identity (docs/ARCHITECTURE.md §3). The AWS implementation is the
// one outbound call account deletion and a ban make (AGENTS.md, exception 3): it signs the user out everywhere
// and, for a deletion, deletes that one Cognito user, in the one configured pool, with two actions and nothing
// else. The username comes from a verified sign-in token (the caller's own for a deletion, the one recorded at
// the target's own sign-in for a ban), never from a request body, and no URL is ever fetched.
package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
)

// callTimeout limits each Cognito call.
const callTimeout = 5 * time.Second

// ErrNoUsername is returned for an empty username. It is an error, never "not found", so a missing username
// cannot make a deletion look finished while the identity survives.
var ErrNoUsername = errors.New("identity: empty username")

// ErrSignOut and ErrDeleteUser say which Cognito call failed. They are all an error carries: the AWS error is
// dropped, because its text can name the username and the logs must never hold one.
var (
	ErrSignOut    = errors.New("identity: sign out failed")
	ErrDeleteUser = errors.New("identity: delete user failed")
)

// Client is the two Cognito calls used; tests pass a fake.
type Client interface {
	AdminUserGlobalSignOut(
		ctx context.Context, in *cognitoidentityprovider.AdminUserGlobalSignOutInput,
		opts ...func(*cognitoidentityprovider.Options),
	) (*cognitoidentityprovider.AdminUserGlobalSignOutOutput, error)
	AdminDeleteUser(
		ctx context.Context, in *cognitoidentityprovider.AdminDeleteUserInput,
		opts ...func(*cognitoidentityprovider.Options),
	) (*cognitoidentityprovider.AdminDeleteUserOutput, error)
}

// Cognito deletes users from one user pool.
type Cognito struct {
	client Client
	poolID string
}

// Noop is the deleter for dev sign-in and local runs: there is no identity provider to call.
type Noop struct{}

// NewCognito wraps a client for the one pool. New builds the production client.
func NewCognito(client Client, poolID string) *Cognito {
	return &Cognito{client: client, poolID: poolID}
}

// New builds the production Cognito deleter for region and pool (the default AWS credential chain, i.e. the
// Lambda role).
func New(ctx context.Context, region, poolID string) (*Cognito, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("identity: load AWS configuration: %w", err)
	}
	return NewCognito(cognitoidentityprovider.NewFromConfig(cfg), poolID), nil
}

// DeleteIdentity signs the user out everywhere, then deletes them. A user that is already gone (on either call)
// is success, so a retry can finish the job. Any other error stops before the delete and is returned.
func (c *Cognito) DeleteIdentity(ctx context.Context, username string) error {
	if username == "" {
		return ErrNoUsername
	}
	if err := c.SignOut(ctx, username); err != nil {
		return err
	}
	pool, user := c.poolID, username

	deleteCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	_, err := c.client.AdminDeleteUser(deleteCtx, &cognitoidentityprovider.AdminDeleteUserInput{
		UserPoolId: &pool, Username: &user,
	})
	if err != nil && !isGone(err) {
		return ErrDeleteUser
	}
	return nil
}

// SignOut ends every session of the user at the identity provider (account ban). A user that is already gone is
// success. The username is the one the service recorded from the user's own verified sign-in, never a request value.
func (c *Cognito) SignOut(ctx context.Context, username string) error {
	if username == "" {
		return ErrNoUsername
	}
	pool, user := c.poolID, username

	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	_, err := c.client.AdminUserGlobalSignOut(ctx, &cognitoidentityprovider.AdminUserGlobalSignOutInput{
		UserPoolId: &pool, Username: &user,
	})
	if err != nil && !isGone(err) {
		return ErrSignOut
	}
	return nil
}

func isGone(err error) bool {
	var nf *types.UserNotFoundException
	return errors.As(err, &nf)
}

// DeleteIdentity does nothing.
func (Noop) DeleteIdentity(context.Context, string) error { return nil }

// SignOut does nothing.
func (Noop) SignOut(context.Context, string) error { return nil }
