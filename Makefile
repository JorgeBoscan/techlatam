# techlatam — see AGENTS.md "Commands" and kitty-specs/.../quickstart.md.
SHELL := /usr/bin/env bash

# Load .env if present, so targets work without the caller exporting
# variables by hand. Each target that needs a variable from it checks for
# the variable directly and fails with a clear message if it is missing.
ifneq (,$(wildcard .env))
include .env
export
endif

.DEFAULT_GOAL := help

# Go test binaries `make test` runs at once (go test -p). Why this number: DECISIONS, v0-32.
GO_TEST_PARALLEL ?= 8

.PHONY: help fmt lint test generate up down migrate migrate-status run-api run-mcp load e2e lighthouse eval eval-gate eval-live ingest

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
		python3 -I infra/scripts/check-api-routes.py; \
		infra/scripts/check-api-routes_test.sh; \
		( cd infra && tflint --init --config "$$PWD/.tflint.hcl" && \
		  for sub in envs modules; do [ -d "$$sub" ] || continue; \
		    tflint --recursive --chdir "$$sub" --config "$$PWD/.tflint.hcl" || exit 1; \
		  done ); \
	else echo "skip: infra/ has no Terraform yet (WP08)"; fi

test: ## Reset the test databases, then run Go (-race), integration and website tests in parallel
	@test -f evals/$$(cat VERSION).json || { echo "evals/$$(cat VERSION).json is missing: run make eval"; exit 1; }
	scripts/dev/testdb.sh
	scripts/dev/env-parity_test.sh
	scripts/dev/preflight_test.sh
	.claude/hooks/orchestrator-output-guard_test.sh
	# -count=1 is load-bearing, not hygiene: Go's test cache does not key on
	# database state, so a cached pass would be a pass against a database that
	# was reset since (only the elapsed time betrays it).
	#
	# Go packages run in parallel (v0-32; supersedes v0-02's -p 1): each package
	# that touches Postgres resets and migrates a database of its own, named
	# after TEST_DATABASE_URL plus the package path (internal/testdb), so no
	# package drops another's schema mid-run ("no schema has been selected to
	# create in"). The per-package databases are reused on the next run, not
	# created anew. GO_TEST_PARALLEL (default at the top) caps the test
	# binaries running at once; see DECISIONS, v0-32.
	#
	# The website build and unit tests run at the same time as the Go tests,
	# each into its own log, printed one after the other once both finish;
	# either failing fails the target. The build is
	# load-bearing: web/src/app/not-found.build.test.ts asserts on
	# web/out/404.html, and it rebuilds every run so a stale out/ cannot pass.
	# Once built, the deploy scripts' RealBuild tests run on that real export in
	# the same branch (the Go run above skips them without DEPLOY_TEST_BUILD_DIR),
	# so the page list, the short addresses and the pages the check compares come
	# from what the website really produces.
	@logs="$$(mktemp -d)"; trap 'rm -f "$$logs/go.log" "$$logs/web.log"; rmdir "$$logs"' EXIT; \
	SKIP_TIMING_TESTS=1 go tool gotestsum -- -race -count=1 -p $(GO_TEST_PARALLEL) ./... > "$$logs/go.log" 2>&1 & go_pid=$$!; \
	web_pid=""; if [ -f web/package.json ]; then \
		( (cd web && npm run build && npm test) && \
		DEPLOY_TEST_BUILD_DIR=web/out go tool gotestsum -- -race -count=1 -run 'RealBuild' ./scripts/deploy/... \
		) > "$$logs/web.log" 2>&1 & web_pid=$$!; \
	else echo "skip: web tests not set up yet (WP07); no web build to test the deploy scripts against" \
		> "$$logs/web.log"; fi; \
	wait $$go_pid; go_status=$$?; web_status=0; \
	if [ -n "$$web_pid" ]; then wait $$web_pid; web_status=$$?; fi; \
	echo "==> Go tests (exit $$go_status)"; cat "$$logs/go.log"; \
	echo "==> Website build, unit tests and deploy scripts on the build (exit $$web_status)"; cat "$$logs/web.log"; \
	if [ $$go_status -ne 0 ] || [ $$web_status -ne 0 ]; then \
		echo "FAILED: Go tests exit $$go_status, website exit $$web_status" >&2; exit 1; fi
	# NFR timing tests skip in the parallel run above (SKIP_TIMING_TESTS) and are
	# timed here alone, so the machine's load does not decide them (v0-32).
	go tool gotestsum -- -race -count=1 -run 'UnderASecond' ./internal/jobs/... ./internal/httpapi/...

# The eval reads the committed sample folder explicitly (-data ./data-sample, read through os.DirFS), not a data
# folder setting: no program has one any more, and the sample is the invented data.
# The AI re-ranking is scored from committed recordings (make eval-live POOL=rules RECORD=...): the frozen set's, and a
# real-size one the cost per ranking is read from. `make eval` and `make eval-gate` never call a provider.
AI_RECORDINGS = -ai-recordings internal/evallive/testdata/recorded -ai-cost-recordings internal/evallive/testdata/recorded-realsize

eval: ## Run the parser, eligibility, rules ranking and recorded AI re-ranking evals; write results as JSON, evals/<VERSION>.json and the README section
	@mkdir -p .eval
	@if go list ./internal/eval/... >/dev/null 2>&1; then \
		go run ./internal/eval -data ./data-sample -out .eval/latest.json -release evals/$(shell cat VERSION).json \
			-readme README.md -evals evals $(AI_RECORDINGS); \
	else echo "skip: no evals yet (fixtures arrive with the parser and ranking work)"; fi

# Fails when a metric is worse than in the newest evals/*.json on BASE_REF by more than evals/tolerances.yaml allows,
# or when evals/<VERSION>.json or the README quality section is not what a fresh `make eval` writes. It writes nothing
# under evals/ or README.md. A deliberate drop is accepted by raising the tolerance in the same PR.
BASE_REF ?= main
eval-gate: ## Compare a fresh eval with the newest release file on BASE_REF (default main); exit 1 on a regression or a stale file
	@git rev-parse --verify --quiet "$(BASE_REF)^{commit}" >/dev/null || { echo "eval-gate: BASE_REF '$(BASE_REF)' is not a commit (fetch it, or pass BASE_REF=<ref>)" >&2; exit 2; }
	@mkdir -p .eval
	@go run ./internal/eval -data ./data-sample -out .eval/gate-full.json -release .eval/gate-head.json $(AI_RECORDINGS)
	@file=$$(git ls-tree --name-only $(BASE_REF) evals/ | grep -E '^evals/[0-9]+\.[0-9]+\.[0-9]+\.json$$' | sort -V | tail -n 1); \
	base=""; \
	if [ -n "$$file" ]; then git show "$(BASE_REF):$$file" > .eval/gate-base.json && base="-base .eval/gate-base.json"; fi; \
	go run ./internal/eval/gate -head .eval/gate-head.json $$base -ref $(BASE_REF) -tolerances evals/tolerances.yaml \
		-release evals/$(shell cat VERSION).json -readme README.md -evals evals

# Calls the paid provider (never in CI): needs AI_PROVIDER_API_KEY in the environment and stops before BUDGET_USD.
# The model answers are always recorded to .eval/recorded-<date>/ (git-ignored; answers only, no key or headers) so a run
# can be re-scored for free with -replay. RECORD=internal/evallive/testdata/recorded records somewhere else instead.
# POOL=rules ranks what the monthly AI run sends (the person's best 30 rules matches, best first, in the person's language):
# the recording `make eval` scores. REPEATS=n ranks each persona n times (the eval averages them).
eval-live: ## Rank the ranking fixtures with real models (MODELS=a,b BUDGET_USD=1; FIXTURES=dir, EFFORT=none|low|..., POOL=rules|labelled and REPEATS=n are passed through to the runner, e.g. FIXTURES=internal/evallive/testdata/realsize); prints a table, writes .eval/live-<date>.json
	@test -n "$(MODELS)" -a -n "$(BUDGET_USD)" || { echo "usage: make eval-live MODELS=id1,id2 BUDGET_USD=1 [FIXTURES=dir] [EFFORT=level] [POOL=rules] [REPEATS=n]"; exit 2; }
	go run ./internal/evallive -data ./data-sample -models "$(MODELS)" -budget "$(BUDGET_USD)" -out .eval $(if $(RECORD),-record "$(RECORD)") $(if $(FIXTURES),-fixtures "$(FIXTURES)") $(if $(EFFORT),-effort "$(EFFORT)") $(if $(POOL),-pool "$(POOL)") $(if $(REPEATS),-repeats "$(REPEATS)")

generate: ## Regenerate committed code from api/openapi.yaml and /schemas
	go tool oapi-codegen -config oapi-codegen.yaml api/openapi.yaml
	@if [ -f web/package.json ]; then cd web && npx openapi-typescript ../api/openapi.yaml -o src/types/api.d.ts; \
		else echo "skip: website types not set up yet (WP07)"; fi
	go tool sqlc generate

up: ## Start Postgres (docker compose), then apply migrations
	scripts/dev/preflight.sh
	docker compose up -d --wait
	$(MAKE) migrate

down: ## Stop Postgres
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

# k6 image, pinned by digest (k6 v2.4.0). Docker only; nothing is installed on the host.
K6_IMAGE ?= grafana/k6@sha256:3d8e5c7f1d53ec59408c2ffbd9943602a0985ffcbd4a2430ec00f3ffca89796e
# .env defines API_URL and MCP_URL for the host, so the container's default is built from the ports; only a value
# given on the command line (`make load API_URL=...`) replaces it.
LOAD_API_URL = $(if $(filter command line,$(origin API_URL)),$(API_URL),http://host.docker.internal:$(API_PORT))
LOAD_MCP_URL = $(if $(filter command line,$(origin MCP_URL)),$(MCP_URL),http://host.docker.internal:$(MCP_PORT)/mcp)

load: ## Load-test the local stack with k6 in Docker (run-api and run-mcp up; see docs/LOAD.md); not part of make test
	docker run --rm -i --add-host=host.docker.internal:host-gateway -v "$(CURDIR)/loadtest:/scripts:ro" \
		-e API_URL=$(LOAD_API_URL) -e MCP_URL=$(LOAD_MCP_URL) \
		-e ADMIN_SUGGEST_PER_MINUTE -e ADDED_JOBS_DAILY_LIMIT -e OAUTH_REGISTRATIONS_PER_HOUR \
		-e MCP_CALLS_PER_HOUR -e MCP_JOBS_PER_DAY -e USER_BEARER -e ADMIN_BEARER \
		$(K6_IMAGE) run /scripts/main.js

e2e: ## Run Playwright (phone 390x844, desktop 1440x900) against a built static export
	node --test web/e2e/checks/scan-build-output.test.ts
	# build:e2e, not build: the e2e export enables the in-memory stand-in API,
	# without which no session resolves and every signed-in page is blank.
	# See web/e2e/playwright.config.ts's webServer comment.
	cd web && npm run build:e2e
	node web/e2e/checks/scan-build-output.ts web/out
	cd web && npx playwright test -c e2e/playwright.config.ts

lighthouse: ## Run Lighthouse CI (mobile default + desktop) against a built static export; minimums in web/lighthouserc.cjs
	cd web && npm run build
	node web/e2e/checks/scan-build-output.ts web/out
	cd web && npx lhci autorun
	cd web && npx lhci autorun --collect.settings.preset=desktop --upload.outputDir=.lighthouseci-desktop

ingest: ## Run one full collection pass against local services and the sample data
	go run ./cmd/ingest
