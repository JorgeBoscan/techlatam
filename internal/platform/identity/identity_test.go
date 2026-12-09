package identity

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
)

type fakeClient struct {
	calls      []string
	pools      []string
	users      []string
	deadlines  []bool
	signOutErr error
	deleteErr  error
}

func (f *fakeClient) AdminUserGlobalSignOut(
	ctx context.Context, in *cognitoidentityprovider.AdminUserGlobalSignOutInput,
	_ ...func(*cognitoidentityprovider.Options),
) (*cognitoidentityprovider.AdminUserGlobalSignOutOutput, error) {
	f.record("signout", ctx, *in.UserPoolId, *in.Username)
	return &cognitoidentityprovider.AdminUserGlobalSignOutOutput{}, f.signOutErr
}

func (f *fakeClient) AdminDeleteUser(
	ctx context.Context, in *cognitoidentityprovider.AdminDeleteUserInput,
	_ ...func(*cognitoidentityprovider.Options),
) (*cognitoidentityprovider.AdminDeleteUserOutput, error) {
	f.record("delete", ctx, *in.UserPoolId, *in.Username)
	return &cognitoidentityprovider.AdminDeleteUserOutput{}, f.deleteErr
}

func (f *fakeClient) record(call string, ctx context.Context, pool, user string) {
	dl, ok := ctx.Deadline()
	f.deadlines = append(f.deadlines, ok && time.Until(dl) <= callTimeout)
	f.calls = append(f.calls, call)
	f.pools = append(f.pools, pool)
	f.users = append(f.users, user)
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestDeleteIdentity_SignsOutThenDeletesInTheConfiguredPool(t *testing.T) {
	f := &fakeClient{}
	if err := NewCognito(f, "us-east-2_POOL").DeleteIdentity(context.Background(), "google_123"); err != nil {
		t.Fatalf("DeleteIdentity: %v", err)
	}
	if !equal(f.calls, []string{"signout", "delete"}) {
		t.Fatalf("calls = %v, want sign-out before delete", f.calls)
	}
	if !equal(f.pools, []string{"us-east-2_POOL", "us-east-2_POOL"}) ||
		!equal(f.users, []string{"google_123", "google_123"}) {
		t.Fatalf("pools = %v users = %v", f.pools, f.users)
	}
	for i, ok := range f.deadlines {
		if !ok {
			t.Errorf("call %d has no deadline of at most %s", i, callTimeout)
		}
	}
}

func TestDeleteIdentity_EmptyUsernameIsAnErrorAndCallsNothing(t *testing.T) {
	f := &fakeClient{signOutErr: &types.UserNotFoundException{}, deleteErr: &types.UserNotFoundException{}}
	err := NewCognito(f, "us-east-2_POOL").DeleteIdentity(context.Background(), "")
	if !errors.Is(err, ErrNoUsername) {
		t.Fatalf("err = %v, want ErrNoUsername", err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("calls = %v, want none", f.calls)
	}
}

func TestDeleteIdentity_UserNotFoundOnSignOutStillDeletes(t *testing.T) {
	f := &fakeClient{signOutErr: &types.UserNotFoundException{}}
	if err := NewCognito(f, "p").DeleteIdentity(context.Background(), "u"); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if !equal(f.calls, []string{"signout", "delete"}) {
		t.Fatalf("calls = %v, want the delete to still run", f.calls)
	}
}

func TestDeleteIdentity_UserNotFoundOnDeleteIsSuccess(t *testing.T) {
	f := &fakeClient{deleteErr: &types.UserNotFoundException{}}
	if err := NewCognito(f, "p").DeleteIdentity(context.Background(), "u"); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
}

func TestDeleteIdentity_OtherSignOutErrorSkipsTheDelete(t *testing.T) {
	f := &fakeClient{signOutErr: errors.New("throttled")}
	if err := NewCognito(f, "p").DeleteIdentity(context.Background(), "u"); err == nil {
		t.Fatal("err = nil, want an error")
	}
	if !equal(f.calls, []string{"signout"}) {
		t.Fatalf("calls = %v, want no delete", f.calls)
	}
}

func TestDeleteIdentity_OtherDeleteErrorIsReturned(t *testing.T) {
	f := &fakeClient{deleteErr: errors.New("access denied")}
	if err := NewCognito(f, "p").DeleteIdentity(context.Background(), "u"); err == nil {
		t.Fatal("err = nil, want an error")
	}
}

func TestDeleteIdentity_ErrorsNeverCarryTheUsernameOrAWSText(t *testing.T) {
	leaky := errors.New(`operation error: User user@example.com / google_123 does not exist`)
	cases := map[string]struct {
		client *fakeClient
		kind   error
	}{
		"sign out": {&fakeClient{signOutErr: leaky}, ErrSignOut},
		"delete":   {&fakeClient{deleteErr: leaky}, ErrDeleteUser},
	}
	for name, c := range cases {
		err := NewCognito(c.client, "p").DeleteIdentity(context.Background(), "google_123")
		if !errors.Is(err, c.kind) {
			t.Fatalf("%s: err = %v, want kind %v", name, err, c.kind)
		}
		for _, secret := range []string{"user@example.com", "google_123", "does not exist"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("%s: error %q contains %q", name, err.Error(), secret)
			}
		}
	}
}

func TestNoop_DoesNothing(t *testing.T) {
	if err := (Noop{}).DeleteIdentity(context.Background(), "u"); err != nil {
		t.Fatalf("err = %v", err)
	}

	if err := (Noop{}).SignOut(context.Background(), "u"); err != nil {
		t.Fatalf("SignOut err = %v", err)
	}
}

func TestSignOut_SignsOutOnlyInTheConfiguredPool(t *testing.T) {
	f := &fakeClient{}
	if err := NewCognito(f, "us-east-2_POOL").SignOut(context.Background(), "google_123"); err != nil {
		t.Fatalf("SignOut: %v", err)
	}

	if !equal(f.calls, []string{"signout"}) || !equal(f.pools, []string{"us-east-2_POOL"}) ||
		!equal(f.users, []string{"google_123"}) || !f.deadlines[0] {
		t.Fatalf("calls %v pools %v users %v deadlines %v; want one bounded sign-out and no delete",
			f.calls, f.pools, f.users, f.deadlines)
	}
}

func TestSignOut_EmptyUsernameIsAnErrorAndCallsNothing(t *testing.T) {
	f := &fakeClient{}
	if err := NewCognito(
		f,
		"p",
	).SignOut(context.Background(), ""); !errors.Is(err, ErrNoUsername) ||
		len(f.calls) != 0 {
		t.Fatalf("err = %v calls = %v, want ErrNoUsername and no call", err, f.calls)
	}
}

func TestSignOut_UserNotFoundIsSuccessAndOtherErrorsCarryNoText(t *testing.T) {
	if err := NewCognito(&fakeClient{signOutErr: &types.UserNotFoundException{}}, "p").
		SignOut(context.Background(), "u"); err != nil {
		t.Fatalf("not found: err = %v, want nil", err)
	}

	err := NewCognito(&fakeClient{signOutErr: errors.New("User google_123 throttled")}, "p").
		SignOut(context.Background(), "google_123")
	if !errors.Is(err, ErrSignOut) || strings.Contains(err.Error(), "google_123") {
		t.Fatalf("err = %v, want ErrSignOut without the username", err)
	}
}
