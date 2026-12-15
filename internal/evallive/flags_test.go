package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/rank"
	"github.com/JorgeBoscan/techlatam/internal/parse"
)

const (
	realsizeDir = "testdata/realsize"
	dataDir     = "../../data-sample"
)

// requestLog is a model client that keeps every request it gets and answers with a perfect ranking.
type requestLog struct {
	mu   sync.Mutex
	reqs []airun.CompletionRequest
	fx   []fixture
}

type logged struct {
	log     *requestLog
	persona string
}

// sentBody is the part of the provider request the wiring test reads.
type sentBody struct {
	Messages  []struct{ Content string } `json:"messages"`
	Reasoning json.RawMessage            `json:"reasoning"`
}

// loadDir loads the fixtures in dir, enriched with the data-sample parser as the harness does.
func loadDir(t *testing.T, dir string) []fixture {
	t.Helper()

	parser, err := parse.Load(os.DirFS(dataDir))
	if err != nil {
		t.Fatal(err)
	}

	fx, err := loadFixtures(os.DirFS(dir), parser)
	if err != nil {
		t.Fatal(err)
	}

	return fx
}

func (l *requestLog) factory(_, persona string) airun.LLM { return logged{l, persona} }

func (c logged) Complete(_ context.Context, req airun.CompletionRequest) (airun.CompletionResult, error) {
	c.log.mu.Lock()
	defer c.log.mu.Unlock()

	c.log.reqs = append(c.log.reqs, req)

	base, _, _ := strings.Cut(c.persona, "#") // a repeated run is "<persona>#<n>"

	return airun.CompletionResult{
		JSON:  json.RawMessage(perfect(c.log.fx)(base, 1)),
		Usage: airun.Usage{CostUSD: 0.001},
	}, nil
}

func runLogged(t *testing.T, fx []fixture, mutate func(*Options)) (*requestLog, Report) {
	t.Helper()

	log := &requestLog{fx: fx}
	o := testOptions(t, nil, 1, "m/one")
	o.Fixtures, o.NewLLM = fx, log.factory

	if mutate != nil {
		mutate(&o)
	}

	rep, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}

	return log, rep
}

func TestRealsizeFixtures_ArePersonasByJobsAtProductionSize(t *testing.T) {
	fx := loadDir(t, realsizeDir)
	if len(fx) != 4 {
		t.Fatalf("%d fixtures, want 4 personas", len(fx))
	}

	for _, f := range fx {
		user, err := rank.BuildPrompt(f.Doc, f.Items, f.Language)
		if err != nil {
			t.Fatal(err)
		}

		if len(f.Items) != poolSize || len(user) < 25_000 || len(user) > 40_000 {
			t.Errorf(
				"%s: %d jobs, user message %d characters, want 30 jobs and 25k to 40k",
				f.ID,
				len(f.Items),
				len(user),
			)
		}

		withSkills := 0

		for _, it := range f.Items {
			if !strings.HasPrefix(it.Company, "Empresa ") || it.Eligibility != "eligible" {
				t.Fatalf("%s: item %q has company %q eligibility %q", f.ID, it.Title, it.Company, it.Eligibility)
			}

			if len(it.Features.Skills.Required) > 0 {
				withSkills++
			}
		}

		if withSkills == 0 {
			t.Errorf("%s: no job carries parsed skills, so the enrichment is not applied", f.ID)
		}
	}
}

// With the default flags a call keeps the system prompt as is, sends no reasoning parameter and ranks
// each persona once.
// The user message changed on purpose in v1-12 (company, eligibility and parsed facts are now filled in), so this test
// guards everything except what that message held before.
func TestFlags_DefaultsSendTheSameRequestsAsBefore(t *testing.T) {
	fx := loadAll(t)
	log, rep := runLogged(t, fx, nil)

	if len(log.reqs) != len(fx) || rep.Models[0].Runs != len(fx) {
		t.Fatalf("%d requests and %d runs for %d personas", len(log.reqs), rep.Models[0].Runs, len(fx))
	}

	for i, req := range log.reqs {
		user, _ := rank.BuildPrompt(fx[i].Doc, fx[i].Items, fx[i].Language)

		if req.System != rank.SystemPrompt() || req.ReasoningEffort != "" || req.User != user ||
			req.Model != "m/one" || req.Timeout != 45*time.Second ||
			string(req.Schema) != string(rank.ProviderSchema()) {
			t.Errorf("request %d differs from the default one: effort %q, system changed %v, timeout %v",
				i, req.ReasoningEffort, req.System != rank.SystemPrompt(), req.Timeout)
		}
	}
}

func TestFlags_EffortShortCapsAndRepeatsReachTheRequests(t *testing.T) {
	fx := loadAll(t)

	log, _ := runLogged(t, fx, func(o *Options) { o.Effort = "none" })
	for _, req := range log.reqs {
		if req.ReasoningEffort != "none" {
			t.Errorf("effort %q, want none", req.ReasoningEffort)
		}
	}

	log, _ = runLogged(t, fx, func(o *Options) { o.ShortCaps = true })
	for _, req := range log.reqs {
		if !strings.Contains(req.System, "at most 150 characters") || !strings.Contains(req.System, "at most 100") {
			t.Fatalf("the short caps are not in the system prompt: %q", req.System)
		}

		back := strings.Replace(req.System, "at most 150", "at most 300", 1)
		back = strings.Replace(back, "at most 100", "at most 200", 1)

		if back != rank.SystemPrompt() || req.ReasoningEffort != "" {
			t.Error("-short-caps changed more than the two caps")
		}
	}

	log, rep := runLogged(t, fx, func(o *Options) { o.Repeats = 3 })
	if len(log.reqs) != 3*len(fx) || rep.Models[0].Runs != 3*len(fx) || rep.Models[0].Planned != 3*len(fx) {
		t.Errorf("%d requests, %d runs, %d planned for 3 repeats of %d personas",
			len(log.reqs), rep.Models[0].Runs, rep.Models[0].Planned, len(fx))
	}

	seen := map[string]bool{}
	for _, p := range rep.Models[0].Personas {
		seen[p.Persona] = true
	}

	if len(seen) != 3*len(fx) {
		t.Errorf("%d distinct persona keys, want %d (a repeat must not overwrite its recording)", len(seen), 3*len(fx))
	}
}

// The command line reaches the same options: the flags' defaults add nothing to a request, and each flag changes only
// its own part. The provider is a test server that answers an empty list, so every persona is called twice.
func TestFlags_CommandLineWiring(t *testing.T) {
	var (
		mu     sync.Mutex
		bodies []sentBody
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)

		var b sentBody

		_ = json.Unmarshal(raw, &b)

		mu.Lock()
		bodies = append(bodies, b)
		mu.Unlock()

		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"items\":[]}"}}],"usage":{"cost":0.0001}}`))
	}))
	defer srv.Close()

	prev := providerBaseURL
	providerBaseURL = srv.URL

	t.Cleanup(func() { providerBaseURL = prev })

	live := func(extra ...string) []sentBody {
		mu.Lock()
		bodies = nil
		mu.Unlock()

		args := append([]string{
			"-data", dataDir, "-fixtures", fixturesDir, "-models", "anthropic/claude-haiku-5.5", "-budget", "1",
			"-out", t.TempDir(),
		}, extra...)
		env := func(k string) string { return map[string]string{"AI_PROVIDER_API_KEY": "k"}[k] }

		if err := run(context.Background(), args, &bytes.Buffer{}, env); err != nil {
			t.Fatal(err)
		}

		return bodies
	}

	base := live()
	if len(base) != 8 {
		t.Fatalf("%d calls with the default flags, want 8 (4 personas, one retry each)", len(base))
	}

	for _, b := range base {
		if b.Reasoning != nil || b.Messages[0].Content != rank.SystemPrompt() {
			t.Fatal("the default flags changed a request: a reasoning parameter or another system prompt")
		}
	}

	for _, b := range live("-effort", "none") {
		if string(b.Reasoning) != `{"effort":"none"}` {
			t.Errorf("-effort none sent reasoning %s", b.Reasoning)
		}
	}

	for _, b := range live("-short-caps") {
		if !strings.Contains(b.Messages[0].Content, "at most 150") {
			t.Error("-short-caps did not reach the system prompt")
		}
	}

	if got := len(live("-repeats", "3")); got != 3*len(base) {
		t.Errorf("-repeats 3 made %d calls, want %d", got, 3*len(base))
	}
}

func TestMedian(t *testing.T) {
	for want, in := range map[float64][]float64{0: nil, 2: {3, 1, 2}, 2.5: {4, 1, 2, 3}} {
		if got := median(in); got != want {
			t.Errorf("median(%v) = %v, want %v", in, got, want)
		}
	}
}

// Each call is reported with its reasoning tokens, the report carries the medians, and a replay gives the same ones.
func TestReport_CarriesReasoningTokensAndMedianLatency(t *testing.T) {
	dir := t.TempDir()
	f := &fake{cost: 0.0005, reasoning: 812}
	f.answer = perfect(loadAll(t))

	var stderr bytes.Buffer

	live := testOptions(t, f, 1, "m/one")
	live.RecordDir, live.Log = dir, &stderr

	rep, err := Run(context.Background(), live)
	if err != nil {
		t.Fatal(err)
	}

	m := rep.Models[0]
	if m.MedianReasoningTokens != 812 || m.MedianRankLatencyMS < 0 {
		t.Errorf("median reasoning %v, median latency %v", m.MedianReasoningTokens, m.MedianRankLatencyMS)
	}

	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	if len(lines) != 4 || !strings.Contains(lines[0], "reasoning=812") || !strings.Contains(lines[0], "items=30/30") ||
		!strings.Contains(lines[0], "in=5000") || !strings.Contains(lines[0], "out=800") {
		t.Errorf("per-call lines = %q", lines)
	}

	again := testOptions(t, nil, 1e9, "m/one")
	again.NewLLM = ReplayFactory(dir)

	got, err := Run(context.Background(), again)
	if err != nil {
		t.Fatal(err)
	}

	if got.Models[0].MedianReasoningTokens != 812 {
		t.Errorf("replay median reasoning = %v, want 812 (the recording carries each attempt's value)",
			got.Models[0].MedianReasoningTokens)
	}

	if !strings.Contains(Markdown(rep), "reasoning") {
		t.Error("the table does not show reasoning tokens")
	}
}
