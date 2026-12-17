package rank_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/rank"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/subjectkey"
)

func (e *env) result(u user, id uuid.UUID) httpapi.AIRunResult {
	e.t.Helper()

	resp, err := e.svc.GetAIRunResult(u.ctx(), httpapi.GetAIRunResultRequestObject{Id: id})
	if err != nil {
		e.t.Fatal(err)
	}

	ok, is := resp.(httpapi.GetAIRunResult200JSONResponse)
	if !is {
		e.t.Fatalf("GetAIRunResult = %#v, want 200", resp)
	}

	return httpapi.AIRunResult(ok)
}

func (e *env) state(u user) httpapi.AIRunState {
	e.t.Helper()

	resp, err := e.svc.GetAIRunState(u.ctx(), httpapi.GetAIRunStateRequestObject{})
	if err != nil {
		e.t.Fatal(err)
	}

	ok, is := resp.(httpapi.GetAIRunState200JSONResponse)
	if !is {
		e.t.Fatalf("GetAIRunState = %#v, want 200", resp)
	}

	return httpapi.AIRunState(ok)
}

func (e *env) vote(u user, id uuid.UUID, v httpapi.AIRunVoteRequestVote) httpapi.VoteAIRunResponseObject {
	e.t.Helper()

	resp, err := e.svc.VoteAIRun(u.ctx(), httpapi.VoteAIRunRequestObject{
		Id: id, Body: &httpapi.VoteAIRunJSONRequestBody{Vote: v},
	})
	if err != nil {
		e.t.Fatal(err)
	}

	return resp
}

// --- Result (FR-011) ---

func TestResult_BothListsWithTheirSource(t *testing.T) {
	e := newEnv(t)
	u := e.readyUser(fakeGoogleID, false)
	e.items[0].Analysis.Score = 91
	e.llm.answers = []fakeAnswer{e.validAnswer()}

	res := e.result(u, e.startOK(u))

	if res.Status != httpapi.AIRunResultStatusDone || len(res.Regular) != 3 || len(res.Ai) != 3 {
		t.Fatalf("status %s, %d regular, %d ai", res.Status, len(res.Regular), len(res.Ai))
	}

	if res.Regular[0].Score != 91 || res.Regular[0].Title != "Backend Engineer" ||
		res.Regular[0].Source.Name != "Greenhouse" {
		t.Errorf("regular[0] = %+v", res.Regular[0])
	}

	first := res.Ai[0]
	if first.Reason != "Fits the profile." || first.Concern == nil || *first.Concern != "Salary is not stated." ||
		first.Source.Attribution != "via Greenhouse" || first.Source.Url == "" {
		t.Errorf("ai[0] = %+v", first)
	}

	if res.Ai[1].Concern != nil {
		t.Errorf("an empty concern must be left out, got %q", *res.Ai[1].Concern)
	}

	if res.Vote != nil {
		t.Errorf("vote = %v before voting", *res.Vote)
	}
}

func TestResult_RunningAndFailedHaveEmptyListsNotNull(t *testing.T) {
	e := newEnv(t)
	u := e.readyUser(fakeGoogleID, false)
	e.invoker.run = nil
	id := e.startOK(u)

	res := e.result(u, id)
	raw, _ := json.Marshal(res)

	if res.Status != httpapi.AIRunResultStatusRunning || string(raw) != `{"ai":[],"regular":[],"status":"running"}` {
		t.Errorf("running result = %s", raw)
	}
}

func TestResult_OnlyTheOwnerSeesARanking(t *testing.T) {
	e := newEnv(t)
	owner := e.readyUser(fakeGoogleID, false)
	e.llm.answers = []fakeAnswer{e.validAnswer()}
	id := e.startOK(owner)

	stranger := e.readyUser("g-stranger", false)

	resp, err := e.svc.GetAIRunResult(stranger.ctx(), httpapi.GetAIRunResultRequestObject{Id: id})
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := resp.(httpapi.GetAIRunResult404JSONResponse); !ok {
		t.Errorf("another user's ranking = %#v, want 404", resp)
	}
}

// --- Vote (FR-012) ---

func TestVote_RegularIsStoredAsAlgoAndReturnedAsRegular(t *testing.T) {
	e := newEnv(t)
	u := e.readyUser(fakeGoogleID, false)
	e.llm.answers = []fakeAnswer{e.validAnswer()}
	id := e.startOK(u)

	for vote, stored := range map[httpapi.AIRunVoteRequestVote]string{
		httpapi.AIRunVoteRequestVoteRegular: "algo",
		httpapi.AIRunVoteRequestVoteAi:      "ai",
		httpapi.AIRunVoteRequestVoteSame:    "same",
	} {
		if _, ok := e.vote(u, id, vote).(httpapi.VoteAIRun204Response); !ok {
			t.Fatalf("vote %s was not accepted", vote)
		}

		if got := e.ranking(id).Vote.String; got != stored {
			t.Errorf("vote %s stored as %q, want %q", vote, got, stored)
		}

		if res := e.result(u, id); res.Vote == nil || string(*res.Vote) != string(vote) {
			t.Errorf("result vote = %v, want %s", res.Vote, vote)
		}
	}
}

func TestVote_OnlyTheOwnerAndOnlyDuringTheMonth(t *testing.T) {
	e := newEnv(t)
	u := e.readyUser(fakeGoogleID, false)
	e.llm.answers = []fakeAnswer{e.validAnswer()}
	id := e.startOK(u)

	stranger := e.readyUser("g-stranger", false)
	if _, ok := e.vote(stranger, id, httpapi.AIRunVoteRequestVoteAi).(httpapi.VoteAIRun404JSONResponse); !ok {
		t.Error("another user's vote was not a 404")
	}

	if e.ranking(id).Vote.Valid {
		t.Error("another user's vote was stored")
	}

	if _, err := e.pool.Exec(context.Background(),
		"UPDATE ai_rankings SET month = (month - interval '1 month')::date WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}

	if _, ok := e.vote(u, id, httpapi.AIRunVoteRequestVoteAi).(httpapi.VoteAIRun403JSONResponse); !ok {
		t.Error("a vote on a past month's ranking was not refused")
	}

	resp, err := e.svc.VoteAIRun(u.ctx(), httpapi.VoteAIRunRequestObject{Id: id})
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := resp.(httpapi.VoteAIRun400JSONResponse); !ok {
		t.Errorf("no body = %#v, want 400", resp)
	}
}

// --- Consent (FR-003) ---

func TestConsent_GrantIsAppendOnlyAndWithdrawDeletesTheCV(t *testing.T) {
	e := newEnv(t)
	u := e.addUser(fakeGoogleID, false)

	if _, err := e.pool.Exec(context.Background(),
		"INSERT INTO cv_contents (user_id, content_json, schema_version) VALUES ($1, '{}', '1')", u.id); err != nil {
		t.Fatal(err)
	}

	for range 2 { // the second grant is already current and adds nothing
		resp, err := e.svc.GrantAIRunConsent(u.ctx(), httpapi.GrantAIRunConsentRequestObject{})
		if err != nil {
			t.Fatal(err)
		}

		if _, ok := resp.(httpapi.GrantAIRunConsent204Response); !ok {
			t.Fatalf("grant = %#v", resp)
		}
	}

	if st := e.state(
		u,
	); !st.Consent.Granted || st.Consent.TextVersion == nil ||
		*st.Consent.TextVersion != consentVersion {
		t.Errorf("consent after grant = %+v", st.Consent)
	} else if g := st.Consent.GrantedAt; g == nil || time.Since(*g).Abs() > time.Minute {
		t.Errorf("granted_at after grant = %v, want about now", g)
	}

	if n := e.count("consents WHERE user_id = '" + u.id.String() + "'"); n != 1 {
		t.Errorf("%d consent rows after two grants, want 1", n)
	}

	resp, err := e.svc.WithdrawAIRunConsent(u.ctx(), httpapi.WithdrawAIRunConsentRequestObject{})
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := resp.(httpapi.WithdrawAIRunConsent204Response); !ok {
		t.Fatalf("withdraw = %#v", resp)
	}

	if n := e.count("cv_contents WHERE user_id = '" + u.id.String() + "'"); n != 0 {
		t.Errorf("%d cv_contents rows after withdrawing", n)
	}

	if n := e.count("consents WHERE user_id = '" + u.id.String() + "'"); n != 2 {
		t.Errorf("%d consent rows, want the grant and the withdrawal (append-only)", n)
	}

	if st := e.state(u); st.Consent.Granted || st.Consent.GrantedAt != nil {
		t.Errorf("consent after the withdrawal = %+v, want not granted and no date", st.Consent)
	}
}

func (e *env) count(from string) int {
	e.t.Helper()

	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		e.t.Fatal(err)
	}

	return n
}

// A consent at an older text version asks again (FR-003, FR-020).
func TestConsent_ANewTextVersionAsksAgain(t *testing.T) {
	e := newEnv(t)
	u := e.addUser(fakeGoogleID, false)
	e.consent(u, "2026-06-old")

	if st := e.state(u); st.Consent.Granted || st.Consent.GrantedAt != nil ||
		st.Consent.CurrentTextVersion != consentVersion {
		t.Errorf("consent = %+v, want not granted, no date, at the current version", st.Consent)
	}

	if _, err := e.svc.GrantAIRunConsent(u.ctx(), httpapi.GrantAIRunConsentRequestObject{}); err != nil {
		t.Fatal(err)
	}

	if st := e.state(u); !st.Consent.Granted {
		t.Error("granting the new version did not count")
	}
}

// --- State (FR-013) ---

func TestState_EveryStateOfThePage(t *testing.T) {
	e := newEnv(t)
	u := e.readyUser(fakeGoogleID, false)
	admin := e.readyUser("g-admin", true)
	future := time.Now().Add(48 * time.Hour)
	e.profiles.res = profile.Result{Dates: profile.Dates{CorrectionUntil: &future, NextAllowed: &future}}

	st := e.state(u)
	if st.State != httpapi.AIRunStateStateAvailable || st.Used != 0 || st.Limit == nil || *st.Limit != 1 ||
		st.Processor.Maker != "Anthropic" || len(st.Processor.Hosts) != 2 ||
		st.Processor.Hosts[0].Name != "Google Cloud" || st.Processor.RetentionCopy != "zdr" ||
		st.Cv.CorrectionUntil == nil || st.Cv.NextUploadOn == nil || st.LatestRanking != nil {
		t.Errorf("fresh state = %+v", st)
	}

	if want := time.Now().UTC().AddDate(0, 1, 0).Format("2006-01") + "-01"; st.ResetsOn.Format("2006-01-02") != want {
		t.Errorf("resets_on = %s, want %s", st.ResetsOn.Format("2006-01-02"), want)
	}

	if ast := e.state(admin); ast.Limit != nil || ast.Cv.NextUploadOn != nil || ast.Cv.CorrectionUntil != nil {
		t.Errorf("admin state has a limit %v or CV dates %+v, want none", ast.Limit, ast.Cv)
	}

	e.matches.items = nil
	if got := e.state(u).State; got != httpapi.AIRunStateStateNoMatches {
		t.Errorf("no matches: %s", got)
	}

	e.matches.items = e.items
	e.set.paused = true

	if got := e.state(u).State; got != httpapi.AIRunStateStatePaused {
		t.Errorf("paused: %s", got)
	}

	e.set.paused = false
	e.invoker.run = nil
	e.startOK(u)

	if got := e.state(u); got.State != httpapi.AIRunStateStateRunning || got.LatestRanking == nil ||
		got.LatestRanking.Status != httpapi.AIRunLatestStatusRunning {
		t.Errorf("running: %+v", got)
	}

	_, _ = e.pool.Exec(context.Background(), "UPDATE ai_rankings SET status = 'failed', finished_at = now()")

	if got := e.state(u).State; got != httpapi.AIRunStateStateFailed {
		t.Errorf("failed: %s", got)
	}

	e.invoker.run = e.svc.RunRanking
	e.llm.answers = []fakeAnswer{e.validAnswer()}
	e.startOK(u)

	if got := e.state(u); got.State != httpapi.AIRunStateStateUsed || got.Used != 1 {
		t.Errorf("used: %s (%d)", got.State, got.Used)
	}
}

func TestState_NoAIConfiguredIsUnavailable(t *testing.T) {
	e := newEnv(t)
	u := e.readyUser(fakeGoogleID, false)
	e.set.global.AI.Model = ""

	resp, err := e.svc.GetAIRunState(u.ctx(), httpapi.GetAIRunStateRequestObject{})
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := resp.(httpapi.GetAIRunState503JSONResponse); !ok {
		t.Errorf("= %#v, want 503 unavailable", resp)
	}
}

// --- Ledger (FR-016) and the subject key (FR-017) ---

func TestLedger_RowsKeepTheSubjectKeyAndNeverTheGoogleID(t *testing.T) {
	e := newEnv(t)
	u := e.readyUser(fakeGoogleID, false)
	e.llm.answers = []fakeAnswer{e.validAnswer()}
	e.startOK(u)

	var key []byte
	if err := e.pool.QueryRow(context.Background(), "SELECT subject_key FROM ai_usage").Scan(&key); err != nil {
		t.Fatal(err)
	}

	want := subjectkey.Key("fake-subject-secret", fakeGoogleID)
	if string(key) != string(want) || len(key) != 32 {
		t.Errorf("subject key = %x, want HMAC-SHA256 of google:<id> = %x", key, want)
	}

	var leaked int
	if err := e.pool.QueryRow(
		context.Background(),
		"SELECT count(*) FROM ai_usage WHERE position($1 in convert_from(subject_key, 'LATIN1')) > 0",
		fakeGoogleID,
	).Scan(&leaked); err != nil || leaked != 0 {
		t.Errorf("the Google id appears in the ledger: %d (%v)", leaked, err)
	}

	if string(subjectkey.Key("another-secret", fakeGoogleID)) == string(key) {
		t.Error("the key does not depend on the secret")
	}
}

// The ledger also records a CV reading (a call with no ranking) from the signed-in session.
func TestLedger_ACallWithNoRankingTakesTheKeyFromTheSession(t *testing.T) {
	e := newEnv(t)
	u := e.readyUser(fakeGoogleID, false)

	err := e.svc.Shared().Ledger.Record(u.ctx(), airun.UsageEntry{
		UserID:    u.id,
		Purpose:   airun.PurposeCVRead,
		Model:     modelID,
		Usage:     airun.Usage{InputTokens: 10, OutputTokens: 5, CostUSD: 0.0001},
		Succeeded: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	var key []byte

	var purpose string
	if err = e.pool.QueryRow(context.Background(), "SELECT subject_key, purpose FROM ai_usage").
		Scan(&key, &purpose); err != nil {
		t.Fatal(err)
	}

	if string(key) != string(subjectkey.Key("fake-subject-secret", fakeGoogleID)) || purpose != "cv_read" {
		t.Errorf("row = %x %s", key, purpose)
	}

	// A CV reading never counts toward the monthly run.
	if status, _ := reasonOf(t, e.start(u)); status != http.StatusAccepted {
		t.Errorf("a CV reading used the month's run: %d", status)
	}
}

// The first guard run of a month purges the subject key of earlier months; this month's rows keep theirs.
func TestPurge_ClearsTheKeyFromPastMonthsOnly(t *testing.T) {
	e := newEnv(t)
	u := e.readyUser(fakeGoogleID, false)
	key := subjectkey.Key("fake-subject-secret", fakeGoogleID)

	if _, err := e.pool.Exec(context.Background(),
		"INSERT INTO ai_usage (id, purpose, model, subject_key, created_at, succeeded) "+
			"VALUES (gen_random_uuid(), 'ai_rank', 'm', $1, date_trunc('month', now()) - interval '1 day', true)",
		key); err != nil {
		t.Fatal(err)
	}

	e.llm.answers = []fakeAnswer{e.validAnswer()}
	e.startOK(u)

	if n := e.count("ai_usage WHERE subject_key IS NOT NULL AND created_at < date_trunc('month', now())"); n != 0 {
		t.Errorf("%d past-month rows still carry a subject key", n)
	}

	if n := e.count("ai_usage WHERE subject_key IS NOT NULL AND created_at >= date_trunc('month', now())"); n != 1 {
		t.Errorf("%d current-month rows carry a key, want the 1 that counts toward the allowance", n)
	}

	// The last month's success is no longer anyone's allowance, and this month's still is.
	if _, code := reasonOf(t, e.start(u)); code != "used" {
		t.Errorf("second run = %q, want used", code)
	}
}

// A person whose provider id is unknown cannot be counted, so cannot run (never a loose count).
func TestStart_NoProviderIDIsRefused(t *testing.T) {
	e := newEnv(t)
	u := e.readyUser("", false)

	if status, code := reasonOf(t, e.start(u)); status != http.StatusServiceUnavailable || code != "unavailable" {
		t.Errorf("= %d %q, want 503 unavailable", status, code)
	}
}

// --- Prompt (FR-009, AGENTS.md: no sensitive attributes, job text only as data) ---

func TestPrompt_ProfileAndJobsComeFromAnAllowlist(t *testing.T) {
	country := "CL"
	years := 8
	doc := profile.Document{}
	doc.Seniority = "senior"
	doc.YearsExperience = &years
	doc.Location = &profile.Location{Country: &country, City: "Santiago"}
	doc.Skills = []profile.Skill{{Name: "Go", Years: &years, Level: "expert"}}

	item := jobs.Item{
		ID:      uuid.New(),
		Title:   "Go\x00 Engineer\n",
		Company: "Acme",
		Summary: "x",
		Source:  json.RawMessage(`{"url":"https://secret.example"}`),
	}

	prompt, err := rank.BuildPrompt(doc, []jobs.Item{item}, "es")
	if err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	if err = json.Unmarshal([]byte(prompt), &got); err != nil {
		t.Fatal(err)
	}

	profileMap, ok := got["profile"].(map[string]any)
	if !ok {
		t.Fatal("no profile object in the prompt")
	}

	for k := range profileMap {
		switch k {
		case "seniority", "years_experience", "skills", "country":
		default:
			t.Errorf("profile key %q is outside the allowlist", k)
		}
	}

	for _, banned := range []string{"Santiago", "secret.example"} { // the city, the job's link
		if strings.Contains(prompt, banned) {
			t.Errorf("the prompt contains %q", banned)
		}
	}

	jobList, _ := got["jobs"].([]any)
	if len(jobList) != 1 {
		t.Fatalf("%d jobs in the prompt, want 1", len(jobList))
	}

	job, _ := jobList[0].(map[string]any)
	if job["title"] != "Go Engineer" || got["language"] != "es" {
		t.Errorf("job title %q, language %v: control characters must go", job["title"], got["language"])
	}

	if _, ok := job["url"]; ok {
		t.Error("a job link is in the prompt")
	}
}
