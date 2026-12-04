package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

func meHandler(pool *pgxpool.Pool, authn MiddlewareFunc) http.Handler {
	h, _ := NewHandler(NewServer(queries(pool)), Middlewares(authn)...)

	return h
}

func keys(t *testing.T, raw json.RawMessage) []string {
	t.Helper()

	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("not an object: %v", err)
	}

	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}

	sort.Strings(out)

	return out
}

// Privacy tier (FULL): the body holds exactly the contract's fields and only
// the caller's own email.
func TestGetMe_ReturnsExactlyTheContractFieldsAndOnlyTheOwnEmail(t *testing.T) {
	pool := testPool(t)
	h := meHandler(pool, realAuth(pool, auth.Uncapped{}))

	// Both accounts exist, so a leak of the other one's data would show.
	if rec := call(h, http.MethodGet, "/v1/me", "dev-admin"); rec.Code != http.StatusOK {
		t.Fatalf("admin sign-in: %d", rec.Code)
	}

	rec := call(h, http.MethodGet, "/v1/me", "dev-user")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200: %s", rec.Code, rec.Body)
	}

	var top json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &top); err != nil {
		t.Fatal(err)
	}

	want := []string{"email", "id", "locale", "onboarding", "role", "status", "theme"}
	if got := keys(t, top); !slices.Equal(got, want) {
		t.Fatalf("top-level fields = %v, want exactly %v", got, want)
	}

	var parts map[string]json.RawMessage
	_ = json.Unmarshal(top, &parts)

	if got := keys(t, parts["onboarding"]); !slices.Equal(got, []string{"has_preferences", "has_profile"}) {
		t.Fatalf("onboarding fields = %v", got)
	}

	var s Session
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}

	if string(s.Email) != auth.DevUserEmail || s.Role != User || s.Status != Active {
		t.Fatalf("session = %+v", s)
	}

	if strings.Contains(rec.Body.String(), auth.DevAdminEmail) || strings.Contains(rec.Body.String(), "dev:") {
		t.Fatalf("body leaks another account or a subject: %s", rec.Body)
	}

	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
	}
}

// Normal tier.
func TestGetMe_AdminSessionHasRoleAdmin(t *testing.T) {
	pool := testPool(t)
	rec := call(meHandler(pool, realAuth(pool, auth.Uncapped{})), http.MethodGet, "/v1/me", "dev-admin")

	var s Session
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil || s.Role != Admin {
		t.Fatalf("role = %q (err %v), want admin; body %s", s.Role, err, rec.Body)
	}
}

// Admin tier (FULL): a personal token is never reported as admin, even when
// the identity claims it.
func TestGetMe_PersonalTokenIdentityIsNeverAdmin(t *testing.T) {
	pool := testPool(t)

	u, err := auth.NewAccounts(pool, auth.Uncapped{}, slog.New(slog.NewTextHandler(io.Discard, nil))).
		Resolve(context.Background(),
			auth.Claims{Subject: "tok-owner", Email: "tok-owner@example.test", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}

	id := auth.Identity{
		UserID: u.ID.Bytes, Subject: "tok-owner", Method: auth.MethodPersonalToken,
		Admin: true, Status: auth.StatusActive,
	}
	rec := call(meHandler(pool, identityAuth(id)), http.MethodGet, "/v1/me", "")

	var s Session
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d err %v body %s", rec.Code, err, rec.Body)
	}

	if s.Role != User {
		t.Fatalf("personal-token role = %q, want user", s.Role)
	}
}

// Admin tier (FULL): the role comes from the same test RequireAdmin uses. The context helper already clears Admin
// for a token, so this calls session() with identities the middleware would never build.
func TestSession_RoleIsAdminOnlyForAnAdminSession(t *testing.T) {
	pool := testPool(t)

	u, err := auth.NewAccounts(pool, auth.Uncapped{}, slog.New(slog.NewTextHandler(io.Discard, nil))).
		Resolve(context.Background(),
			auth.Claims{Subject: "role-owner", Email: "role-owner@example.test", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		id   auth.Identity
		want SessionRole
	}{
		{"admin session", auth.Identity{Method: auth.MethodSession, Admin: true}, Admin},
		{"user session", auth.Identity{Method: auth.MethodSession}, User},
		{"admin flag on a personal token", auth.Identity{Method: auth.MethodPersonalToken, Admin: true}, User},
		{"admin flag on no method", auth.Identity{Admin: true}, User},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.id.UserID, tc.id.Status = u.ID.Bytes, auth.StatusActive

			s, err := NewServer(queries(pool)).session(context.Background(), tc.id)
			if err != nil {
				t.Fatal(err)
			}

			if s.Role != tc.want {
				t.Errorf("role = %q, want %q", s.Role, tc.want)
			}
		})
	}
}

// Normal tier.
func TestGetMe_WaitlistedAccountSeesItsStatusAndNothingElse(t *testing.T) {
	pool := testPool(t)
	h := meHandler(pool, realAuth(pool, capOf(0)))

	rec := call(h, http.MethodGet, "/v1/me", "dev-user")

	var s Session
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d err %v body %s", rec.Code, err, rec.Body)
	}

	if s.Status != Waitlist {
		t.Fatalf("status = %q, want waitlist", s.Status)
	}

	if rec := call(h, http.MethodGet, "/v1/jobs", "dev-user"); rec.Code != http.StatusForbidden {
		t.Fatalf("waitlisted GET /v1/jobs = %d, want 403", rec.Code)
	}
}

// Normal tier.
func TestGetMe_OnboardingReflectsTheStoredProfile(t *testing.T) {
	pool := testPool(t)
	h := meHandler(pool, realAuth(pool, auth.Uncapped{}))

	get := func() Session {
		var s Session
		rec := call(h, http.MethodGet, "/v1/me", "dev-user")
		if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("status %d err %v", rec.Code, err)
		}

		return s
	}

	if s := get(); s.Onboarding.HasProfile || s.Onboarding.HasPreferences {
		t.Fatalf("no profile row: onboarding = %+v, want both false", s.Onboarding)
	}

	var uid pgtype.UUID
	if err := pool.QueryRow(context.Background(), "SELECT id FROM users").Scan(&uid); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(context.Background(),
		`INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version) VALUES ($1, '{"x":1}', '{}', 'v1')`,
		uid); err != nil {
		t.Fatal(err)
	}

	if s := get(); !s.Onboarding.HasProfile || s.Onboarding.HasPreferences {
		t.Fatalf("cv only: onboarding = %+v, want profile true, preferences false", s.Onboarding)
	}
}

// Normal tier: the middleware guarantees an identity, but the handler must not
// answer without one.
func TestGetMe_WithoutIdentityIs401(t *testing.T) {
	h, _ := NewHandler(NewServer(nil))

	rec := call(h, http.MethodGet, "/v1/me", "")
	if rec.Code != http.StatusUnauthorized || decodeError(t, rec.Body.Bytes()).Error.Code != "unauthorized" {
		t.Fatalf("got %d %s, want 401 unauthorized", rec.Code, rec.Body)
	}
}
