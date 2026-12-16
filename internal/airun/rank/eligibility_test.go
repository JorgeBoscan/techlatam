package rank_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/profile"
)

// The settings of the tests: an account must be 7 days old, onboarded and active on 2 days; accounts younger than 30
// days share 3 runs a day (helpers_test.go sampleAI).
const (
	minAge  = 7
	minDays = 2
	capRuns = 3
	oldDays = 365
	newDays = 10 // old enough for the gate, young enough for the cap
	cvJSON  = `{"schema":"cv.v1","target_titles":["Backend Engineer"],"skills":[{"name":"Go"}],` +
		`"languages":[{"code":"en","level":"c1"}]}`
	prefJSON = `{"location":{"country":"CO"},"work_modes":["remote"]}`
)

// plain is an account with no grant, created ageDays ago, with consent, optionally onboarded and active on days days.
func (e *env) plain(externalID string, ageDays int, onboarded bool, days int) user {
	e.t.Helper()

	u := e.addPlainUser(externalID, false, e.now.AddDate(0, 0, -ageDays))
	e.consent(u, consentVersion)

	if onboarded {
		if _, err := e.pool.Exec(context.Background(),
			"INSERT INTO profiles (user_id, cv_json, prefs_json, schema_version) VALUES ($1, $2, $3, 'profile.v1')",
			u.id, cvJSON, prefJSON); err != nil {
			e.t.Fatal(err)
		}
	}

	for i := range days {
		if _, err := e.pool.Exec(context.Background(),
			"INSERT INTO user_active_days (user_id, day) VALUES ($1, $2)", u.id, e.now.AddDate(0, 0, -i)); err != nil {
			e.t.Fatal(err)
		}
	}

	return u
}

// refusedBeforeAnyWork fails when a refused start left a CV read, a model call, a ledger row, a ranking or an invoke.
func (e *env) refusedBeforeAnyWork() {
	e.t.Helper()

	total, _ := e.usageRows()
	if e.llm.calls() != 0 || total != 0 || e.count("ai_rankings") != 0 || len(e.invoker.ids) != 0 {
		e.t.Errorf("a refusal did work: %d model calls, %d ledger rows, %d rankings, %d invokes",
			e.llm.calls(), total, e.count("ai_rankings"), len(e.invoker.ids))
	}
}

func conditionsOf(m []struct {
	Condition httpapi.AIRunEligibilityMissingCondition `json:"condition"`
	Have      int                                      `json:"have"`
	Need      int                                      `json:"need"`
}) []string {
	out := make([]string, 0, len(m))
	for _, c := range m {
		out = append(out, string(c.Condition))
	}

	slices.Sort(out)

	return out
}

// Each condition alone, and every combination: the run is refused with not_eligible before any CV or model work, and
// the state lists exactly what is missing (FR-007, FR-009, SC-002).
func TestGate_EachMissingConditionAloneAndCombined(t *testing.T) {
	cases := []struct {
		name      string
		age       int
		onboarded bool
		days      int
		want      []string
	}{
		{"all met", minAge, true, minDays, nil},
		{"age only", minAge - 1, true, minDays, []string{"account_age"}},
		{"onboarding only", minAge, false, minDays, []string{"onboarding"}},
		{"active days only", minAge, true, minDays - 1, []string{"active_days"}},
		{"age and onboarding", 0, false, minDays, []string{"account_age", "onboarding"}},
		{"age and active days", 1, true, 0, []string{"account_age", "active_days"}},
		{"onboarding and active days", minAge, false, 1, []string{"active_days", "onboarding"}},
		{"all three", 0, false, 0, []string{"account_age", "active_days", "onboarding"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			u := e.plain(fakeGoogleID, tc.age, tc.onboarded, tc.days)
			e.llm.answers = []fakeAnswer{e.validAnswer()}

			st := e.state(u)
			if got := conditionsOf(
				st.Eligibility.Missing,
			); !slices.Equal(got, tc.want) &&
				(len(got) > 0 || len(tc.want) > 0) {
				t.Errorf("state missing = %v, want %v", got, tc.want)
			}

			if st.Eligibility.Eligible != (len(tc.want) == 0) {
				t.Errorf("eligible = %v with %v missing", st.Eligibility.Eligible, tc.want)
			}

			if len(tc.want) == 0 {
				e.startOK(u)

				return
			}

			status, code := reasonOf(t, e.start(u))
			if status != http.StatusForbidden || code != "not_eligible" {
				t.Errorf("start = %d %q, want 403 not_eligible", status, code)
			}

			e.refusedBeforeAnyWork()
		})
	}
}

// The state carries have and need for the page's progress lines.
func TestGate_TheStateCarriesProgress(t *testing.T) {
	e := newEnv(t)
	u := e.plain(fakeGoogleID, 2, false, 1)

	got := e.state(u).Eligibility.Missing
	if len(got) != 3 || got[0].Condition != httpapi.AIRunEligibilityMissingConditionAccountAge || got[0].Have != 2 ||
		got[0].Need != minAge ||
		got[1].Condition != httpapi.AIRunEligibilityMissingConditionOnboarding ||
		got[2].Condition != httpapi.AIRunEligibilityMissingConditionActiveDays ||
		got[2].Have != 1 ||
		got[2].Need != minDays {
		t.Errorf("missing = %+v", got)
	}
}

// The same guard stops the CV read, which comes first in the flow and is the costly call.
func TestGate_TheCVReadIsRefusedToo(t *testing.T) {
	e := newEnv(t)
	u := e.plain(fakeGoogleID, 0, false, 0)

	err := e.svc.Shared().Guards.Check(
		u.ctx(),
		airun.User{ID: u.id, Username: "Google_" + u.externalID},
		airun.PurposeCVRead,
	)

	var r *airun.Refusal
	if !errors.As(err, &r) || r.Reason != "not_eligible" {
		t.Fatalf("CV read guard = %v, want a not_eligible refusal", err)
	}

	e.refusedBeforeAnyWork()
}

// A grant passes the gate and the cap, but the monthly allowance, the budget and the pause still apply (FR-011, C-003).
func TestGrant_SkipsTheGateAndCapButNotTheAllowance(t *testing.T) {
	e := newEnv(t)
	u := e.plain(fakeGoogleID, 0, false, 0) // fails the gate, and is a new account

	if _, err := e.q.InsertAIGrant(context.Background(), pgUUID(u.id)); err != nil {
		t.Fatal(err)
	}

	if st := e.state(u); !st.Eligibility.Eligible || len(st.Eligibility.Missing) != 0 || st.NewAccountCap.Full {
		t.Errorf("a granted account's state = %+v", st)
	}

	e.llm.answers = []fakeAnswer{e.validAnswer()}
	e.startOK(u) // gate skipped

	status, code := reasonOf(t, e.start(u)) // the one run of the month is used
	if status != http.StatusForbidden || code != "used" {
		t.Errorf("granted account's second run = %d %q, want 403 used", status, code)
	}
}

func TestGrant_DoesNotSkipThePauseOrTheBudgetOrConsent(t *testing.T) {
	e := newEnv(t)
	u := e.plain(fakeGoogleID, 0, false, 0)

	if _, err := e.q.InsertAIGrant(context.Background(), pgUUID(u.id)); err != nil {
		t.Fatal(err)
	}

	e.set.paused = true

	if _, code := reasonOf(t, e.start(u)); code != "paused" {
		t.Errorf("paused: %q", code)
	}

	e.refusedBeforeAnyWork()

	e.set.paused = false
	e.budget.err = aibudget.ErrBudgetSpent

	if _, code := reasonOf(t, e.start(u)); code != "budget" {
		t.Errorf("budget: %q", code)
	}

	e.refusedBeforeAnyWork()
}

// An admin passes the gate and the cap through limits.Policy, and nothing else of the run is skipped.
func TestGate_AnAdminPassesThroughThePolicy(t *testing.T) {
	e := newEnv(t)
	admin := e.addPlainUser("g-admin", true, e.now) // created just now, no profile, no active days
	e.consent(admin, consentVersion)
	e.llm.answers = []fakeAnswer{e.validAnswer()}

	if st := e.state(admin); !st.Eligibility.Eligible || st.NewAccountCap.Full {
		t.Errorf("admin state = %+v", st)
	}

	e.startOK(admin)

	e.set.paused = true

	if _, code := reasonOf(t, e.start(admin)); code != "paused" {
		t.Errorf("an admin is still held by the pause: %q", code)
	}
}

// An admin passes the gate through the policy's explicit flag even when no caps are configured at all.
func TestGate_AnAdminPassesTheGuardsWithAnEmptyPolicy(t *testing.T) {
	e := newEnvWithPolicy(t, limits.NewPolicy(10, 200))
	admin := e.addPlainUser("g-admin", true, e.now)
	e.consent(admin, consentVersion)

	if err := e.svc.Shared().Guards.Check(
		admin.ctx(),
		airun.User{ID: admin.id, Username: "Google_g-admin", Admin: true},
		airun.PurposeAIRank,
	); err != nil {
		t.Fatalf("an admin was refused: %v", err) // For(true) carries SkipAIGate: this is the admin path
	}
}

// --- The new-account cap (FR-008, NFR-004) ---

func (e *env) eligibleNew(externalID string) user { return e.plain(externalID, newDays, true, minDays) }

func TestCap_TheLastSlotIsTakenOnceAndTheRestAreRefused(t *testing.T) {
	e := newEnv(t)
	e.invoker.run = nil

	for i := range capRuns {
		e.startOK(e.eligibleNew(fmt.Sprintf("g-new-%d", i)))
	}

	late := e.eligibleNew("g-late")
	if st := e.state(late); !st.NewAccountCap.Full || st.NewAccountCap.ResetsAt == nil ||
		!st.NewAccountCap.ResetsAt.Equal(
			time.Date(e.now.UTC().Year(), e.now.UTC().Month(), e.now.UTC().Day()+1, 0, 0, 0, 0, time.UTC),
		) {
		t.Errorf("full cap state = %+v, want full until the next UTC midnight", st.NewAccountCap)
	}

	status, code := reasonOf(t, e.start(late))
	if status != http.StatusForbidden || code != "new_account_cap" {
		t.Errorf("start = %d %q, want 403 new_account_cap", status, code)
	}

	if n := e.count("ai_rankings"); n != capRuns {
		t.Errorf("%d rankings, want %d", n, capRuns)
	}
}

func TestCap_OldAccountsAreUnaffectedAndNeedNoSlot(t *testing.T) {
	e := newEnv(t)
	e.invoker.run = nil

	for i := range capRuns {
		e.startOK(e.eligibleNew(fmt.Sprintf("g-new-%d", i)))
	}

	old := e.plain("g-old", oldDays, true, minDays)
	if st := e.state(old); st.NewAccountCap.Full {
		t.Errorf("an old account sees a full cap: %+v", st.NewAccountCap)
	}

	e.startOK(old)
}

func TestCap_AdminsAndGrantedAccountsAreNotCapped(t *testing.T) {
	e := newEnv(t)
	e.invoker.run = nil

	for i := range capRuns {
		e.startOK(e.eligibleNew(fmt.Sprintf("g-new-%d", i)))
	}

	granted := e.eligibleNew("g-granted")
	if _, err := e.q.InsertAIGrant(context.Background(), pgUUID(granted.id)); err != nil {
		t.Fatal(err)
	}

	e.startOK(granted)

	admin := e.addPlainUser("g-admin", true, e.now)
	e.consent(admin, consentVersion)
	e.startOK(admin)
}

func TestCap_AFailedRunDoesNotCount(t *testing.T) {
	e := newEnv(t)
	e.invoker.run = nil

	for i := range capRuns {
		e.startOK(e.eligibleNew(fmt.Sprintf("g-new-%d", i)))
	}

	late := e.eligibleNew("g-late")
	if _, code := reasonOf(t, e.start(late)); code != "new_account_cap" {
		t.Fatalf("control: %q", code)
	}

	if _, err := e.pool.Exec(
		context.Background(),
		"UPDATE ai_rankings SET status = 'failed', finished_at = now() WHERE id = (SELECT id FROM ai_rankings LIMIT 1)",
	); err != nil {
		t.Fatal(err)
	}

	e.startOK(late)
}

// N accounts start at once with K slots left: exactly K are accepted (NFR-004).
func TestCap_ConcurrentStartsTakeExactlyTheSlotsThatAreLeft(t *testing.T) {
	const starters = 24

	e := newEnv(t)
	e.invoker.run = nil

	users := make([]user, starters)
	for i := range users {
		users[i] = e.eligibleNew(fmt.Sprintf("g-conc-%d", i))
	}

	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		accepted int
		capped   int
	)

	gate := make(chan struct{})

	for _, u := range users {
		wg.Go(func() {
			<-gate

			resp, err := e.svc.StartAIRun(u.ctx(), httpapi.StartAIRunRequestObject{})
			if err != nil {
				t.Error(err)

				return
			}

			mu.Lock()
			defer mu.Unlock()

			if _, ok := resp.(httpapi.StartAIRun202JSONResponse); ok {
				accepted++
			} else if _, code := reasonOf(t, resp); code == "new_account_cap" {
				capped++
			}
		})
	}

	close(gate)
	wg.Wait()

	if accepted != capRuns || capped != starters-capRuns || e.count("ai_rankings") != capRuns {
		t.Errorf("%d accepted, %d capped, %d rankings; want %d, %d, %d",
			accepted, capped, e.count("ai_rankings"), capRuns, starters-capRuns, capRuns)
	}
}

// --- Settings without the blocks fail closed (the stored 1.1.0 set has neither) ---

func TestSettings_AMissingBlockRefusesTheRunAsUnavailable(t *testing.T) {
	for name, arrange := range map[string]func(e *env){
		"no eligibility":  func(e *env) { e.set.global.AI.Eligibility = nil },
		"no new accounts": func(e *env) { e.set.global.AI.NewAccounts = nil },
		"neither": func(e *env) {
			e.set.global.AI.Eligibility, e.set.global.AI.NewAccounts = nil, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			plain := e.eligibleNew("g-plain") // would pass both
			granted := e.readyUser("g-granted", false)
			admin := e.readyUser("g-admin", true)
			arrange(e)

			for _, u := range []user{plain, granted, admin} {
				status, code := reasonOf(t, e.start(u))
				if status != http.StatusServiceUnavailable || code != "unavailable" {
					t.Errorf("start = %d %q, want 503 unavailable", status, code)
				}

				if st := e.state(u); st.State != httpapi.AIRunStateStateUnavailable || st.Eligibility.Eligible {
					t.Errorf(
						"state = %s eligible %v, want unavailable and not eligible",
						st.State,
						st.Eligibility.Eligible,
					)
				}
			}

			e.refusedBeforeAnyWork()
		})
	}
}

// --- CVExempt fails closed (FR-020) ---

// A policy with no CV cooldown configured does not exempt an ordinary user: the page still shows the dates.
func TestCVState_ANoCooldownPolicyDoesNotExemptAnOrdinaryUser(t *testing.T) {
	e := newEnvWithPolicy(t, limits.NewPolicy(10, 200).WithAIRunsPerMonth(1))
	u := e.readyUser(fakeGoogleID, false)
	admin := e.readyUser("g-admin", true)
	future := time.Now().Add(48 * time.Hour)
	e.profiles.res = profile.Result{Dates: profile.Dates{NextAllowed: &future}}

	if st := e.state(u); st.Cv.NextUploadOn == nil {
		t.Error("an ordinary user with no cooldown configured was treated as exempt (no CV dates shown)")
	}

	if st := e.state(admin); st.Cv.NextUploadOn != nil {
		t.Errorf("an admin shows CV dates %+v, want none", st.Cv)
	}
}

// --- Timing (NFR-002): logged, never failed ---

func TestGate_TimingOnTheLocalDatabase(t *testing.T) {
	e := newEnv(t)
	u := e.eligibleNew(fakeGoogleID)
	au := airun.User{ID: u.id, Username: "Google_" + u.externalID}
	guards := e.svc.Shared().Guards

	const rounds = 50

	start := time.Now()

	for range rounds {
		if err := guards.Check(u.ctx(), au, airun.PurposeAIRank); err != nil {
			t.Fatal(err)
		}
	}

	t.Logf("the whole guard chain, with the gate and cap: %v per check (budget 20 ms over the old chain)",
		time.Since(start)/rounds)
}
