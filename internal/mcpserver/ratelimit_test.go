package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/applykit"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/ratelimit"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// leakedID is the id the leaky store's error text quotes.
const leakedID = "6f1c2f0e-0b0e-4c53-9d5e-3c6f0d1d9a11"

var limitsNow = time.Date(2026, time.June, 15, 10, 20, 30, 0, time.UTC)

// limitJobs answers the jobs the test sets, counting the calls that reached it.
type limitJobs struct {
	items  []jobs.Item
	cursor string
	calls  atomic.Int32
}

// callerVerifier signs in a token as its identity: the bearer "other" is the user's second token, any other bearer the
// first.
type callerVerifier struct{ id, other auth.Identity }

// limitKit answers the first job of the fake as the kit of any job id.
type limitKit struct{ jobs *limitJobs }

// failingCounters is a counter store that is down.
type failingCounters struct{}

// leakyCounters is a counter store whose error text quotes an id, the way a Postgres foreign key error does.
type leakyCounters struct{}

// failingJobsCounter counts the tool calls for real and fails on the jobs counter only.
type failingJobsCounter struct{ real *store.Queries }

type limitRig struct {
	t          *testing.T
	pool       *pgxpool.Pool
	jobs       *limitJobs
	now        time.Time
	session    *mcp.ClientSession
	other      *mcp.ClientSession // the same user's second token
	user       uuid.UUID
	token      uuid.UUID
	otherToken uuid.UUID
	admins     atomic.Int32 // how many times the admin check ran
}

// limitOptions picks who the caller is and what the limits are.
type limitOptions struct {
	oauthAdmin bool                                   // an OAuth connection of an admin: Config.IsAdmin says true
	calls      int                                    // MCP_CALLS_PER_HOUR; 0 is 60
	jobs       int                                    // MCP_JOBS_PER_DAY; 0 is 500
	userCalls  int                                    // MCP_CALLS_PER_HOUR_PER_USER; 0 is the per-token value
	userJobs   int                                    // MCP_JOBS_PER_DAY_PER_USER; 0 is the per-token value
	counters   func(*store.Queries) ratelimit.Querier // the counter store; nil is the real one
}

func (f *limitJobs) List(context.Context, uuid.UUID, jobs.Query) (jobs.Page, error) {
	f.calls.Add(1)

	return jobs.Page{Items: f.items, Total: 1000, NextCursor: f.cursor}, nil
}

func (f *limitJobs) Get(context.Context, uuid.UUID, uuid.UUID, string) (jobs.Item, error) {
	f.calls.Add(1)

	return f.items[0], nil
}

func (f *limitJobs) SetStatus(context.Context, uuid.UUID, uuid.UUID, string, *string) error {
	return nil
}

func (k limitKit) Get(context.Context, uuid.UUID, uuid.UUID, string, string) (applykit.Kit, error) {
	return applykit.Kit{Job: k.jobs.items[0]}, nil
}

func (l leakyCounters) TakeRatePair(context.Context, store.TakeRatePairParams) (store.TakeRatePairRow, error) {
	return store.TakeRatePairRow{}, l.err()
}

func (leakyCounters) TakeRate(context.Context, store.TakeRateParams) (int32, error) {
	return 0, leakyCounters{}.err()
}

func (leakyCounters) err() error {
	return errors.New(`insert on table "rate_counters" violates foreign key constraint: Key (user_id)=(` + leakedID +
		`) is not present in table "users"`)
}

func (c callerVerifier) Verify(_ context.Context, bearer string) (auth.Identity, error) {
	if bearer == "other" {
		return c.other, nil
	}

	return c.id, nil
}

func (failingCounters) TakeRate(context.Context, store.TakeRateParams) (int32, error) {
	return 0, errors.New("the store is down")
}

func (failingCounters) TakeRatePair(context.Context, store.TakeRatePairParams) (store.TakeRatePairRow, error) {
	return store.TakeRatePairRow{}, errors.New("the store is down")
}

func (f failingJobsCounter) TakeRatePair(
	ctx context.Context,
	a store.TakeRatePairParams,
) (store.TakeRatePairRow, error) {
	if a.TokenKind == "mcp_jobs" {
		return store.TakeRatePairRow{}, errors.New("the store is down")
	}

	return f.real.TakeRatePair(ctx, a)
}

func (f failingJobsCounter) TakeRate(ctx context.Context, a store.TakeRateParams) (int32, error) {
	if a.Kind == "mcp_jobs" {
		return 0, errors.New("the store is down")
	}

	return f.real.TakeRate(ctx, a)
}

// newLimitRig serves the tools over fake jobs with the real limiter and a real Postgres counter; the caller is one
// token whose owner is a real user, and the clock is the rig's.
func newLimitRig(t *testing.T, o limitOptions) *limitRig {
	t.Helper()

	pool := toolsPool(t)

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	r := &limitRig{t: t, pool: pool, jobs: &limitJobs{}, now: limitsNow, user: uuid.New(), token: uuid.New()}
	if _, err = pool.Exec(context.Background(),
		`INSERT INTO users (id, email) VALUES ($1, $2)`, r.user, r.user.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}

	var counters ratelimit.Querier = store.New(pool)
	if o.counters != nil {
		counters = o.counters(store.New(pool))
	}

	calls, perDay := cmp0(o.calls, 60), cmp0(o.jobs, 500)
	services := &Services{
		Jobs: r.jobs, Kit: limitKit{r.jobs}, Schemas: v,
		Limiter: ratelimit.New(counters, func() time.Time { return r.now }),
		Limits: limits.NewPolicy(10, 200).WithRateLimits(120, calls, perDay).
			WithUserMCPLimits(cmp0(o.userCalls, calls), cmp0(o.userJobs, perDay)),
	}
	id := auth.Identity{
		UserID:  r.user,
		TokenID: r.token,
		Method:  auth.MethodPersonalToken,
		Status:  auth.StatusActive,
		OAuth:   o.oauthAdmin,
	}
	other := id // the same user's second token
	other.TokenID = uuid.New()
	// What AdminOnOAuth does for a personal token: false. An OAuth connection of an admin: true.
	isAdmin := func(_ context.Context, id auth.Identity) bool {
		r.admins.Add(1)

		return id.OAuth && o.oauthAdmin
	}

	srv := httptest.NewServer(Authenticate("aws", callerVerifier{id, other}, New(Config{
		Name: "t", Version: "0", Services: services, IsAdmin: isAdmin,
	})))
	t.Cleanup(srv.Close)

	r.session = connectAs(t, srv.URL, "any")
	r.other = connectAs(t, srv.URL, "other")
	r.otherToken = other.TokenID

	return r
}

func cmp0(v, fallback int) int {
	if v == 0 {
		return fallback
	}

	return v
}

// setJobs makes the fake answer n jobs, titled in order, each with a complete source.
func (r *limitRig) setJobs(n int) {
	r.jobs.items = make([]jobs.Item, n)
	for i := range r.jobs.items {
		r.jobs.items[i] = limitJob(fmt.Sprintf("job %03d", i), "ats")
	}
}

func limitJob(title, sourceType string) jobs.Item {
	src := `{"name":"Greenhouse","type":"` + sourceType + `","url":"https://example.test/1",` +
		`"attribution":"Posted on Acme's Greenhouse job board","retrieved_at":"2026-12-05T10:00:00Z"}`

	return jobs.Item{ID: uuid.New(), Title: title, Source: json.RawMessage(src)}
}

func (r *limitRig) call(tool string, args any) *mcp.CallToolResult {
	r.t.Helper()

	return callTool(r.t, r.session, tool, args)
}

// titles of the jobs a list_new_jobs answer holds.
func (r *limitRig) listTitles(res *mcp.CallToolResult) []string {
	r.t.Helper()

	var list []map[string]any
	if res.IsError || json.Unmarshal([]byte(texts(res)[0]), &list) != nil {
		r.t.Fatalf("list_new_jobs did not answer a list: %v", texts(res))
	}

	out := make([]string, len(list))
	for i, j := range list {
		out[i] = str(j["title"])
	}

	return out
}

func (r *limitRig) counted(kind string) (n int) {
	r.t.Helper()

	if err := r.pool.QueryRow(
		context.Background(),
		`SELECT COALESCE(SUM(count), 0) FROM rate_counters WHERE kind = $1 AND subject = $2`,
		kind,
		r.token,
	).Scan(&n); err != nil {
		r.t.Fatal(err)
	}

	return n
}

// userCounted is what the user's own counter of a kind holds, summed over its tokens: the account's budget used.
func (r *limitRig) userCounted(kind string) (n int) {
	r.t.Helper()

	if err := r.pool.QueryRow(
		context.Background(),
		`SELECT COALESCE(SUM(count), 0) FROM rate_counters WHERE kind = $1 AND subject = $2`,
		kind,
		r.user,
	).Scan(&n); err != nil {
		r.t.Fatal(err)
	}

	return n
}

func wantRateLimited(t *testing.T, res *mcp.CallToolResult, what string) {
	t.Helper()

	got := strings.Join(texts(res), " ")
	if !res.IsError || !strings.HasPrefix(got, "rate_limited: ") || !strings.Contains(got, "Try again in ") {
		t.Fatalf("%s: got IsError=%v %q, want the rate_limited tool error with a wait", what, res.IsError, got)
	}

	sc, _ := res.StructuredContent.(map[string]any)
	if e := obj(sc["error"]); str(e["code"]) != "rate_limited" || str(e["message"]) == "" {
		t.Errorf(
			"%s: structured content %v, want the error.v1 object with code rate_limited",
			what,
			res.StructuredContent,
		)
	}
}

// Limit hit then reset: calls 1..3 answer, call 4 is the rate_limited tool error, the next clock hour answers again.
func TestRateLimit_AnOrdinaryTokenIsRefusedPastItsCallsAndAllowedNextHour(t *testing.T) {
	r := newLimitRig(t, limitOptions{calls: 3})

	for i := 1; i <= 3; i++ {
		if res := r.call(ToolListNewJobs, nil); res.IsError {
			t.Fatalf("call %d: %v, want an answer", i, texts(res))
		}
	}

	wantRateLimited(t, r.call(ToolListNewJobs, nil), "call 4")

	if got := r.jobs.calls.Load(); got != 3 {
		t.Errorf("the tool ran %d times, want 3: a refused call must not run it", got)
	}

	r.now = time.Date(2026, time.June, 15, 11, 0, 0, 0, time.UTC)

	if res := r.call(ToolListNewJobs, nil); res.IsError {
		t.Errorf("the next hour: %v, want an answer", texts(res))
	}
}

// Admin exempt: an admin's OAuth connection is not counted.
func TestRateLimit_AnAdminsOAuthConnectionIsNotLimited(t *testing.T) {
	r := newLimitRig(t, limitOptions{calls: 3, jobs: 5, oauthAdmin: true})
	r.setJobs(4)

	for i := 1; i <= 10; i++ {
		if res := r.call(ToolListNewJobs, nil); res.IsError || len(r.listTitles(res)) != 4 {
			t.Fatalf("admin call %d: %v, want all 4 jobs", i, texts(res))
		}
	}

	if got := r.counted("mcp_calls") + r.counted("mcp_jobs"); got != 0 {
		t.Errorf("%d units counted for an admin, want none", got)
	}
}

// PAT limited: a personal token is never admin, so it is limited (the false IsAdmin of AdminOnOAuth for a token).
func TestRateLimit_APersonalTokenIsLimitedEvenWhenItsOwnerIsAnAdmin(t *testing.T) {
	r := newLimitRig(t, limitOptions{calls: 2}) // the stand-in IsAdmin answers false for a token, as AdminOnOAuth does

	r.call(ToolListNewJobs, nil)
	r.call(ToolListNewJobs, nil)

	wantRateLimited(t, r.call(ToolListNewJobs, nil), "call 3 of a personal token")
}

// US2: 480 jobs used, a 50-job answer is cut to the first 20 in order, the next call is refused, the next UTC day gives
// jobs again.
func TestRateLimit_AnAnswerThatCrossesTheDailyJobsIsCutAndThenRefused(t *testing.T) {
	r := newLimitRig(t, limitOptions{})
	r.setJobs(480)

	if got := len(r.listTitles(r.call(ToolListNewJobs, nil))); got != 480 {
		t.Fatalf("first answer holds %d jobs, want 480", got)
	}

	r.setJobs(50)

	res := r.call(ToolListNewJobs, nil)
	titles := r.listTitles(res)

	want := make([]string, 20)
	for i := range want {
		want[i] = fmt.Sprintf("job %03d", i)
	}

	if !slices.Equal(titles, want) {
		t.Fatalf(
			"crossing answer = %d jobs %v..., want the first 20 in their order",
			len(titles),
			titles[:min(3, len(titles))],
		)
	}

	if all := strings.Join(texts(res), " "); !strings.Contains(all, "cut to 20 of its 50 jobs") {
		t.Errorf("the cut answer carries no note saying so: %v", texts(res)[1:])
	}

	wantRateLimited(t, r.call(ToolListNewJobs, nil), "the call after the cap")

	r.now = time.Date(2026, time.June, 16, 0, 0, 5, 0, time.UTC)

	if got := len(r.listTitles(r.call(ToolListNewJobs, nil))); got != 50 {
		t.Errorf("the next UTC day answered %d jobs, want 50", got)
	}
}

// A page that is cut keeps its order and total, and gives no cursor that would skip the cut jobs.
func TestRateLimit_ACutSearchPageKeepsItsTotalAndDropsItsCursor(t *testing.T) {
	r := newLimitRig(t, limitOptions{jobs: 5})
	r.setJobs(8)
	r.jobs.cursor = "next-page"

	var page map[string]any
	if err := json.Unmarshal([]byte(texts(r.call(ToolSearchJobs, map[string]any{}))[0]), &page); err != nil {
		t.Fatal(err)
	}

	if got := len(arr(page["jobs"])); got != 5 {
		t.Errorf("search page holds %d jobs, want 5", got)
	}

	if page["total"] != float64(1000) || page["next_cursor"] != nil {
		t.Errorf("total %v and next_cursor %v, want the total kept and no cursor", page["total"], page["next_cursor"])
	}
}

// A call refused for the call limit does not run the tool, so it adds no jobs.
func TestRateLimit_ACallRefusedForTheCallLimitAddsNoJobs(t *testing.T) {
	r := newLimitRig(t, limitOptions{calls: 1})
	r.setJobs(5)

	r.call(ToolListNewJobs, nil)
	wantRateLimited(t, r.call(ToolListNewJobs, nil), "second call")

	if got := r.counted("mcp_jobs"); got != 5 {
		t.Errorf("%d jobs counted, want 5: the refused call must add none", got)
	}
}

// The user's own added jobs and answers with no job take nothing from the day.
func TestRateLimit_OwnAddedJobsAndEmptyAnswersAreNotCounted(t *testing.T) {
	r := newLimitRig(t, limitOptions{jobs: 5})
	r.jobs.items = []jobs.Item{limitJob("mine", "user_added"), limitJob("mine too", "user_added")}

	if got := len(r.listTitles(r.call(ToolListNewJobs, nil))); got != 2 {
		t.Fatalf("answered %d jobs, want the 2 added ones", got)
	}

	r.jobs.items = nil
	r.call(ToolListNewJobs, nil)

	if got := r.counted("mcp_jobs"); got != 0 {
		t.Errorf("%d jobs counted, want none", got)
	}
}

// get_job counts as one job.
func TestRateLimit_AGetJobCountsOneJobAndIsRefusedAtTheCap(t *testing.T) {
	r := newLimitRig(t, limitOptions{jobs: 1})
	r.setJobs(1)

	args := map[string]any{"id": uuid.NewString()}
	if res := r.call(ToolGetJob, args); res.IsError {
		t.Fatalf("first get_job: %v", texts(res))
	}

	wantRateLimited(t, r.call(ToolGetJob, args), "second get_job")
}

// The tool error holds no request value.
func TestRateLimit_TheRefusalHoldsNothingFromTheRequest(t *testing.T) {
	r := newLimitRig(t, limitOptions{calls: 1})
	r.call(ToolSearchJobs, map[string]any{"q": "first"})

	res := r.call(ToolSearchJobs, map[string]any{"q": "SECRET-SEARCH-WORDS"})
	wantRateLimited(t, res, "second call")

	if all := strings.Join(
		texts(res),
		" ",
	) + fmt.Sprint(
		res.StructuredContent,
	); strings.Contains(
		all,
		"SECRET-SEARCH-WORDS",
	) {
		t.Errorf("the refusal repeats the request: %s", all)
	}
}

// NFR-003: a counter store that is down never lets a call through.
func TestRateLimit_AStoreErrorRefusesTheCall(t *testing.T) {
	r := newLimitRig(t, limitOptions{counters: func(*store.Queries) ratelimit.Querier { return failingCounters{} }})
	r.setJobs(3)

	res := r.call(ToolListNewJobs, nil)
	if !res.IsError || strings.Join(texts(res), " ") != genericMessage {
		t.Errorf("got IsError=%v %v, want the generic tool error", res.IsError, texts(res))
	}

	if got := r.jobs.calls.Load(); got != 0 {
		t.Errorf("the tool ran %d times with the store down, want 0", got)
	}
}

// NFR-003: when only the jobs counter fails, the answer is not sent with its jobs uncounted.
func TestRateLimit_AJobsCounterErrorRefusesTheAnswer(t *testing.T) {
	r := newLimitRig(
		t,
		limitOptions{counters: func(q *store.Queries) ratelimit.Querier { return failingJobsCounter{q} }},
	)
	r.setJobs(3)

	res := r.call(ToolListNewJobs, nil)
	if !res.IsError || strings.Join(texts(res), " ") != genericMessage {
		t.Errorf("got IsError=%v %v, want the generic tool error and no jobs", res.IsError, texts(res))
	}
}

// Every tool is either counted for the shared jobs it returns or is listed here as one that returns none, so a new
// job-returning tool fails this test until someone decides which it is.
func TestRateLimit_EveryToolIsListedAsCountedOrNot(t *testing.T) {
	counted := map[string]bool{
		ToolSetProfile: false, ToolSetPreferences: false, ToolGetProfile: false, ToolListNewJobs: true,
		ToolSearchJobs: true, ToolGetJob: true, ToolUpdateJobStatus: false,
		ToolGetApplyKit: true, ToolReportJob: false,
		ToolAddJob: false, // answers the user's own added job
	}

	for _, name := range ToolNames() {
		want, listed := counted[name]
		if !listed {
			t.Errorf(
				"tool %q is not listed in this test: decide whether it returns shared jobs and add it to jobTools",
				name,
			)
		}

		if jobTools[name] != want {
			t.Errorf("jobTools[%q] = %v, want %v", name, jobTools[name], want)
		}
	}

	if len(counted) != len(ToolNames()) {
		t.Errorf("the test lists %d tools, the server has %d", len(counted), len(ToolNames()))
	}
}

// A prompt that builds the kit of one job counts like get_apply_kit: one call, one job.
func (r *limitRig) draft() error {
	r.t.Helper()

	_, err := r.session.GetPrompt(context.Background(), &mcp.GetPromptParams{
		Name: PromptDraftApplication, Arguments: map[string]string{"job_id": uuid.NewString()},
	})

	return err
}

func wantPromptRateLimited(t *testing.T, err error, what string) {
	t.Helper()

	if err == nil || !strings.Contains(err.Error(), "rate_limited: ") ||
		!strings.Contains(err.Error(), "Try again in ") {
		t.Fatalf("%s: got %v, want the rate_limited refusal with a wait", what, err)
	}
}

func TestRateLimit_DraftApplicationCountsACallAndIsRefusedAtTheLimit(t *testing.T) {
	r := newLimitRig(t, limitOptions{calls: 2})
	r.setJobs(1)

	if err := r.draft(); err != nil {
		t.Fatalf("first prompt: %v", err)
	}

	if res := r.call(ToolListNewJobs, nil); res.IsError { // a tool call and a prompt share the token's hour
		t.Fatalf("tool call: %v", texts(res))
	}

	wantPromptRateLimited(t, r.draft(), "third use of the token's hour")

	if got := r.counted("mcp_calls"); got != 2 {
		t.Errorf("%d calls counted, want 2: a refused prompt must add none", got)
	}
}

func TestRateLimit_DraftApplicationCountsOneJobAndIsRefusedAtTheCap(t *testing.T) {
	r := newLimitRig(t, limitOptions{jobs: 1})
	r.setJobs(1)

	if err := r.draft(); err != nil {
		t.Fatalf("first prompt: %v", err)
	}

	wantPromptRateLimited(t, r.draft(), "second prompt past the day's jobs")

	if got := r.counted("mcp_jobs"); got != 1 {
		t.Errorf("%d jobs counted, want 1", got)
	}
}

func TestRateLimit_DraftApplicationOfAnOAuthAdminIsNotLimited(t *testing.T) {
	r := newLimitRig(t, limitOptions{calls: 1, jobs: 1, oauthAdmin: true})
	r.setJobs(1)

	for i := 1; i <= 3; i++ {
		if err := r.draft(); err != nil {
			t.Fatalf("admin prompt %d: %v", i, err)
		}
	}

	if got := r.counted("mcp_calls") + r.counted("mcp_jobs"); got != 0 {
		t.Errorf("%d units counted for an admin, want none", got)
	}
}

func TestRateLimit_DraftApplicationFailsClosedWhenTheStoreIsDown(t *testing.T) {
	r := newLimitRig(t, limitOptions{counters: func(*store.Queries) ratelimit.Querier { return failingCounters{} }})
	r.setJobs(1)

	if err := r.draft(); err == nil {
		t.Fatal("the prompt answered with the counter store down")
	}
}

// NFR: the log holds neither the id a store error quotes nor the error text.
func TestRateLimit_AStoreErrorLogsNoQuotedID(t *testing.T) {
	logs := captureLogs(t)
	r := newLimitRig(t, limitOptions{counters: func(*store.Queries) ratelimit.Querier { return leakyCounters{} }})
	r.setJobs(1)

	r.call(ToolListNewJobs, nil)

	var logged int

	for _, line := range logs() {
		if msg := fmt.Sprint(line); strings.Contains(msg, "rate limit") {
			logged++

			if strings.Contains(msg, leakedID) {
				t.Errorf("the log line quotes the id: %s", msg)
			}
		}
	}

	if logged == 0 {
		t.Error("no rate limit log line was written, so the test proves nothing")
	}
}

// One admin read per request: the per-request check in wrap is the one the tool call reuses.
func TestRateLimit_AToolCallReadsTheAdminCheckOnce(t *testing.T) {
	for _, admin := range []bool{false, true} {
		r := newLimitRig(t, limitOptions{oauthAdmin: admin})
		r.admins.Store(0) // the connect handshake is not a tool call

		if res := r.call(ToolListNewJobs, nil); res.IsError {
			t.Fatalf("admin=%v: %v", admin, texts(res))
		}

		if got := r.admins.Load(); got != 1 {
			t.Errorf("admin=%v: the admin check ran %d times for one tool call, want 1", admin, got)
		}
	}
}

// Per-user caps (a): two tokens of one user together hit the account's call cap, each far under its own.
func TestRateLimit_TwoTokensOfOneUserShareTheAccountCallCap(t *testing.T) {
	r := newLimitRig(t, limitOptions{calls: 100, userCalls: 4})

	for i := 1; i <= 2; i++ {
		for _, s := range []*mcp.ClientSession{r.session, r.other} {
			if res := callTool(t, s, ToolListNewJobs, nil); res.IsError {
				t.Fatalf("call %d: %v, want an answer", i, texts(res))
			}
		}
	}

	res := callTool(t, r.other, ToolListNewJobs, nil)
	wantRateLimited(t, res, "fifth call of the account")

	if got := strings.Join(texts(res), " "); !strings.Contains(got, "4 tool calls per hour on this account") {
		t.Errorf("the refusal %q does not name the account limit", got)
	}

	if a, b := r.counted("mcp_calls"), r.userCounted("mcp_user_calls"); a != 2 || b != 4 {
		t.Errorf("token A counted %d, the account %d, want 2 and 4: a refused call adds nothing", a, b)
	}
}

// The token's own cap still holds under the account's, and says it is the token's.
func TestRateLimit_TheTokenCapStillAppliesUnderTheAccountCap(t *testing.T) {
	r := newLimitRig(t, limitOptions{calls: 1, userCalls: 100})

	r.call(ToolListNewJobs, nil)

	res := r.call(ToolListNewJobs, nil)
	wantRateLimited(t, res, "second call of one token")

	if got := strings.Join(texts(res), " "); !strings.Contains(got, "1 tool calls per hour on this token") {
		t.Errorf("the refusal %q does not name the token limit", got)
	}

	if res := callTool(t, r.other, ToolListNewJobs, nil); res.IsError { // the other token is untouched
		t.Errorf("the second token: %v, want an answer", texts(res))
	}

	if got := r.userCounted("mcp_user_calls"); got != 2 {
		t.Errorf("the account counted %d calls, want 2: the refused one must not burn it", got)
	}
}

// Per-user caps (b): token A takes 300 jobs, token B's answer of 300 is cut to the 200 left, then B is refused.
func TestRateLimit_TheJobsCutWorksAcrossTheTokensOfOneUser(t *testing.T) {
	r := newLimitRig(t, limitOptions{jobs: 1000, userJobs: 500})
	r.setJobs(300)

	if got := len(r.listTitles(r.call(ToolListNewJobs, nil))); got != 300 {
		t.Fatalf("token A got %d jobs, want 300", got)
	}

	res := callTool(t, r.other, ToolListNewJobs, nil)
	if got := len(r.listTitles(res)); got != 200 {
		t.Fatalf("token B got %d jobs, want the 200 left", got)
	}

	if all := strings.Join(texts(res), " "); !strings.Contains(all, "cut to 200 of its 300 jobs") ||
		!strings.Contains(all, "500 returned per day on this account") {
		t.Errorf("the cut note does not say what was cut and by which limit: %v", texts(res)[1:])
	}

	wantRateLimited(t, callTool(t, r.other, ToolListNewJobs, nil), "token B after the account's day")
	wantRateLimited(t, r.call(ToolListNewJobs, nil), "token A after the account's day")

	if got := r.userCounted("mcp_user_jobs"); got != 500 {
		t.Errorf("the account counted %d jobs, want exactly 500", got)
	}
}

// When both budgets apply, the smaller remainder governs, and the other budget is charged only what was granted.
func TestRateLimit_TheSmallerRemainderGovernsTheCut(t *testing.T) {
	r := newLimitRig(t, limitOptions{jobs: 100, userJobs: 1000})
	r.setJobs(150)

	res := r.call(ToolListNewJobs, nil)
	if got := len(r.listTitles(res)); got != 100 || !strings.Contains(strings.Join(texts(res), " "), "on this token") {
		t.Fatalf("got %d jobs, want 100 and a note naming the token", got)
	}

	if got := r.userCounted("mcp_user_jobs"); got != 100 {
		t.Errorf("the account counted %d jobs, want 100: only what was granted", got)
	}
}

// Per-user caps (c): an OAuth admin is exempt from the account caps too, counted nowhere.
func TestRateLimit_AnAdminsOAuthConnectionIsNotLimitedByTheAccountCaps(t *testing.T) {
	r := newLimitRig(t, limitOptions{calls: 100, userCalls: 2, jobs: 1000, userJobs: 3, oauthAdmin: true})
	r.setJobs(4)

	for i := 1; i <= 5; i++ {
		if res := r.call(ToolListNewJobs, nil); res.IsError || len(r.listTitles(res)) != 4 {
			t.Fatalf("admin call %d: %v, want all 4 jobs", i, texts(res))
		}
	}

	if got := r.userCounted("mcp_user_calls") + r.userCounted("mcp_user_jobs"); got != 0 {
		t.Errorf("%d units counted on the account of an admin's connection, want none", got)
	}
}

// Per-user caps (c): a personal token is never admin, so it is under the account caps even when its owner is an admin.
func TestRateLimit_APersonalTokenIsLimitedByTheAccountCapEvenForAnAdminsOwner(t *testing.T) {
	r := newLimitRig(t, limitOptions{calls: 100, userCalls: 2})

	r.call(ToolListNewJobs, nil)
	r.call(ToolListNewJobs, nil)

	wantRateLimited(t, r.call(ToolListNewJobs, nil), "third call of a personal token under the account cap")
}

// The prompt is under the account's caps like the tool: a prompt and a tool call share the account's hour.
func TestRateLimit_DraftApplicationCountsOnTheAccountToo(t *testing.T) {
	r := newLimitRig(t, limitOptions{calls: 100, userCalls: 1})
	r.setJobs(1)

	if err := r.draft(); err != nil {
		t.Fatalf("first prompt: %v", err)
	}

	wantRateLimited(t, callTool(t, r.other, ToolListNewJobs, nil), "a tool call on the second token")
}
