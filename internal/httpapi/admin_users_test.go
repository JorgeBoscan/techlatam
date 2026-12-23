package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/account"
	"github.com/JorgeBoscan/techlatam/internal/auth"
)

// usersAPI is the real handler over the real sign-in, with the real admin users service on a fake identity signer.
type usersAPI struct {
	t      *testing.T
	pool   *pgxpool.Pool
	h      http.Handler
	signer *recordingSigner
}

type recordingSigner struct{ calls []string }

func (s *recordingSigner) SignOut(_ context.Context, username string) error {
	s.calls = append(s.calls, username)

	return nil
}

func newUsersAPI(t *testing.T, perMinute int) *usersAPI {
	t.Helper()

	pool := testPool(t)
	signer := &recordingSigner{}
	svc := account.NewAdminUsers(account.AdminUsersConfig{
		Pool: pool, Admins: auth.NewEmailAdmins(auth.DevAdminEmail), Signer: signer,
		SubjectSecret: func(context.Context) (string, error) { return receiptSecret, nil },
		Log:           slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	srv := NewServer(
		queries(pool),
		WithAdminUsers(svc, AdminUsersLimits{SuggestLimit: 10, SuggestPerMinute: perMinute}),
	)
	h, _ := NewHandler(srv, MiddlewaresWithPause(realAuth(pool, auth.Uncapped{}), nil, verifiedStates{})...)

	return &usersAPI{t: t, pool: pool, h: h, signer: signer}
}

func (a *usersAPI) send(bearer, method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()

	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+bearer)

	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)

	return rec
}

func (a *usersAPI) exec(sql string, args ...any) {
	a.t.Helper()

	if _, err := a.pool.Exec(context.Background(), sql, args...); err != nil {
		a.t.Fatalf("%s: %v", sql, err)
	}
}

// signIn makes the dev account exist (first request creates it) and returns its id.
func (a *usersAPI) signIn(bearer, email string) uuid.UUID {
	a.t.Helper()

	if rec := a.send(bearer, http.MethodGet, "/v1/me", ""); rec.Code != http.StatusOK {
		a.t.Fatalf("first sign-in as %s: %d %s", bearer, rec.Code, rec.Body)
	}

	var id uuid.UUID
	if err := a.pool.QueryRow(context.Background(), "SELECT id FROM users WHERE email = $1", email).
		Scan(&id); err != nil {
		a.t.Fatal(err)
	}

	return id
}

func (a *usersAPI) addUser(email, status string, age int) uuid.UUID {
	a.t.Helper()

	id := uuid.New()
	a.exec(
		`INSERT INTO users (id, cognito_sub, email, status, created_at)
		VALUES ($1, $2, $3, $4, now() - make_interval(secs => $5))`,
		id,
		"sub-"+id.String(),
		email,
		status,
		age,
	)

	return id
}

func codeOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()

	return decodeError(t, rec.Body.Bytes()).Error.Code
}

func banPath(id uuid.UUID, verb string) string { return "/v1/admin/users/" + id.String() + "/" + verb }

// A ban stops the person's session on every route at once; an unban lets the same session back in.
func TestAdminBan_StopsTheSessionAndUnbanRestoresIt(t *testing.T) {
	a := newUsersAPI(t, 30)
	admin := a.signIn("dev-admin", auth.DevAdminEmail)
	user := a.signIn("dev-user", auth.DevUserEmail)

	if rec := a.send("dev-user", http.MethodGet, "/v1/me", ""); rec.Code != http.StatusOK {
		t.Fatalf("before the ban GET /v1/me = %d", rec.Code)
	}

	rec := a.send("dev-admin", http.MethodPost, banPath(user, "ban"), `{"reason":" spam "}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("ban = %d %s", rec.Code, rec.Body)
	}

	var res AdminBanResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}

	// The dev sign-in recorded its user name at the first request, so the sign-out ran with it.
	if res.User.Status != AdminUserRowStatusBanned || res.User.Id != user || !res.SignedOut ||
		len(a.signer.calls) != 1 || a.signer.calls[0] != "dev:user" {
		t.Fatalf("ban result = %+v, signer calls %v", res, a.signer.calls)
	}

	for _, path := range []string{"/v1/me", "/v1/me/tokens", "/v1/jobs"} {
		rec = a.send("dev-user", http.MethodGet, path, "")
		if rec.Code != http.StatusForbidden || codeOf(t, rec) != "account_suspended" {
			t.Fatalf("banned GET %s = %d %s, want 403 account_suspended", path, rec.Code, rec.Body)
		}
	}

	// The admin is unaffected.
	if rec = a.send("dev-admin", http.MethodGet, "/v1/me", ""); rec.Code != http.StatusOK {
		t.Fatalf("admin GET /v1/me = %d", rec.Code)
	}

	rec = a.send("dev-admin", http.MethodPost, banPath(user, "unban"), `{"reason":"mistake"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"active"`) {
		t.Fatalf("unban = %d %s", rec.Code, rec.Body)
	}

	if rec = a.send("dev-user", http.MethodGet, "/v1/me", ""); rec.Code != http.StatusOK {
		t.Fatalf("after the unban GET /v1/me = %d, want 200", rec.Code)
	}

	var n int
	if err := a.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM admin_audit WHERE admin_user_id = $1 AND action IN ('user.ban', 'user.unban')", admin).
		Scan(&n); err != nil || n != 2 {
		t.Fatalf("ban and unban audit rows = %d, %v; want 2", n, err)
	}
}

func TestAdminBan_Refusals(t *testing.T) {
	a := newUsersAPI(t, 30)
	admin := a.signIn("dev-admin", auth.DevAdminEmail)
	user := a.signIn("dev-user", auth.DevUserEmail)

	tests := []struct {
		name, path, body string
		want             int
		code             string
	}{
		{"empty reason", banPath(user, "ban"), `{"reason":""}`, 400, "bad_request"},
		{"blank reason", banPath(user, "ban"), `{"reason":"  \n "}`, 400, "bad_request"},
		{"too long", banPath(user, "ban"), `{"reason":"` + strings.Repeat("x", 501) + `"}`, 400, "bad_request"},
		{"no body", banPath(user, "ban"), ``, 400, "bad_request"},
		{"unknown field", banPath(user, "ban"), `{"reason":"r","extra":1}`, 400, "bad_request"},
		{"self", banPath(admin, "ban"), `{"reason":"r"}`, 403, "cannot_ban_admin"},
		{"no such user", banPath(uuid.New(), "ban"), `{"reason":"r"}`, 404, "not_found"},
		{"unban of an active account", banPath(user, "unban"), `{"reason":"r"}`, 409, "conflict"},
		{"unban with no reason", banPath(user, "unban"), `{"reason":""}`, 400, "bad_request"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := a.send("dev-admin", http.MethodPost, tc.path, tc.body)
			if rec.Code != tc.want || codeOf(t, rec) != tc.code {
				t.Fatalf("status %d code %q (%s), want %d %q", rec.Code, codeOf(t, rec), rec.Body, tc.want, tc.code)
			}
		})
	}

	// None of them changed anything: the user still gets in, and nothing was banned.
	if rec := a.send("dev-user", http.MethodGet, "/v1/me", ""); rec.Code != http.StatusOK {
		t.Fatalf("after the refusals GET /v1/me = %d", rec.Code)
	}

	// Banning twice is a conflict; a banned account cannot be banned again.
	if rec := a.send("dev-admin", http.MethodPost, banPath(user, "ban"), `{"reason":"r"}`); rec.Code != http.StatusOK {
		t.Fatalf("ban = %d", rec.Code)
	}

	if rec := a.send(
		"dev-admin",
		http.MethodPost,
		banPath(user, "ban"),
		`{"reason":"r"}`,
	); rec.Code != http.StatusConflict {
		t.Fatalf("second ban = %d, want 409", rec.Code)
	}
}

func TestAdminListUsers_FiltersByStatusAndPrefixAndPages(t *testing.T) {
	a := newUsersAPI(t, 30)
	a.signIn("dev-admin", auth.DevAdminEmail)
	a.addUser("ana@x.test", "active", 10)
	a.addUser("Andres@x.test", "waitlist", 20)
	a.addUser("bruno@x.test", "banned", 30)
	a.addUser("carla@x.test", "paused", 40)

	list := func(query string) AdminUserList {
		t.Helper()

		rec := a.send("dev-admin", http.MethodGet, "/v1/admin/users"+query, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/admin/users%s = %d %s", query, rec.Code, rec.Body)
		}

		var out AdminUserList
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}

		return out
	}

	emails := func(l AdminUserList) string {
		out := make([]string, 0, len(l.Items))
		for _, it := range l.Items {
			out = append(out, it.Email)
		}

		return strings.Join(out, ",")
	}

	all := list("")
	if emails(all) != "dev-admin@example.test,ana@x.test,Andres@x.test,bruno@x.test,carla@x.test" ||
		all.Counts.All != 5 || all.Counts.Active != 2 || all.Counts.Waitlist != 1 || all.Counts.Paused != 1 ||
		all.Counts.Banned != 1 || all.NextCursor != nil {
		t.Fatalf("all = %s %+v", emails(all), all.Counts)
	}

	if got := emails(list("?status=banned")); got != "bruno@x.test" {
		t.Fatalf("banned tab = %q", got)
	}

	if got := emails(list("?q=AN")); got != "ana@x.test,Andres@x.test" {
		t.Fatalf("prefix AN = %q", got)
	}

	if got := emails(list("?q=an&status=waitlist")); got != "Andres@x.test" {
		t.Fatalf("prefix an in waitlist = %q", got)
	}

	// Counts ignore the search; a % in the search is a literal character.
	if l := list("?q=%25"); len(l.Items) != 0 || l.Counts.All != 5 {
		t.Fatalf("q=%%: %d items, counts %+v", len(l.Items), l.Counts)
	}
}

func TestAdminListUsers_PagesWithACursorAndRejectsBadInput(t *testing.T) {
	a := newUsersAPI(t, 30)
	a.signIn("dev-admin", auth.DevAdminEmail)

	for i := range 52 {
		a.addUser(fmt.Sprintf("u%02d@x.test", i), "active", 100+i)
	}

	get := func(query string) *httptest.ResponseRecorder {
		return a.send("dev-admin", http.MethodGet, "/v1/admin/users"+query, "")
	}

	var first, second AdminUserList

	rec := get("")
	_ = json.Unmarshal(rec.Body.Bytes(), &first)

	if len(first.Items) != 50 || first.NextCursor == nil {
		t.Fatalf("first page: %d items, cursor %v; want 50 and a cursor", len(first.Items), first.NextCursor)
	}

	rec = get("?cursor=" + *first.NextCursor)
	_ = json.Unmarshal(rec.Body.Bytes(), &second)

	seen := map[uuid.UUID]bool{}
	for _, it := range first.Items {
		seen[it.Id] = true
	}

	for _, it := range second.Items {
		if seen[it.Id] {
			t.Fatalf("%s is on both pages", it.Email)
		}
	}

	if len(second.Items) != 3 || second.NextCursor != nil {
		t.Fatalf(
			"second page: %d items, cursor %v; want 3 (52 + the admin - 50) and none",
			len(second.Items),
			second.NextCursor,
		)
	}

	for _, q := range []string{"?status=nonsense", "?cursor=!!!", "?cursor=" + strings.Repeat("a", 40)} {
		if rec = get(q); rec.Code != http.StatusBadRequest {
			t.Errorf("GET /v1/admin/users%s = %d, want 400", q, rec.Code)
		}
	}
}

// No endpoint of this feature returns anything but id, email, status, dates and counts.
func TestAdminUsers_ResponsesHoldNoProfileData(t *testing.T) {
	a := newUsersAPI(t, 30)
	a.signIn("dev-admin", auth.DevAdminEmail)
	id := a.addUser("ana@x.test", "active", 5)
	a.exec(
		`INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version)
		VALUES ($1, '{"marker":"secret-cv"}', '{}', '1')`,
		id,
	)

	for _, path := range []string{"/v1/admin/users", "/v1/admin/users/suggest?q=an"} {
		rec := a.send("dev-admin", http.MethodGet, path, "")
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "secret-cv") {
			t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body)
		}
	}

	var list struct{ Items []map[string]any }

	rec := a.send("dev-admin", http.MethodGet, "/v1/admin/users?q=ana", "")
	_ = json.Unmarshal(rec.Body.Bytes(), &list)

	want := "ai_grant applied_count email id last_active_at saved_count signed_up_at status"
	if len(list.Items) != 1 || strings.Join(sortedKeys(list.Items[0]), " ") != want {
		t.Fatalf("row fields = %v, want %s", list.Items, want)
	}
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}

	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}

	return out
}

func TestAdminSuggest_CapsEscapesAndRateLimits(t *testing.T) {
	a := newUsersAPI(t, 6)
	a.signIn("dev-admin", auth.DevAdminEmail)

	for i := range 15 {
		a.addUser(fmt.Sprintf("Mar%02d@x.test", i), "active", i)
	}

	a.addUser("a_b@x.test", "active", 1)
	a.addUser("axb@x.test", "active", 2)

	suggest := func(q string) (int, []AdminUserSuggestions) {
		rec := a.send("dev-admin", http.MethodGet, "/v1/admin/users/suggest?q="+q, "")

		var out AdminUserSuggestions

		_ = json.Unmarshal(rec.Body.Bytes(), &out)

		return rec.Code, []AdminUserSuggestions{out}
	}

	if code, got := suggest("mar"); code != http.StatusOK || len(got[0].Items) != 10 {
		t.Fatalf("suggest mar = %d with %d items, want 200 and at most 10", code, len(got[0].Items))
	}

	if code, got := suggest("MAR1"); code != http.StatusOK || len(got[0].Items) != 5 ||
		!strings.HasPrefix(strings.ToLower(got[0].Items[0].Email), "mar1") {
		t.Fatalf("suggest MAR1 = %d %+v, want the five Mar1x emails", code, got)
	}

	if _, got := suggest("a_"); len(got[0].Items) != 1 || got[0].Items[0].Email != "a_b@x.test" {
		t.Fatalf("suggest a_ = %+v, want only a_b@x.test (the _ is not a wildcard)", got)
	}

	if _, got := suggest("%25%25"); len(got[0].Items) != 0 {
		t.Fatalf("suggest %%%% = %+v, want nothing", got)
	}

	// Under two characters: refused, and it does not count against the rate.
	for _, q := range []string{"a", "%20a", ""} {
		if rec := a.send(
			"dev-admin",
			http.MethodGet,
			"/v1/admin/users/suggest?q="+q,
			"",
		); rec.Code != http.StatusBadRequest {
			t.Errorf("suggest %q = %d, want 400", q, rec.Code)
		}
	}

	// Six requests were allowed (the four above and two more); the next is over the rate.
	for range 2 {
		if code, _ := suggest("mar"); code != http.StatusOK {
			t.Fatalf("suggest inside the rate = %d, want 200", code)
		}
	}

	rec := a.send("dev-admin", http.MethodGet, "/v1/admin/users/suggest?q=mar", "")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" ||
		codeOf(t, rec) != "rate_limited" {
		t.Fatalf(
			"over the rate = %d %q %s, want 429 with Retry-After",
			rec.Code,
			rec.Header().Get("Retry-After"),
			rec.Body,
		)
	}
}

func TestAdminUsers_EveryActionIsAudited(t *testing.T) {
	a := newUsersAPI(t, 30)
	admin := a.signIn("dev-admin", auth.DevAdminEmail)

	a.send("dev-admin", http.MethodGet, "/v1/admin/users?status=banned", "")
	a.send("dev-admin", http.MethodGet, "/v1/admin/users/suggest?q=de", "")

	for action, details := range map[string]string{"users.list": `{"status": "banned"}`, "users.suggest": ""} {
		var n int

		err := a.pool.QueryRow(context.Background(), `SELECT count(*) FROM admin_audit WHERE admin_user_id = $1
			AND action = $2 AND target_type = 'user' AND ($3 = '' OR details_json = $3::jsonb)`,
			admin, action, details).Scan(&n)
		if err != nil || n != 1 {
			t.Errorf("audit rows for %s = %d, %v; want 1", action, n, err)
		}
	}
}

// The routes are admin routes the authorization sweep covers, and they stay open while the service is paused.
func TestAdminUsers_RoutesAreInTheSweepAndOpenWhilePaused(t *testing.T) {
	_, routes := NewHandler(NewServer(nil))
	admin := adminRoutes(t, routes)

	want := []string{
		"GET /v1/admin/users", "GET /v1/admin/users/suggest", "POST /v1/admin/users/{id}/ban",
		"POST /v1/admin/users/{id}/unban", "POST /v1/admin/users/{id}/reset", "POST /v1/admin/users/{id}/let-in",
		"POST /v1/admin/users/{id}/profile",
	}
	for _, w := range want {
		if !routeExists(admin, w) {
			t.Errorf("%s is not an admin route in the table the sweep reads", w)
		}

		if !pauseAllowlist[w] {
			t.Errorf("%s is not on the kill-switch allowlist: an admin could not ban while paused", w)
		}
	}
}

// A reset deletes the account's data and answers with the account; it works on the caller's own account, refuses an
// unknown one with 404, and is audited as user.reset.
func TestAdminReset_DeletesTheDataKeepsTheAccountAndAudits(t *testing.T) {
	a := newUsersAPI(t, 30)
	admin := a.signIn("dev-admin", auth.DevAdminEmail)
	user := a.signIn("dev-user", auth.DevUserEmail)
	a.exec("INSERT INTO user_prefs (user_id) VALUES ($1), ($2)", user, admin)

	rec := a.send("dev-admin", http.MethodPost, banPath(user, "reset"), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("reset = %d %s", rec.Code, rec.Body)
	}

	var res AdminResetResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || res.User.Id != user ||
		res.User.Email != auth.DevUserEmail || res.User.Status != AdminUserRowStatusActive {
		t.Fatalf("reset result = %+v, %v", res, err)
	}

	count := func(id uuid.UUID) (n int) {
		if err := a.pool.QueryRow(context.Background(), "SELECT count(*) FROM user_prefs WHERE user_id = $1", id).
			Scan(&n); err != nil {
			t.Fatal(err)
		}

		return n
	}
	if count(user) != 0 || count(admin) != 1 {
		t.Fatalf("user_prefs rows: target %d, other %d; want 0 and 1", count(user), count(admin))
	}

	if rec = a.send("dev-user", http.MethodGet, "/v1/me", ""); rec.Code != http.StatusOK {
		t.Fatalf("the reset account can no longer sign in: %d", rec.Code)
	}

	if rec = a.send("dev-admin", http.MethodPost, banPath(admin, "reset"), ""); rec.Code != http.StatusOK {
		t.Fatalf("self reset = %d %s", rec.Code, rec.Body)
	}

	if rec = a.send("dev-admin", http.MethodPost, banPath(uuid.New(), "reset"), ""); rec.Code != http.StatusNotFound ||
		codeOf(t, rec) != "not_found" {
		t.Fatalf("unknown account = %d %s, want 404 not_found", rec.Code, rec.Body)
	}

	var n int
	if err := a.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM admin_audit WHERE admin_user_id = $1 AND action = 'user.reset'", admin).
		Scan(&n); err != nil || n != 2 {
		t.Fatalf("user.reset audit rows = %d, %v; want 2", n, err)
	}
}

// created=today cuts the list to today's sign-ups (UTC), and every row says whether the account has an AI grant.
func TestAdminListUsers_CreatedTodayFilterAndTheAIGrantMarker(t *testing.T) {
	a := newUsersAPI(t, 30)
	a.signIn("dev-admin", auth.DevAdminEmail)
	fresh := a.addUser("fresh@x.test", "active", 0)
	a.addUser("old@x.test", "active", 3*24*3600)
	a.exec(`INSERT INTO ai_grants (user_id) VALUES ($1)`, fresh)

	list := func(query string) (AdminUserList, int) {
		t.Helper()

		rec := a.send("dev-admin", http.MethodGet, "/v1/admin/users"+query, "")

		var out AdminUserList
		if rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
		}

		return out, rec.Code
	}

	today, code := list("?created=today")
	if code != http.StatusOK || len(today.Items) != 2 { // the dev admin signed in today too
		t.Fatalf("created=today: %d, %d items, want 2 (the admin and fresh@x.test)", code, len(today.Items))
	}

	for _, it := range today.Items {
		if it.Email == "old@x.test" || it.AiGrant != (it.Email == "fresh@x.test") {
			t.Errorf("created=today row %s: ai_grant %v", it.Email, it.AiGrant)
		}
	}

	if all, _ := list(""); len(all.Items) != 3 {
		t.Errorf("no filter: %d items, want 3", len(all.Items))
	}

	if _, code = list("?created=yesterday"); code != http.StatusBadRequest {
		t.Errorf("created=yesterday: %d, want 400", code)
	}
}
