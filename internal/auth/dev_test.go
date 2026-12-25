package auth

import (
	"context"
	"errors"
	"testing"
)

// The dev user has a name and the dev admin none, so both menu states run locally.
func TestDevVerifierNames(t *testing.T) {
	u, _ := DevVerifier{}.Verify(context.Background(), "dev-user")
	a, _ := DevVerifier{}.Verify(context.Background(), "dev-admin")

	if u.Name != "Dev User" || a.Name != "" {
		t.Fatalf("names: user %q, admin %q", u.Name, a.Name)
	}
}

func TestDevVerifier(t *testing.T) {
	tests := []struct {
		bearer  string
		want    Claims
		wantErr bool
	}{
		{"dev-admin", Claims{Subject: "dev:admin", Email: DevAdminEmail, EmailVerified: true}, false},
		{"dev-user", Claims{Subject: "dev:user", Email: DevUserEmail, EmailVerified: true}, false},
		{"dev-admin ", Claims{}, true},
		{" dev-admin", Claims{}, true},
		{"Dev-Admin", Claims{}, true},
		{"dev-user\n", Claims{}, true},
		{"dev-", Claims{}, true},
		{"", Claims{}, true},
		{"anything", Claims{}, true},
	}

	for _, tc := range tests {
		t.Run(tc.bearer, func(t *testing.T) {
			got, err := DevVerifier{}.Verify(context.Background(), tc.bearer)
			if tc.wantErr {
				if !errors.Is(err, ErrUnauthenticated) {
					t.Fatalf("err = %v, want ErrUnauthenticated", err)
				}

				return
			}

			if err != nil || got.Subject != tc.want.Subject || got.Email != tc.want.Email ||
				got.EmailVerified != tc.want.EmailVerified {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}

// Dev admin must be recognised by the admin list the dev wiring builds.
func TestDevAdminIsAdminUserIsNot(t *testing.T) {
	admins := NewEmailAdmins(DevAdminEmail)
	v := DevVerifier{}
	ctx := context.Background()

	ac, _ := v.Verify(ctx, "dev-admin")
	uc, _ := v.Verify(ctx, "dev-user")

	if ok, _ := admins.IsAdmin(ctx, ac); !ok {
		t.Fatal("dev-admin is not admin")
	}

	if ok, _ := admins.IsAdmin(ctx, uc); ok {
		t.Fatal("dev-user is admin")
	}
}

// Admin tier (FULL): a dev token has one fixed session id, different for each of the two dev identities.
func TestDevVerifierGivesAFixedSessionID(t *testing.T) {
	a1, _ := DevVerifier{}.Verify(context.Background(), "dev-admin")
	a2, _ := DevVerifier{}.Verify(context.Background(), "dev-admin")
	u, _ := DevVerifier{}.Verify(context.Background(), "dev-user")

	if a1.SessionID == "" || a1.SessionID != a2.SessionID || a1.SessionID == u.SessionID {
		t.Fatalf("session ids: admin %q then %q, user %q", a1.SessionID, a2.SessionID, u.SessionID)
	}
}
