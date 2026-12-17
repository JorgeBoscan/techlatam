package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/account"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/subjectkey"
)

const receiptSecret = "http-receipt-secret" //nolint:gosec // a fake secret for the test

type fakeDeleter struct {
	calls []string
	err   error
}

type accountRig struct {
	pool    *pgxpool.Pool
	deleter *fakeDeleter
	svc     *account.Service
}

func (f *fakeDeleter) DeleteIdentity(_ context.Context, username string) error {
	f.calls = append(f.calls, username)

	return f.err
}

func newAccountRig(t *testing.T) *accountRig {
	t.Helper()

	pool := testPool(t)
	if _, err := pool.Exec(context.Background(), "TRUNCATE deleted_subjects, consent_receipts"); err != nil {
		t.Fatal(err)
	}

	d := &fakeDeleter{}

	return &accountRig{pool: pool, deleter: d, svc: account.New(account.Config{
		Pool: pool, Deleter: d, TombstoneTTLMinutes: 60,
		SubjectSecret: func(context.Context) (string, error) { return receiptSecret, nil },
		Log:           slog.New(slog.NewTextHandler(io.Discard, nil)),
	})}
}

func (a *accountRig) handler(authn MiddlewareFunc) http.Handler {
	h, _ := NewHandler(
		NewServer(queries(a.pool), WithAccount(a.svc)),
		MiddlewaresWithPause(authn, nil, verifiedStates{})...)

	return h
}

// signedIn is the production middleware over the dev verifier (dev-user, dev-admin).
func (a *accountRig) signedIn(userCap auth.UserCap) http.Handler {
	return a.handler(realAuth(a.pool, userCap))
}

func send(h http.Handler, method, path, bearer, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()

	return decodeError(t, rec.Body.Bytes()).Error.Code
}

func countRows(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()

	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

// A token issued before the deletion re-creates no account; the same token may still retry DELETE /v1/me.
func TestDeleteMe_APreDeletionTokenReCreatesNoAccount(t *testing.T) {
	a := newAccountRig(t)
	h := a.signedIn(auth.Uncapped{})

	if rec := send(h, "GET", "/v1/me", "dev-user", ""); rec.Code != http.StatusOK {
		t.Fatalf("sign-in: %d", rec.Code)
	}

	if rec := send(h, "DELETE", "/v1/me", "dev-user", ""); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("delete = %d %s, want 204 with no body", rec.Code, rec.Body)
	}

	if len(a.deleter.calls) != 1 || a.deleter.calls[0] != "dev:user" {
		t.Fatalf("identity delete calls = %v, want one for the dev user", a.deleter.calls)
	}

	for _, route := range [][2]string{{"GET", "/v1/me"}, {"GET", "/v1/me/export"}, {"PATCH", "/v1/me/settings"}} {
		rec := send(h, route[0], route[1], "dev-user", "{}")
		if rec.Code != http.StatusUnauthorized || errorCode(t, rec) != "account_deleted" {
			t.Errorf("%v with the old token = %d %s, want 401 account_deleted", route, rec.Code, rec.Body)
		}
	}

	if n := countRows(t, a.pool, "users"); n != 0 {
		t.Fatalf("%d users exist after the old token was used again, want none", n)
	}
}

// DELETE /v1/me keeps a receipt of each consent record, found again from the Google id the verified token carries (the
// dev token's id is "dev:user"), and the account's own consents are gone.
func TestDeleteMe_KeepsAConsentReceiptFoundAgainFromTheGoogleID(t *testing.T) {
	a := newAccountRig(t)
	h := a.signedIn(auth.Uncapped{})

	send(h, "GET", "/v1/me", "dev-user", "")

	if _, err := a.pool.Exec(context.Background(), `INSERT INTO consents (id, user_id, purpose, granted, text_version)
		SELECT gen_random_uuid(), id, p, true, 'v1' FROM users, unnest(ARRAY['ai_run', 'tailoring']) p`); err != nil {
		t.Fatal(err)
	}

	if rec := send(h, "DELETE", "/v1/me", "dev-user", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s, want 204", rec.Code, rec.Body)
	}

	got, err := store.New(a.pool).FindConsentReceipts(context.Background(), subjectkey.Key(receiptSecret, "dev:user"))
	if err != nil || len(got) != 2 || got[0].KeyFingerprint != subjectkey.Fingerprint(receiptSecret) {
		t.Fatalf("receipts = %+v (%v), want 2 found from the Google id", got, err)
	}

	if n := countRows(t, a.pool, "consents"); n != 0 {
		t.Errorf("consents left: %d", n)
	}
}

// The identity step failed: 503 with Retry-After, the data is gone, and the retry returns 204.
func TestDeleteMe_TheRetryAfterAnIdentityFailureReturns204(t *testing.T) {
	a := newAccountRig(t)
	h := a.signedIn(auth.Uncapped{})
	a.deleter.err = errors.New("provider down")

	send(h, "GET", "/v1/me", "dev-user", "")

	rec := send(h, "DELETE", "/v1/me", "dev-user", "")
	if rec.Code != http.StatusServiceUnavailable || errorCode(t, rec) != "deletion_incomplete" ||
		rec.Header().Get("Retry-After") != "5" {
		t.Fatalf("first delete = %d %s retry-after %q", rec.Code, rec.Body, rec.Header().Get("Retry-After"))
	}

	if n := countRows(t, a.pool, "users"); n != 0 {
		t.Fatalf("users left: %d, the data must already be gone", n)
	}

	a.deleter.err = nil

	if rec = send(h, "DELETE", "/v1/me", "dev-user", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("retry = %d %s, want 204", rec.Code, rec.Body)
	}

	if len(a.deleter.calls) != 2 {
		t.Errorf("identity delete calls = %v, want 2", a.deleter.calls)
	}
}

func TestDeleteMe_AnAdminGets409AndNothingChanges(t *testing.T) {
	a := newAccountRig(t)
	h := a.signedIn(auth.Uncapped{})

	send(h, "GET", "/v1/me", "dev-admin", "")

	rec := send(h, "DELETE", "/v1/me", "dev-admin", "")
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "admin_cannot_delete" {
		t.Fatalf("admin delete = %d %s, want 409 admin_cannot_delete", rec.Code, rec.Body)
	}

	if countRows(t, a.pool, "users") != 1 || countRows(t, a.pool, "deleted_subjects") != 0 ||
		len(a.deleter.calls) != 0 {
		t.Error("a refused admin deletion changed something")
	}
}

func TestDeleteMe_AWaitlistedUserCanDelete(t *testing.T) {
	a := newAccountRig(t)
	h := a.signedIn(capOf(0))

	if rec := send(h, "GET", "/v1/me", "dev-user", ""); !strings.Contains(rec.Body.String(), "waitlist") {
		t.Fatalf("the user should be waitlisted: %s", rec.Body)
	}

	if rec := send(h, "DELETE", "/v1/me", "dev-user", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("waitlisted delete = %d %s, want 204", rec.Code, rec.Body)
	}
}

// A personal token cannot delete, export or change settings; it may read settings.
func TestAccountRoutes_PersonalTokensAreRefusedExceptReadingSettings(t *testing.T) {
	a := newAccountRig(t)

	if rec := send(a.signedIn(auth.Uncapped{}), "GET", "/v1/me", "dev-user", ""); rec.Code != http.StatusOK {
		t.Fatal("sign-in failed")
	}

	var userID [16]byte
	if err := a.pool.QueryRow(context.Background(), "SELECT id FROM users").Scan(&userID); err != nil {
		t.Fatal(err)
	}

	id := auth.Identity{
		UserID:  userID,
		Subject: "dev:user",
		Method:  auth.MethodPersonalToken,
		Status:  auth.StatusActive,
	}
	h := a.handler(identityAuth(id))

	for _, route := range [][2]string{{"DELETE", "/v1/me"}, {"GET", "/v1/me/export"}, {"PATCH", "/v1/me/settings"}} {
		if rec := send(h, route[0], route[1], "", `{"locale":"es"}`); rec.Code != http.StatusForbidden {
			t.Errorf("%v with a personal token = %d, want 403", route, rec.Code)
		}
	}

	if rec := send(h, "GET", "/v1/me/settings", "", ""); rec.Code != http.StatusOK {
		t.Errorf("GET settings with a personal token = %d, want 200", rec.Code)
	}

	if len(a.deleter.calls) != 0 || countRows(t, a.pool, "users") != 1 {
		t.Error("a personal token deleted something")
	}
}

func TestGetMyExport_HeadersAndOwnData(t *testing.T) {
	a := newAccountRig(t)
	h := a.signedIn(auth.Uncapped{})

	send(h, "GET", "/v1/me", "dev-admin", "") // another account, whose data must not appear

	rec := send(h, "GET", "/v1/me/export", "dev-user", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("export = %d %s", rec.Code, rec.Body)
	}

	for header, want := range map[string]string{
		"Content-Type":        "application/json",
		"Content-Disposition": `attachment; filename="techlatam-export.json"`,
		"Cache-Control":       "no-store",
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("not JSON: %v", err)
	}

	if !bytes.Contains(doc["user"], []byte(auth.DevUserEmail)) ||
		strings.Contains(rec.Body.String(), auth.DevAdminEmail) {
		t.Errorf("the export must hold the caller's row and nobody else's: %s", rec.Body)
	}
}

func TestPatchMySettings_RoundTripAndInvalidValuesChangeNothing(t *testing.T) {
	a := newAccountRig(t)
	h := a.signedIn(auth.Uncapped{})

	rec := send(h, "PATCH", "/v1/me/settings", "dev-user", `{"locale":"es","theme":"dark"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch = %d %s", rec.Code, rec.Body)
	}

	var s Session
	if err := json.Unmarshal(send(h, "GET", "/v1/me/settings", "dev-user", "").Body.Bytes(), &s); err != nil ||
		s.Locale != SessionLocaleEs || s.Theme != SessionThemeDark {
		t.Fatalf("after patch the session = %+v (%v), want es/dark", s, err)
	}

	bad := []string{
		`{"locale":"fr"}`,
		`{"theme":"neon"}`,
		`{"locale":"pt","theme":"neon"}`,
		`{"colour":"red"}`,
		`not json`,
	}
	for _, body := range bad {
		rec = send(h, "PATCH", "/v1/me/settings", "dev-user", body)
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_settings" {
			t.Errorf("patch %s = %d %s, want 400 invalid_settings", body, rec.Code, rec.Body)
		}
	}

	if err := json.Unmarshal(send(h, "GET", "/v1/me/settings", "dev-user", "").Body.Bytes(), &s); err != nil ||
		s.Locale != SessionLocaleEs || s.Theme != SessionThemeDark {
		t.Fatalf("an invalid patch changed the settings: %+v", s)
	}

	for _, body := range []string{"", "{}"} { // an empty body is a no-op that returns the session
		if rec = send(h, "PATCH", "/v1/me/settings", "dev-user", body); rec.Code != http.StatusOK {
			t.Errorf("patch %q = %d, want 200", body, rec.Code)
		}
	}

	// One field only leaves the other alone.
	send(h, "PATCH", "/v1/me/settings", "dev-user", `{"theme":"light"}`)

	if err := json.Unmarshal(send(h, "GET", "/v1/me/settings", "dev-user", "").Body.Bytes(), &s); err != nil ||
		s.Locale != SessionLocaleEs || s.Theme != SessionThemeLight {
		t.Fatalf("session = %+v, want es/light", s)
	}
}

// Without an account service the routes stay unbuilt rather than guessing.
func TestAccountRoutes_WithoutAServiceAnswer501(t *testing.T) {
	pool := testPool(t)
	h := meHandler(pool, realAuth(pool, auth.Uncapped{}))

	send(h, "GET", "/v1/me", "dev-user", "")

	for _, route := range [][2]string{{"DELETE", "/v1/me"}, {"GET", "/v1/me/export"}, {"PATCH", "/v1/me/settings"}} {
		if rec := send(h, route[0], route[1], "dev-user", "{}"); rec.Code != http.StatusNotImplemented {
			t.Errorf("%v = %d, want 501", route, rec.Code)
		}
	}
}
