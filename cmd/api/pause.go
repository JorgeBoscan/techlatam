package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/airun/rank"
	"github.com/JorgeBoscan/techlatam/internal/ceiling"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/metrics"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// pauseStateTTL is how long an instance reuses the trip state before reading the database again: a trip, or a
// resume, reaches every instance within it (NFR-002).
const pauseStateTTL = time.Minute

// pauseWiring is the service pause as the API sees it (ARCHITECTURE §16): the manual flag of the active settings and
// the automatic pause at the cost ceiling. The kill switch, the overview and the AI guards all read it, so they can
// never disagree about whether the service is paused.
type pauseWiring struct {
	manual func(context.Context) bool
	ceil   *ceiling.Service
	// spend is the AWS month total from the one configured budget; nil when none is configured.
	spend metrics.SpendSource
}

// pausedSettings is the AI guards' settings with the pause of both causes: the manual flag from the settings, or the
// trip. ActiveGlobal and everything else is the settings' own.
type pausedSettings struct {
	rank.Settings
	trip func(context.Context) bool
}

// newPauseWiring builds the pause: the Budgets source once (the overview shows the same figure the check reads), and
// the ceiling service over it and the AI ledger. With no AWS budget configured the automatic check never runs, because
// the AI ledger alone is not the month's spend; an open trip is still honoured. manual is the settings flag.
func newPauseWiring(
	ctx context.Context,
	cfg *config.Config,
	pool *pgxpool.Pool,
	manual interface{ Paused(context.Context) bool },
	logger *slog.Logger,
) (*pauseWiring, error) {
	spend, err := spendSource(ctx, cfg)
	if err != nil {
		return nil, err
	}

	var aws ceiling.SpendSource // a nil metrics.SpendSource must stay a nil interface here

	if spend != nil {
		aws = spend
	} else if cfg.CostCeilingUSD > 0 {
		logger.Info("cost ceiling: no AWS budget configured; automatic pause off")
	}

	ceil, err := ceiling.New(ceiling.Config{
		Pool: pool, AWS: aws, AISpend: store.New(pool).AiSpendThisMonth, CeilingUSD: cfg.CostCeilingUSD,
		StateTTL: pauseStateTTL, CheckEvery: spendTTL, Log: logger,
	})
	if err != nil {
		return nil, err
	}

	return &pauseWiring{manual: manual.Paused, ceil: ceil, spend: spend}, nil
}

// Paused is true when either cause is on: the manual flag, or an open cost-ceiling trip. It reads no role.
func (p *pauseWiring) Paused(ctx context.Context) bool { return p.manual(ctx) || p.ceil.Paused(ctx) }

// Manual is the manual flag alone, for the overview.
func (p *pauseWiring) Manual(ctx context.Context) bool { return p.manual(ctx) }

// Paused implements rank.Settings.
func (p pausedSettings) Paused(ctx context.Context) bool {
	return p.Settings.Paused(ctx) || p.trip(ctx)
}

// tripSource is the trip state only: no spend source, so it never calls Budgets. The ranking function and the AI
// guards use it, since the API instance is the one that decides.
func tripSource(pool *pgxpool.Pool, logger *slog.Logger) (func(context.Context) bool, error) {
	ceil, err := ceiling.New(ceiling.Config{Pool: pool, StateTTL: pauseStateTTL, Log: logger})
	if err != nil {
		return nil, err
	}

	return ceil.Paused, nil
}
