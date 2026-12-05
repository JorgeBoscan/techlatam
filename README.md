# TechLatam

**Tech jobs you can actually take from Latin America**, ranked for you and served to your AI assistant through MCP, plus a simple website.

TechLatam collects open jobs at tech companies (all roles: engineering, product, design, data, sales, support and more) from sources whose terms allow it, works out which countries can apply, and ranks them against your profile with an explainable score. Every job shows where it came from and links to the original posting.

> Status: in development. v0 coming soon at [techlatam.dev](https://techlatam.dev).

## How it works
- **Connect your AI** (Claude, ChatGPT, Cursor or any MCP client) and ask "what's new for me today?".
- **Or use the website:** sign in with Google, set up your profile, see today's ranked list.
- **Deterministic and explainable:** no AI in parsing, eligibility or ranking; every score shows its breakdown.
- **Private by design:** no CV files or contact details stored; no trackers.

## Documentation
- [Product requirements](docs/PRD.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Decisions](docs/DECISIONS.md)
- [Rules for coding agents](AGENTS.md)
- [Security policy](SECURITY.md)

## Getting started
Machine setup (Go, Node, Docker, the scanners): [SETUP.md](SETUP.md) (written so Claude Code can run it for you), excluded from the time below. **This includes installing web dependencies** (`npm ci --ignore-scripts` in `web/`, SETUP.md §7) — skip it and `make lint` fails with `eslint: command not found`. For anything else, see [docs/INDEX.md](docs/INDEX.md).

Once the machine is set up, this is the whole local loop — five commands, no cloud account:

```bash
git clone <repo> && cd techlatam
cp .env.example .env          # 1. fake values only; no secret to obtain
make up                       # 2. Postgres 18.7 + Mailpit, then migrate from zero
make generate                 # 3. must leave zero changes to tracked files
make lint                     # 4. zero findings
make test                     # 5. Go unit + race, integration on Postgres, web tests
```

What to expect: `docker compose ps` shows two healthy services (`db`, `mailpit`); the Mailpit inbox is at `http://localhost:8025`; after `make run-api`, `curl localhost:8080/healthz` returns `{"status":"ok"}`; after `make run-mcp`, an MCP client completes the handshake and reports **zero tools** — that is the correct result for this stage, not a bug.

`.env.example` gives the API port 8080 (`API_PORT`) and the MCP server port 8081 (`MCP_PORT`, served at `http://localhost:8081/mcp`), so `make run-api` and `make run-mcp` can run at the same time.

Each git worktree needs its own `TEST_DATABASE_URL` (see `AGENTS.md` "Worktrees"); `make test` creates that database if missing and resets it at the start of every run. The Postgres and Mailpit containers are shared across worktrees, but **run `make up` from one worktree only**: Compose names its project after the directory, so running `make up` again from a *different* worktree starts a second, unpublished-port project instead of reusing the first. Re-running `make up` in the worktree that started the stack is safe and a no-op; other worktrees should just use the running stack. Never run `docker compose down` while other work may depend on it — doing it from the wrong worktree removes the wrong project.

**One-time upgrade if your stack predates the Postgres 18.7 pin:** 18+ images store data in a major-version-specific subdirectory (see https://github.com/docker-library/postgres/pull/1259), so a `techlatam-db-data` volume initialized by Postgres 17 has no such subdirectory and the image's startup guard refuses to proceed. `make up` (or `docker compose up`) will exit with the Postgres image's own refusal, starting `Error: in 18+, these Docker images are configured to store database data in a format which is compatible with "pg_ctlcluster"` and naming the conflicting path as `/var/lib/postgresql`. If you see that, run `docker compose down -v` once to discard the old volume — this is safe because every local table is rebuilt from zero by `make migrate` plus `/data-sample`; nothing in it is data you created and need to keep.

**What doesn't work yet:** no sign-in, no ranked list, no website pages beyond the skeleton. Every v0 route answers `501 not_implemented`. That's the correct state for this stage, not a broken product.

## Collecting jobs locally

```bash
go run ./cmd/admin load-data ./data-sample   # validate the sample settings and make them the active set
make ingest                                  # one full collection pass, local services, active settings
go run ./cmd/admin skipped --counts          # how many jobs the settings skipped, and why
```

The settings are plain data files (`settings/global.yaml`, `settings/sites/*.yaml`, `settings/companies/*.yaml`, plus the parsing, places, taxonomy and scoring files), validated against JSON Schemas, with no code and no release needed to add a company, correct a limit or skip a kind of job. They live in the database as one active set: `admin load-data <dir>` loads a local folder (`./data-sample` for local runs), and `make ingest` reads the active set, so run `load-data` first. `admin refresh-config` loads the private data repo from GitHub instead, using `SETTINGS_REPO`, `SETTINGS_REF` and a token (`SETTINGS_TOKEN` locally, or `SETTINGS_TOKEN_PARAM`, the Parameter Store name, on AWS); the admin endpoint `POST /v1/admin/settings/refresh` does the same. `refresh-config` exits `0` activated or unchanged, `2` the files are invalid, `3` the repository could not be read (unreachable, bad token, timeout, size limit) and `1` for anything else. `make ingest` exits `0` only when every enabled source finished `ok`; a source failure and a startup failure (a bad config, an invalid data file) exit with different non-zero codes, so a caller can tell them apart without reading anything further.

Afterwards, `source_runs` holds each source's last outcome and error, and `jobs` holds what was collected — see [`quickstart.md`](kitty-specs/v0-02-ingestion-01M8P616/quickstart.md) for the exact queries and a walkthrough of the behaviour that matters (re-runs, updates, the two-miss closure rule, failure isolation).

The settings set also holds the parsing rules (`parsing/rules.yaml`, `parsing/red_flags.yaml`) and the places (`geo/aliases.yaml`, `geo/regions.yaml`). They are read before any source is contacted: a pattern that does not compile, an output a field does not allow or a file that breaks its schema is refused before anything changes: `load-data` and `refresh-config` exit `2`. The error names the file and, for a problem in one entry of the rules, red-flag or region files, the entry number; a broken alias file or broken YAML gives the file only. It never shows the file's content. Each job gets a work mode, a published salary (only from the fields a source sends), a seniority (from the title) and red flags, plus the countries that can apply. Until the eligibility rules exist, a job with a red flag is `restricted` and every other job is `unknown`.

**What this stage does not do:** nothing is ranked, no currency is converted, salary is not read from free text, and no website page or MCP tool shows a collected job yet — collection only populates the database for a later mission to build on.

## Measuring the parsing

```bash
make eval                # writes .eval/latest.json (git-ignored)
```

`make eval` reads a fixed set of invented jobs (English, Spanish, Portuguese) with the rules in `./data-sample` (passed with `-data`) and writes JSON: accuracy and unknown share per feature, country accuracy, precision and recall per region, and the average time to read one 20 KB job with 200 rules. The jobs are invented, so **the numbers show regressions between rule versions, not real-world accuracy**. The report holds no job text.

## License
[Functional Source License 1.1, Apache 2.0 future license (FSL-1.1-ALv2)](LICENSE.md). You can use, modify and share TechLatam for any purpose except offering a competing product or service; each version becomes available under the Apache License 2.0 two years after its release. Curated data is not part of this repository.
