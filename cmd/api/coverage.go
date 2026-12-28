package main

import (
	"context"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/coverage"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

// coverageOption turns on GET /v1/public/coverage: the same document `cmd/stats coverage` writes at deploy
// (coverage.Current and Marshal), kept in memory and cached at the edge for the configured times.
func coverageOption(cfg *config.Config, base Base) httpapi.ServerOption {
	build := func(ctx context.Context) ([]byte, error) {
		f, err := coverage.Current(ctx, base.Queries, activeSet{base.Source}, time.Now())
		if err != nil {
			return nil, err
		}

		return coverage.Marshal(f, base.Validator)
	}

	return httpapi.WithCoverage(build,
		httpapi.CoverageConfig{Memory: cfg.CoverageMemory, CacheSeconds: cfg.CoverageCacheSeconds})
}
