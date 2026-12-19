package main

import (
	"errors"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/companiesadmin"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/httpapi"
	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// companiesOption turns on the admin Companies and sources page: GET and POST /v1/admin/companies, its export,
// activate, disable and check, and PUT /v1/admin/sources/{source}/enabled. A one-company Check starts the same ingest
// function as a source re-run (AGENTS.md exception 7), through the same starter.
func companiesOption(
	cfg *config.Config,
	pool *pgxpool.Pool,
	src *settings.AuthSource,
	logger *slog.Logger,
) (httpapi.ServerOption, error) {
	eventAge, err := maxEventAge(os.Getenv)
	if err != nil {
		return nil, err
	}

	v, err := schema.New()
	if err != nil {
		return nil, errors.New("companies: the export schema cannot be loaded")
	}

	svc, err := companiesadmin.New(companiesadmin.Config{
		Pool:          pool,
		Settings:      src,
		Starter:       ingestStarter(cfg, pool, logger),
		Schemas:       v,
		IngestTimeout: cfg.IngestTimeout,
		MaxEventAge:   eventAge,
		Log:           logger,
	})
	if err != nil {
		return nil, errors.New("companies: the companies service could not be built")
	}

	return httpapi.WithAdminCompanies(svc), nil
}
