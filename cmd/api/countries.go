package main

import (
	"context"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/countrystats"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

// countriesOption turns on GET /v1/public/countries: the same document `cmd/stats countries` writes at deploy
// (countrystats.Current and Marshal), kept in memory and cached at the edge for the configured times.
func countriesOption(cfg *config.Config, base Base) httpapi.ServerOption {
	build := func(ctx context.Context) ([]byte, error) {
		f, err := countrystats.Current(ctx, base.Queries, base.Settings, time.Now())
		if err != nil {
			return nil, err
		}

		return countrystats.Marshal(f, base.Validator)
	}

	return httpapi.WithCountries(build,
		httpapi.CountriesConfig{Memory: cfg.CountriesMemory, CacheSeconds: cfg.CountriesCacheSeconds})
}
