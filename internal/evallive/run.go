package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/rank"
	"github.com/JorgeBoscan/techlatam/internal/evallive/recording"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// Rough size of one ranking call, used only to project a cost before any call has been measured.
const (
	charsPerToken    = 3.0
	outputTokensEach = 70.0 // per ranked job
	callTimeout      = 45 * time.Second
)

// The caps the system prompt gives the reason and the concern; -short-caps halves them.
var (
	reasonCap  = regexp.MustCompile(`at most 300(\s+characters)`)
	concernCap = regexp.MustCompile(`at most 200(\s+characters)`)
)

// spec is one model to evaluate: where it may run and what it costs, from its settings entry.
type spec struct {
	ID    string
	Hosts []string
	Price settings.AIPrice
}

// Factory gives the model client for one (model, persona): the live client, or a replay of a recording.
type Factory func(model, persona string) airun.LLM

// PersonaResult is one persona ranked by one model.
type PersonaResult struct {
	Persona    string  `json:"persona"`
	Overlap    float64 `json:"overlap_at_10"`
	Spearman   float64 `json:"rank_correlation"`
	FirstValid bool    `json:"first_attempt_valid"`
	Retries    int     `json:"retries"`
	Failed     bool    `json:"failed"`
	CostUSD    float64 `json:"cost_usd"`
}

// ModelReport sums one model's runs.
type ModelReport struct {
	Model            string  `json:"model"`
	Runs             int     `json:"runs"`
	Planned          int     `json:"planned"`
	Overlap          float64 `json:"overlap_at_10"`
	Spearman         float64 `json:"rank_correlation"`
	FirstValidPct    float64 `json:"first_attempt_valid_pct"`
	Retries          int     `json:"retries"`
	Failures         int     `json:"failures"`
	P95RankLatencyMS float64 `json:"p95_rank_latency_ms"`
	// MedianRankLatencyMS and MedianReasoningTokens are over every call, retries included.
	MedianRankLatencyMS   float64         `json:"median_rank_latency_ms"`
	MedianReasoningTokens float64         `json:"median_reasoning_tokens"`
	CostPerRunUSD         float64         `json:"usd_per_run"`
	TotalUSD              float64         `json:"total_usd"`
	Personas              []PersonaResult `json:"personas"`
}

// Report is the whole evaluation; Stopped says why it ended early (the budget), "" when every run finished.
type Report struct {
	Date      string        `json:"date"`
	BudgetUSD float64       `json:"budget_usd"`
	SpentUSD  float64       `json:"spent_usd"`
	Stopped   string        `json:"stopped,omitempty"`
	Models    []ModelReport `json:"models"`
}

// Options is one evaluation.
type Options struct {
	Specs     []spec
	Fixtures  []fixture
	Budget    float64
	NewLLM    Factory
	RecordDir string // when set, every model's answers are written under it
	Validator *schema.Validator
	Now       func() time.Time
	// Effort is sent as the reasoning effort of every call; empty sends none, so the model keeps its default.
	Effort string
	// ShortCaps halves the reason and concern caps in the system prompt. For measuring only: never used by the service.
	ShortCaps bool
	// Repeats is how many times each persona is ranked; 0 or 1 is once.
	Repeats int
	// Log, when set, gets one line per model call.
	Log io.Writer
	// Pool is the recorded pool: recording.PoolRules (F12's candidate list, with the localized prompt) or
	// recording.PoolLabelled (empty means this, the model comparison's pool). FixturesName names the fixture set in
	// the manifest ("frozen" for the committed ranking set).
	Pool, FixturesName string
}

// samples are what each call measured, in call order.
type samples struct{ latency, reasoning []float64 }

// latencyReporter is a client that knows the latency of its last call itself (a replay gives the recorded one).
type latencyReporter interface{ LastLatencyMS() float64 }

// replay answers from one recorded run, in order, and reports each attempt's recorded latency.
type replay struct {
	r    *recording.Replay
	last float64
}

type failing struct{ err error }

// Run ranks every fixture with every model, never passing the budget. A model that cannot finish within it is not
// started, and the run stops when the next call would pass it; the report then holds what was measured.
func Run(ctx context.Context, o Options) (Report, error) {
	rep := Report{Date: o.Now().UTC().Format("2006-01-02"), BudgetUSD: o.Budget}
	o.Fixtures = repeated(o.Fixtures, o.Repeats)

	for _, sp := range o.Specs {
		mr := ModelReport{Model: sp.ID, Planned: len(o.Fixtures)}

		if len(o.Fixtures) > 0 {
			if need := rep.SpentUSD + estimate(sp, o.Fixtures[0])*float64(len(o.Fixtures)); need > o.Budget {
				rep.Stopped = fmt.Sprintf("budget: %s would bring the total to about $%.4f, over $%.2f",
					sp.ID, need, o.Budget)
				rep.Models = append(rep.Models, mr)

				return rep, nil
			}
		}

		err := o.writeManifest(sp.ID)
		if err == nil {
			err = runModel(ctx, o, sp, &mr, &rep)
		}

		rep.Models = append(rep.Models, mr)

		if err != nil || rep.Stopped != "" {
			return rep, err
		}
	}

	return rep, nil
}

// runModel ranks every fixture with one model, stopping when the next call would pass the budget.
func runModel(ctx context.Context, o Options, sp spec, mr *ModelReport, rep *Report) error {
	var s samples

	defer func() { mr.finish(s) }()

	for _, fx := range o.Fixtures {
		next := estimate(sp, fx)
		if mr.Runs > 0 {
			next = mr.TotalUSD / float64(mr.Runs) // measured, not declared
		}

		if rep.SpentUSD+next > o.Budget {
			rep.Stopped = fmt.Sprintf("budget: the next %s call (about $%.4f) would pass $%.2f", sp.ID, next, o.Budget)

			return nil
		}

		pr, atts, err := runOne(ctx, o, sp, fx)
		if err != nil {
			return err
		}

		rep.SpentUSD += pr.CostUSD
		mr.add(pr, atts, &s)
	}

	return nil
}

func (m *ModelReport) add(pr PersonaResult, atts []recording.Attempt, s *samples) {
	m.Runs++
	m.TotalUSD += pr.CostUSD
	m.Retries += pr.Retries
	m.Overlap += pr.Overlap
	m.Spearman += pr.Spearman
	m.Personas = append(m.Personas, pr)

	if pr.FirstValid {
		m.FirstValidPct++
	}

	if pr.Failed {
		m.Failures++
	}

	for _, a := range atts {
		s.latency = append(s.latency, a.LatencyMS)
		s.reasoning = append(s.reasoning, float64(a.Usage.ReasoningTokens))
	}
}

func (m *ModelReport) finish(s samples) {
	if m.Runs > 0 {
		n := float64(m.Runs)
		m.Overlap /= n
		m.Spearman /= n
		m.FirstValidPct = 100 * m.FirstValidPct / n
		m.CostPerRunUSD = m.TotalUSD / n
	}

	m.P95RankLatencyMS = percentile95(s.latency)
	m.MedianRankLatencyMS = median(s.latency)
	m.MedianReasoningTokens = median(s.reasoning)
}

// repeated is every fixture n times over (once for n below 2). A repeat gets its own id ("<id>#<n>"), so its recording
// does not overwrite the first run's.
func repeated(fx []fixture, n int) []fixture {
	out := append([]fixture(nil), fx...)

	for r := 2; r <= n; r++ {
		for _, f := range fx {
			f.ID = fmt.Sprintf("%s#%d", f.ID, r)
			out = append(out, f)
		}
	}

	return out
}

// systemPrompt is the service's system prompt; with shortCaps the reason cap is 150 and the concern cap 100 instead of
// 300 and 200, to measure what shorter text would save. The service itself never does this. The rules pool asks in
// the person's language, as the service does (rank.SystemPromptFor); the labelled pool keeps the English prompt.
func (o Options) systemPrompt(fx fixture) string {
	s := rank.SystemPrompt()
	if o.Pool == recording.PoolRules {
		s = rank.SystemPromptFor(fx.Language)
	}

	if o.ShortCaps {
		s = reasonCap.ReplaceAllString(s, "at most 150$1")
		s = concernCap.ReplaceAllString(s, "at most 100$1")
	}

	return s
}

// estimate projects one ranking call's cost from the declared price and the size of its prompt.
func estimate(sp spec, fx fixture) float64 {
	user, _ := rank.BuildPrompt(fx.Doc, fx.Items, fx.Language)
	in := float64(len(rank.SystemPrompt())+len(user)+len(rank.ProviderSchema())) / charsPerToken
	out := outputTokensEach * float64(len(fx.Items))

	return (in*sp.Price.Input + out*sp.Price.Output) / 1e6
}

// runOne is the service's own sequence (recording.Sequence): one call, one retry when the answer is not a valid
// ranking; a provider error or timeout ends the run as failed.
func runOne(ctx context.Context, o Options, sp spec, fx fixture) (PersonaResult, []recording.Attempt, error) {
	user, err := rank.BuildPrompt(fx.Doc, fx.Items, fx.Language)
	if err != nil {
		return PersonaResult{}, nil, err
	}

	ids := make([]uuid.UUID, len(fx.Items))
	for i, it := range fx.Items {
		ids[i] = it.ID
	}

	req := airun.CompletionRequest{
		Model:   sp.ID,
		Hosts:   sp.Hosts,
		System:  o.systemPrompt(fx),
		User:    user,
		Schema:  rank.ProviderSchema(),
		Timeout: callTimeout,

		ReasoningEffort: o.Effort,
	}
	llm := o.NewLLM(sp.ID, fx.ID)
	out := recording.Sequence(func() (recording.Attempt, error) { return callOnce(ctx, llm, req) }, o.Validator, ids)
	pr := PersonaResult{
		Persona:    fx.ID,
		FirstValid: out.FirstValid,
		Retries:    len(out.Attempts) - 1,
		Failed:     out.Failed(),
	}

	for _, a := range out.Attempts {
		logCall(o.Log, a, len(ids))
		pr.CostUSD += a.Usage.CostUSD
	}

	if !out.Failed() {
		pr.Overlap, pr.Spearman = scoreStored(out.Stored, ids, fx.Relevant)
	}

	return pr, out.Attempts, o.save(sp.ID, fx, out.Attempts)
}

// logCall writes one line for a call: its time, tokens, and the items the model returned against the ones sent.
func logCall(w io.Writer, a recording.Attempt, sent int) {
	if w == nil {
		return
	}

	var out struct {
		Items []json.RawMessage `json:"items"`
	}

	_ = json.Unmarshal(a.JSON, &out)

	_, _ = fmt.Fprintf(w, "call ms=%.0f in=%d out=%d reasoning=%d items=%d/%d usd=%.5f %s\n",
		a.LatencyMS, a.Usage.InputTokens, a.Usage.OutputTokens, a.Usage.ReasoningTokens, len(out.Items), sent,
		a.Usage.CostUSD, cmp.Or(a.Error, "ok"))
}

// callOnce makes one model call. Only the answer, its usage, its time and an error class are kept: never the request.
func callOnce(ctx context.Context, llm airun.LLM, req airun.CompletionRequest) (recording.Attempt, error) {
	start := time.Now()
	res, err := llm.Complete(ctx, req)
	a := recording.Attempt{
		JSON: res.JSON, LatencyMS: float64(time.Since(start)) / float64(time.Millisecond),
		Usage: recording.Usage{
			InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens, CostUSD: res.Usage.CostUSD,
			ReasoningTokens: res.Usage.ReasoningTokens,
		},
	}

	if lr, ok := llm.(latencyReporter); ok {
		a.LatencyMS = lr.LastLatencyMS()
	}

	return a, err
}

func scoreStored(stored json.RawMessage, pool []uuid.UUID, relevant map[uuid.UUID]bool) (overlap, rho float64) {
	var out struct {
		Items []struct {
			JobID uuid.UUID `json:"job_id"`
		} `json:"items"`
	}

	_ = json.Unmarshal(stored, &out)

	ranked := make([]uuid.UUID, len(out.Items))
	for i, it := range out.Items {
		ranked[i] = it.JobID
	}

	return overlapAtN(ranked, relevant, topN), spearman(ranked, pool, relevant)
}

// writeManifest writes a model's manifest once, before its first run, when answers are being recorded.
func (o Options) writeManifest(model string) error {
	if o.RecordDir == "" {
		return nil
	}

	return recording.WriteManifest(o.RecordDir, recording.Manifest{
		Model: model, Recorded: o.Now().UTC().Format("2006-01-02"), Effort: o.Effort, Repeats: max(o.Repeats, 1),
		Pool: cmp.Or(o.Pool, recording.PoolLabelled), Fixtures: cmp.Or(o.FixturesName, "frozen"),
	})
}

// save records one run: the ids of the jobs sent and every attempt. Never the prompt, a profile, a key or a header.
func (o Options) save(model string, fx fixture, atts []recording.Attempt) error {
	if o.RecordDir == "" {
		return nil
	}

	return recording.WriteRun(o.RecordDir, model, fx.ID, recording.Run{JobIDs: fx.JobIDs, Attempts: atts})
}

func (r *replay) Complete(context.Context, airun.CompletionRequest) (airun.CompletionResult, error) {
	a, err := r.r.Next()
	r.last = a.LatencyMS

	return airun.CompletionResult{
		JSON: a.JSON,
		Usage: airun.Usage{
			InputTokens: a.Usage.InputTokens, OutputTokens: a.Usage.OutputTokens, CostUSD: a.Usage.CostUSD,
			ReasoningTokens: a.Usage.ReasoningTokens,
		},
	}, err
}

func (r *replay) LastLatencyMS() float64 { return r.last }

// ReplayFactory serves the answers recorded under dir; a missing recording is an error at the first call.
func ReplayFactory(dir string) Factory {
	return func(model, persona string) airun.LLM {
		run, err := recording.ReadRun(dir, model, persona)
		if err != nil {
			return failing{err}
		}

		return &replay{r: recording.NewReplay(run.Attempts)}
	}
}

func (f failing) Complete(context.Context, airun.CompletionRequest) (airun.CompletionResult, error) {
	return airun.CompletionResult{}, f.err
}
