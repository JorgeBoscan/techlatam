// Integration tests for the consent receipts (v1-26 FR-003, FR-004, FR-005): deleting or resetting an account keeps one
// pseudonymous receipt per consent record, written in the same transaction, found again from the Google id.
package account

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/subjectkey"
)

const (
	// leakyError is an error text that must never reach a log.
	leakyError    = "ssm is down for "
	receiptSecret = "receipt-test-secret"
	receiptGoogle = "109876543210"
)

// wantReceipt is one consent record: what the receipt must hold for it.
type wantReceipt struct {
	purpose, version string
	granted          bool
	at               time.Time
}

// consentHistory is a grant and a withdrawal of ai_run, and a grant of cv_statistics, at three different times.
func consentHistory() []wantReceipt {
	base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

	return []wantReceipt{
		{"ai_run", "ai-v1", true, base},
		{"ai_run", "ai-v1", false, base.Add(24 * time.Hour)},
		{"cv_statistics", "stats-v3", true, base.Add(48 * time.Hour)},
	}
}

func (r *rig) addConsents(t *testing.T, u testUser, history []wantReceipt) {
	t.Helper()

	for _, c := range history {
		r.exec(t, `INSERT INTO consents (id, user_id, purpose, granted, text_version, created_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, $5)`, u.id, c.purpose, c.granted, c.version, c.at)
	}
}

// receipts finds a person's receipts again the way the maintainer would: from the Google id and the secret.
func (r *rig) receipts(t *testing.T, googleID string) []store.ConsentReceipt {
	t.Helper()

	all, err := store.New(r.pool).FindConsentReceipts(context.Background(), subjectkey.Key(receiptSecret, googleID))
	if err != nil {
		t.Fatal(err)
	}

	var out []store.ConsentReceipt

	for _, c := range all {
		if c.KeyFingerprint == subjectkey.Fingerprint(receiptSecret) {
			out = append(out, c)
		}
	}

	return out
}

func (r *rig) receiptCount(t *testing.T) int {
	t.Helper()

	var n int
	if err := r.pool.QueryRow(context.Background(), "SELECT count(*) FROM consent_receipts").Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

func requireReceipts(t *testing.T, got []store.ConsentReceipt, want []wantReceipt) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("receipts = %d, want %d: %+v", len(got), len(want), got)
	}

	for i, w := range want { // FindConsentReceipts orders by consented_at, and consentHistory is in that order
		g := got[i]
		if g.Purpose != w.purpose || g.TextVersion != w.version || g.Granted != w.granted ||
			!g.ConsentedAt.Time.Equal(w.at) {
			t.Errorf("receipt %d = %s %s granted=%v at %v, want %+v", i, g.Purpose, g.TextVersion, g.Granted,
				g.ConsentedAt.Time, w)
		}

		if g.KeyFingerprint != subjectkey.Fingerprint(receiptSecret) || !g.KeptAt.Valid {
			t.Errorf("receipt %d: fingerprint %q, kept_at valid %v", i, g.KeyFingerprint, g.KeptAt.Valid)
		}
	}
}

// googleIdentity is u's sign-in identity with the Google id the verified token carries.
func googleIdentity(u testUser) auth.Identity {
	id := u.identity()
	id.ExternalID = receiptGoogle

	return id
}

func TestDelete_KeepsOneReceiptPerConsentRecordFoundAgainFromTheGoogleID(t *testing.T) {
	r := newRig(t)
	u := r.addUser(t, "active", "en")
	other := r.addUser(t, "active", "en")
	r.addConsents(t, u, consentHistory())
	r.addConsents(t, other, consentHistory()[:1])

	if err := r.svc.Delete(context.Background(), googleIdentity(u)); err != nil {
		t.Fatalf("Delete = %v", err)
	}

	requireReceipts(t, r.receipts(t, receiptGoogle), consentHistory())

	if n := r.receiptCount(t); n != 3 {
		t.Errorf("receipts in the table = %d, want 3 (the other account's consents are not kept)", n)
	}

	if got := r.receipts(t, "another-google-id"); len(got) != 0 {
		t.Errorf("another person's id found %d receipts", len(got))
	}
}

func TestDelete_TheGoogleIDFallsBackToTheStoredUserName(t *testing.T) {
	r := newRig(t)
	u := r.addUser(t, "active", "en")
	r.addConsents(t, u, consentHistory())

	id := u.identity() // no ExternalID in the token
	id.Username = "Google_" + receiptGoogle

	if err := r.svc.Delete(context.Background(), id); err != nil {
		t.Fatalf("Delete = %v", err)
	}

	requireReceipts(t, r.receipts(t, receiptGoogle), consentHistory())
}

func TestDelete_NoConsentsKeepsNoReceiptAndStillDeletes(t *testing.T) {
	r := newRig(t)
	u := r.addUser(t, "active", "en")

	if err := r.svc.Delete(context.Background(), googleIdentity(u)); err != nil {
		t.Fatalf("Delete = %v", err)
	}

	if n := r.receiptCount(t); n != 0 {
		t.Errorf("receipts = %d, want 0", n)
	}
}

func TestDelete_NoGoogleIDOrNoSecretKeepsNoReceiptLogsOnceWithoutPersonalDataAndStillDeletes(t *testing.T) {
	cases := map[string]func(*rig, testUser) auth.Identity{
		"no google id": func(_ *rig, u testUser) auth.Identity { return u.identity() },
		"no secret": func(r *rig, u testUser) auth.Identity {
			r.svc.cfg.SubjectSecret = func(context.Context) (string, error) { return "", nil }

			return googleIdentity(u)
		},
	}

	for name, identity := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			u := r.addUser(t, "active", "en")
			r.addConsents(t, u, consentHistory())
			id := identity(r, u)

			if err := r.svc.Delete(context.Background(), id); err != nil {
				t.Fatalf("Delete = %v", err)
			}

			if n := r.receiptCount(t); n != 0 {
				t.Errorf("receipts = %d, want 0", n)
			}

			logs := r.logs.String()
			if strings.Count(logs, "consent receipt") != 1 {
				t.Errorf("want one log line about the missing receipt, got: %s", logs)
			}

			for _, personal := range []string{u.email, u.id.String(), u.sub, u.name, receiptGoogle} {
				if strings.Contains(logs, personal) {
					t.Errorf("the log holds %q", personal)
				}
			}
		})
	}
}

// A receipt never blocks a data right (workspace ruling 2026-12-16): a secret that cannot be read keeps no receipt,
// logs one ERROR-level marker with no error text and no personal data, and the deletion goes ahead.
func TestDelete_ASecretThatCannotBeReadKeepsNoReceiptLogsOneErrorAndStillDeletes(t *testing.T) {
	r := newRig(t)
	u := r.addUser(t, "active", "en")
	r.addConsents(t, u, consentHistory())
	r.svc.cfg.SubjectSecret = func(context.Context) (string, error) { return "", errors.New(leakyError + u.email) }

	if err := r.svc.Delete(context.Background(), googleIdentity(u)); err != nil {
		t.Fatalf("Delete = %v, want nil: a receipt never blocks a deletion", err)
	}

	var users int
	if err := r.pool.QueryRow(context.Background(), "SELECT count(*) FROM users WHERE id = $1", u.id).
		Scan(&users); err != nil ||
		users != 0 {
		t.Errorf("the account is still there (%d, %v)", users, err)
	}

	if n := r.receiptCount(t); n != 0 {
		t.Errorf("receipts = %d, want 0", n)
	}

	requireOneErrorLineWithoutPersonalData(t, r.logs.String(), u)
}

// requireOneErrorLineWithoutPersonalData checks the alarm-countable marker: one line, ERROR level, a reason and the
// error's type, and nothing that identifies the person (nor the error's own text, which carried the email here).
func requireOneErrorLineWithoutPersonalData(t *testing.T, logs string, u testUser) {
	t.Helper()

	if n := strings.Count(logs, `"level":"ERROR"`); n != 1 {
		t.Fatalf("ERROR-level lines = %d, want 1: %s", n, logs)
	}

	wants := []string{
		`"msg":"consent receipt not kept"`,
		`"reason":"secret_unreadable"`,
		`"kind":"*errors.errorString"`,
	}
	for _, want := range wants {
		if !strings.Contains(logs, want) {
			t.Errorf("the log lacks %s: %s", want, logs)
		}
	}

	for _, personal := range []string{u.email, u.id.String(), u.sub, u.name, receiptGoogle, leakyError} {
		if strings.Contains(logs, personal) {
			t.Errorf("the log holds %q", personal)
		}
	}
}

func TestReset_ASecretThatCannotBeReadKeepsNoReceiptLogsOneErrorAndStillResets(t *testing.T) {
	b := newBanRig(t)
	u := b.resetTarget(t)
	b.svc.cfg.SubjectSecret = func(context.Context) (string, error) { return "", errors.New(leakyError + u.email) }

	if _, err := b.svc.Reset(context.Background(), b.actor(), u.id); err != nil {
		t.Fatalf("Reset = %v, want nil: a receipt never blocks a reset", err)
	}

	var consents int
	if err := b.pool.QueryRow(context.Background(), "SELECT count(*) FROM consents WHERE user_id = $1", u.id).
		Scan(&consents); err != nil ||
		consents != 0 {
		t.Errorf("consents after the reset = %d (%v), want 0", consents, err)
	}

	if n := b.receiptCount(t); n != 0 {
		t.Errorf("receipts = %d, want 0", n)
	}

	requireOneErrorLineWithoutPersonalData(t, b.logs.String(), u)
}

// The deletion is refused (an admin_audit row, ON DELETE RESTRICT) after the receipts were written: they roll back too.
func TestDelete_ARolledBackDeletionLeavesNoReceipt(t *testing.T) {
	r := newRig(t)
	job := r.addJob(t)
	u := r.addUser(t, "active", "en")
	r.seedUser(t, u, job, true) // admin_audit included
	r.addConsents(t, u, consentHistory())

	if err := r.svc.Delete(context.Background(), googleIdentity(u)); !errors.Is(err, ErrAdmin) {
		t.Fatalf("Delete = %v, want ErrAdmin", err)
	}

	if n := r.receiptCount(t); n != 0 {
		t.Errorf("receipts = %d after a rolled-back deletion, want 0", n)
	}
}

// resetTarget is an account whose stored sign-in name carries the Google id, with the consent history.
func (b *banRig) resetTarget(t *testing.T) testUser {
	t.Helper()

	u := b.addUser(t, "active", "en")
	b.exec(t, "UPDATE users SET cognito_username = $2 WHERE id = $1", u.id, "Google_"+receiptGoogle)
	b.addConsents(t, u, consentHistory())

	return u
}

func TestReset_KeepsOneReceiptPerConsentRecordFoundAgainFromTheGoogleID(t *testing.T) {
	b := newBanRig(t)
	u := b.resetTarget(t)

	if _, err := b.svc.Reset(context.Background(), b.actor(), u.id); err != nil {
		t.Fatal(err)
	}

	requireReceipts(t, b.receipts(t, receiptGoogle), consentHistory())

	var consents int
	if err := b.pool.QueryRow(context.Background(), "SELECT count(*) FROM consents WHERE user_id = $1", u.id).
		Scan(&consents); err != nil ||
		consents != 0 {
		t.Errorf("consents after the reset = %d (%v), want 0", consents, err)
	}
}

func TestReset_NoConsentsKeepsNoReceiptAndStillResets(t *testing.T) {
	b := newBanRig(t)
	u := b.addUser(t, "active", "en")
	b.exec(t, "UPDATE users SET cognito_username = $2 WHERE id = $1", u.id, "Google_"+receiptGoogle)

	if _, err := b.svc.Reset(context.Background(), b.actor(), u.id); err != nil {
		t.Fatal(err)
	}

	if n := b.receiptCount(t); n != 0 {
		t.Errorf("receipts = %d, want 0", n)
	}
}

func TestReset_NoStoredGoogleNameKeepsNoReceiptAndStillResets(t *testing.T) {
	b := newBanRig(t)
	u := b.addUser(t, "active", "en") // no cognito_username yet
	b.addConsents(t, u, consentHistory())

	if _, err := b.svc.Reset(context.Background(), b.actor(), u.id); err != nil {
		t.Fatal(err)
	}

	if n := b.receiptCount(t); n != 0 {
		t.Errorf("receipts = %d, want 0", n)
	}

	if strings.Contains(b.logs.String(), u.email) || strings.Contains(b.logs.String(), u.id.String()) {
		t.Errorf("the log holds personal data: %s", b.logs)
	}
}

func TestReset_ARolledBackResetLeavesNoReceipt(t *testing.T) {
	b := newBanRig(t)
	u := b.resetTarget(t)

	// An actor that is not an account: the audit insert breaks its foreign key after the receipts were written.
	ghost := auth.Identity{UserID: uuid.New(), Method: auth.MethodSession, Admin: true, Status: auth.StatusActive}
	if _, err := b.svc.Reset(context.Background(), ghost, u.id); err == nil {
		t.Fatal("reset succeeded although its audit row could not be written")
	}

	if n := b.receiptCount(t); n != 0 {
		t.Errorf("receipts = %d after a rolled-back reset, want 0", n)
	}
}
