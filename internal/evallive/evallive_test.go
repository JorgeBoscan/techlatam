package main

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

const fixturesDir = "../eval/testdata/ranking"

// fake answers each persona with the pool ranked by a rule, and counts its calls. It never touches the network.
// hostRecorder is an http.RoundTripper that notes the host of every request it carries and passes it on.
type hostRecorder struct {
	next  http.RoundTripper
	mu    sync.Mutex
	hosts []string
}

type fake struct {
	mu    sync.Mutex
	calls int
	cost  float64
	// reasoning is the reasoning-token count every answer reports.
	reasoning int
	answer    func(persona string, call int) string
}

type fake2 struct {
	f       *fake
	persona string
	n       int
}

func loadAll(t *testing.T) []fixture {
	t.Helper()

	return loadDir(t, fixturesDir)
}

func TestFixtures_PoolsHoldEveryRelevantJobAndNoMoreThanThirty(t *testing.T) {
	fx := loadAll(t)
	if len(fx) != 4 {
		t.Fatalf("%d fixtures, want the 4 frozen personas", len(fx))
	}

	for _, f := range fx {
		rel := 0
		for _, it := range f.Items {
			if f.Relevant[it.ID] {
				rel++
			}
		}

		total := 0

		for _, ok := range f.Relevant {
			if ok {
				total++
			}
		}

		if rel != total || len(f.Items) != poolSize || f.Language == "" {
			t.Errorf(
				"%s: %d relevant of %d in the pool, %d jobs, language %q",
				f.ID,
				rel,
				total,
				len(f.Items),
				f.Language,
			)
		}
	}
}

func (f *fake) factory(_, persona string) airun.LLM { return &fake2{f: f, persona: persona} }

func (c *fake2) Complete(context.Context, airun.CompletionRequest) (airun.CompletionResult, error) {
	c.f.mu.Lock()
	defer c.f.mu.Unlock()

	c.f.calls++
	c.n++

	return airun.CompletionResult{
		JSON: json.RawMessage(
			c.f.answer(c.persona, c.n),
		),
		Usage: airun.Usage{InputTokens: 5000, OutputTokens: 800, CostUSD: c.f.cost, ReasoningTokens: c.f.reasoning},
	}, nil
}

// perfect lists the relevant jobs first, as a perfect ranker would.
func perfect(fx []fixture) func(string, int) string {
	return func(persona string, call int) string {
		for _, f := range fx {
			if f.ID != persona {
				continue
			}

			var items []map[string]any

			for _, want := range []bool{true, false} {
				for _, it := range f.Items {
					if f.Relevant[it.ID] == want {
						items = append(
							items,
							map[string]any{"job_id": it.ID, "reason": "r", "concern": "", "confidence": 0.8},
						)
					}
				}
			}

			raw, _ := json.Marshal(map[string]any{"items": items})

			return string(raw)
		}

		return `{}`
	}
}

func testOptions(t *testing.T, f *fake, budget float64, models ...string) Options {
	t.Helper()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	specs := make([]spec, 0, len(models))
	for _, m := range models {
		price := settings.AIPrice{Input: 0.10, Output: 0.50}
		specs = append(specs, spec{ID: m, Hosts: []string{"google-vertex"}, Price: price})
	}

	return Options{
		Specs: specs, Fixtures: loadAll(t), Budget: budget, NewLLM: f.factory, Validator: v,
		Now: func() time.Time { return time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC) },
	}
}

func TestRun_APerfectRankerScoresOneAndCostsWhatItWasBilled(t *testing.T) {
	f := &fake{cost: 0.0005}
	f.answer = perfect(loadAll(t))

	rep, err := Run(context.Background(), testOptions(t, f, 1, "m/one"))
	if err != nil {
		t.Fatal(err)
	}

	m := rep.Models[0]
	if m.Runs != 4 || m.Overlap < 0.999 || m.Spearman < 0.999 || m.FirstValidPct != 100 || m.Retries != 0 ||
		rep.Stopped != "" {
		t.Errorf("report = %+v", m)
	}

	if math.Abs(m.TotalUSD-0.002) > 1e-9 || math.Abs(rep.SpentUSD-0.002) > 1e-9 ||
		math.Abs(m.CostPerRunUSD-0.0005) > 1e-9 {
		t.Errorf("cost: total %v spent %v per run %v", m.TotalUSD, rep.SpentUSD, m.CostPerRunUSD)
	}
}

func TestRun_AnInvalidFirstAnswerIsRetriedAndCounted(t *testing.T) {
	f := &fake{cost: 0.0005}
	good := perfect(loadAll(t))
	f.answer = func(p string, call int) string {
		if call == 1 {
			return `{"items":[]}`
		}

		return good(p, call)
	}

	rep, err := Run(context.Background(), testOptions(t, f, 1, "m/one"))
	if err != nil {
		t.Fatal(err)
	}

	m := rep.Models[0]
	if m.FirstValidPct != 0 || m.Retries != 4 || m.Failures != 0 || f.calls != 8 || math.Abs(m.TotalUSD-0.004) > 1e-9 {
		t.Errorf("report = %+v, %d calls", m, f.calls)
	}
}

// The budget is a hard stop: no call is made that would pass it, and the partial table is reported.
func TestRun_TheBudgetStopsTheRunBeforeTheCallThatWouldPassIt(t *testing.T) {
	f := &fake{cost: 0.003}
	f.answer = perfect(loadAll(t))

	// The declared-price projection (about $0.006 for four runs) fits, so the model starts; each run is then billed
	// $0.003, so a third would pass $0.0065 and is not made.
	rep, err := Run(context.Background(), testOptions(t, f, 0.0065, "m/one", "m/two"))
	if err != nil {
		t.Fatal(err)
	}

	if f.calls != 2 || rep.SpentUSD > 0.0065 || !strings.HasPrefix(rep.Stopped, "budget") {
		t.Errorf("%d calls, spent %v, stopped %q", f.calls, rep.SpentUSD, rep.Stopped)
	}

	if len(rep.Models) != 1 || rep.Models[0].Runs != 2 || rep.Models[0].Planned != 4 {
		t.Errorf("partial table = %+v", rep.Models)
	}

	if !strings.Contains(Markdown(rep), "STOPPED EARLY") {
		t.Error("the table does not say the run stopped early")
	}
}

// A model whose whole run cannot fit in what is left is not started at all.
func TestRun_AModelThatCannotFinishIsNotStarted(t *testing.T) {
	f := &fake{cost: 0.0001}
	f.answer = perfect(loadAll(t))

	rep, err := Run(context.Background(), testOptions(t, f, 0.0000001, "m/one"))
	if err != nil {
		t.Fatal(err)
	}

	if f.calls != 0 || rep.Stopped == "" || rep.Models[0].Runs != 0 {
		t.Errorf("%d calls, stopped %q", f.calls, rep.Stopped)
	}
}

// Recorded answers replay to the same report with no client at all.
func TestReplay_ScoresRecordedAnswersWithoutTheNetwork(t *testing.T) {
	dir := t.TempDir()
	f := &fake{cost: 0.0005}
	f.answer = perfect(loadAll(t))

	live := testOptions(t, f, 1, "meta/muse-ember")
	live.RecordDir = dir

	want, err := Run(context.Background(), live)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = os.Stat(filepath.Join(dir, "meta__muse-ember", "engineer_cl.json")); err != nil {
		t.Fatalf("no recording: %v", err)
	}

	again := testOptions(t, nil, 1e9, "meta/muse-ember")
	again.NewLLM = ReplayFactory(dir)

	got, err := Run(context.Background(), again)
	if err != nil {
		t.Fatal(err)
	}

	if got.Models[0].Overlap != want.Models[0].Overlap || got.Models[0].TotalUSD != want.Models[0].TotalUSD ||
		got.Models[0].Runs != 4 || got.Models[0].Spearman != want.Models[0].Spearman {
		t.Errorf("replay %+v differs from live %+v", got.Models[0], want.Models[0])
	}
}

// Whatever recordings are committed under testdata/recorded replay cleanly and score above chance (CI never calls the
// API).
func TestReplay_CommittedRecordings(t *testing.T) {
	dirs, _ := filepath.Glob("testdata/recorded/*")

	for _, d := range dirs {
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			continue
		}

		model := strings.ReplaceAll(filepath.Base(d), "__", "/")
		o := testOptions(t, nil, 1e9, model)
		o.NewLLM = ReplayFactory("testdata/recorded")

		rep, err := Run(context.Background(), o)
		if err != nil {
			t.Fatal(err)
		}

		if m := rep.Models[0]; m.Runs != len(o.Fixtures) || m.Failures == len(o.Fixtures) {
			t.Errorf("%s: %+v", model, m)
		}
	}
}

func TestScore(t *testing.T) {
	a, b, c, d := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	rel := map[uuid.UUID]bool{a: true, b: true}
	pool := []uuid.UUID{a, b, c, d}

	if got := overlapAtN([]uuid.UUID{a, c, b}, rel, 2); got != 0.5 {
		t.Errorf("overlap = %v, want 0.5", got)
	}

	if got := spearman([]uuid.UUID{a, b, c, d}, pool, rel); math.Abs(got-1) > 1e-9 {
		t.Errorf("best order = %v, want 1", got)
	}

	if got := spearman([]uuid.UUID{c, d, a, b}, pool, rel); math.Abs(got+1) > 1e-9 {
		t.Errorf("worst order = %v, want -1", got)
	}

	if got := percentile95([]float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 100}); got != 100 {
		t.Errorf("p95 = %v", got)
	}
}

// The command never reaches the provider without a key and a budget, and never in CI.
func TestMain_RefusesWithoutKeyBudgetOrInCI(t *testing.T) {
	// Whatever a refusal lets through must not reach the real provider: nothing answers on this address.
	prev := providerBaseURL
	providerBaseURL = "http://127.0.0.1:1"

	t.Cleanup(func() { providerBaseURL = prev })

	args := []string{
		"-data",
		"../../data-sample",
		"-fixtures",
		fixturesDir,
		"-models",
		"anthropic/claude-haiku-5.5",
		"-out",
		t.TempDir(),
	}
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

	for name, tc := range map[string]struct {
		args []string
		env  map[string]string
		want string
	}{
		"CI": {
			append([]string{"-budget", "1"}, args...),
			map[string]string{"CI": "true", "AI_PROVIDER_API_KEY": "k"}, "CI",
		},
		"no budget": {args, map[string]string{"AI_PROVIDER_API_KEY": "k"}, "budget"},
		"no key":    {append([]string{"-budget", "1"}, args...), map[string]string{}, "AI_PROVIDER_API_KEY"},
	} {
		err := run(context.Background(), tc.args, &bytes.Buffer{}, env(tc.env))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want an error naming %q", name, err, tc.want)
		}
	}
}

// The old score divided by a strictly ordered ideal list, so a list that left the irrelevant jobs out (tied at the
// tail) or ranked only the relevant ones beat it: 1.15 and 1.17 in the paid run.
func TestScore_NeverAboveOneWhateverTheModelListed(t *testing.T) {
	a, b, c, d, e := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	rel := map[uuid.UUID]bool{a: true, b: true, c: true}
	pool := []uuid.UUID{a, b, c, d, e}

	for name, ranked := range map[string][]uuid.UUID{
		"only the relevant ones": {a, b, c},
		"outside the pool":       {a, uuid.New(), b, c, d, e},
		"a duplicate":            {a, a, b, c, d, e},
	} {
		if got := spearman(ranked, pool, rel); got > 1+1e-9 || got < 1-1e-9 {
			t.Errorf("%s: %v, want 1 (every relevant job is above every other)", name, got)
		}
	}
}

func TestScore_PropertyBoundedAndIdealIsOne(t *testing.T) {
	rng := rand.New(rand.NewSource(42)) //nolint:gosec // a fixed seed for a reproducible test

	for range 2000 {
		n := 2 + rng.Intn(12)
		pool := make([]uuid.UUID, n)
		rel := map[uuid.UUID]bool{}

		for i := range pool {
			pool[i] = uuid.New()
			rel[pool[i]] = rng.Intn(2) == 0
		}

		// a random list: shuffled, maybe short, maybe with strangers and repeats
		ranked := append([]uuid.UUID(nil), pool...)
		rng.Shuffle(len(ranked), func(i, j int) { ranked[i], ranked[j] = ranked[j], ranked[i] })
		ranked = ranked[:rng.Intn(n+1)]

		for range rng.Intn(3) {
			ranked = append(ranked, uuid.New(), pool[rng.Intn(n)])
		}

		if got := spearman(ranked, pool, rel); got > 1+1e-9 || got < -1-1e-9 {
			t.Fatalf("score %v outside [-1, 1] for %v", got, ranked)
		}

		ideal := append([]uuid.UUID(nil), pool...)
		sort.SliceStable(ideal, func(i, j int) bool { return rel[ideal[i]] && !rel[ideal[j]] })

		rng.Shuffle(len(ideal), func(i, j int) { // shuffle inside each label group only: still an ideal order
			if rel[ideal[i]] == rel[ideal[j]] {
				ideal[i], ideal[j] = ideal[j], ideal[i]
			}
		})

		if got := spearman(ideal, pool, rel); hasBoth(pool, rel) && math.Abs(got-1) > 1e-9 {
			t.Fatalf("ideal order scored %v", got)
		}
	}
}

func hasBoth(pool []uuid.UUID, rel map[uuid.UUID]bool) bool {
	n := 0

	for _, id := range pool {
		if rel[id] {
			n++
		}
	}

	return n > 0 && n < len(pool)
}

// A live run writes its answers under <out>/recorded-<date> without RECORD, so a bad score can be re-scored for free.
func TestRun_RecordsByDefaultAndRecordOverrides(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"items\":[]}"}}],"usage":{"cost":0.0001}}`))
	}))
	defer srv.Close()

	prev := providerBaseURL
	providerBaseURL = srv.URL

	t.Cleanup(func() { providerBaseURL = prev })

	env := func(k string) string { return map[string]string{"AI_PROVIDER_API_KEY": "k"}[k] }
	live := func(out string, extra ...string) {
		t.Helper()

		args := append([]string{
			"-data", "../../data-sample", "-fixtures", fixturesDir, "-models", "anthropic/claude-haiku-5.5",
			"-budget", "1", "-out", out,
		}, extra...)
		if err := run(context.Background(), args, &bytes.Buffer{}, env); err != nil {
			t.Fatal(err)
		}
	}

	out := t.TempDir()
	live(out)

	got, _ := filepath.Glob(filepath.Join(out, "recorded-*", "*", "*.json"))
	if len(got) == 0 {
		t.Fatalf("nothing recorded under %s/recorded-<date> with no -record", out)
	}

	over := t.TempDir()
	live(t.TempDir(), "-record", over)

	if got, _ = filepath.Glob(filepath.Join(over, "*", "*.json")); len(got) == 0 {
		t.Errorf("-record %s wrote nothing", over)
	}
}

func (h *hostRecorder) RoundTrip(r *http.Request) (*http.Response, error) {
	h.mu.Lock()
	h.hosts = append(h.hosts, r.URL.Host)
	h.mu.Unlock()

	return h.next.RoundTrip(r)
}

// FR-023: a live run calls only the configured provider base URL. The client is the real one (its own http.Client over
// the default transport), the base is a test server, and every request that leaves the process is recorded: all of
// them must be to that server, none to the real provider's host.
func TestRun_LiveRequestsGoOnlyToTheProviderBaseURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"items\":[]}"}}],"usage":{"cost":0.0001}}`))
	}))
	defer srv.Close()

	rec := &hostRecorder{next: http.DefaultTransport}
	prevTransport, prevBase := http.DefaultTransport, providerBaseURL
	http.DefaultTransport, providerBaseURL = rec, srv.URL

	t.Cleanup(func() { http.DefaultTransport, providerBaseURL = prevTransport, prevBase })

	env := func(k string) string { return map[string]string{"AI_PROVIDER_API_KEY": "k"}[k] }
	args := []string{
		"-data", "../../data-sample", "-fixtures", fixturesDir, "-models", "anthropic/claude-haiku-5.5",
		"-budget", "1", "-out", t.TempDir(),
	}

	if err := run(context.Background(), args, &bytes.Buffer{}, env); err != nil {
		t.Fatal(err)
	}

	want := strings.TrimPrefix(srv.URL, "http://")

	if len(rec.hosts) == 0 {
		t.Fatal("the live run made no request: the check proves nothing")
	}

	for _, h := range rec.hosts {
		if h != want {
			t.Errorf("a request went to %q, want only %q (providerBaseURL)", h, want)
		}
	}
}
