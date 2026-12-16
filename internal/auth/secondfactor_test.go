package auth

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth/totp"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// factorRig is a second-factor service over the test database with a clock the test moves, and one admin.
type factorRig struct {
	t     *testing.T
	pool  *pgxpool.Pool
	svc   *SecondFactor
	clock *time.Time
	admin Identity
	email string
	key   []byte
}

func newFactorRig(t *testing.T) *factorRig {
	t.Helper()

	pool := accountsPool(t)
	key := bytes.Repeat([]byte{9}, totp.KeyBytes)
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

	svc, err := NewSecondFactor(pool, key)
	if err != nil {
		t.Fatal(err)
	}

	svc.now = func() time.Time { return now }

	id := uuid.New()
	email := id.String() + "@example.test"

	if _, err = pool.Exec(context.Background(),
		`INSERT INTO users (id, email, status) VALUES ($1, $2, 'active')`, id, email); err != nil {
		t.Fatal(err)
	}

	return &factorRig{
		t: t, pool: pool, svc: svc, clock: &now, key: key, email: email,
		admin: Identity{
			UserID: id, Method: MethodSession, Admin: true, Status: StatusActive, SessionID: "session-a",
		},
	}
}

func (r *factorRig) in(d time.Duration) { *r.clock = r.clock.Add(d) }

// as is the same admin in another sign-in session.
func (r *factorRig) as(session string) Identity {
	id := r.admin
	id.SessionID = session

	return id
}

// enrol starts an enrolment and returns the secret (as the admin's app would hold it).
func (r *factorRig) enrol() []byte {
	r.t.Helper()

	b32, _, err := r.svc.StartEnrolment(context.Background(), r.admin, r.email)
	if err != nil {
		r.t.Fatalf("StartEnrolment: %v", err)
	}

	secret, err := totp.Decode(b32)
	if err != nil {
		r.t.Fatal(err)
	}

	return secret
}

// enrolled is a confirmed factor, verified in session-a, with the clock moved on two steps so the next code differs.
func (r *factorRig) enrolled() []byte {
	r.t.Helper()

	secret := r.enrol()
	if err := r.svc.Confirm(context.Background(), r.admin, totp.At(secret, totp.Step(*r.clock))); err != nil {
		r.t.Fatalf("Confirm: %v", err)
	}

	r.in(2 * 30 * time.Second)

	return secret
}

func (r *factorRig) code(secret []byte) string { return totp.At(secret, totp.Step(*r.clock)) }

func (r *factorRig) state(id Identity) FactorStatus {
	r.t.Helper()

	st, err := r.svc.State(context.Background(), id.UserID, id.SessionID)
	if err != nil {
		r.t.Fatalf("State: %v", err)
	}

	return st
}

func (r *factorRig) wrongCode(secret []byte) string {
	good := map[string]bool{}
	for d := int64(-3); d <= 3; d++ {
		good[totp.At(secret, totp.Step(*r.clock)+d)] = true
	}

	for i := 0; ; i++ {
		if c := fmt.Sprintf("%06d", i); !good[c] {
			return c
		}
	}
}

func (r *factorRig) auditActions() []string {
	r.t.Helper()

	rows, err := r.pool.Query(context.Background(),
		`SELECT action FROM admin_audit WHERE target_type = 'admin_second_factor' ORDER BY created_at, action`)
	if err != nil {
		r.t.Fatal(err)
	}
	defer rows.Close()

	var out []string

	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			r.t.Fatal(err)
		}

		out = append(out, a)
	}

	return out
}

func (r *factorRig) auditCount(action string) int {
	var n int
	if err := r.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM admin_audit WHERE action = $1`, action).Scan(&n); err != nil {
		r.t.Fatal(err)
	}

	return n
}

func TestSecondFactor_StateFollowsEnrolmentAndVerification(t *testing.T) {
	r := newFactorRig(t)
	ctx := context.Background()

	if got := r.state(r.admin).State; got != FactorNone {
		t.Fatalf("a new admin is %q, want none", got)
	}

	secret := r.enrol()
	if got := r.state(r.admin).State; got != FactorPending {
		t.Fatalf("after enrol start: %q, want pending", got)
	}

	if err := r.svc.Confirm(ctx, r.admin, r.code(secret)); err != nil {
		t.Fatalf("Confirm: %v", err)
	}

	if got := r.state(r.admin).State; got != FactorVerified {
		t.Fatalf("after confirm the session is %q, want verified", got)
	}

	// A1: nothing ends a session on the server; the verification is keyed by the sign-in session id, so a different
	// session id (a new sign-in) needs its own code.
	if got := r.state(r.as("session-b")).State; got != FactorRequired {
		t.Fatalf("another session is %q, want required", got)
	}

	r.in(60 * time.Second)

	if err := r.svc.Verify(ctx, r.as("session-b"), r.code(secret)); err != nil {
		t.Fatalf("Verify in the new session: %v", err)
	}

	if got := r.state(r.as("session-b")).State; got != FactorVerified {
		t.Fatalf("session-b after its code is %q", got)
	}
}

func TestSecondFactor_ASessionWithoutAnIDIsNeverVerified(t *testing.T) {
	r := newFactorRig(t)
	secret := r.enrolled()

	noSession := r.as("")
	if got := r.state(noSession).State; got != FactorRequired {
		t.Fatalf("no session id: %q, want required", got)
	}

	if err := r.svc.Verify(context.Background(), noSession, r.code(secret)); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("Verify without a session id = %v, want ErrInvalidCode", err)
	}

	if got := r.state(noSession).State; got != FactorRequired {
		t.Fatalf("still %q after a refused verify, want required", got)
	}

	// Not even a row written for an empty id can make it verify.
	if _, err := r.pool.Exec(
		context.Background(),
		`INSERT INTO admin_verified_sessions (user_id, session_hash, expires_at)
		 VALUES ($1, ''::bytea, now() + interval '1 h')`,
		r.admin.UserID,
	); err != nil {
		t.Fatal(err)
	}

	if got := r.state(noSession).State; got != FactorRequired {
		t.Fatalf("an empty session id verified: %q", got)
	}
}

func TestSecondFactor_VerificationEndsTwelveHoursAfterTheCode(t *testing.T) {
	r := newFactorRig(t)
	secret := r.enrolled()

	// session-a was verified at confirm, two steps ago. 12 h from that moment it is over, a second earlier it is not.
	r.in(12*time.Hour - 2*30*time.Second - time.Second)

	if got := r.state(r.admin).State; got != FactorVerified {
		t.Fatalf("just inside 12 h: %q, want verified", got)
	}

	r.in(2 * time.Second)

	if got := r.state(r.admin).State; got != FactorRequired {
		t.Fatalf("after 12 h: %q, want required", got)
	}

	if err := r.svc.Verify(context.Background(), r.admin, r.code(secret)); err != nil {
		t.Fatalf("a fresh code in the same session after 12 h: %v", err)
	}

	if got := r.state(r.admin).State; got != FactorVerified {
		t.Fatalf("after the fresh code: %q", got)
	}
}

func TestSecondFactor_ACodeIsSingleUseEvenFromAnotherSession(t *testing.T) {
	r := newFactorRig(t)
	ctx := context.Background()
	secret := r.enrolled()

	code := r.code(secret)
	if err := r.svc.Verify(ctx, r.as("session-b"), code); err != nil {
		t.Fatalf("first use: %v", err)
	}

	if err := r.svc.Verify(ctx, r.as("session-c"), code); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("the same code in another session = %v, want ErrInvalidCode", err)
	}

	// An earlier step than the last accepted one is a replay as well, though it is inside the window.
	r.in(30 * time.Second)

	earlier := totp.At(secret, totp.Step(*r.clock)-1)
	if err := r.svc.Verify(ctx, r.as("session-c"), earlier); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("a code from the last accepted step = %v, want ErrInvalidCode", err)
	}

	if got := r.state(r.as("session-c")).State; got != FactorRequired {
		t.Fatalf("session-c = %q after replays, want required", got)
	}

	// The next step's code is fine.
	if err := r.svc.Verify(ctx, r.as("session-c"), totp.At(secret, totp.Step(*r.clock)+1)); err != nil {
		t.Fatalf("a later step: %v", err)
	}
}

func TestSecondFactor_TwoSessionsSubmittingTheSameCodeAtOnceOneWins(t *testing.T) {
	r := newFactorRig(t)
	secret := r.enrolled()
	code := r.code(secret)

	var wins, losses int

	var mu sync.Mutex

	var wg sync.WaitGroup

	for i := range 8 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			err := r.svc.Verify(context.Background(), r.as(fmt.Sprintf("racer-%d", i)), code)

			mu.Lock()
			defer mu.Unlock()

			switch {
			case err == nil:
				wins++
			case errors.Is(err, ErrInvalidCode):
				losses++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}

	wg.Wait()

	if wins != 1 || losses != 7 {
		t.Fatalf("%d sessions accepted the one code, %d refused; want 1 and 7", wins, losses)
	}
}

func TestSecondFactor_FiveWrongCodesLockForFifteenMinutes(t *testing.T) {
	r := newFactorRig(t)
	ctx := context.Background()
	secret := r.enrolled()
	wrong := r.wrongCode(secret)

	for i := range 5 {
		if err := r.svc.Verify(ctx, r.as("attacker"), wrong); !errors.Is(err, ErrInvalidCode) {
			t.Fatalf("wrong code %d = %v, want ErrInvalidCode", i+1, err)
		}
	}

	st := r.state(r.as("attacker"))
	if st.State != FactorLocked || !st.LockedUntil.Equal(r.clock.Add(15*time.Minute)) {
		t.Fatalf("after five wrong codes: %+v, want locked until now+15m", st)
	}

	// The sixth is refused as locked even though it is right, and is not checked: the count does not move and nothing
	// is audited as a refused code.
	refused := r.auditCount("second_factor.code_refused")

	var locked *LockedError
	if err := r.svc.Verify(ctx, r.as("attacker"), r.code(secret)); !errors.As(err, &locked) {
		t.Fatalf("the correct code while locked = %v, want a LockedError", err)
	}

	if !locked.Until.Equal(r.clock.Add(15 * time.Minute)) {
		t.Fatalf("LockedError.Until = %v", locked.Until)
	}

	if got := r.auditCount("second_factor.code_refused"); got != refused {
		t.Fatalf("a locked attempt was audited as a refused code (%d -> %d): it must not be checked", refused, got)
	}

	if r.auditCount("second_factor.locked") != 1 {
		t.Fatalf("lockouts audited = %d, want 1", r.auditCount("second_factor.locked"))
	}

	r.in(15*time.Minute - time.Second)

	if err := r.svc.Verify(ctx, r.as("attacker"), r.code(secret)); !errors.As(err, &locked) {
		t.Fatalf("one second before the lock lifts = %v, want locked", err)
	}

	r.in(time.Second)

	if err := r.svc.Verify(ctx, r.as("attacker"), r.code(secret)); err != nil {
		t.Fatalf("after 15 minutes the right code works: %v", err)
	}
}

func TestSecondFactor_ACorrectCodeResetsTheWrongCount(t *testing.T) {
	r := newFactorRig(t)
	ctx := context.Background()
	secret := r.enrolled()
	wrong := r.wrongCode(secret)

	for range 4 {
		_ = r.svc.Verify(ctx, r.admin, wrong)
	}

	if err := r.svc.Verify(ctx, r.admin, r.code(secret)); err != nil {
		t.Fatal(err)
	}

	for range 4 {
		_ = r.svc.Verify(ctx, r.as("b"), wrong)
	}

	if got := r.state(r.as("b")).State; got == FactorLocked {
		t.Fatal("four wrong codes after a right one locked: the count was not reset")
	}
}

func TestSecondFactor_AWrongCodeWhilePendingCountsAndStaysPending(t *testing.T) {
	r := newFactorRig(t)
	ctx := context.Background()
	secret := r.enrol()

	if err := r.svc.Confirm(ctx, r.admin, r.wrongCode(secret)); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("Confirm with a wrong code = %v", err)
	}

	if got := r.state(r.admin).State; got != FactorPending {
		t.Fatalf("after a wrong confirm: %q, want pending", got)
	}

	var n int32
	if err := r.pool.QueryRow(ctx, `SELECT failed_count FROM admin_second_factors WHERE user_id = $1`,
		r.admin.UserID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("failed_count = %d, %v; want 1", n, err)
	}
}

func TestSecondFactor_RestartingAPendingEnrolmentKeepsTheLockAndCount(t *testing.T) {
	r := newFactorRig(t)
	ctx := context.Background()
	first := r.enrol()
	wrong := r.wrongCode(first)

	for range 3 {
		_ = r.svc.Confirm(ctx, r.admin, wrong)
	}

	second := r.enrol() // restarting replaces the secret...
	if bytes.Equal(first, second) {
		t.Fatal("restart kept the old secret")
	}

	// ...and keeps the count: two more wrong codes make five and lock.
	for range 2 {
		_ = r.svc.Confirm(ctx, r.admin, wrong)
	}

	if got := r.state(r.admin).State; got != FactorLocked {
		t.Fatalf("3 wrong, a restart, 2 wrong = %q, want locked (the restart reset the count)", got)
	}

	// Restarting during the lock does not clear it: the right code for the new secret is still refused unchecked.
	third := r.enrol()

	var locked *LockedError
	if err := r.svc.Confirm(ctx, r.admin, r.code(third)); !errors.As(err, &locked) {
		t.Fatalf("Confirm after restarting during a lock = %v, want locked", err)
	}

	r.in(15 * time.Minute)

	if err := r.svc.Confirm(ctx, r.admin, r.code(third)); err != nil {
		t.Fatalf("after the lock: %v", err)
	}
}

func TestSecondFactor_EnrolmentRules(t *testing.T) {
	r := newFactorRig(t)
	ctx := context.Background()

	if err := r.svc.Confirm(ctx, r.admin, "123456"); !errors.Is(err, ErrNotPending) {
		t.Fatalf("Confirm with no enrolment = %v, want ErrNotPending", err)
	}

	if err := r.svc.Verify(ctx, r.admin, "123456"); !errors.Is(err, ErrEnrolmentRequired) {
		t.Fatalf("Verify with no factor = %v, want ErrEnrolmentRequired", err)
	}

	secret := r.enrol()

	if err := r.svc.Verify(ctx, r.admin, r.code(secret)); !errors.Is(err, ErrEnrolmentRequired) {
		t.Fatalf("Verify while pending = %v, want ErrEnrolmentRequired", err)
	}

	if err := r.svc.Confirm(ctx, r.admin, r.code(secret)); err != nil {
		t.Fatal(err)
	}

	if _, _, err := r.svc.StartEnrolment(ctx, r.admin, r.email); !errors.Is(err, ErrAlreadyEnrolled) {
		t.Fatalf("enrolling twice = %v, want ErrAlreadyEnrolled", err)
	}

	r.in(60 * time.Second)

	if err := r.svc.Confirm(ctx, r.admin, r.code(secret)); !errors.Is(err, ErrNotPending) {
		t.Fatalf("Confirm on an active factor = %v, want ErrNotPending", err)
	}

	// The refused second enrolment did not touch the secret: its codes still verify.
	if err := r.svc.Verify(ctx, r.as("b"), r.code(secret)); err != nil {
		t.Fatalf("the original secret stopped working: %v", err)
	}
}

func TestSecondFactor_TheSecretIsStoredOnlySealedAndBoundToTheUser(t *testing.T) {
	r := newFactorRig(t)
	ctx := context.Background()
	secret := r.enrol()

	var sealed []byte
	if err := r.pool.QueryRow(ctx, `SELECT secret_sealed FROM admin_second_factors WHERE user_id = $1`,
		r.admin.UserID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}

	if bytes.Contains(sealed, secret) || strings.Contains(string(sealed), totp.Encode(secret)) {
		t.Fatal("the stored secret holds the plain secret")
	}

	if got, err := totp.Open(r.key, r.admin.UserID.String(), sealed); err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("the stored value does not open as this user's: %v", err)
	}

	// A row copied to another admin does not open: their codes cannot be made from it.
	other := uuid.New()
	if _, err := r.pool.Exec(ctx, `INSERT INTO users (id, email, status) VALUES ($1, $2, 'active')`,
		other, other.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}

	if _, err := r.pool.Exec(ctx,
		`INSERT INTO admin_second_factors (user_id, secret_sealed, confirmed_at) VALUES ($1, $2, now())`,
		other, sealed); err != nil {
		t.Fatal(err)
	}

	stolen := r.admin
	stolen.UserID = other

	if err := r.svc.Verify(ctx, stolen, r.code(secret)); err == nil || errors.Is(err, ErrInvalidCode) {
		t.Fatalf("a copied secret verified (or was treated as a wrong code): %v", err)
	}
}

// Admin tier (FULL): NFR-001/002. No code, secret or session id reaches an audit row or a log line, over a whole
// flow: enrolment, a wrong code, a replay, a lockout and a verification.
func TestSecondFactor_NoCodeSecretOrSessionIDInAuditRowsOrLogs(t *testing.T) {
	var logs bytes.Buffer

	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	r := newFactorRig(t)
	ctx := context.Background()
	secret := r.enrol()
	good := r.code(secret)
	wrong := r.wrongCode(secret)

	_ = r.svc.Confirm(ctx, r.admin, wrong)
	_ = r.svc.Confirm(ctx, r.admin, good)
	_ = r.svc.Verify(ctx, r.admin, good) // a replay

	r.in(60 * time.Second)

	for range 5 {
		_ = r.svc.Verify(ctx, r.as("secret-session-id"), wrong)
	}

	rows, err := r.pool.Query(ctx,
		`SELECT coalesce(action,'') || coalesce(target_type,'') || coalesce(target_id,'') || coalesce(reason,'') ||
		        coalesce(actor,'') || coalesce(details_json::text,'') FROM admin_audit`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var all strings.Builder

	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}

		all.WriteString(line + "\n")
	}

	if all.Len() == 0 {
		t.Fatal("no audit rows were written")
	}

	forbidden := []string{
		good, wrong, totp.Encode(secret), base64.StdEncoding.EncodeToString(secret), "secret-session-id", "session-a",
		r.code(secret),
	}

	for _, f := range forbidden {
		if strings.Contains(all.String(), f) {
			t.Errorf("an audit row holds %q", f)
		}

		if strings.Contains(logs.String(), f) {
			t.Errorf("a log line holds %q", f)
		}
	}
}

func TestSecondFactor_EveryChangeWritesItsAuditRow(t *testing.T) {
	r := newFactorRig(t)
	ctx := context.Background()
	secret := r.enrol()
	_ = r.svc.Confirm(ctx, r.admin, r.wrongCode(secret))

	if err := r.svc.Confirm(ctx, r.admin, r.code(secret)); err != nil {
		t.Fatal(err)
	}

	got := strings.Join(r.auditActions(), ",")
	for _, want := range []string{"second_factor.enrol_start", "second_factor.code_refused", "second_factor.enrolled"} {
		if !strings.Contains(got, want) {
			t.Errorf("audit lacks %s: %s", want, got)
		}
	}

	var by, target string
	if err := r.pool.QueryRow(ctx,
		`SELECT admin_user_id::text, target_id FROM admin_audit WHERE action = 'second_factor.enrolled'`).
		Scan(&by, &target); err != nil || by != r.admin.UserID.String() || target != by {
		t.Fatalf("enrolled row: admin %q target %q, %v", by, target, err)
	}
}

func TestSecondFactor_DeletingTheFactorDropsEverySession(t *testing.T) {
	r := newFactorRig(t)
	r.enrolled()

	if _, err := r.pool.Exec(context.Background(),
		`DELETE FROM admin_second_factors WHERE user_id = $1`, r.admin.UserID); err != nil {
		t.Fatal(err)
	}

	var n int
	if err := r.pool.QueryRow(context.Background(), `SELECT count(*) FROM admin_verified_sessions`).
		Scan(&n); err != nil ||
		n != 0 {
		t.Fatalf("%d verified sessions survive the factor, %v", n, err)
	}

	if got := r.state(r.admin).State; got != FactorNone {
		t.Fatalf("after a reset: %q, want none", got)
	}
}

func TestNewSecondFactor_RefusesAKeyOfTheWrongLength(t *testing.T) {
	if _, err := NewSecondFactor(nil, []byte("short")); err == nil {
		t.Fatal("a short key was accepted")
	}
}

// Admin tier (FULL): FR-008. The lock is also in the accepting query itself, not only in the check before it: a lock
// that lands between the read and the write (a concurrent wrong code) still stops the code.
func TestSecondFactor_TheAcceptQueryRefusesALockedFactorOnItsOwn(t *testing.T) {
	r := newFactorRig(t)
	ctx := context.Background()
	r.enrolled()

	if _, err := r.pool.Exec(ctx, `UPDATE admin_second_factors SET locked_until = $2 WHERE user_id = $1`,
		r.admin.UserID, r.clock.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	_, err := store.New(r.pool).AcceptStep(ctx, store.AcceptStepParams{
		UserID: toPG(r.admin.UserID), Step: totp.Step(*r.clock) + 1, Now: timestamp(*r.clock), Confirm: false,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("AcceptStep on a locked factor = %v, want no row", err)
	}
}

// Admin tier (FULL): FR-005. A token with no session id gets no verification, and nothing is stored for it.
func TestSecondFactor_ASessionWithoutAnIDCannotPresentACode(t *testing.T) {
	r := newFactorRig(t)
	ctx := context.Background()
	secret := r.enrolled()

	if err := r.svc.Verify(ctx, r.as(""), totp.At(secret, totp.Step(*r.clock))); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("Verify with no session id = %v, want ErrInvalidCode", err)
	}

	var n int
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM admin_verified_sessions WHERE user_id = $1 AND session_hash = ''::bytea`,
		r.admin.UserID).
		Scan(&n); err != nil ||
		n != 0 {
		t.Fatalf("a verified row for an empty session id: %d, %v", n, err)
	}
}
