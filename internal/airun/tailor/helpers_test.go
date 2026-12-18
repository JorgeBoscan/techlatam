package tailor_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/rank"
	"github.com/JorgeBoscan/techlatam/internal/airun/tailor"
	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/jobs"
	"github.com/JorgeBoscan/techlatam/internal/limits"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/testdb"
)

const (
	modelID        = "openai/gpt-6-luna"
	aiVersion      = "2026-12-ai-2"
	tailorVersion  = "2026-12-tailor-1"
	jobTitleMarker = "Staff Backend Engineer JOBTITLEMARK"
	jobSummaryText = "JOBSUMMARYMARK is the third-party description of the posting."
	// tailoredMarker is in the tailored text only, never in the stored CV: a leak of the tailored content finds it.
	tailoredMarker = "TAILORMARK7Q"
)

// untraceableAnswer keeps nothing the CV has: it is invalid for the trace-back check.
const untraceableAnswer = `{"summary": {"text": "", "origin": "", "unsupported": false},
  "roles": [{"origin": "roles[9]", "bullets": []}], "education": [], "certifications": [], "changes": [],
  "uncovered_requirements": []}`

// notTheSchema is not an answer of the contract.
const notTheSchema = `{"hello": "world"}`

// fakeLLM answers from a queue and keeps every request. Nothing here reaches the network.
type fakeLLM struct {
	mu       sync.Mutex
	answers  []string
	requests []airun.CompletionRequest
	delay    time.Duration
}

type fakeSettings struct {
	mu     sync.Mutex
	paused bool
	global settings.Global
}

type fakeBudget struct{ err error }

// fakeJobs serves the jobs the test registers: shared ones to everybody, added ones to their owner only.
type fakeJobs struct {
	shared map[uuid.UUID]jobs.Item
	added  map[uuid.UUID]struct {
		owner uuid.UUID
		item  jobs.Item
	}
}

type user struct {
	id    uuid.UUID
	ext   string
	admin bool
}

// env is the tailoring service behind the real router on a migrated database, every dependency faked.
type env struct {
	t       *testing.T
	pool    *pgxpool.Pool
	q       *store.Queries
	llm     *fakeLLM
	set     *fakeSettings
	budget  *fakeBudget
	jobs    *fakeJobs
	svc     *tailor.Service
	handler http.Handler
	logs    *bytes.Buffer
	current user
}

func (f *fakeLLM) Complete(_ context.Context, req airun.CompletionRequest) (airun.CompletionResult, error) {
	f.mu.Lock()
	f.requests = append(f.requests, req)

	var answer string
	if len(f.answers) > 0 {
		answer = f.answers[0]
		if len(f.answers) > 1 {
			f.answers = f.answers[1:]
		}
	}

	delay := f.delay
	f.mu.Unlock()

	time.Sleep(delay)

	return airun.CompletionResult{
		JSON:  json.RawMessage(answer),
		Usage: airun.Usage{InputTokens: 900, OutputTokens: 300, CostUSD: 0.0002},
	}, nil
}

func (f *fakeLLM) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.requests)
}

func (f *fakeLLM) queue(answers ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.answers = answers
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

func (f *fakeJobs) UnrankedAdded(_ context.Context, user, id uuid.UUID) (jobs.Item, error) {
	if a, ok := f.added[id]; ok && a.owner == user {
		return a.item, nil
	}

	return jobs.Item{}, jobs.ErrNotFound
}

func (f *fakeJobs) Get(_ context.Context, _, id uuid.UUID, _ string) (jobs.Item, error) {
	if it, ok := f.shared[id]; ok {
		return it, nil
	}

	return jobs.Item{}, jobs.ErrNotFound
}

func newEnv(t *testing.T) *env {
	t.Helper()

	pool, err := pgxpool.New(context.Background(), testdb.Migrated(t))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	if _, err = pool.Exec(context.Background(), "TRUNCATE users, ai_usage, jobs, added_jobs CASCADE"); err != nil {
		t.Fatal(err)
	}

	validator, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	answerSchema, err := tailor.AnswerSchema()
	if err != nil {
		t.Fatal(err)
	}

	e := &env{
		t: t, pool: pool, q: store.New(pool), llm: &fakeLLM{}, budget: &fakeBudget{}, logs: &bytes.Buffer{},
		set: &fakeSettings{global: settings.Global{AI: sampleAI(tailorVersion)}},
		jobs: &fakeJobs{shared: map[uuid.UUID]jobs.Item{}, added: map[uuid.UUID]struct {
			owner uuid.UUID
			item  jobs.Item
		}{}},
	}

	logger := slog.New(slog.NewJSONHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	old := slog.Default()

	slog.SetDefault(logger)
	t.Cleanup(func() { slog.SetDefault(old) })

	policy := limits.NewPolicy(10, 200).WithAIRunsPerMonth(1).WithTailoringsPerMonth(3)
	ranker := rank.New(rank.Deps{
		Pool: pool, Queries: e.q, LLM: e.llm, Secrets: secrets.New(&config.Config{
			AIProviderAPIKey: "fake-provider-key", AISubjectKeySecret: "fake-subject-secret",
		}, nil),
		Settings: e.set, Budget: e.budget, Validator: validator, Policy: policy, RankTimeout: time.Second, Log: logger,
	})

	e.svc = &tailor.Service{
		Shared: ranker.Shared(), Jobs: e.jobs, Used: ranker, Queries: e.q, Pool: pool, Policy: policy,
		Validator: validator, AnswerSchema: answerSchema, Log: logger, Now: time.Now,
		Total: 20 * time.Second, MinRetry: 100 * time.Millisecond, Attempt: 10 * time.Second,
	}

	authn := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := e.current
			id := auth.Identity{
				UserID: u.id, Subject: "sub-" + u.id.String(), Username: "Google_" + u.ext, ExternalID: u.ext,
				Method: auth.MethodSession, Admin: u.admin, Status: auth.StatusActive,
			}
			next.ServeHTTP(w, r.WithContext(auth.WithIdentity(r.Context(), id)))
		})
	}

	e.handler, _ = httpapi.NewHandler(httpapi.NewServer(nil, httpapi.WithTailor(e.svc)), authn)

	return e
}

func sampleAI(version string) settings.AI {
	return settings.AI{
		Model:            modelID,
		PriceCeilingPerM: settings.AIPrice{Input: 0.10, Output: 0.50},
		Models: []settings.AIModel{{
			ID: modelID, Maker: "OpenAI", Display: "GPT Luna",
			Hosts:     []settings.AIHost{{Slug: "openai", Name: "OpenAI"}, {Slug: "azure", Name: "Microsoft Azure"}},
			PricePerM: settings.AIPrice{Input: 0.10, Output: 0.50}, ConsentTextVersion: aiVersion,
			TailoringConsentTextVersion: version,
		}},
	}
}

// addUser is an account with no profile, no grant and no active days: tailoring has no eligibility gate.
func (e *env) addUser(ext string, admin bool) user {
	e.t.Helper()

	u := user{id: uuid.New(), ext: ext, admin: admin}
	if _, err := e.pool.Exec(context.Background(),
		"INSERT INTO users (id, cognito_sub, email, status, locale) VALUES ($1, $2, $3, 'active', 'es')",
		u.id, "sub-"+u.id.String(), u.id.String()+"@example.test"); err != nil {
		e.t.Fatal(err)
	}

	return u
}

// withCV stores the invented fixture CV as the user's cv_content.
func (e *env) withCV(u user) {
	e.t.Helper()

	raw, err := os.ReadFile("testdata/cv.json")
	if err != nil {
		e.t.Fatal(err)
	}

	if err = e.q.UpsertCVContent(context.Background(), store.UpsertCVContentParams{
		UserID: pgtype.UUID{Bytes: u.id, Valid: true}, ContentJson: raw, SchemaVersion: "cv_content.v1",
	}); err != nil {
		e.t.Fatal(err)
	}
}

// sharedJob registers an open shared job (a row, for the foreign key, and an item for the fake service).
func (e *env) sharedJob() uuid.UUID {
	e.t.Helper()

	id := uuid.New()
	if _, err := e.pool.Exec(
		context.Background(),
		"INSERT INTO jobs (id, source, url, status) VALUES ($1, 'lever', $2, 'open')",
		id,
		"https://example.test/"+id.String(),
	); err != nil {
		e.t.Fatal(err)
	}

	e.jobs.shared[id] = jobItem(id)

	return id
}

// addedJob registers one of u's own added jobs.
func (e *env) addedJob(u user) uuid.UUID {
	e.t.Helper()

	id := uuid.New()
	if _, err := e.pool.Exec(
		context.Background(),
		"INSERT INTO added_jobs (id, user_id, url) VALUES ($1, $2, $3)",
		id,
		u.id,
		"https://example.test/a/"+id.String(),
	); err != nil {
		e.t.Fatal(err)
	}

	e.jobs.added[id] = struct {
		owner uuid.UUID
		item  jobs.Item
	}{u.id, jobItem(id)}

	return id
}

func jobItem(id uuid.UUID) jobs.Item {
	f := parse.Features{}
	f.Seniority.Value = "senior"
	f.Skills.Required = []parse.Field{{Value: "Go"}, {Value: "Kubernetes"}}
	f.Skills.NiceToHave = []parse.Field{{Value: "Terraform"}}
	f.Languages = []parse.Language{{Lang: "en", Level: "B2", Required: true}}

	return jobs.Item{ID: id, Title: jobTitleMarker, Company: "Acme", Summary: jobSummaryText, Features: f}
}

func (e *env) consent(u user, granted bool, version string) {
	e.t.Helper()

	if _, err := e.pool.Exec(
		context.Background(),
		"INSERT INTO consents (id, user_id, purpose, granted, text_version) "+
			"VALUES (gen_random_uuid(), $1, 'tailoring', $2, $3)",
		u.id,
		granted,
		version,
	); err != nil {
		e.t.Fatal(err)
	}
}

// do makes a request as u through the real router and returns the status and body.
func (e *env) do(u user, method, path string) (int, []byte) {
	e.t.Helper()

	e.current = u
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), method, path, nil))

	body, _ := io.ReadAll(rec.Body)

	return rec.Code, body
}

func (e *env) tailor(u user, job uuid.UUID) (int, []byte) {
	return e.do(u, http.MethodPost, "/v1/tailor/"+job.String())
}

// code is the error.code of a refusing body.
func code(t *testing.T, body []byte) string {
	t.Helper()

	var b struct{ Error struct{ Code string } }
	if err := json.Unmarshal(body, &b); err != nil {
		t.Fatalf("not an error body: %v: %s", err, body)
	}

	return b.Error.Code
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()

	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}

	return n
}

// ledger is the tailoring rows of the spend ledger: all of them, and the successful ones.
func (e *env) ledger() (total, succeeded int) {
	e.t.Helper()

	if err := e.pool.QueryRow(context.Background(),
		"SELECT count(*), count(*) FILTER (WHERE succeeded) FROM ai_usage WHERE purpose = 'tailoring'").
		Scan(&total, &succeeded); err != nil {
		e.t.Fatal(err)
	}

	return total, succeeded
}

// goodAnswer is a fully traced answer that rewords one bullet with tailoredMarker and reports requirements, one of
// which the job does not have.
func goodAnswer() string {
	return fmt.Sprintf(`{
  "summary": {"text": "Payments backend engineer, Go and PostgreSQL.", "origin": "summary", "unsupported": false},
  "roles": [
    {"origin": "roles[0]", "bullets": [
      {"text": "Built a Go ledger service %s for 2M daily transactions.",
       "origin": "roles[0].bullets[0]", "unsupported": false},
      {"text": "Cut settlement API p95 latency from 900 ms to 180 ms.",
       "origin": "roles[0].bullets[1]", "unsupported": false}]},
    {"origin": "roles[1]", "bullets": [
      {"text": "Moved the checkout flow of a PHP monolith to Go.",
       "origin": "roles[1].bullets[0]", "unsupported": false}]}
  ],
  "education": [{"origin": "education[0]"}],
  "certifications": [{"origin": "certifications[0]"}],
  "changes": [
    {"origin": "summary", "kind": "summary", "description": "Focused the summary on payments."},
    {"origin": "roles[0].bullets[2]", "kind": "removed", "description": "Dropped the mentoring bullet."}
  ],
  "uncovered_requirements": ["Kubernetes", "terraform", "Invented Skill"]
}`, tailoredMarker)
}

func mustContain(t *testing.T, what, got string, wants ...string) {
	t.Helper()

	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("%s does not contain %q", what, w)
		}
	}
}
