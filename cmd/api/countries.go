package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/countrystats"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// activeSet reads the active settings set through the shared source, for the public documents: the countries and
// coverage builders ask only for the set, never for its id.
type activeSet struct{ src *settings.AuthSource }

func (a activeSet) Active(ctx context.Context) (*settings.Set, pgtype.UUID, error) {
	set, err := a.src.ActiveSet(ctx)

	return set, pgtype.UUID{}, err
}

// countriesOption turns on GET /v1/public/countries: the same document `cmd/stats countries` writes at deploy
// (countrystats.Current and Marshal), kept in memory and cached at the edge for the configured times.
func countriesOption(cfg *config.Config, base Base) httpapi.ServerOption {
	build := func(ctx context.Context) ([]byte, error) {
		f, err := countrystats.Current(ctx, base.Queries, activeSet{base.Source}, time.Now())
		if err != nil {
			return nil, err
		}

		return countrystats.Marshal(f, base.Validator)
	}

	return httpapi.WithCountries(build,
		httpapi.CountriesConfig{Memory: cfg.CountriesMemory, CacheSeconds: cfg.CountriesCacheSeconds})
}
