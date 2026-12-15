// Command evallive ranks the frozen ranking fixtures (invented personas and jobs) with the models in settings, through
// the same client, prompts and checks as the monthly AI run, and reports quality, validity, latency and cost per model.
//
// It spends real money when it calls the provider, so it only ever runs by hand: `make eval-live`. It refuses to run in
// CI, needs AI_PROVIDER_API_KEY in the environment and a budget, and never passes the budget. With -replay it reads
// recorded answers instead, with no network and no key.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/parse"
	"github.com/JorgeBoscan/techlatam/internal/platform/openrouter"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// providerBaseURL is the API the live client calls; a test points it at an address nothing answers on, so a refusal
// that stops working cannot spend real money.
var providerBaseURL = openrouter.DefaultBaseURL

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, "evallive:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout io.Writer, env func(string) string) error {
	fs := flag.NewFlagSet("evallive", flag.ContinueOnError)
	models := fs.String("models", "", "comma-separated model ids from the settings' ai.models")
	budget := fs.Float64("budget", 0, "most US$ to spend (required for a live run)")
	data := fs.String("data", "data-sample", "settings folder")
	fixtures := fs.String("fixtures", "internal/eval/testdata/ranking", "the frozen ranking fixtures")
	out := fs.String("out", ".eval", "folder for live-<date>.json")
	record := fs.String("record", "", "write each model's answers here (default <out>/recorded-<date>)")
	replayDir := fs.String("replay", "", "score recorded answers from this folder instead of calling the provider")
	effort := fs.String(
		"effort",
		"",
		"reasoning effort of every call (none, minimal, low, medium, high); empty sends none",
	)
	shortCaps := fs.Bool("short-caps", false, "measure only: halve the reason and concern caps in the system prompt")
	repeats := fs.Int("repeats", 1, "how many times each persona is ranked")

	if err := fs.Parse(args); err != nil {
		return err
	}

	o, err := options(*data, *fixtures, *models)
	if err != nil {
		return err
	}

	o.Effort, o.ShortCaps, o.Repeats, o.Log = *effort, *shortCaps, *repeats, os.Stderr
	o.Budget, o.RecordDir = *budget, *record
	if o.RecordDir == "" && *replayDir == "" {
		o.RecordDir = filepath.Join(*out, "recorded-"+time.Now().UTC().Format("2006-01-02"))
	}

	if err = chooseClient(&o, *replayDir, env); err != nil {
		return err
	}

	rep, err := Run(ctx, o)
	if err != nil {
		return err
	}

	if _, err = io.WriteString(stdout, Markdown(rep)); err != nil {
		return err
	}

	return writeJSON(*out, rep)
}

// chooseClient picks the provider (a live run, which needs a key and a budget and never runs in CI) or a replay of
// recordings (no network, no key, no spend).
func chooseClient(o *Options, replayDir string, env func(string) string) error {
	if replayDir != "" {
		o.Budget = 1e9 // a replay spends nothing
		o.NewLLM = ReplayFactory(replayDir)

		return nil
	}

	if env("CI") != "" {
		return fmt.Errorf("a live run never runs in CI")
	}

	if o.Budget <= 0 {
		return fmt.Errorf("-budget (US$) is required for a live run")
	}

	key := env("AI_PROVIDER_API_KEY")
	if key == "" {
		return fmt.Errorf("AI_PROVIDER_API_KEY is not set")
	}

	client := openrouter.New(func(context.Context) (string, error) { return key, nil })
	client.BaseURL = providerBaseURL
	o.NewLLM = func(string, string) airun.LLM { return client }

	return nil
}

func options(data, fixtures, models string) (Options, error) {
	v, err := schema.New()
	if err != nil {
		return Options{}, err
	}

	set, err := settings.Load(os.DirFS(data), v)
	if err != nil {
		return Options{}, fmt.Errorf("settings: %w", err)
	}

	parser, err := parse.Load(os.DirFS(data))
	if err != nil {
		return Options{}, fmt.Errorf("parse rules: %w", err)
	}

	fx, err := loadFixtures(os.DirFS(fixtures), parser)
	if err != nil {
		return Options{}, err
	}

	var specs []spec

	for _, id := range strings.Split(models, ",") {
		sp, ok := specOf(set.Global.AI, strings.TrimSpace(id))
		if !ok {
			return Options{}, fmt.Errorf("model %q is not in the settings' ai.models", id)
		}

		specs = append(specs, sp)
	}

	return Options{Specs: specs, Fixtures: fx, Validator: v, Now: time.Now}, nil
}

func specOf(ai settings.AI, id string) (spec, bool) {
	for _, m := range ai.Models {
		if m.ID == id {
			sp := spec{ID: id, Price: m.PricePerM}
			for _, h := range m.Hosts {
				sp.Hosts = append(sp.Hosts, h.Slug)
			}

			return sp, true
		}
	}

	return spec{}, false
}

func writeJSON(dir string, rep Report) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}

	raw, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(dir, "live-"+rep.Date+".json"), raw, 0o600)
}

// Markdown is the table printed on stdout.
func Markdown(rep Report) string {
	var b strings.Builder

	fmt.Fprintf(
		&b,
		"| model | runs | overlap@10 | rank corr. | valid 1st try | retries | median rank ms | p95 rank ms | "+
			"median reasoning tok | US$/run | US$ total |\n",
	)
	fmt.Fprintf(&b, "|---|---|---|---|---|---|---|---|---|---|---|\n")

	for _, m := range rep.Models {
		fmt.Fprintf(
			&b,
			"| %s | %d/%d | %.2f | %.2f | %.0f%% | %d | %.0f | %.0f | %.0f | %.5f | %.4f |\n",
			m.Model,
			m.Runs,
			m.Planned,
			m.Overlap,
			m.Spearman,
			m.FirstValidPct,
			m.Retries,
			m.MedianRankLatencyMS,
			m.P95RankLatencyMS,
			m.MedianReasoningTokens,
			m.CostPerRunUSD,
			m.TotalUSD,
		)
	}

	fmt.Fprintf(&b, "\nSpent $%.4f of $%.2f.", rep.SpentUSD, rep.BudgetUSD)

	if rep.Stopped != "" {
		fmt.Fprintf(&b, " STOPPED EARLY, %s.", rep.Stopped)
	}

	b.WriteString("\n")

	return b.String()
}
