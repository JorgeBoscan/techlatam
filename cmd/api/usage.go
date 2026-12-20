package main

import (
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
	"github.com/JorgeBoscan/techlatam/internal/usage"
)

// usageOptions turns on the usage dashboard: the three admin tabs, the screen beacon, the request counter and CV
// statistics (F15). Admin
// and test accounts are left out of every figure and every count (the active settings' lists). The Overview's own
// figures come from a metrics service built the same way as GET /v1/admin/metrics.
func usageOptions(
	cfg *config.Config, pool *pgxpool.Pool, src *settings.AuthSource, pause *pauseWiring, logger *slog.Logger,
) ([]httpapi.ServerOption, error) {
	overview, err := newMetricsService(cfg, pool, src, pause, logger)
	if err != nil {
		return nil, err
	}

	var extra []string
	if cfg.AuthMode == config.AuthModeDev {
		extra = append(extra, auth.DevAdminEmail) // dev has the one fixed admin and no settings list
	}

	q := store.New(pool)
	excluded := usage.ExcludedFrom(src, extra...)

	svc, err := usage.New(usage.Config{
		Store: q, Overview: overview, Excluded: excluded, MinGroup: usage.MinGroupFrom(src),
	})
	if err != nil {
		return nil, fmt.Errorf("usage: %w", err)
	}

	counter := usage.NewCounter(q, excluded, logger)

	cvStats, err := cvStatisticsOption(pool, src, excluded) // the same excluded accounts as the tabs
	if err != nil {
		return nil, err
	}

	return []httpapi.ServerOption{
		httpapi.WithAdminUsage(svc), httpapi.WithScreenCounter(counter), httpapi.WithRequestCounter(counter), cvStats,
	}, nil
}
