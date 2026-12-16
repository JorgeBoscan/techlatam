package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/auth/totp"
)

const (
	enrolPath  = "/v1/admin/second-factor/enrol"
	confirmURL = "/v1/admin/second-factor/confirm"
	verifyURL  = "/v1/admin/second-factor/verify"
)

// factorAPI is the real handler chain (real auth middleware over the dev verifier, the real admin guard over the real
// second-factor service) with a clock the test moves.
type factorAPI struct {
	t      *testing.T
	pool   *pgxpool.Pool
	svc    *auth.SecondFactor
	clock  *time.Time
	h      http.Handler
	routes []Route
}

// otherSession is the same dev admin account in another sign-in session: its own handler, with the identity set the way
// the auth middleware would for a token carrying that session id.
type otherSession struct {
	identity auth.Identity
	h        http.Handler
}

func newFactorAPI(t *testing.T) *factorAPI {
	t.Helper()

	pool := testPool(t)
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

	svc, err := auth.NewSecondFactor(pool, make([]byte, totp.KeyBytes))
	if err != nil {
		t.Fatal(err)
	}

	svc.WithClock(func() time.Time { return now })

	h, routes := NewHandler(NewServer(queries(pool), WithSecondFactor(svc)),
		MiddlewaresWithPause(realAuth(pool, auth.Uncapped{}), nil, svc)...)

	return &factorAPI{t: t, pool: pool, svc: svc, clock: &now, h: h, routes: routes}
}

// send POSTs a JSON body ("" for none) as a dev bearer.
func (f *factorAPI) send(path, bearer, body string) *httptest.ResponseRecorder {
	f.t.Helper()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, strings.NewReader(body))
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)

	return rec
}

func (f *factorAPI) enrol(bearer string) []byte {
	f.t.Helper()

	rec := f.send(enrolPath, bearer, "")
	if rec.Code != http.StatusOK {
		f.t.Fatalf("enrol: %d %s", rec.Code, rec.Body)
	}

	var out SecondFactorEnrolment
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		f.t.Fatal(err)
	}

	secret, err := totp.Decode(out.Secret)
	if err != nil {
		f.t.Fatal(err)
	}

	return secret
}

func (f *factorAPI) code(secret []byte) string { return totp.At(secret, totp.Step(*f.clock)) }

func (f *factorAPI) codeBody(code string) string { return fmt.Sprintf(`{"code":%q}`, code) }

// enrolled signs the dev admin in, enrols and confirms; the admin's dev session is then verified. The clock moves two
// steps on so the next code is a new one.
func (f *factorAPI) enrolled() []byte {
	f.t.Helper()

	secret := f.enrol("dev-admin")
	if rec := f.send(confirmURL,
		"dev-admin",
		f.codeBody(f.code(secret)),
	); rec.Code != http.StatusNoContent {
		f.t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}

	*f.clock = f.clock.Add(60 * time.Second)

	return secret
}

func wrongCodeFor(secret []byte, now time.Time) string {
	for i := range 1000000 {
		c := fmt.Sprintf("%06d", i)
		if _, ok := totp.Check(secret, c, now); !ok {
			return c
		}
	}

	return ""
}

// Admin tier (FULL): SC-001, FR-001, FR-002, FR-005. Every /v1/admin/* operation of the contract is refused for an
// unenrolled admin, for an enrolled admin whose session did not present a code, and for a verified session that is not
// the caller's, and served for the verified one. Exactly the three second-factor routes are open to the first two.
func TestAdminRoutes_NeedTheSecondFactor(t *testing.T) {
	f := newFactorAPI(t)
	admin := adminRoutes(t, f.routes)

	open := func(r Route) bool { return strings.HasPrefix(r.Path, "/v1/admin/second-factor/") }

	var gated []Route

	for _, r := range admin {
		if !open(r) {
			gated = append(gated, r)
		}
	}

	if len(admin)-len(gated) != 3 || len(gated) == 0 {
		t.Fatalf("%d of %d admin routes are second-factor routes, want exactly 3", len(admin)-len(gated), len(admin))
	}

	// (a) Signed in, no factor.
	if rec := call(f.h, http.MethodGet, "/v1/me", "dev-admin"); rec.Code != http.StatusOK {
		t.Fatalf("sign-in: %d", rec.Code)
	}

	for _, r := range gated {
		rec := call(f.h, r.Method, dummyPathParams(r.Path), "dev-admin")
		if rec.Code != http.StatusForbidden || errorCode(t, rec) != "second_factor_enrolment_required" {
			t.Errorf(
				"unenrolled: %s %s = %d %s, want 403 second_factor_enrolment_required",
				r.Method,
				r.Path,
				rec.Code,
				rec.Body,
			)
		}
	}

	for _, r := range admin {
		if open(r) {
			if rec := call(
				f.h,
				r.Method,
				dummyPathParams(r.Path),
				"dev-admin",
			); rec.Code == http.StatusForbidden ||
				rec.Code == http.StatusUnauthorized {
				t.Errorf("unenrolled: %s %s = %d, want it served", r.Method, r.Path, rec.Code)
			}
		}
	}

	// (b) Enrolled, but this sign-in session has not presented a code: another session of the same admin verified.
	secret := f.enrolled()
	other := f.otherSession("another-sign-in")

	if rec := f.send(verifyURL, "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("verify without credentials: %d", rec.Code)
	}

	if err := f.svc.Verify(context.Background(), other.identity, f.code(secret)); err != nil {
		t.Fatalf("another session verifies: %v", err)
	}

	// The dev admin's own session was verified at confirm (so it is served); a third session of the same admin is not.
	third := f.otherSession("third-sign-in")

	for _, r := range gated {
		rec := call(third.h, r.Method, dummyPathParams(r.Path), "")
		if rec.Code != http.StatusForbidden || errorCode(t, rec) != "second_factor_required" {
			t.Errorf(
				"unverified session: %s %s = %d %s, want 403 second_factor_required",
				r.Method,
				r.Path,
				rec.Code,
				rec.Body,
			)
		}
	}

	// (d) The verified session is served. (Its own session id is the one the dev bearer carries.)
	for _, r := range gated {
		if rec := call(f.h, r.Method, dummyPathParams(r.Path), "dev-admin"); !adminPasses(rec.Code) {
			t.Errorf("verified: %s %s = %d, want it served", r.Method, r.Path, rec.Code)
		}
	}
}

func (f *factorAPI) otherSession(sessionID string) otherSession {
	f.t.Helper()

	var userID uuid.UUID
	if err := f.pool.QueryRow(context.Background(),
		`SELECT id FROM users WHERE email = $1`, auth.DevAdminEmail).Scan(&userID); err != nil {
		f.t.Fatalf("the dev admin does not exist yet: %v", err)
	}

	id := auth.Identity{
		UserID: userID, Subject: "dev:admin", Method: auth.MethodSession, Admin: true, Status: auth.StatusActive,
		SessionID: sessionID,
	}
	h, _ := NewHandler(NewServer(queries(f.pool), WithSecondFactor(f.svc)),
		MiddlewaresWithPause(identityAuth(id), nil, f.svc)...)

	return otherSession{identity: id, h: h}
}

// Admin tier (FULL): FR-013. Personal tokens and user sessions never reach the three routes, and nothing is created or
// audited for them.
func TestSecondFactorRoutes_RefuseTokensAndUsers(t *testing.T) {
	f := newFactorAPI(t)
	if rec := call(f.h, http.MethodGet, "/v1/me", "dev-user"); rec.Code != http.StatusOK {
		t.Fatalf("user sign-in: %d", rec.Code)
	}

	tokenAPI, _ := NewHandler(NewServer(queries(f.pool), WithSecondFactor(f.svc)),
		MiddlewaresWithPause(identityAuth(tokenIdentity), nil, f.svc)...)

	for _, path := range []string{enrolPath, confirmURL, verifyURL} {
		if rec := f.send(path, "dev-user", `{"code":"123456"}`); rec.Code != http.StatusForbidden {
			t.Errorf("user session on %s: %d, want 403", path, rec.Code)
		}

		req := httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			path,
			strings.NewReader(`{"code":"123456"}`),
		)

		rec := httptest.NewRecorder()
		tokenAPI.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Errorf("personal token on %s: %d, want 403", path, rec.Code)
		}
	}

	var factors, audits int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM admin_second_factors`).
		Scan(&factors); err != nil {
		t.Fatal(err)
	}

	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM admin_audit`).Scan(&audits); err != nil {
		t.Fatal(err)
	}

	if factors != 0 || audits != 0 {
		t.Fatalf("a refused caller left %d factors and %d audit rows", factors, audits)
	}
}

func TestSecondFactorHandlers_FollowTheContract(t *testing.T) {
	f := newFactorAPI(t)

	// No factor: confirm and verify have nothing to act on.
	if rec := f.send(confirmURL, "dev-admin", `{"code":"123456"}`); rec.Code != http.StatusConflict ||
		errorCode(t, rec) != "second_factor_not_pending" {
		t.Fatalf("confirm with no enrolment: %d %s", rec.Code, rec.Body)
	}

	if rec := f.send(verifyURL, "dev-admin", `{"code":"123456"}`); rec.Code != http.StatusConflict ||
		errorCode(t, rec) != "second_factor_enrolment_required" {
		t.Fatalf("verify with no factor: %d %s", rec.Code, rec.Body)
	}

	enrolRec := f.send(enrolPath, "dev-admin", "")
	if enrolRec.Code != http.StatusOK || enrolRec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("enrol: %d, Cache-Control %q", enrolRec.Code, enrolRec.Header().Get("Cache-Control"))
	}

	var enrolment SecondFactorEnrolment
	if err := json.Unmarshal(enrolRec.Body.Bytes(), &enrolment); err != nil || enrolment.Secret == "" ||
		!strings.HasPrefix(enrolment.OtpauthUri, "otpauth://totp/TechLatam:"+auth.DevAdminEmail+"?") ||
		!strings.Contains(enrolment.OtpauthUri, "secret="+enrolment.Secret) {
		t.Fatalf("enrol body: %s (%v)", enrolRec.Body, err)
	}

	secret, _ := totp.Decode(enrolment.Secret)

	// A body that is not JSON or has another field is a bad request; a code that is not six digits is an invalid code
	// and is never counted.
	for _, body := range []string{"", "nonsense", `{"code":"123456","x":1}`} {
		if rec := f.send(confirmURL, "dev-admin", body); rec.Code != http.StatusBadRequest ||
			errorCode(t, rec) != "bad_request" {
			t.Errorf("body %q: %d %s, want 400 bad_request", body, rec.Code, rec.Body)
		}
	}

	for _, code := range []string{"12345", "1234567", "abcdef", "12 345", ""} {
		if rec := f.send(confirmURL,
			"dev-admin",
			f.codeBody(code),
		); rec.Code != http.StatusBadRequest ||
			errorCode(t, rec) != "invalid_code" {
			t.Errorf("code %q: %d %s, want 400 invalid_code", code, rec.Code, rec.Body)
		}
	}

	var failed int
	if err := f.pool.QueryRow(context.Background(), `SELECT failed_count FROM admin_second_factors`).
		Scan(&failed); err != nil ||
		failed != 0 {
		t.Fatalf("malformed codes were counted: %d, %v", failed, err)
	}

	if rec := f.send(confirmURL,
		"dev-admin",
		f.codeBody(wrongCodeFor(secret, *f.clock)),
	); rec.Code != http.StatusBadRequest ||
		errorCode(t, rec) != "invalid_code" {
		t.Fatalf("a wrong code: %d %s", rec.Code, rec.Body)
	}

	if rec := f.send(confirmURL,
		"dev-admin",
		f.codeBody(f.code(secret)),
	); rec.Code != http.StatusNoContent {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}

	if rec := f.send(enrolPath, "dev-admin", ""); rec.Code != http.StatusConflict ||
		errorCode(t, rec) != "second_factor_already_enrolled" {
		t.Fatalf("a second enrolment: %d %s", rec.Code, rec.Body)
	}

	// The refused answers hold no code.
	if strings.Contains(enrolRec.Body.String(), f.code(secret)) {
		t.Fatal("an answer echoes a code")
	}
}

func TestSecondFactorHandlers_LockAnswers429WithRetryAfter(t *testing.T) {
	f := newFactorAPI(t)
	secret := f.enrolled()
	wrong := wrongCodeFor(secret, *f.clock)

	for range 5 {
		if rec := f.send(verifyURL,
			"dev-admin",
			f.codeBody(wrong),
		); rec.Code != http.StatusBadRequest {
			t.Fatalf("wrong code: %d", rec.Code)
		}
	}

	rec := f.send(verifyURL, "dev-admin", f.codeBody(f.code(secret)))
	if rec.Code != http.StatusTooManyRequests || errorCode(t, rec) != "second_factor_locked" {
		t.Fatalf("a locked factor: %d %s", rec.Code, rec.Body)
	}

	if n, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || n < 1 {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
}

// Admin tier (FULL): FR-014. GET /v1/me tells an admin the state of this session, and tells nobody else anything.
func TestGetMe_ShowsTheSecondFactorStateToAdminsOnly(t *testing.T) {
	f := newFactorAPI(t)

	state := func(bearer string) (string, bool) {
		rec := call(f.h, http.MethodGet, "/v1/me", bearer)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/me as %s: %d %s", bearer, rec.Code, rec.Body)
		}

		var s Session
		if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}

		if s.AdminSecondFactor == nil {
			return "", false
		}

		return string(s.AdminSecondFactor.State), true
	}

	if got, ok := state("dev-user"); ok {
		t.Fatalf("a user session carries admin_second_factor %q", got)
	}

	if got, _ := state("dev-admin"); got != "none" {
		t.Fatalf("new admin: %q, want none", got)
	}

	secret := f.enrol("dev-admin")

	if got, _ := state("dev-admin"); got != "pending" {
		t.Fatalf("after enrol: %q, want pending", got)
	}

	f.send(confirmURL, "dev-admin", f.codeBody(f.code(secret)))

	if got, _ := state("dev-admin"); got != "verified" {
		t.Fatalf("after confirm: %q, want verified", got)
	}

	if _, err := f.pool.Exec(context.Background(), `DELETE FROM admin_verified_sessions`); err != nil {
		t.Fatal(err)
	}

	if got, _ := state("dev-admin"); got != "required" {
		t.Fatalf("session not verified: %q, want required", got)
	}

	*f.clock = f.clock.Add(time.Minute)
	wrong := wrongCodeFor(secret, *f.clock)

	for range 5 {
		f.send(verifyURL, "dev-admin", f.codeBody(wrong))
	}

	rec := call(f.h, http.MethodGet, "/v1/me", "dev-admin")

	var s Session
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil || s.AdminSecondFactor == nil ||
		s.AdminSecondFactor.State != AdminSecondFactorStateLocked || s.AdminSecondFactor.LockedUntil == nil ||
		!s.AdminSecondFactor.LockedUntil.Equal(f.clock.Add(15*time.Minute)) {
		t.Fatalf("locked: %s (%v)", rec.Body, err)
	}
}
