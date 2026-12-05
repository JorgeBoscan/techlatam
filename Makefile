# TechLatam — see AGENTS.md "Commands" and kitty-specs/.../quickstart.md.
SHELL := /usr/bin/env bash

# Load .env if present, so targets work without the caller exporting
# variables by hand. Each target that needs a variable from it checks for
# the variable directly and fails with a clear message if it is missing.
ifneq (,$(wildcard .env))
include .env
export
endif

.DEFAULT_GOAL := help

.PHONY: help fmt lint test generate up down migrate migrate-status run-api run-mcp e2e lighthouse ingest spec-kitty-patch

help: ## List every target with its one-line description
	@grep -hE '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

fmt: ## Apply formatters: Go (golangci-lint fmt), and the website's when set up
	golangci-lint fmt
	@if [ -f web/package.json ]; then cd web && npm run fmt; \
		else echo "skip: web/ not set up yet (WP07)"; fi

lint: ## Run every linter with zero warnings: Go, website and Terraform
	golangci-lint run
	@if [ -f web/package.json ]; then cd web && npm run lint; \
		else echo "skip: web lint not set up yet (WP07)"; fi
	@if ls infra/envs/*/*.tf >/dev/null 2>&1; then \
		set -e; \
		terraform fmt -check -recursive infra; \
		for env in infra/envs/*/; do \
			echo "  terraform validate $$env"; \
			( cd "$$env" && terraform init -backend=false -input=false >/dev/null && terraform validate ); \
		done; \
		( cd infra && tflint --init --config "$$PWD/.tflint.hcl" && \
		  for sub in envs modules; do [ -d "$$sub" ] || continue; \
		    tflint --recursive --chdir "$$sub" --config "$$PWD/.tflint.hcl" || exit 1; \
		  done ); \
	else echo "skip: infra/ has no Terraform yet (WP08)"; fi

test: ## Reset the test database, then run Go (-race), integration and website tests
	scripts/dev/testdb.sh
	scripts/dev/env-parity_test.sh
	scripts/dev/preflight_test.sh
	scripts/dev/spec-kitty-patch_test.sh
	# -count=1 is load-bearing, not hygiene: the line above resets the test
	# database, and Go's test cache does not key on database state. Without it a
	# cached pass is a pass against a database that was just wiped, and only the
	# elapsed time betrays it (1.4s cached vs 5.6s real on this suite).
	#
	# -p 1 runs package test binaries serially. internal/store and
	# internal/ingest each DROP SCHEMA and re-run goose against the same
	# TEST_DATABASE_URL, so the default cross-package parallelism makes
	# this target intermittently red ("no schema has been selected to
	# create in"). Maintainer-authorised fix, mission v0-02 -- observed on
	# that tree only; main and v0-06's lane could not reproduce it across
	# nine consecutive uncached runs, and it costs roughly 4x per run. See
	# PR #10's "-p 1" section: keep or strip deliberately, not silently.
	go tool gotestsum -- -race -count=1 -p 1 ./...
	# The build is load-bearing, not convenience: web/src/app/not-found.build.test.ts
	# asserts on web/out/404.html, so without a build this target fails with ENOENT
	# on any clean checkout — and AGENTS.md mandates `make test` before every commit.
	# CI hid this by building in a separate job. Building unconditionally rather than
	# only when web/out is missing is deliberate: a stale out/ would let a build test
	# pass against output that was never regenerated, which is the false green this
	# test exists to prevent. (The test exists because a bare 404 shipped once.)
	@if [ -f web/package.json ]; then cd web && npm run build && npm test; \
		else echo "skip: web tests not set up yet (WP07)"; fi
	# The deploy scripts' tests ran above against a pretend `aws` and local
	# servers. These two also run them on the real export just built, so the
	# page list, the short addresses and the pages the check compares come from
	# what the website really produces. Without DEPLOY_TEST_BUILD_DIR they skip.
	@if [ -f web/package.json ]; then \
		DEPLOY_TEST_BUILD_DIR=web/out go tool gotestsum -- -race -count=1 -run 'RealBuild' ./scripts/deploy/...; \
		else echo "skip: no web build to test the deploy scripts against"; fi

# The eval reads the committed sample folder explicitly (-data ./data-sample, read through os.DirFS), not a data
# folder setting: no program has one any more, and the sample is the invented data.
eval: ## Run the parser, eligibility and ranking evals; write results as JSON
	@mkdir -p .eval
	@if go list ./internal/eval/... >/dev/null 2>&1; then \
		go run ./internal/eval -data ./data-sample -out .eval/latest.json; \
	else echo "skip: no evals yet (fixtures arrive with the parser and ranking work)"; fi

generate: ## Regenerate committed code from api/openapi.yaml and /schemas
	go tool oapi-codegen -config oapi-codegen.yaml api/openapi.yaml
	@if [ -f web/package.json ]; then cd web && npx openapi-typescript ../api/openapi.yaml -o src/types/api.d.ts; \
		else echo "skip: website types not set up yet (WP07)"; fi
	go tool sqlc generate

up: ## Start Postgres and Mailpit (docker compose), then apply migrations
	scripts/dev/preflight.sh
	docker compose up -d --wait
	$(MAKE) migrate

down: ## Stop Postgres and Mailpit
	docker compose down

migrate: ## Apply pending database migrations
	@test -n "$$DATABASE_URL" || { echo "migrate: DATABASE_URL is not set; copy .env.example to .env" >&2; exit 1; }
	go tool goose -dir internal/store/migrations postgres "$$DATABASE_URL" up

migrate-status: ## Show which migrations are applied
	@test -n "$$DATABASE_URL" || { echo "migrate-status: DATABASE_URL is not set; copy .env.example to .env" >&2; exit 1; }
	go tool goose -dir internal/store/migrations postgres "$$DATABASE_URL" status

run-api: ## Run the HTTP API locally
	go run ./cmd/api

run-mcp: ## Run the MCP server locally
	go run ./cmd/mcp

e2e: ## Run Playwright (phone 390x844, desktop 1440x900) against a built static export
	node --test web/e2e/checks/scan-build-output.test.ts
	# build:e2e, not build: the e2e export enables the in-memory stand-in API,
	# without which no session resolves and every signed-in page is blank.
	# See web/e2e/playwright.config.ts's webServer comment.
	cd web && npm run build:e2e
	node web/e2e/checks/scan-build-output.ts web/out
	cd web && npx playwright test -c e2e/playwright.config.ts

lighthouse: ## Run Lighthouse CI (mobile default + desktop) against a built static export; minimums in web/lighthouserc.json
	cd web && npm run build
	node web/e2e/checks/scan-build-output.ts web/out
	cd web && npx lhci autorun
	cd web && npx lhci autorun --collect.settings.preset=desktop --upload.outputDir=.lighthouseci-desktop

ingest: ## Run one full collection pass against local services and the sample data
	go run ./cmd/ingest

spec-kitty-patch: ## Apply our local fixes to the installed Spec Kitty; rerun after every install or upgrade
	scripts/dev/spec-kitty-patch.sh
