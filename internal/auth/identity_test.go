package auth

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestWithIdentityClearsAdminForPersonalToken(t *testing.T) {
	tests := []struct {
		name      string
		method    Method
		wantAdmin bool
	}{
		{"session keeps admin", MethodSession, true},
		{"personal token loses admin", MethodPersonalToken, false},
		{"zero method loses admin", 0, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := WithIdentity(context.Background(), Identity{Method: tc.method, Admin: true, Status: StatusActive})

			got, ok := FromContext(ctx)
			if !ok {
				t.Fatal("identity not found")
			}

			if got.Admin != tc.wantAdmin {
				t.Fatalf("Admin = %v, want %v", got.Admin, tc.wantAdmin)
			}
		})
	}
}

func TestFromContextRoundTrip(t *testing.T) {
	want := Identity{UserID: uuid.New(), Subject: "s", Method: MethodSession, Status: StatusActive}

	got, ok := FromContext(WithIdentity(context.Background(), want))
	if !ok || got != want {
		t.Fatalf("got %+v, %v; want %+v", got, ok, want)
	}

	if _, ok := FromContext(context.Background()); ok {
		t.Fatal("empty context yielded an identity")
	}
}

// A string key (what another package could write) must not reach the identity.
func TestContextKeyCannotBeForged(t *testing.T) {
	forged := Identity{Method: MethodSession, Admin: true}
	for _, key := range []any{"identity", "auth.identity", "ctxKey", struct{}{}} {
		ctx := context.WithValue(context.Background(), key, forged)
		if _, ok := FromContext(ctx); ok {
			t.Fatalf("identity forged with key %#v", key)
		}
	}
}

func TestMethodZeroValueIsInvalid(t *testing.T) {
	var m Method
	if m == MethodSession || m == MethodPersonalToken {
		t.Fatal("zero Method must not be a valid method")
	}
}

func TestClaimsNeverPrintEmail(t *testing.T) {
	c := Claims{Subject: "sub-1", Email: "secret@example.test", EmailVerified: true, Groups: []string{"g"}}

	// Production logs through the JSON handler; the text handler falls back to fmt and String().
	handlers := map[string]func(io.Writer) slog.Handler{
		"text": func(w io.Writer) slog.Handler { return slog.NewTextHandler(w, nil) },
		"json": func(w io.Writer) slog.Handler { return slog.NewJSONHandler(w, nil) },
	}
	for name, newHandler := range handlers {
		t.Run(name, func(t *testing.T) {
			var buf strings.Builder

			slog.New(newHandler(&buf)).Info("x", "claims", c)

			if strings.Contains(buf.String(), "secret@") || strings.Contains(buf.String(), "sub-1") {
				t.Fatalf("leaked claims: %q", buf.String())
			}

			if !strings.Contains(buf.String(), "Claims{redacted}") {
				t.Fatalf("log = %q", buf.String())
			}
		})
	}

	for _, out := range []string{
		fmt.Sprintf("%v", c),
		fmt.Sprintf("%+v", c),
		fmt.Sprintf("%#v", c),
		fmt.Sprintf("%v", &c),
	} {
		if strings.Contains(out, "secret@") || strings.Contains(out, "sub-1") {
			t.Fatalf("leaked claims: %q", out)
		}
	}
}

func TestEmailAdmins(t *testing.T) {
	a := NewEmailAdmins("Dev-Admin@Example.test ", "other@example.test")

	tests := []struct {
		name string
		c    Claims
		want bool
	}{
		{"verified exact", Claims{Email: "other@example.test", EmailVerified: true}, true},
		{"verified case mismatch", Claims{Email: "Dev-Admin@Example.test", EmailVerified: true}, true},
		{"verified with spaces", Claims{Email: "  dev-admin@example.test ", EmailVerified: true}, true},
		{"unverified listed email", Claims{Email: "dev-admin@example.test", EmailVerified: false}, false},
		{"verified unlisted", Claims{Email: "nobody@example.test", EmailVerified: true}, false},
		{"empty email", Claims{EmailVerified: true}, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := a.IsAdmin(context.Background(), tc.c)
			if err != nil || got != tc.want {
				t.Fatalf("IsAdmin = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

func TestEmptyEmailAdminsDeniesEveryone(t *testing.T) {
	got, _ := NewEmailAdmins().IsAdmin(context.Background(), Claims{Email: "", EmailVerified: true})
	if got {
		t.Fatal("empty set admitted an empty email")
	}
}

func TestDenyAllAndUncapped(t *testing.T) {
	ctx := context.Background()

	if ok, err := (DenyAll{}).IsAdmin(ctx, Claims{Email: "a@b.test", EmailVerified: true}); ok || err != nil {
		t.Fatalf("DenyAll = %v, %v", ok, err)
	}

	if n, capped, err := (Uncapped{}).MaxActiveUsers(ctx); n != 0 || capped || err != nil {
		t.Fatalf("Uncapped = %d, %v, %v", n, capped, err)
	}
}

// Admin tier (FULL): a token identity never carries a sign-in session id, so it cannot borrow a verification.
func TestWithIdentityClearsSessionIDForTokens(t *testing.T) {
	got, _ := FromContext(WithIdentity(context.Background(), Identity{Method: MethodPersonalToken, SessionID: "s"}))
	if got.SessionID != "" {
		t.Fatalf("a token identity kept session id %q", got.SessionID)
	}

	got, _ = FromContext(WithIdentity(context.Background(), Identity{Method: MethodSession, SessionID: "s"}))
	if got.SessionID != "s" {
		t.Fatalf("a session identity lost its session id: %q", got.SessionID)
	}
}
