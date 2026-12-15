package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/rank"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// Rough size of one ranking call, used only to project a cost before any call has been measured.
const (
	charsPerToken    = 3.0
	outputTokensEach = 70.0 // per ranked job
	callTimeout      = 45 * time.Second
	maxAttempts      = 2 // the first call and one retry, as the service does
)

var errNoRecording = errors.New("evallive: the recording has no more answers")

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

// attempt is one model call as recorded: the raw answer, its cost and how long it took. Nothing here is personal: the
// fixtures are invented.
type attempt struct {
	JSON      json.RawMessage `json:"json,omitempty"`
	Usage     airun.Usage     `json:"usage"`
	LatencyMS float64         `json:"latency_ms"`
	Error     string          `json:"error,omitempty"`
}

type recording struct {
	Attempts []attempt `json:"attempts"`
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
}

// samples are what each call measured, in call order.
type samples struct{ latency, reasoning []float64 }

// latencyReporter is a client that knows the latency of its last call itself (a replay gives the recorded one).
type latencyReporter interface{ LastLatencyMS() float64 }

// replay answers from a recording, in order, and reports each attempt's recorded latency.
type replay struct {
	atts []attempt
	next int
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

		err := runModel(ctx, o, sp, &mr, &rep)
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

func (m *ModelReport) add(pr PersonaResult, atts []attempt, s *samples) {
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
// 300 and 200, to measure what shorter text would save. The service itself never does this.
func systemPrompt(shortCaps bool) string {
	s := rank.SystemPrompt()
	if shortCaps {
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

// runOne is the service's own sequence: one call, one retry when the answer is not a valid ranking.
func runOne(ctx context.Context, o Options, sp spec, fx fixture) (PersonaResult, []attempt, error) {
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
		System:  systemPrompt(o.ShortCaps),
		User:    user,
		Schema:  rank.ProviderSchema(),
		Timeout: callTimeout,

		ReasoningEffort: o.Effort,
	}
	llm := o.NewLLM(sp.ID, fx.ID)
	pr := PersonaResult{Persona: fx.ID}

	var atts []attempt

	for n := 0; n < maxAttempts; n++ {
		a, stored := callOnce(ctx, llm, req, o.Validator, ids)
		atts = append(atts, a)
		logCall(o.Log, a, len(ids))
		pr.CostUSD += a.Usage.CostUSD

		if stored != nil {
			pr.FirstValid = n == 0
			pr.Retries = n
			pr.Overlap, pr.Spearman = scoreStored(stored, ids, fx.Relevant)

			return pr, atts, o.save(sp.ID, fx.ID, atts)
		}
	}

	pr.Failed, pr.Retries = true, maxAttempts-1

	return pr, atts, o.save(sp.ID, fx.ID, atts)
}

// logCall writes one line for a call: its time, tokens, and the items the model returned against the ones sent.
func logCall(w io.Writer, a attempt, sent int) {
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

func callOnce(ctx context.Context, llm airun.LLM, req airun.CompletionRequest, v *schema.Validator, ids []uuid.UUID,
) (attempt, json.RawMessage) {
	start := time.Now()
	res, err := llm.Complete(ctx, req)
	a := attempt{JSON: res.JSON, Usage: res.Usage, LatencyMS: float64(time.Since(start)) / float64(time.Millisecond)}

	if lr, ok := llm.(latencyReporter); ok {
		a.LatencyMS = lr.LastLatencyMS()
	}

	if err != nil {
		a.Error = err.Error()

		return a, nil
	}

	stored, verr := rank.ValidateOutput(v, res.JSON, ids)
	if verr != nil {
		a.Error = "invalid output"

		return a, nil
	}

	return a, stored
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

func (o Options) save(model, persona string, atts []attempt) error {
	if o.RecordDir == "" {
		return nil
	}

	dir := filepath.Join(o.RecordDir, modelDir(model))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}

	raw, err := json.MarshalIndent(recording{Attempts: atts}, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(dir, persona+".json"), raw, 0o600)
}

// modelDir is the folder of a model's recordings: its id with the slash made safe.
func modelDir(model string) string { return strings.ReplaceAll(model, "/", "__") }

func (r *replay) Complete(context.Context, airun.CompletionRequest) (airun.CompletionResult, error) {
	if r.next >= len(r.atts) {
		return airun.CompletionResult{}, errNoRecording
	}

	a := r.atts[r.next]
	r.next++
	r.last = a.LatencyMS

	if a.Error != "" && a.JSON == nil {
		return airun.CompletionResult{Usage: a.Usage}, errors.New(a.Error)
	}

	return airun.CompletionResult{JSON: a.JSON, Usage: a.Usage}, nil
}

func (r *replay) LastLatencyMS() float64 { return r.last }

// ReplayFactory serves the answers recorded under dir; a missing recording is an error at the first call.
func ReplayFactory(dir string) Factory {
	return func(model, persona string) airun.LLM {
		path := filepath.Join(dir, modelDir(model), persona+".json")

		raw, err := os.ReadFile(path) //nolint:gosec // dir is the operator's own flag, never a request value
		if err != nil {
			return failing{err}
		}

		var rec recording
		if err = json.Unmarshal(raw, &rec); err != nil {
			return failing{err}
		}

		return &replay{atts: rec.Attempts}
	}
}

func (f failing) Complete(context.Context, airun.CompletionRequest) (airun.CompletionResult, error) {
	return airun.CompletionResult{}, f.err
}
