package tailor_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

// ready is a user with a CV, the tailoring consent and a shared job, and a queue with one good answer.
func ready(t *testing.T) (*env, user, uuid.UUID) {
	t.Helper()

	e := newEnv(t)
	u := e.addUser("g-"+t.Name(), false)
	e.withCV(u)
	e.consent(u, true, tailorVersion)
	e.llm.queue(goodAnswer())

	return e, u, e.sharedJob()
}

func decodeTailoring(t *testing.T, body []byte) httpapi.Tailoring {
	t.Helper()

	var out httpapi.Tailoring
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a tailoring: %v: %s", err, body)
	}

	return out
}

func TestTailor_HappyPath(t *testing.T) {
	e, u, job := ready(t)

	status, body := e.tailor(u, job)
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}

	out := decodeTailoring(t, body)
	roles := *out.Content.Roles

	if len(roles) != 2 || *roles[0].Company != "Zorblax Payments" || len(*roles[0].Bullets) != 2 ||
		!strings.Contains((*roles[0].Bullets)[0], tailoredMarker) {
		t.Errorf("content = %+v", out.Content)
	}

	if len(out.Changes) != 2 || out.Changes[0].Origin != "summary" {
		t.Errorf("changes = %+v", out.Changes)
	}

	// The model's uncovered list is filtered to the job's own requirement names, spelled as the job has them.
	if len(out.UncoveredRequirements) != 2 || out.UncoveredRequirements[0] != "Kubernetes" ||
		out.UncoveredRequirements[1] != "Terraform" {
		t.Errorf("uncovered = %q, want the two requirements of the job", out.UncoveredRequirements)
	}

	if out.Allowance.Used != 1 || out.Allowance.Limit == nil || *out.Allowance.Limit != 3 {
		t.Errorf("allowance = %+v, want 1 of 3", out.Allowance)
	}

	if n := e.count(
		"SELECT count(*) FROM tailorings WHERE user_id = $1 AND job_id = $2 AND added_job_id IS NULL",
		u.id,
		job,
	); n != 1 {
		t.Errorf("%d tailoring rows for the shared job, want 1", n)
	}

	if total, ok := e.ledger(); total != 1 || ok != 1 {
		t.Errorf("ledger rows %d (succeeded %d), want 1 and 1", total, ok)
	}
}

// The prompt carries the job's parsed features and never its third-party summary; the call is zero-retention ready:
// hosts and model come from the settings.
func TestTailor_ThePromptHasTheFeaturesAndNotTheJobSummary(t *testing.T) {
	e, u, job := ready(t)

	if status, body := e.tailor(u, job); status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}

	req := e.llm.requests[0]
	mustContain(t, "the user message", req.User, jobTitleMarker, `"Go"`, `"Kubernetes"`, `"Terraform"`, `"senior"`,
		"roles[0].bullets[1]", "Quillfeather Labs")

	if strings.Contains(req.User, "JOBSUMMARYMARK") || strings.Contains(req.System, "JOBSUMMARYMARK") {
		t.Error("the job summary reached the prompt")
	}

	if req.Model != modelID || len(req.Hosts) != 2 || req.Hosts[0] != "openai" || len(req.Schema) == 0 {
		t.Errorf("model %q, hosts %q, schema %d bytes", req.Model, req.Hosts, len(req.Schema))
	}

	if strings.Contains(string(req.Schema), `"$id"`) {
		t.Error("the strict schema still carries $id")
	}

	if req.Timeout <= 0 || req.Timeout > 10*time.Second {
		t.Errorf("attempt timeout %v, want at most the attempt limit", req.Timeout)
	}
}

func TestTailor_AnInvalidAnswerIsRetriedOnceAndOnlyTheSuccessCounts(t *testing.T) {
	e, u, job := ready(t)
	e.llm.queue(notTheSchema, goodAnswer())

	if status, body := e.tailor(u, job); status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}

	if n := e.llm.calls(); n != 2 {
		t.Errorf("%d model calls, want 2", n)
	}

	if total, ok := e.ledger(); total != 2 || ok != 1 {
		t.Errorf("ledger rows %d (succeeded %d), want 2 and 1", total, ok)
	}

	if n := e.count("SELECT count(*) FROM tailorings"); n != 1 {
		t.Errorf("%d tailoring rows, want 1", n)
	}
}

func TestTailor_TwoUnusableAnswersCostNothing(t *testing.T) {
	for name, answers := range map[string][]string{
		"not the schema": {notTheSchema, notTheSchema},
		"untraceable":    {untraceableAnswer, untraceableAnswer},
		"mixed":          {notTheSchema, untraceableAnswer},
	} {
		t.Run(name, func(t *testing.T) {
			e, u, job := ready(t)
			e.llm.queue(answers...)

			status, body := e.tailor(u, job)
			if status != http.StatusServiceUnavailable || code(t, body) != "unavailable" {
				t.Fatalf("status %d: %s, want 503 unavailable", status, body)
			}

			if total, ok := e.ledger(); total != 2 || ok != 0 {
				t.Errorf("ledger rows %d (succeeded %d), want 2 and 0", total, ok)
			}

			if n := e.count("SELECT count(*) FROM tailorings"); n != 0 {
				t.Errorf("%d tailoring rows, want none", n)
			}

			_, state := e.do(u, http.MethodGet, "/v1/tailor")

			var st httpapi.TailoringState
			_ = json.Unmarshal(state, &st)

			if st.Allowance.Used != 0 {
				t.Errorf("allowance used = %d after two failures, want 0", st.Allowance.Used)
			}
		})
	}
}

// NFR-001: the retry starts only while time is left; with the fake provider slow, the second call is not made.
func TestTailor_NoRetryWithoutTimeLeft(t *testing.T) {
	e, u, job := ready(t)
	e.llm.queue(notTheSchema, goodAnswer())
	e.llm.delay = 60 * time.Millisecond
	e.svc.Total, e.svc.MinRetry = 100*time.Millisecond, 80*time.Millisecond

	if status, _ := e.tailor(u, job); status != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", status)
	}

	if n := e.llm.calls(); n != 1 {
		t.Errorf("%d model calls, want 1 (no time for a retry)", n)
	}
}

func TestTailor_AnAddedJobIsRecordedAsAnAddedJob(t *testing.T) {
	e, u, _ := ready(t)
	added := e.addedJob(u)

	if status, body := e.tailor(u, added); status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}

	if n := e.count("SELECT count(*) FROM tailorings WHERE added_job_id = $1 AND job_id IS NULL", added); n != 1 {
		t.Errorf("%d rows for the added job, want 1", n)
	}
}

func TestTailor_AnotherUsersAddedJobOrAnUnknownJobIsNotFound(t *testing.T) {
	e, u, _ := ready(t)
	other := e.addUser("g-other", false)
	theirs := e.addedJob(other)

	ids := map[string]string{
		"another user's added job": theirs.String(),
		"no such job":              "00000000-0000-0000-0000-000000000009",
	}

	for name, id := range ids {
		status, body := e.do(u, http.MethodPost, "/v1/tailor/"+id)
		if status != http.StatusNotFound || code(t, body) != "not_found" {
			t.Errorf("%s: %d %s, want 404", name, status, body)
		}
	}

	if e.llm.calls() != 0 {
		t.Error("the model was called for a job the person cannot open")
	}
}

func TestTailor_NoCVContentIsRefused(t *testing.T) {
	e := newEnv(t)
	u := e.addUser("g-nocv", false)
	e.consent(u, true, tailorVersion)

	status, body := e.tailor(u, e.sharedJob())
	if status != http.StatusForbidden || code(t, body) != "no_cv_content" {
		t.Errorf("%d %s, want 403 no_cv_content", status, body)
	}

	if e.llm.calls() != 0 {
		t.Error("the model was called with no CV")
	}
}

// Withdrawing deletes the tailoring records, leaves the ledger and records the withdrawal.
func TestTailor_WithdrawDeletesTheRecordsAndKeepsTheLedger(t *testing.T) {
	e, u, job := ready(t)
	e.tailor(u, job)

	if status, _ := e.do(u, http.MethodDelete, "/v1/tailor/consent"); status != http.StatusNoContent {
		t.Fatalf("withdraw status %d", status)
	}

	if n := e.count("SELECT count(*) FROM tailorings"); n != 0 {
		t.Errorf("%d tailoring rows after the withdrawal, want 0", n)
	}

	if total, ok := e.ledger(); total != 1 || ok != 1 {
		t.Errorf("ledger rows %d (succeeded %d) after the withdrawal, want 1 and 1", total, ok)
	}

	if n := e.count(
		"SELECT count(*) FROM consents WHERE user_id = $1 AND purpose = 'tailoring' AND NOT granted",
		u.id,
	); n != 1 {
		t.Errorf("%d withdrawal rows, want 1", n)
	}

	// The CV content and the AI run consent are not the tailoring's data.
	if n := e.count("SELECT count(*) FROM cv_contents WHERE user_id = $1", u.id); n != 1 {
		t.Error("the CV content was deleted by the tailoring withdrawal")
	}
}

// SC-003 (full rigour): 3 successes, the 4th is refused `used`, and withdraw then re-grant does not reset it.
func TestTailor_TheAllowanceSurvivesWithdrawAndRegrant(t *testing.T) {
	e, u, job := ready(t)

	for i := range 3 {
		e.llm.queue(goodAnswer())

		if status, body := e.tailor(u, job); status != http.StatusOK {
			t.Fatalf("tailoring %d: %d %s", i+1, status, body)
		}
	}

	calls := e.llm.calls()

	status, body := e.tailor(u, job)
	if status != http.StatusForbidden || code(t, body) != "used" {
		t.Fatalf("4th tailoring: %d %s, want 403 used", status, body)
	}

	if status, _ = e.do(u, http.MethodDelete, "/v1/tailor/consent"); status != http.StatusNoContent {
		t.Fatalf("withdraw %d", status)
	}

	if status, body = e.tailor(u, job); status != http.StatusForbidden || code(t, body) != "no_consent" {
		t.Fatalf("after the withdrawal: %d %s, want no_consent", status, body)
	}

	time.Sleep(2 * time.Millisecond) // consents are ordered by created_at

	if status, _ = e.do(u, http.MethodPost, "/v1/tailor/consent"); status != http.StatusNoContent {
		t.Fatalf("re-grant %d", status)
	}

	status, body = e.tailor(u, job)
	if status != http.StatusForbidden || code(t, body) != "used" {
		t.Errorf("after withdraw and re-grant: %d %s, want 403 used", status, body)
	}

	if e.llm.calls() != calls {
		t.Errorf("the model was called %d more times after the allowance was used", e.llm.calls()-calls)
	}
}

// The consent guard (full rigour): no consent, no model call.
func TestTailor_NoConsentMakesNoModelCall(t *testing.T) {
	e := newEnv(t)
	u := e.addUser("g-noconsent", false)
	e.withCV(u)
	e.llm.queue(goodAnswer())

	status, body := e.tailor(u, e.sharedJob())
	if status != http.StatusForbidden || code(t, body) != "no_consent" {
		t.Fatalf("%d %s, want 403 no_consent", status, body)
	}

	if n := e.llm.calls(); n != 0 {
		t.Errorf("the model was called %d times without consent", n)
	}
}

func TestTailor_BudgetPauseAndMissingVersionMakeNoModelCall(t *testing.T) {
	cases := map[string]struct {
		arrange func(*env)
		status  int
		code    string
	}{
		"budget spent": {
			func(e *env) { e.budget.err = aibudget.ErrBudgetSpent },
			http.StatusServiceUnavailable,
			"budget",
		},
		"paused": {func(e *env) { e.set.paused = true }, http.StatusServiceUnavailable, "paused"},
		"no tailoring text version": {func(e *env) {
			e.set.global.AI.Models[0].TailoringConsentTextVersion = ""
		}, http.StatusServiceUnavailable, "unavailable"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			e, u, job := ready(t)
			tc.arrange(e)

			status, body := e.tailor(u, job)
			if status != tc.status || code(t, body) != tc.code {
				t.Errorf("%d %s, want %d %s", status, body, tc.status, tc.code)
			}

			if e.llm.calls() != 0 {
				t.Error("the model was called")
			}
		})
	}
}

// An admin has no allowance, but the budget applies to everyone.
func TestTailor_AnAdminHasNoAllowanceButTheBudgetApplies(t *testing.T) {
	e := newEnv(t)
	admin := e.addUser("g-admin", true)
	e.withCV(admin)
	e.consent(admin, true, tailorVersion)
	job := e.sharedJob()

	for i := range 5 {
		e.llm.queue(goodAnswer())

		status, body := e.tailor(admin, job)
		if status != http.StatusOK {
			t.Fatalf("admin tailoring %d: %d %s", i+1, status, body)
		}

		if got := decodeTailoring(t, body); got.Allowance.Limit != nil || got.Allowance.Used != i+1 {
			t.Errorf("admin allowance = %+v, want %d used and no limit", got.Allowance, i+1)
		}
	}

	calls := e.llm.calls()
	e.budget.err = aibudget.ErrBudgetSpent

	status, body := e.tailor(admin, job)
	if status != http.StatusServiceUnavailable || code(t, body) != "budget" || e.llm.calls() != calls {
		t.Errorf(
			"admin with the budget spent: %d %s (calls %d), want 503 budget and no call",
			status,
			body,
			e.llm.calls()-calls,
		)
	}
}

func TestTailorState(t *testing.T) {
	e := newEnv(t)
	u := e.addUser("g-state", false)

	read := func() httpapi.TailoringState {
		status, body := e.do(u, http.MethodGet, "/v1/tailor")
		if status != http.StatusOK {
			t.Fatalf("state %d: %s", status, body)
		}

		var st httpapi.TailoringState
		if err := json.Unmarshal(body, &st); err != nil {
			t.Fatal(err)
		}

		return st
	}

	st := read()
	if st.Consent.Granted || st.Consent.CurrentTextVersion != tailorVersion || st.HasCvContent ||
		st.Allowance.Used != 0 || st.Allowance.Limit == nil || *st.Allowance.Limit != 3 {
		t.Errorf("empty state = %+v", st)
	}

	if !st.Allowance.ResetsAt.After(time.Now()) || st.Allowance.ResetsAt.Day() != 1 {
		t.Errorf("resets_at = %v, want the first of next month", st.Allowance.ResetsAt)
	}

	e.withCV(u)

	if status, _ := e.do(u, http.MethodPost, "/v1/tailor/consent"); status != http.StatusNoContent {
		t.Fatalf("grant %d", status)
	}

	e.do(u, http.MethodPost, "/v1/tailor/consent") // again: no second row

	if n := e.count("SELECT count(*) FROM consents WHERE user_id = $1 AND purpose = 'tailoring'", u.id); n != 1 {
		t.Errorf("%d consent rows after granting twice, want 1", n)
	}

	st = read()
	if !st.Consent.Granted || st.Consent.TextVersion == nil || *st.Consent.TextVersion != tailorVersion ||
		st.Consent.GrantedAt == nil || !st.HasCvContent {
		t.Errorf("state after the grant = %+v", st)
	}
}

func TestTailorState_NoTextVersionIsUnavailableAndTheGrantRefused(t *testing.T) {
	e := newEnv(t)
	u := e.addUser("g-unconf", false)
	e.set.global.AI.Models[0].TailoringConsentTextVersion = ""

	for method, path := range map[string]string{http.MethodGet: "/v1/tailor", http.MethodPost: "/v1/tailor/consent"} {
		status, body := e.do(u, method, path)
		if status != http.StatusServiceUnavailable || code(t, body) != "unavailable" {
			t.Errorf("%s %s: %d %s, want 503 unavailable", method, path, status, body)
		}
	}

	// A withdrawal is the person's right and works whether or not tailoring is configured.
	if status, _ := e.do(u, http.MethodDelete, "/v1/tailor/consent"); status != http.StatusNoContent {
		t.Errorf("withdraw: %d, want 204", status)
	}
}

func TestTailorState_AnAdminHasNoLimit(t *testing.T) {
	e := newEnv(t)
	admin := e.addUser("g-admin-state", true)

	_, body := e.do(admin, http.MethodGet, "/v1/tailor")
	if strings.Contains(string(body), `"limit"`) {
		t.Errorf("an admin's allowance carries a limit: %s", body)
	}
}

// The response carries the exact stored snapshot the tailoring was made from (maintainer decision 2026-12-18), so the
// page can show it beside the tailored text. It is the owner's own data, returned and never stored.
func TestTailor_TheResponseCarriesTheStoredSnapshotAsOriginal(t *testing.T) {
	e, u, job := ready(t)

	status, body := e.tailor(u, job)
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}

	row, err := e.q.GetCVContent(context.Background(), pgtype.UUID{Bytes: u.id, Valid: true})
	if err != nil {
		t.Fatal(err)
	}

	var stored httpapi.CVContent
	if err = json.Unmarshal(row.ContentJson, &stored); err != nil {
		t.Fatal(err)
	}

	out := decodeTailoring(t, body)
	if !reflect.DeepEqual(out.Original, stored) {
		t.Errorf("original = %+v, want the stored snapshot %+v", out.Original, stored)
	}

	if reflect.DeepEqual(out.Original, out.Content) {
		t.Error("the original equals the tailored content: the fixture does not tell them apart")
	}
}

// A spend path (full rigour): one person's tailorings are serialised from the guard check to the ledger write by a lock
// that is tried, never waited for. At limit-1 with parallel POSTs and a slow model, exactly one is served; the others
// are refused at once with 409 `running` (no wait, no model call, no ledger row), and the one served stays within its
// time budget.
func TestTailor_ParallelTailoringsAtTheLimitAdmitExactlyOne(t *testing.T) {
	e, u, job := ready(t)

	for i := range 2 { // the limit is 3: the user is at limit-1
		if status, body := e.tailor(u, job); status != http.StatusOK {
			t.Fatalf("tailoring %d: %d %s", i+1, status, body)
		}
	}

	const (
		parallel = 6
		delay    = 400 * time.Millisecond // the model call; long enough that, without the lock, all are past the check
	)

	e.llm.delay = delay
	e.svc.Total, e.svc.Attempt = 2*time.Second, 2*time.Second
	e.current = u

	type reply struct {
		status  int
		code    string
		elapsed time.Duration
	}

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		replies []reply
	)

	for range parallel {
		wg.Go(func() {
			start, rec := time.Now(), httptest.NewRecorder()
			e.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
				context.Background(), http.MethodPost, "/v1/tailor/"+job.String(), nil))

			r := reply{status: rec.Code, elapsed: time.Since(start)}
			if rec.Code != http.StatusOK {
				r.code = code(t, rec.Body.Bytes())
			}

			mu.Lock()
			defer mu.Unlock()

			replies = append(replies, r)
		})
	}

	wg.Wait()

	served := 0

	for _, r := range replies {
		switch {
		case r.status == http.StatusOK:
			served++

			if r.elapsed >= e.svc.Total {
				t.Errorf("the served tailoring took %v, over its %v budget", r.elapsed, e.svc.Total)
			}
		case r.status != http.StatusConflict || r.code != "running":
			t.Errorf("refusal %d %q, want 409 running", r.status, r.code)
		case r.elapsed >= delay/2:
			t.Errorf("a refusal took %v: it waited for the lock instead of being refused at once", r.elapsed)
		}
	}

	if served != 1 {
		t.Fatalf("%d served of %d parallel, want exactly 1", served, parallel)
	}

	if calls := e.llm.calls(); calls != 3 {
		t.Errorf("%d model calls, want 3 (2 before, 1 of the parallel ones): a refusal must not call the model", calls)
	}

	if total, ok := e.ledger(); total != 3 || ok != 3 {
		t.Errorf("ledger rows %d (succeeded %d), want 3 and 3: a refusal must leave no row", total, ok)
	}
}
