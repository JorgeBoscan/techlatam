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
	h, _ := NewHandler(NewServer(queries(pool)), MiddlewaresWithPause(authn, nil, verifiedStates{})...)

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

	want := []string{"display_name", "email", "id", "locale", "onboarding", "role", "status", "theme"}
	if got := keys(t, top); !slices.Equal(got, want) {
		t.Fatalf("top-level fields = %v, want exactly %v", got, want)
	}

	var parts map[string]json.RawMessage
	_ = json.Unmarshal(top, &parts)

	if got := keys(
		t,
		parts["onboarding"],
	); !slices.Equal(
		got,
		[]string{"has_preferences", "has_profile", "profile_complete", "profile_source"},
	) {
		t.Fatalf("onboarding fields = %v", got)
	}

	var s Session
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}

	if string(s.Email) != auth.DevUserEmail || s.Role != User || s.Status != SessionStatusActive {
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

	if s.Status != SessionStatusWaitlist {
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

// seedQueue inserts n waitlisted accounts that signed up before anyone else, oldest first, and returns their ids.
func seedQueue(t *testing.T, pool *pgxpool.Pool, n int) []string {
	t.Helper()

	ids := make([]string, 0, n)

	for i := range n {
		var id string

		err := pool.QueryRow(context.Background(),
			`INSERT INTO users (id, email, status, created_at)
			 VALUES (gen_random_uuid(), $1, 'waitlist', now() - interval '1 day' + $2 * interval '1 minute')
			 RETURNING id::text`,
			"queued"+string(rune('a'+i))+"@example.test", i).Scan(&id)
		if err != nil {
			t.Fatalf("seed queue: %v", err)
		}

		ids = append(ids, id)
	}

	return ids
}

// Privacy tier (FULL): a waitlisted caller gets its own place as a bare number; nothing about the accounts ahead of
// it, no id, no email, no count beyond the place itself.
func TestGetMe_WaitlistedAccountGetsItsLivePlaceAndNothingAboutOthers(t *testing.T) {
	pool := testPool(t)
	ahead := seedQueue(t, pool, 2)
	h := meHandler(pool, realAuth(pool, capOf(0)))

	rec := call(h, http.MethodGet, "/v1/me", "dev-user")

	var s Session
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d err %v body %s", rec.Code, err, rec.Body)
	}

	if s.Status != SessionStatusWaitlist || s.WaitlistPosition == nil || *s.WaitlistPosition != 3 {
		t.Fatalf("status %q position %v, want waitlist and 3 (two ahead)", s.Status, s.WaitlistPosition)
	}

	body := rec.Body.String()
	for _, secret := range append(ahead, "queueda@example.test", "queuedb@example.test") {
		if strings.Contains(body, secret) {
			t.Fatalf("body leaks another account (%s): %s", secret, body)
		}
	}

	var top json.RawMessage
	_ = json.Unmarshal(rec.Body.Bytes(), &top)

	want := []string{
		"display_name", "email", "id", "locale", "onboarding", "role", "status", "theme", "waitlist_position",
	}
	if got := keys(t, top); !slices.Equal(got, want) {
		t.Fatalf("fields = %v, want exactly %v", got, want)
	}

	// Someone ahead is activated: the place moves up on the next read.
	if _, err := pool.Exec(
		context.Background(),
		`UPDATE users SET status = 'active' WHERE id = $1`,
		ahead[0],
	); err != nil {
		t.Fatal(err)
	}

	_ = json.Unmarshal(call(h, http.MethodGet, "/v1/me", "dev-user").Body.Bytes(), &s)
	if s.WaitlistPosition == nil || *s.WaitlistPosition != 2 {
		t.Fatalf("after one ahead is activated: %v, want 2", s.WaitlistPosition)
	}

	// Someone ahead leaves.
	if _, err := pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, ahead[1]); err != nil {
		t.Fatal(err)
	}

	_ = json.Unmarshal(call(h, http.MethodGet, "/v1/me", "dev-user").Body.Bytes(), &s)
	if s.WaitlistPosition == nil || *s.WaitlistPosition != 1 {
		t.Fatalf("after one ahead leaves: %v, want 1", s.WaitlistPosition)
	}
}

// Admin tier (FULL): the field is for waitlisted callers only. Active users, admins and personal-token callers get
// none, even with a queue behind and ahead of them, and the field is absent, not null.
func TestGetMe_NobodyButAWaitlistedCallerCarriesAPlace(t *testing.T) {
	pool := testPool(t)
	seedQueue(t, pool, 3)

	u, err := auth.NewAccounts(pool, auth.Uncapped{}, slog.New(slog.NewTextHandler(io.Discard, nil))).
		Resolve(context.Background(),
			auth.Claims{Subject: "tok-owner", Email: "tok-owner@example.test", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}

	token := auth.Identity{
		UserID: u.ID.Bytes, Subject: "tok-owner", Method: auth.MethodPersonalToken,
		Admin: true, Status: auth.StatusActive,
	}

	cases := []struct {
		name string
		h    http.Handler
		bear string
	}{
		{"active user", meHandler(pool, realAuth(pool, auth.Uncapped{})), "dev-user"},
		{"admin session", meHandler(pool, realAuth(pool, auth.Uncapped{})), "dev-admin"},
		{"personal token", meHandler(pool, identityAuth(token)), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := call(tc.h, http.MethodGet, "/v1/me", tc.bear)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}

			if strings.Contains(rec.Body.String(), "waitlist_position") {
				t.Fatalf("a non-waitlisted caller carries a place: %s", rec.Body)
			}
		})
	}
}

// v0-36: the onboarding block says how the profile was written and whether it holds the required set.
func TestGetMe_OnboardingSourceAndCompleteStates(t *testing.T) {
	pool := testPool(t)
	h := meHandler(pool, realAuth(pool, auth.Uncapped{}))

	get := func() map[string]any {
		rec := call(h, http.MethodGet, "/v1/me", "dev-user")

		var s struct {
			Onboarding map[string]any `json:"onboarding"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("status %d err %v", rec.Code, err)
		}

		return s.Onboarding
	}

	check := func(name string, source any, complete bool) {
		t.Helper()

		if o := get(); o["profile_source"] != source || o["profile_complete"] != complete {
			t.Errorf("%s: onboarding = %v, want source %v complete %v", name, o, source, complete)
		}
	}

	check("no row", nil, false)

	var uid pgtype.UUID
	if err := pool.QueryRow(context.Background(), "SELECT id FROM users").Scan(&uid); err != nil {
		t.Fatal(err)
	}

	const completeCV = `{"schema":"profile.v1","target_titles":["Dev"],"skills":[{"name":"Go"}],` +
		`"languages":[{"code":"en","level":"B2"}]}`

	const completePrefs = `{"location":{"country":"CL"},"work_modes":["remote"]}`

	put := func(cv, prefs string, source any) {
		t.Helper()

		_, err := pool.Exec(
			context.Background(),
			`INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version, source)
			VALUES ($1, $2, $3, 'profile.v1', $4)
			ON CONFLICT (user_id) DO UPDATE SET cv_json = $2, prefs_json = $3, source = $4`,
			uid,
			cv,
			prefs,
			source,
		)
		if err != nil {
			t.Fatal(err)
		}
	}

	put(completeCV, "{}", "form")
	check("form, incomplete", "form", false)

	put(completeCV, completePrefs, "form")
	check("form, complete", "form", true)

	put(completeCV, completePrefs, "mcp")
	check("mcp, complete", "mcp", true)

	put(completeCV, completePrefs, nil) // saved before the column existed
	check("old row, no source", "form", true)

	put(completeCV, `{"location":{"city":"Santiago"},"work_modes":["remote"]}`, "paste")
	check("paste, no country", "paste", false)
}
