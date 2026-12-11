package rank_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/rank"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const (
	modelID        = "anthropic/claude-haiku-5.5"
	consentVersion = "2026-12-ai-2"
	fakeGoogleID   = "g-1098765"
)

// fakeLLM answers from a queue and keeps every request. Nothing here reaches the network.
type fakeLLM struct {
	mu       sync.Mutex
	answers  []fakeAnswer
	requests []airun.CompletionRequest
	onCall   func() // runs after each call is counted (a test flips a guard between the call and its retry)
}

type fakeAnswer struct {
	json  string
	usage airun.Usage
	err   error
}

// adapterTimeout is the provider adapter's timeout (openrouter.ErrTimeout): a class, not context.DeadlineExceeded.
type adapterTimeout struct{}

type fakeSettings struct {
	mu     sync.Mutex
	paused bool
	global settings.Global
}

type fakeBudget struct{ err error }

type fakeMatches struct {
	items []jobs.Item
	err   error
}

type fakeProfiles struct {
	res profile.Result
	err error
}

// fakeInvoker records the ids; with run set it runs the ranking at once, in the caller's goroutine.
type fakeInvoker struct {
	mu  sync.Mutex
	ids []string
	run func(ctx context.Context, id string) error
	err error
}

// env is one ranking service on a fresh database with every dependency faked.
type env struct {
	t        *testing.T
	pool     *pgxpool.Pool
	q        *store.Queries
	svc      *rank.Service
	llm      *fakeLLM
	set      *fakeSettings
	budget   *fakeBudget
	matches  *fakeMatches
	profiles *fakeProfiles
	invoker  *fakeInvoker
	logs     *bytes.Buffer
	now      time.Time
	items    []jobs.Item
}

// user is a signed-in website user with a Google id.
type user struct {
	id         uuid.UUID
	externalID string
	admin      bool
}

type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (f *fakeLLM) Complete(_ context.Context, req airun.CompletionRequest) (airun.CompletionResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.requests = append(f.requests, req)

	if f.onCall != nil {
		defer f.onCall()
	}

	if len(f.answers) == 0 {
		return airun.CompletionResult{}, fmt.Errorf("fakeLLM: no answer queued")
	}

	a := f.answers[0]
	if len(f.answers) > 1 {
		f.answers = f.answers[1:]
	}

	return airun.CompletionResult{JSON: json.RawMessage(a.json), Usage: a.usage}, a.err
}

func (adapterTimeout) Error() string        { return "openrouter: the call timed out" }
func (adapterTimeout) FailureClass() string { return "timeout" }

func (f *fakeLLM) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.requests)
}

func (f *fakeSettings) Paused(context.Context) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.paused
}

func (f *fakeSettings) ActiveGlobal(context.Context) (settings.Global, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.global, nil
}

func (f *fakeBudget) Check(context.Context) error { return f.err }

func (f *fakeMatches) List(_ context.Context, _ uuid.UUID, q jobs.Query) (jobs.Page, error) {
	if f.err != nil {
		return jobs.Page{}, f.err
	}

	n := len(f.items)
	if q.Limit > 0 && q.Limit < n {
		n = q.Limit
	}

	return jobs.Page{Items: f.items[:n], Total: len(f.items)}, nil
}

func (f *fakeProfiles) Get(context.Context, uuid.UUID) (profile.Result, error) { return f.res, f.err }

func (f *fakeInvoker) Start(ctx context.Context, id string) error {
	f.mu.Lock()
	f.ids = append(f.ids, id)
	f.mu.Unlock()

	if f.err != nil {
		return f.err
	}

	if f.run != nil {
		return f.run(ctx, id)
	}

	return nil
}

func newEnv(t *testing.T) *env {
	t.Helper()

	return newEnvWithPolicy(
		t, limits.NewPolicy(10, 200).WithAIRunsPerMonth(1).WithCVCooldown(30*24*time.Hour, 24*time.Hour),
	)
}

func newEnvWithPolicy(t *testing.T, policy limits.Policy) *env {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), testdb.Migrated(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	if _, err = pool.Exec(context.Background(), "TRUNCATE users, ai_usage CASCADE"); err != nil {
		t.Fatal(err)
	}

	validator, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	e := &env{
		t: t, pool: pool, q: store.New(pool), llm: &fakeLLM{}, budget: &fakeBudget{},
		set: &fakeSettings{global: settings.Global{AI: sampleAI()}}, invoker: &fakeInvoker{}, logs: &bytes.Buffer{},
		profiles: &fakeProfiles{}, now: time.Now(),
	}
	e.items = []jobs.Item{e.item("Backend Engineer"), e.item("Platform Engineer"), e.item("Data Engineer")}
	e.matches = &fakeMatches{items: e.items}

	cfg := &config.Config{AIProviderAPIKey: "fake-provider-key", AISubjectKeySecret: "fake-subject-secret"}
	e.svc = rank.New(rank.Deps{
		Pool:        pool,
		Queries:     e.q,
		LLM:         e.llm,
		Secrets:     secrets.New(cfg, nil),
		Settings:    e.set,
		Budget:      e.budget,
		Matches:     e.matches,
		Profiles:    e.profiles,
		Invoker:     e.invoker,
		Validator:   validator,
		Policy:      policy,
		RankTimeout: time.Second,
		Log:         slog.New(slog.NewJSONHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Now:         func() time.Time { return e.now },
	})
	e.invoker.run = e.svc.RunRanking

	return e
}

func sampleAI() settings.AI {
	return settings.AI{
		Model:            modelID,
		PriceCeilingPerM: settings.AIPrice{Input: 0.10, Output: 0.50},
		Eligibility:      &settings.AIEligibility{MinAccountDays: 7, MinActiveDays: 2},
		NewAccounts:      &settings.AINewAccounts{AgeDays: 30, DailyRuns: 3},
		Models: []settings.AIModel{
			{
				ID:      modelID,
				Maker:   "Anthropic",
				Display: "Claude Haiku",
				Hosts: []settings.AIHost{
					{Slug: "google-vertex", Name: "Google Cloud"},
					{Slug: "amazon-bedrock", Name: "Amazon Web Services"},
				},
				PricePerM:          settings.AIPrice{Input: 0.10, Output: 0.50},
				ConsentTextVersion: consentVersion,
			},
		},
	}
}

func (e *env) item(title string) jobs.Item {
	src := `{"attribution":"via Greenhouse","name":"Greenhouse","retrieved_at":"2026-12-01T00:00:00Z","type":"ats",` +
		`"url":"https://boards.example.test/` + strings.ReplaceAll(strings.ToLower(title), " ", "-") + `"}`

	return jobs.Item{
		ID: uuid.New(), Title: title, Company: "Acme", Summary: "Build things.", Source: json.RawMessage(src),
		Eligibility: "eligible",
	}
}

// addUser is an account that is past the AI run's eligibility gate and cap through a grant, so the tests of the run
// itself need not set a profile and active days up. The gate's own tests use addPlainUser.
func (e *env) addUser(externalID string, admin bool) user {
	e.t.Helper()

	u := e.addPlainUser(externalID, admin, e.now.AddDate(0, 0, -365))
	if _, err := e.pool.Exec(context.Background(), "INSERT INTO ai_grants (user_id) VALUES ($1)", u.id); err != nil {
		e.t.Fatal(err)
	}

	return u
}

// addPlainUser is an account created at createdAt with no grant, no profile and no active days.
func (e *env) addPlainUser(externalID string, admin bool, createdAt time.Time) user {
	e.t.Helper()

	u := user{id: uuid.New(), externalID: externalID, admin: admin}
	if _, err := e.pool.Exec(
		context.Background(),
		"INSERT INTO users (id, cognito_sub, email, status, locale, created_at)"+
			" VALUES ($1, $2, $3, 'active', 'es', $4)",
		u.id,
		"sub-"+u.id.String(),
		u.id.String()+"@example.test",
		createdAt,
	); err != nil {
		e.t.Fatal(err)
	}

	return u
}

func (u user) ctx() context.Context {
	return auth.WithIdentity(context.Background(), auth.Identity{
		UserID: u.id, Subject: "sub-" + u.id.String(), Username: "Google_" + u.externalID, ExternalID: u.externalID,
		Method: auth.MethodSession, Admin: u.admin, Status: auth.StatusActive,
	})
}

func (e *env) consent(u user, version string) {
	e.t.Helper()

	if _, err := e.pool.Exec(
		context.Background(),
		"INSERT INTO consents (id, user_id, purpose, granted, text_version) "+
			"VALUES (gen_random_uuid(), $1, 'ai_run', true, $2)",
		u.id,
		version,
	); err != nil {
		e.t.Fatal(err)
	}
}

// answerAll queues a valid ranking of every item, in order, as the model would give it.
func (e *env) validAnswer() fakeAnswer {
	type it struct {
		JobID      string  `json:"job_id"`
		Reason     string  `json:"reason"`
		Concern    string  `json:"concern"`
		Confidence float64 `json:"confidence"`
	}

	var out struct {
		Items []it `json:"items"`
	}

	for i, item := range e.items {
		concern := ""
		if i == 0 {
			concern = "Salary is not stated."
		}

		out.Items = append(
			out.Items,
			it{JobID: item.ID.String(), Reason: "Fits the profile.", Concern: concern, Confidence: 0.9},
		)
	}

	raw, _ := json.Marshal(out)

	return fakeAnswer{json: string(raw), usage: airun.Usage{InputTokens: 2000, OutputTokens: 400, CostUSD: 0.0004}}
}

// start calls StartAIRun as u and returns the response.
func (e *env) start(u user) httpapi.StartAIRunResponseObject {
	e.t.Helper()

	resp, err := e.svc.StartAIRun(u.ctx(), httpapi.StartAIRunRequestObject{})
	if err != nil {
		e.t.Fatal(err)
	}

	return resp
}

// startOK starts a run that must be accepted and returns its id.
func (e *env) startOK(u user) uuid.UUID {
	e.t.Helper()

	resp := e.start(u)

	ok, is := resp.(httpapi.StartAIRun202JSONResponse)
	if !is {
		e.t.Fatalf("StartAIRun = %#v, want 202", resp)
	}

	return ok.RankingId
}

// reason is the error code a refusing response carries, and its status.
func reasonOf(t *testing.T, resp any) (status int, code string) {
	t.Helper()

	rec := &recorder{header: http.Header{}}

	switch r := resp.(type) {
	case httpapi.StartAIRun403JSONResponse:
		_ = r.VisitStartAIRunResponse(rec)
	case httpapi.StartAIRun409JSONResponse:
		_ = r.VisitStartAIRunResponse(rec)
	case httpapi.StartAIRun503JSONResponse:
		_ = r.VisitStartAIRunResponse(rec)
	case httpapi.StartAIRun202JSONResponse:
		return http.StatusAccepted, ""
	default:
		t.Fatalf("unexpected response %#v", resp)
	}

	var body struct {
		Error struct{ Code string }
	}

	_ = json.Unmarshal(rec.body.Bytes(), &body)

	return rec.status, body.Error.Code
}

func (r *recorder) Header() http.Header { return r.header }

func (r *recorder) WriteHeader(code int) { r.status = code }

func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }

func (e *env) spent() float64 {
	e.t.Helper()

	v, err := e.q.AiSpendThisMonth(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}

	return v
}

func (e *env) ranking(id uuid.UUID) store.AiRanking {
	e.t.Helper()

	row, err := e.q.GetAIRankingByID(context.Background(), pgUUID(id))
	if err != nil {
		e.t.Fatal(err)
	}

	return row
}

func (e *env) usageRows() (total, succeeded int) {
	e.t.Helper()

	if err := e.pool.QueryRow(context.Background(),
		"SELECT count(*), count(*) FILTER (WHERE succeeded) FROM ai_usage").Scan(&total, &succeeded); err != nil {
		e.t.Fatal(err)
	}

	return total, succeeded
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }
