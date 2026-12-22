package rank_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/cvread"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const cvAnswer = `{"contact":{"name":"Ana Perez","email":"ana.perez@example.test"},` +
	`"profile_cv_part":{"target_titles":["Backend Engineer"],"seniority":"senior",` +
	`"skills":[{"name":"Go"}],"languages":[{"code":"es","level":"native"}]},` +
	`"cv_content":{"summary":"Builds backends."}}`

// cvService is the real CV read on the real guards, ledger and profile service, with only the model faked.
func (e *env) cvService() *cvread.Service {
	e.t.Helper()

	v, err := schema.New()
	if err != nil {
		e.t.Fatal(err)
	}

	e.llm.answers = []fakeAnswer{
		{json: cvAnswer, usage: airun.Usage{InputTokens: 100, OutputTokens: 50, CostUSD: 0.01}},
	}

	return &cvread.Service{
		Shared:    e.svc.Shared(),
		Profiles:  profile.NewService(e.pool, v, 30*24*time.Hour, 24*time.Hour),
		Policy:    e.svc.Policy,
		Contents:  e.q,
		Validator: v,
		Now:       func() time.Time { return e.now },
		Total:     25 * time.Second,
	}
}

// readCV posts a TXT CV as u with ?save=<save> and returns the status and the error code ("" on 200).
func (e *env) readCV(s *cvread.Service, u user, save bool) (int, string) {
	e.t.Helper()

	var buf bytes.Buffer

	w := multipart.NewWriter(&buf)

	fw, err := w.CreateFormFile("file", "cv.txt")
	if err != nil {
		e.t.Fatal(err)
	}

	_, _ = fw.Write([]byte("Ana Perez. Backend engineer with eight years of Go and PostgreSQL."))
	_ = w.Close()

	resp, err := s.ReadAIRunCV(u.ctx(), httpapi.ReadAIRunCVRequestObject{
		Params: httpapi.ReadAIRunCVParams{Save: &save}, Body: multipart.NewReader(&buf, w.Boundary()),
	})
	if err != nil {
		e.t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	if err = resp.VisitReadAIRunCVResponse(rec); err != nil {
		e.t.Fatal(err)
	}

	var body struct{ Error struct{ Code string } }

	_ = json.Unmarshal(rec.Body.Bytes(), &body)

	return rec.Code, body.Error.Code
}

// noRows fails when the user has any profile, profile history or CV content row.
func (e *env) noRows(u user) {
	e.t.Helper()

	for _, table := range []string{"profiles", "profile_history", "cv_contents"} {
		var n int
		if err := e.pool.QueryRow(context.Background(),
			"SELECT count(*) FROM "+table+" WHERE user_id = $1", u.id).Scan(&n); err != nil {
			e.t.Fatal(err)
		}

		if n != 0 {
			e.t.Errorf("%s holds %d rows of the user after a read that must store nothing", table, n)
		}
	}
}

// FR-006 (privacy, mutation-proven): a no-save read stores nothing, and its ledger row exists with succeeded.
func TestOnboardingRead_NoSaveStoresNothing(t *testing.T) {
	e := newEnv(t)
	s := e.cvService()
	u := e.plain(fakeGoogleID, 0, false, 0) // a new account, onboarding not done: the gate would refuse a saving read

	if code, reason := e.readCV(s, u, false); code != http.StatusOK {
		t.Fatalf("no-save read = %d %q, want 200", code, reason)
	}

	e.noRows(u)

	if total, ok := e.usageRows(); total != 1 || ok != 1 || e.llm.calls() != 1 {
		t.Errorf("ledger rows %d (succeeded %d), model calls %d; want 1, 1, 1", total, ok, e.llm.calls())
	}
}

// Positive control: a saving read of an eligible account does store, so noRows can fail.
func TestOnboardingRead_SaveTrueStillStores(t *testing.T) {
	e := newEnv(t)
	s := e.cvService()
	u := e.addUser(fakeGoogleID, false) // past the gate through a grant
	e.consent(u, consentVersion)

	if code, reason := e.readCV(s, u, true); code != http.StatusOK {
		t.Fatalf("saving read = %d %q, want 200", code, reason)
	}

	if e.count("profiles") != 1 || e.count("cv_contents") != 1 {
		t.Errorf("profiles %d, cv_contents %d; want 1 each", e.count("profiles"), e.count("cv_contents"))
	}
}

// FR-007: a saving read keeps the gate (an account whose onboarding is incomplete is refused, before any model call),
// and a no-save read skips it only while onboarding is incomplete: a completed profile that the gate refuses (an
// account too young) is refused not_eligible, an incomplete one of the same age is read.
func TestOnboardingRead_TheGateIsSkippedOnlyWhileOnboardingIsIncomplete(t *testing.T) {
	e := newEnv(t)
	s := e.cvService()

	incomplete := e.plain("g-inc", 0, false, 0)
	complete := e.plain("g-done", 0, true, 0) // same age, profile complete, too young for the gate

	if code, reason := e.readCV(s, incomplete, true); code != http.StatusForbidden || reason != "not_eligible" {
		t.Errorf("save=true, incomplete = %d %q, want 403 not_eligible", code, reason)
	}

	if code, reason := e.readCV(s, complete, false); code != http.StatusForbidden || reason != "not_eligible" {
		t.Errorf("save=false, complete profile, too young = %d %q, want 403 not_eligible", code, reason)
	}

	if total, _ := e.usageRows(); total != 0 || e.llm.calls() != 0 {
		t.Errorf("refusals did work: %d ledger rows, %d model calls", total, e.llm.calls())
	}

	if code, reason := e.readCV(s, incomplete, false); code != http.StatusOK {
		t.Errorf("save=false, incomplete, same age = %d %q, want 200", code, reason)
	}

	e.noRows(incomplete)
}

// FR-008 (mutation-proven): the fourth successful read in 24 hours is refused `used` before any model call and writes
// no ledger row; the first three are read.
func TestOnboardingRead_TheFourthReadIsRefusedBeforeTheModel(t *testing.T) {
	e := newEnv(t)
	s := e.cvService()
	u := e.plain(fakeGoogleID, 0, false, 0)

	for i := 1; i <= 3; i++ {
		if code, reason := e.readCV(s, u, false); code != http.StatusOK {
			t.Fatalf("read %d = %d %q, want 200", i, code, reason)
		}
	}

	if code, reason := e.readCV(s, u, false); code != http.StatusForbidden || reason != "used" {
		t.Fatalf("read 4 = %d %q, want 403 used", code, reason)
	}

	if total, ok := e.usageRows(); total != 3 || ok != 3 || e.llm.calls() != 3 {
		t.Errorf(
			"after the refusal: %d ledger rows (%d succeeded), %d model calls; want 3, 3, 3",
			total,
			ok,
			e.llm.calls(),
		)
	}

	e.noRows(u)
}

// A guard-level view of the same cap: what counts and what does not.
func TestOnboardingGuard_CapCountsSuccessfulReadsOfTheLast24HoursOfThatPerson(t *testing.T) {
	e := newEnv(t)
	u := e.plain(fakeGoogleID, 0, false, 0)
	other := e.plain("g-other", 0, false, 0)

	e.ledger(u, airun.PurposeCVRead, false, 5) // failed reads do not count
	e.ledger(other, airun.PurposeCVRead, true, 5)
	e.ledger(u, airun.PurposeAIRank, true, 5) // other purposes do not count

	if got := e.guard(u, airun.PurposeCVReadOnboarding); got != "" {
		t.Fatalf("with no successful read of its own: %q, want allowed", got)
	}

	e.ledger(u, airun.PurposeCVRead, true, 2)

	if got := e.guard(u, airun.PurposeCVReadOnboarding); got != "" {
		t.Errorf("2 successful reads: %q, want allowed (the cap is 3)", got)
	}

	e.ledger(u, airun.PurposeCVRead, true, 1)

	if got := e.guard(u, airun.PurposeCVReadOnboarding); got != "used" {
		t.Errorf("3 successful reads: %q, want used", got)
	}

	if _, err := e.pool.Exec(context.Background(),
		"UPDATE ai_usage SET created_at = now() - interval '25 hours' WHERE purpose = 'cv_read'"); err != nil {
		t.Fatal(err)
	}

	if got := e.guard(u, airun.PurposeCVReadOnboarding); got != "" {
		t.Errorf("reads older than 24 hours: %q, want allowed again", got)
	}
}

// The cap is the setting's value, and an admin has none, through the limits policy.
func TestOnboardingGuard_CapFollowsTheSettingAndAdminsHaveNone(t *testing.T) {
	e := newEnv(t)
	one := 1
	e.set.global.AI.OnboardingCVReadsPerDay = &one

	u := e.plain(fakeGoogleID, 0, false, 0)
	e.ledger(u, airun.PurposeCVRead, true, 1)

	if got := e.guard(u, airun.PurposeCVReadOnboarding); got != "used" {
		t.Errorf("a cap of 1 with 1 read: %q, want used", got)
	}

	a := e.addPlainUser("g-admin", true, e.now)
	e.consent(a, consentVersion)
	e.ledger(a, airun.PurposeCVRead, true, 10)

	if got := e.guard(a, airun.PurposeCVReadOnboarding); got != "" {
		t.Errorf("an admin: %q, want no cap", got)
	}
}

// The kill switch, the budget, the consent and an unconfigured model still refuse a no-save read, and the monthly AI
// run allowance does not count against it.
func TestOnboardingGuard_GlobalChecksAndConsentStillApply(t *testing.T) {
	e := newEnv(t)
	u := e.addUser(fakeGoogleID, false) // past the gate through a grant, so the saving read reaches the allowance
	e.consent(u, consentVersion)

	noConsent := e.addPlainUser("g-nc", false, e.now)

	if got := e.guard(noConsent, airun.PurposeCVReadOnboarding); got != "no_consent" {
		t.Errorf("no consent: %q, want no_consent", got)
	}

	e.ledger(u, airun.PurposeAIRank, true, 1) // the monthly allowance (1) is spent
	if got := e.guard(u, airun.PurposeCVRead); got != "used" {
		t.Fatalf("the saving read's allowance: %q, want used", got)
	}

	if got := e.guard(u, airun.PurposeCVReadOnboarding); got != "" {
		t.Errorf("a spent monthly allowance: %q, want an onboarding read allowed", got)
	}

	e.budget.err = aibudget.ErrBudgetSpent
	if got := e.guard(u, airun.PurposeCVReadOnboarding); got != "budget" {
		t.Errorf("spent budget: %q, want budget", got)
	}

	e.budget.err = nil
	e.set.mu.Lock()
	e.set.paused = true
	e.set.mu.Unlock()

	if got := e.guard(u, airun.PurposeCVReadOnboarding); got != "paused" {
		t.Errorf("kill switch: %q, want paused", got)
	}
}
