package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

func letInReason(a *usersAPI, id uuid.UUID) (n int, reason string) {
	a.t.Helper()

	err := a.pool.QueryRow(a.t.Context(),
		`SELECT count(*), coalesce(max(reason), '') FROM admin_audit WHERE action = 'user.let_in' AND target_id = $1`,
		id.String()).Scan(&n, &reason)
	if err != nil {
		a.t.Fatal(err)
	}

	return n, reason
}

// A let-in answers 200 with the account now active, with or without a note, and audits each one.
func TestAdminLetIn_ActivatesAWaitlistedAccountWithOrWithoutANote(t *testing.T) {
	a := newUsersAPI(t, 30)
	a.signIn("dev-admin", auth.DevAdminEmail)
	user := a.signIn("dev-user", auth.DevUserEmail)

	for _, tc := range []struct{ name, body, note string }{
		{"with a note", `{"note":"  welcome  "}`, "welcome"},
		{"no body", ``, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a.exec("UPDATE users SET status = 'waitlist' WHERE id = $1", user)
			a.exec("DELETE FROM admin_audit WHERE action = 'user.let_in'")

			rec := a.send("dev-admin", http.MethodPost, banPath(user, "let-in"), tc.body)
			if rec.Code != http.StatusOK {
				t.Fatalf("let-in = %d %s", rec.Code, rec.Body)
			}

			var res AdminLetInResult
			if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || res.User.Id != user ||
				res.User.Status != AdminUserRowStatusActive {
				t.Fatalf("let-in result = %+v, %v", res, err)
			}

			if n, note := letInReason(a, user); n != 1 || note != tc.note {
				t.Fatalf("audit rows = %d with note %q, want 1 with %q", n, note, tc.note)
			}
		})
	}
}

func TestAdminLetIn_Refusals(t *testing.T) {
	a := newUsersAPI(t, 30)
	a.signIn("dev-admin", auth.DevAdminEmail)
	user := a.signIn("dev-user", auth.DevUserEmail)
	a.exec("UPDATE users SET status = 'waitlist' WHERE id = $1", user)

	tests := []struct {
		name, path, body string
		want             int
		code             string
	}{
		{
			"note of 201 characters",
			banPath(user, "let-in"),
			`{"note":"` + strings.Repeat("x", 201) + `"}`,
			400,
			"bad_request",
		},
		{"unknown field", banPath(user, "let-in"), `{"note":"n","extra":1}`, 400, "bad_request"},
		{"no such user", banPath(uuid.New(), "let-in"), ``, 404, "not_found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := a.send("dev-admin", http.MethodPost, tc.path, tc.body)
			if rec.Code != tc.want || codeOf(t, rec) != tc.code {
				t.Fatalf("status %d code %q (%s), want %d %q", rec.Code, codeOf(t, rec), rec.Body, tc.want, tc.code)
			}
		})
	}

	if n, _ := letInReason(a, user); n != 0 {
		t.Fatalf("refusals wrote %d let-in audit rows, want none", n)
	}

	// An account that is not on the waitlist is a conflict, and stays as it was.
	a.exec("UPDATE users SET status = 'active' WHERE id = $1", user)

	rec := a.send("dev-admin", http.MethodPost, banPath(user, "let-in"), ``)
	if rec.Code != http.StatusConflict || codeOf(t, rec) != "conflict" {
		t.Fatalf("let-in of an active account = %d %s, want 409 conflict", rec.Code, rec.Body)
	}

	if n, _ := letInReason(a, user); n != 0 {
		t.Fatalf("a conflict wrote %d let-in audit rows, want none", n)
	}
}
