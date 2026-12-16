package grant_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/account"
	"github.com/JorgeBoscan/techlatam/internal/airun/grant"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

type rig struct {
	t     *testing.T
	pool  *pgxpool.Pool
	svc   *grant.Service
	admin auth.Identity
	user  uuid.UUID
}

type auditRow struct{ action, targetType, targetID, reason, details string }

// verifiedStates answers "verified" for every admin and session: a test that is not about the second factor uses it
// so the admin guard lets its admin through.
type verifiedStates struct{}

func newRig(t *testing.T) *rig {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), testdb.Migrated(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	if _, err = pool.Exec(context.Background(), "TRUNCATE users, admin_audit CASCADE"); err != nil {
		t.Fatal(err)
	}

	r := &rig{t: t, pool: pool, svc: grant.New(pool)}
	adminID, userID := uuid.New(), uuid.New()

	for id, role := range map[uuid.UUID]string{adminID: "admin", userID: "user"} {
		if _, err = pool.Exec(context.Background(),
			"INSERT INTO users (id, cognito_sub, email, status) VALUES ($1, $2, $3, 'active')",
			id, "sub-"+role, role+"@example.test"); err != nil {
			t.Fatal(err)
		}
	}

	r.admin = auth.Identity{
		UserID: adminID, Subject: "sub-admin", Method: auth.MethodSession, Admin: true, Status: auth.StatusActive,
	}
	r.user = userID

	return r
}

func (r *rig) count(query string, args ...any) int {
	r.t.Helper()

	var n int
	if err := r.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+query, args...).Scan(&n); err != nil {
		r.t.Fatal(err)
	}

	return n
}

func (r *rig) audits() []auditRow {
	r.t.Helper()

	rows, err := r.pool.Query(context.Background(),
		"SELECT action, target_type, target_id, reason, details_json::text FROM admin_audit "+
			"WHERE admin_user_id = $1 ORDER BY created_at, id", r.admin.UserID)
	if err != nil {
		r.t.Fatal(err)
	}
	defer rows.Close()

	var out []auditRow

	for rows.Next() {
		var a auditRow
		if err = rows.Scan(&a.action, &a.targetType, &a.targetID, &a.reason, &a.details); err != nil {
			r.t.Fatal(err)
		}

		out = append(out, a)
	}

	return out
}

func TestGrant_StoresTheGrantAndAuditsInOneStep(t *testing.T) {
	r := newRig(t)

	if err := r.svc.Grant(context.Background(), r.admin, r.user, "  vouched for  "); err != nil {
		t.Fatal(err)
	}

	if n := r.count("ai_grants WHERE user_id = $1", r.user); n != 1 {
		t.Errorf("%d grant rows, want 1", n)
	}

	got := r.audits()
	if len(got) != 1 ||
		got[0] != (auditRow{"users.ai_grant", "user", r.user.String(), "vouched for", `{"changed": true}`}) {
		t.Errorf("audit = %+v", got)
	}
}

func TestGrant_TwiceAndRevokeOfNothingAreNoOpsStillAudited(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()

	if err := r.svc.Revoke(ctx, r.admin, r.user, ""); err != nil { // nothing to revoke
		t.Fatal(err)
	}

	for range 2 {
		if err := r.svc.Grant(ctx, r.admin, r.user, "twice"); err != nil {
			t.Fatal(err)
		}
	}

	if n := r.count("ai_grants"); n != 1 {
		t.Errorf("%d grant rows after granting twice, want 1", n)
	}

	if err := r.svc.Revoke(ctx, r.admin, r.user, "left"); err != nil {
		t.Fatal(err)
	}

	if n := r.count("ai_grants"); n != 0 {
		t.Errorf("%d grant rows after the revoke, want 0", n)
	}

	audits := r.audits()
	changed := make([]string, 0, len(audits))
	for _, a := range audits {
		changed = append(changed, a.action+" "+a.details)
	}

	want := `users.ai_revoke {"changed": false}|users.ai_grant {"changed": true}|users.ai_grant {"changed": false}|` +
		`users.ai_revoke {"changed": true}`
	if strings.Join(changed, "|") != want {
		t.Errorf("audit trail = %v", changed)
	}
}

func TestGrant_AnUnknownUserIsNotFoundAndLeavesNoRows(t *testing.T) {
	r := newRig(t)

	for name, do := range map[string]func() error{
		"grant":  func() error { return r.svc.Grant(context.Background(), r.admin, uuid.New(), "") },
		"revoke": func() error { return r.svc.Revoke(context.Background(), r.admin, uuid.New(), "") },
	} {
		if err := do(); !errors.Is(err, account.ErrUserNotFound) {
			t.Errorf("%s: err = %v, want ErrUserNotFound", name, err)
		}
	}

	if n, a := r.count("ai_grants"), len(r.audits()); n != 0 || a != 0 {
		t.Errorf("%d grants and %d audit rows for an unknown user", n, a)
	}
}

// A failed audit write undoes the grant: nothing changes without its record.
func TestGrant_NoGrantWithoutItsAuditRow(t *testing.T) {
	r := newRig(t)
	ghost := auth.Identity{UserID: uuid.New()} // not a user: admin_audit's foreign key refuses it

	if err := r.svc.Grant(context.Background(), ghost, r.user, ""); err == nil {
		t.Fatal("the grant went through with no audit row")
	}

	if n := r.count("ai_grants"); n != 0 {
		t.Errorf("%d grant rows left behind by a failed audit", n)
	}
}

// --- The routes are admin-only (F11) ---

func (r *rig) serve(id auth.Identity, method string) *httptest.ResponseRecorder {
	r.t.Helper()

	authn := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(auth.WithIdentity(req.Context(), id)))
		})
	}

	h, _ := httpapi.NewHandler(httpapi.NewServer(nil, httpapi.WithAIGrants(r.svc)),
		httpapi.MiddlewaresWithPause(authn, nil, verifiedStates{})...)
	req := httptest.NewRequestWithContext(
		context.Background(), method, "/v1/admin/users/"+r.user.String()+"/ai-grant", strings.NewReader(`{"note":"x"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func TestRoutes_OnlyAnAdminSessionMayGrantOrRevoke(t *testing.T) {
	r := newRig(t)
	plain := auth.Identity{UserID: r.user, Subject: "sub-user", Method: auth.MethodSession, Status: auth.StatusActive}
	tokenAdmin := r.admin
	tokenAdmin.Method = auth.MethodPersonalToken // a personal token never gets admin rights, whatever the flag says

	for name, id := range map[string]auth.Identity{"user session": plain, "personal token": tokenAdmin} {
		for _, m := range []string{http.MethodPut, http.MethodDelete} {
			if rec := r.serve(id, m); rec.Code != http.StatusForbidden {
				t.Errorf("%s %s: %d, want 403", name, m, rec.Code)
			}
		}
	}

	if n, a := r.count("ai_grants"), len(r.audits()); n != 0 || a != 0 {
		t.Errorf("a refused call left %d grants and %d audit rows", n, a)
	}

	if rec := r.serve(r.admin, http.MethodPut); rec.Code != http.StatusNoContent {
		t.Errorf("admin PUT: %d %s, want 204", rec.Code, rec.Body)
	}

	if rec := r.serve(r.admin, http.MethodDelete); rec.Code != http.StatusNoContent {
		t.Errorf("admin DELETE: %d %s, want 204", rec.Code, rec.Body)
	}

	if a := r.audits(); len(a) != 2 || a[0].action != grant.ActionGrant || a[1].action != grant.ActionRevoke {
		t.Errorf("audit after the two admin calls = %+v", a)
	}
}

func (verifiedStates) State(context.Context, uuid.UUID, string) (auth.FactorStatus, error) {
	return auth.FactorStatus{State: auth.FactorVerified}, nil
}
