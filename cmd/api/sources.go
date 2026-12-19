package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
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

// keyMaxEventAge is how long the ingest function's queue keeps an async invoke before dropping it: the value of
// maximum_event_age_in_seconds in infra/modules/ingest/main.tf. defaultMaxEventAgeSeconds is that value; a test reads
// the .tf file and fails when the two differ, so the default cannot drift from the infrastructure.
const (
	keyMaxEventAge            = "INGEST_MAX_EVENT_AGE_SECONDS"
	defaultMaxEventAgeSeconds = 3600
)

// maxEventAge reads INGEST_MAX_EVENT_AGE_SECONDS: unset means the default; anything that is not a positive whole number
// of seconds is a startup error, as for INGEST_TIMEOUT_SECONDS.
func maxEventAge(getenv func(string) string) (time.Duration, error) {
	raw := getenv(keyMaxEventAge)
	if raw == "" {
		return defaultMaxEventAgeSeconds * time.Second, nil
	}

	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive whole number of seconds", keyMaxEventAge)
	}

	return time.Duration(n) * time.Second, nil
}

// sourcesOption turns on the admin Sources tab: GET /v1/admin/sources, POST /v1/admin/sources/{source}/rerun and
// GET /v1/admin/sources/{source}/failures.
func sourcesOption(
	cfg *config.Config,
	pool *pgxpool.Pool,
	src *settings.AuthSource,
	logger *slog.Logger,
) (httpapi.ServerOption, error) {
	eventAge, err := maxEventAge(os.Getenv)
	if err != nil {
		return nil, err
	}

	svc, err := sourcesadmin.New(sourcesadmin.Config{
		Pool:          pool,
		Settings:      src,
		Starter:       ingestStarter(cfg, pool, logger),
		IngestTimeout: cfg.IngestTimeout,
		MaxEventAge:   eventAge,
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
		Run: func(ctx context.Context, source, board string) error {
			if err := pass.Run(ctx, pool, io.Discard, pass.Options{Only: source, Board: board}); err != nil {
				return fmt.Errorf("ingest %s: %w", source, err)
			}

			return nil
		},
		Timeout: timeout,
		Log:     logger,
	}
}
