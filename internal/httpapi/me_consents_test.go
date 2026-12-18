package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

type consentsBody struct {
	Consents []ConsentRecord `json:"consents"`
}

// consentsRig signs dev-user and dev-admin in (two accounts) and returns the handler.
func consentsRig(t *testing.T) (http.Handler, *pgxpool.Pool) {
	t.Helper()

	pool := testPool(t)
	h, _ := NewHandler(
		NewServer(queries(pool)),
		MiddlewaresWithPause(realAuth(pool, auth.Uncapped{}), nil, verifiedStates{})...)

	for _, bearer := range []string{"dev-user", "dev-admin"} {
		if rec := send(h, "GET", "/v1/me", bearer, ""); rec.Code != http.StatusOK {
			t.Fatalf("sign-in %s: %d", bearer, rec.Code)
		}
	}

	return h, pool
}

func insertConsent(t *testing.T, pool *pgxpool.Pool, email, purpose string, granted bool, at time.Time) {
	t.Helper()

	_, err := pool.Exec(context.Background(),
		`INSERT INTO consents (id, user_id, purpose, granted, text_version, created_at)
		 SELECT gen_random_uuid(), id, $2, $3, 'v1', $4 FROM users WHERE email = $1`, email, purpose, granted, at)
	if err != nil {
		t.Fatal(err)
	}
}

func getConsents(t *testing.T, h http.Handler, bearer string) consentsBody {
	t.Helper()

	rec := send(h, "GET", "/v1/me/consents", bearer, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/me/consents = %d %s", rec.Code, rec.Body)
	}

	var out consentsBody
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}

	return out
}

// NFR-001: a caller sees only their own rows.
func TestListMyConsents_OnlyTheCallersRows(t *testing.T) {
	h, pool := consentsRig(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	insertConsent(t, pool, auth.DevUserEmail, "ai_run", true, base)
	insertConsent(t, pool, auth.DevUserEmail, "tailoring", true, base.Add(time.Hour))
	insertConsent(t, pool, auth.DevAdminEmail, "cv_statistics", true, base.Add(2*time.Hour))
	insertConsent(t, pool, auth.DevAdminEmail, "ai_run", false, base.Add(3*time.Hour))
	insertConsent(t, pool, auth.DevAdminEmail, "ai_run", true, base.Add(4*time.Hour))

	got := getConsents(t, h, "dev-user")
	if len(got.Consents) != 2 {
		t.Fatalf("dev-user got %d rows, want 2: %+v", len(got.Consents), got.Consents)
	}

	for _, c := range got.Consents {
		if c.Purpose == ConsentRecordPurposeCvStatistics || c.CreatedAt.After(base.Add(time.Hour)) {
			t.Fatalf("dev-user sees another user's row: %+v", c)
		}
	}

	other := getConsents(t, h, "dev-admin")
	if len(other.Consents) != 3 {
		t.Fatalf("dev-admin got %d rows, want 3", len(other.Consents))
	}
}

func TestListMyConsents_NewestFirst(t *testing.T) {
	h, pool := consentsRig(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	insertConsent(t, pool, auth.DevUserEmail, "ai_run", true, base.Add(time.Hour))
	insertConsent(t, pool, auth.DevUserEmail, "tailoring", true, base.Add(2*time.Hour))
	insertConsent(t, pool, auth.DevUserEmail, "cv_statistics", true, base)

	got := getConsents(t, h, "dev-user")
	want := []ConsentRecordPurpose{
		ConsentRecordPurposeTailoring,
		ConsentRecordPurposeAiRun,
		ConsentRecordPurposeCvStatistics,
	}

	if len(got.Consents) != len(want) {
		t.Fatalf("got %d rows, want %d", len(got.Consents), len(want))
	}

	for i, c := range got.Consents {
		if c.Purpose != want[i] {
			t.Fatalf("row %d = %s, want %s", i, c.Purpose, want[i])
		}
	}
}

func TestListMyConsents_AtMost500(t *testing.T) {
	h, pool := consentsRig(t)

	_, err := pool.Exec(context.Background(),
		`INSERT INTO consents (id, user_id, purpose, granted, text_version, created_at)
		 SELECT gen_random_uuid(), u.id, 'ai_run', true, 'v1', now() - g * interval '1 second'
		 FROM users u, generate_series(1, 501) g WHERE u.email = $1`, auth.DevUserEmail)
	if err != nil {
		t.Fatal(err)
	}

	if got := getConsents(t, h, "dev-user"); len(got.Consents) != 500 {
		t.Fatalf("got %d rows, want 500", len(got.Consents))
	}
}

func TestListMyConsents_EmptyIsAnArrayAndNotCached(t *testing.T) {
	h, _ := consentsRig(t)

	rec := send(h, "GET", "/v1/me/consents", "dev-user", "")
	if rec.Code != http.StatusOK ||
		rec.Body.String() != "{\"consents\":[]}" && rec.Body.String() != "{\"consents\":[]}\n" {
		t.Fatalf("got %d %q, want 200 {\"consents\":[]}", rec.Code, rec.Body)
	}

	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
}

func TestListMyConsents_NeedsSignIn(t *testing.T) {
	h, _ := consentsRig(t)

	if rec := send(h, "GET", "/v1/me/consents", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no bearer = %d, want 401", rec.Code)
	}
}
