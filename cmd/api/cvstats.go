package main

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/cvstats"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/store"
)

// cvStatisticsOption turns on CV statistics (F15): the consent routes and the admin figures. The text version and the
// minimum group and the person share are read from the active settings on every call, so a settings refresh takes
// effect at once. With no active set the consent is unavailable, the minimum group is 20 and the share is 50.
func cvStatisticsOption(
	pool *pgxpool.Pool, src *settings.AuthSource, excluded func(context.Context) ([]string, error),
) (httpapi.ServerOption, error) {
	svc, err := cvstats.New(cvstats.Config{
		Store:    store.New(pool),
		Excluded: excluded,
		Version: func(ctx context.Context) string {
			if set, err := src.ActiveSet(ctx); err == nil {
				return set.CVStatisticsConsentTextVersion()
			}

			return ""
		},
		Vocabulary: settings.NewScoringFrom(src).Vocabulary,
		MinGroup: func(ctx context.Context) int {
			if set, err := src.ActiveSet(ctx); err == nil {
				return set.CVStatisticsMinGroup()
			}

			return settings.MinCVStatisticsGroup
		},
		MaxPersonShare: func(ctx context.Context) int {
			if set, err := src.ActiveSet(ctx); err == nil {
				return set.CVStatisticsMaxPersonShare()
			}

			return settings.MaxCVStatisticsPersonShare
		},
	})
	if err != nil {
		return nil, fmt.Errorf("cv statistics: %w", err)
	}

	return httpapi.WithCVStatistics(svc), nil
}
