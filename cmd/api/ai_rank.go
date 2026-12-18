package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/airun"
	"github.com/JorgeBoscan/techlatam/internal/airun/rank"
	"github.com/JorgeBoscan/techlatam/internal/platform/invoke"
	"github.com/JorgeBoscan/techlatam/internal/platform/openrouter"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// localRunGrace is how long past the two ranking calls a ranking started in this process may run.
const localRunGrace = 15 * time.Second

// readAIParameter reads the AI secrets' SSM parameters. The ranking mode (the airank Lambda) has no parameter reader
// handed to it by main, so the AI secrets are always read through the SSM adapter here; tests swap it.
var readAIParameter secrets.Reader = secrets.ReadParameter

// errBudgetUnusable is what a budget that could not be built answers: spent.
var errBudgetUnusable = fmt.Errorf("%w: no usable monthly budget", aibudget.ErrBudgetSpent)

type spentBudget struct{}

// init sets the hooks cmd/api/airun.go declares: the ranking half of the AI run, and the ranking mode (the airank
// Lambda). Set here, not there, so the two backend work packages never edit the same file.
func init() {
	newRankPart = func(base Base) (airun.RankPart, airun.Shared, error) {
		svc := buildRank(base)

		return svc, svc.Shared(), nil
	}

	runAIRank = func(ctx context.Context, base Base, rankingID string) error {
		return buildRank(base).RunRanking(ctx, rankingID)
	}
}

// buildRank is the one place the ranking part is assembled, for the API and for the ranking mode alike. The provider
// key and the subject-key secret are read when first needed (from the environment locally, from SSM in AWS), so a
// missing or unreadable secret makes the AI unavailable and never stops the API from starting.
func buildRank(base Base) *rank.Service {
	cfg := base.Config
	sec := secrets.New(cfg, readAIParameter)

	budget, err := aibudget.New(base.Queries.AiSpendThisMonth, cfg.AIMonthlyBudgetUSD)
	if err != nil {
		// A budget that cannot be built is a budget that is spent: the guard fails closed.
		slog.Error("ai run: the monthly AI budget is not usable; AI is off", "error", err)
	}

	// The AI guards refuse under either cause of the pause. The trip is read from its stored state only: the API
	// instances decide it, and this process (the ranking function too) never calls Budgets.
	trip, err := tripSource(base.Pool, slog.Default())
	if err != nil {
		slog.Error("ai run: the pause state is not usable; AI is off", "error", err)

		trip = func(context.Context) bool { return true } // fail closed, as a spent budget does
	}

	deps := rank.Deps{
		Pool:        base.Pool,
		Queries:     base.Queries,
		LLM:         openrouter.New(sec.AIProviderAPIKey),
		Secrets:     sec,
		Settings:    pausedSettings{Settings: settings.NewAuthSource(base.Settings), trip: trip},
		Budget:      budgetOrSpent(budget),
		Matches:     base.Jobs,
		Profiles:    base.Profiles,
		Validator:   base.Validator,
		RankTimeout: cfg.AIRankTimeout,
		Log:         slog.Default(),
		Policy:      limitsPolicy(cfg),
	}

	local := &invoke.Local{Timeout: 2*cfg.AIRankTimeout + localRunGrace, Log: slog.Default()}
	if cfg.AIRankFunctionName != "" {
		deps.Invoker = &invoke.Lambda{Function: cfg.AIRankFunctionName}
	} else {
		deps.Invoker = local
	}

	svc := rank.New(deps)
	local.Run = svc.RunRanking

	return svc
}

func (spentBudget) Check(context.Context) error { return errBudgetUnusable }

func budgetOrSpent(g *aibudget.Guard) rank.Budget {
	if g == nil {
		return spentBudget{}
	}

	return g
}
