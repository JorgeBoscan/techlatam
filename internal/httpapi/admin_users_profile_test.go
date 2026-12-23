package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/account"
	"github.com/JorgeBoscan/techlatam/internal/auth"
)

func (a *usersAPI) openAudits() int {
	a.t.Helper()

	var n int
	if err := a.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM admin_audit WHERE action = 'user.open_profile'").Scan(&n); err != nil {
		a.t.Fatal(err)
	}

	return n
}

func (a *usersAPI) seedProfile(id uuid.UUID) {
	a.exec(`INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version)
		VALUES ($1, '{"seniority":"senior"}', '{"work_modes":["remote"]}', 'profile.v1')`, id)
}

// An admin session gets the stored profile with no-store, nothing else in the body, and one audit row.
func TestAdminOpenProfile_AnAdminGetsTheProfileAndOneAuditRow(t *testing.T) {
	a := newUsersAPI(t, 30)
	a.signIn("dev-admin", auth.DevAdminEmail)
	user := a.signIn("dev-user", auth.DevUserEmail)
	a.seedProfile(user)

	before := a.openAudits()

	rec := a.send("dev-admin", http.MethodPost, banPath(user, "profile"), `{"reason":" support "}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("open = %d %s", rec.Code, rec.Body)
	}

	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}

	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body) != 1 {
		t.Fatalf("body = %s, %v; want only a profile field", rec.Body, err)
	}

	var doc struct {
		Seniority string   `json:"seniority"`
		WorkModes []string `json:"work_modes"`
	}
	if err := json.Unmarshal(body["profile"], &doc); err != nil || doc.Seniority != "senior" ||
		len(doc.WorkModes) != 1 {
		t.Fatalf("profile = %s, %v", body["profile"], err)
	}

	if strings.Contains(rec.Body.String(), auth.DevUserEmail) {
		t.Errorf("the body holds the user's email: %s", rec.Body)
	}

	if got := a.openAudits() - before; got != 1 {
		t.Fatalf("audit rows added = %d, want 1", got)
	}
}

func TestAdminOpenProfile_NoProfileIsNullAndNoReasonIs400(t *testing.T) {
	a := newUsersAPI(t, 30)
	a.signIn("dev-admin", auth.DevAdminEmail)
	user := a.signIn("dev-user", auth.DevUserEmail)

	rec := a.send("dev-admin", http.MethodPost, banPath(user, "profile"), `{"reason":"why"}`)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"profile":null}` {
		t.Fatalf("open with no profile = %d %s, want 200 {\"profile\":null}", rec.Code, rec.Body)
	}

	before := a.openAudits()

	for _, body := range []string{`{}`, `{"reason":""}`, `{"reason":"   "}`, "", `{"reason":"x","extra":1}`} {
		rec = a.send("dev-admin", http.MethodPost, banPath(user, "profile"), body)
		if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), `"profile"`) {
			t.Errorf("body %q = %d %s, want 400 with no profile", body, rec.Code, rec.Body)
		}

		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("body %q Cache-Control = %q, want no-store on the 400 too", body, cc)
		}
	}

	if a.openAudits() != before {
		t.Fatal("a refused request wrote an audit row")
	}
}

func TestAdminOpenProfile_UnknownUserIs404AndNotAudited(t *testing.T) {
	a := newUsersAPI(t, 30)
	a.signIn("dev-admin", auth.DevAdminEmail)
	before := a.openAudits()

	rec := a.send("dev-admin", http.MethodPost, banPath(uuid.New(), "profile"), `{"reason":"why"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown user = %d %s, want 404", rec.Code, rec.Body)
	}

	if a.openAudits() != before {
		t.Fatal("an unknown user wrote an audit row")
	}
}

// A user session and a personal token (even an admin's) get 403, no profile and no audit row. The sweep proves the
// 403; this proves nothing was written or read.
func TestAdminOpenProfile_UserSessionAndPersonalTokenAreRefusedWithoutARow(t *testing.T) {
	a := newUsersAPI(t, 30)
	a.signIn("dev-admin", auth.DevAdminEmail)
	user := a.signIn("dev-user", auth.DevUserEmail)
	a.seedProfile(user)
	before := a.openAudits()

	rec := a.send("dev-user", http.MethodPost, banPath(user, "profile"), `{"reason":"why"}`)
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "senior") {
		t.Fatalf("user session = %d %s, want 403 and no profile", rec.Code, rec.Body)
	}

	svc := account.NewAdminUsers(account.AdminUsersConfig{
		Pool: a.pool, Admins: auth.NewEmailAdmins(auth.DevAdminEmail), Signer: a.signer,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	token, _ := NewHandler(
		NewServer(queries(a.pool), WithAdminUsers(svc, AdminUsersLimits{SuggestLimit: 10, SuggestPerMinute: 30})),
		MiddlewaresWithPause(identityAuth(tokenIdentity), nil, verifiedStates{})...,
	)

	rec = call(token, http.MethodPost, banPath(user, "profile"), `{"reason":"why"}`)
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "senior") {
		t.Fatalf("personal token = %d %s, want 403 and no profile", rec.Code, rec.Body)
	}

	if a.openAudits() != before {
		t.Fatal("a refused caller wrote an audit row")
	}
}
