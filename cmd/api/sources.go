package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/ingest/pass"
	"github.com/JorgeBoscan/techlatam/internal/platform/ingestrun"
	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/sourcesadmin"
)

// localIngestTimeout bounds a re-run in the API process when INGEST_TIMEOUT_SECONDS is not set.
const localIngestTimeout = 15 * time.Minute

// sourcesOption turns on the admin Sources tab: GET /v1/admin/sources and POST /v1/admin/sources/{source}/rerun.
func sourcesOption(
	cfg *config.Config,
	pool *pgxpool.Pool,
	src *settings.AuthSource,
	logger *slog.Logger,
) (httpapi.ServerOption, error) {
	svc, err := sourcesadmin.New(sourcesadmin.Config{
		Pool:          pool,
		Settings:      src,
		Starter:       ingestStarter(cfg, pool, logger),
		IngestTimeout: cfg.IngestTimeout,
		Log:           logger,
	})
	if err != nil {
		return nil, errors.New("sources: the re-run service could not be built")
	}

	return httpapi.WithAdminSources(svc), nil
}

// ingestStarter is how a re-run starts: an async invoke of the one configured ingest function in AWS
// (INGEST_FUNCTION_NAME, AGENTS.md exception 7), the same pass in a goroutine of this process otherwise.
func ingestStarter(cfg *config.Config, pool *pgxpool.Pool, logger *slog.Logger) ingestrun.Starter {
	if cfg.IngestFunctionName != "" {
		return &ingestrun.Lambda{Function: cfg.IngestFunctionName}
	}

	timeout := cfg.IngestTimeout
	if timeout <= 0 {
		timeout = localIngestTimeout
	}

	return ingestrun.Local{
		Run: func(ctx context.Context, source string) error {
			if err := pass.Run(ctx, pool, io.Discard, pass.Options{Only: source}); err != nil {
				return fmt.Errorf("ingest %s: %w", source, err)
			}

			return nil
		},
		Timeout: timeout,
		Log:     logger,
	}
}
