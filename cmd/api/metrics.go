package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/aibudget"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/platform/budgets"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// spendTTL is how long this month's AWS total is reused: Budgets itself refreshes only a few times a day.
const spendTTL = time.Hour

// metricsOptions turns on GET /v1/admin/metrics: the admin overview with the AI budget, the pause (manual flag and
// cost-ceiling trip) and the user cap from the active settings, and the AWS month total when a budget is configured.
func metricsOptions(
	cfg *config.Config,
	pool *pgxpool.Pool,
	src *settings.AuthSource,
	pause *pauseWiring,
	logger *slog.Logger,
) (httpapi.ServerOption, error) {
	svc, err := newMetricsService(cfg, pool, src, pause, logger)
	if err != nil {
		return nil, err
	}

	return httpapi.WithAdminMetrics(svc), nil
}

// newMetricsService is the overview's read model; the usage dashboard reuses its figures through Snapshot.
func newMetricsService(
	cfg *config.Config,
	pool *pgxpool.Pool,
	src *settings.AuthSource,
	pause *pauseWiring,
	logger *slog.Logger,
) (*metrics.Service, error) {
	q := store.New(pool)
	guard, err := aibudget.New(q.AiSpendThisMonth, cfg.AIMonthlyBudgetUSD)
	if err != nil {
		return nil, fmt.Errorf("AI_MONTHLY_BUDGET_USD: %w", err)
	}

	return metrics.New(metrics.Config{
		Store:         q,
		AIBudget:      guard,
		Log:           logger,
		Paused:        pause.Paused,
		Manual:        pause.Manual,
		Trip:          pause.ceil.Trip,
		Spend:         pause.spend,
		CeilingUSD:    cfg.CostCeilingUSD,
		AlertUSD:      cfg.CostAlertUSD,
		Cap:           capFrom(src),
		SignupBurst:   signupBurstFrom(src),
		MinGroup:      usage.MinGroupFrom(src),
		IngestTimeout: cfg.IngestTimeout,
		Sites:         sitesFrom(src, q),
	})
}

// spendSource is the AWS month total from the one configured budget (AGENTS.md exception 4), or nil, so the
// overview says "unavailable", when no budget is configured. Building the client makes no network call.
func spendSource(ctx context.Context, cfg *config.Config) (metrics.SpendSource, error) {
	if cfg.AWSBudgetName == "" {
		return nil, nil //nolint:nilnil // no source is a valid answer: the overview then shows the total as unavailable
	}
	s, err := budgets.NewAWS(ctx, cfg.AWSAccountID, cfg.AWSBudgetName, spendTTL)
	if err != nil {
		return nil, fmt.Errorf("aws spend: %w", err)
	}

	return s, nil
}

// signupBurstFrom is the sign-ups-a-day warning threshold of the active settings; 0 (no warning) when there is no
// active set or it cannot be read.
func signupBurstFrom(src *settings.AuthSource) func(context.Context) int {
	return func(ctx context.Context) int {
		g, err := src.ActiveGlobal(ctx)
		if err != nil {
			return 0
		}

		return g.Admin.SignupBurstPerDay
	}
}

// capFrom is the active user cap, nil when there is none or it cannot be read (the overview then shows no cap).
func capFrom(src *settings.AuthSource) func(context.Context) *int {
	return func(ctx context.Context) *int {
		n, capped, err := src.MaxActiveUsers(ctx)
		if err != nil || !capped {
			return nil
		}

		return &n
	}
}

// sitesFrom is the job sites by key (enabled flag and note) of the active settings with the admin's pending changes
// applied, so a source switched off on the Companies page shows Disabled here too (v1-41). It is nil when there is no
// active set or it, or the pending changes, cannot be read (the overview then shows every source as enabled).
func sitesFrom(src *settings.AuthSource, q *store.Queries) func(context.Context) map[string]settings.SiteState {
	return func(ctx context.Context) map[string]settings.SiteState {
		set, err := src.ActiveSet(ctx)
		if err != nil || set == nil {
			return nil
		}

		overlay, err := settings.LoadOverlay(ctx, q)
		if err != nil {
			return nil
		}

		return set.WithOverlay(overlay, set.AddRule()).SiteStates()
	}
}
