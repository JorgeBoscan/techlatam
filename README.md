# techlatam

**Tech jobs you can actually take from Latin America**, ranked for you and served to your AI assistant through MCP, plus a simple website.

techlatam collects open jobs at tech companies (all roles: engineering, product, design, data, sales, support and more) from sources whose terms allow it, works out which countries can apply, and ranks them against your profile with an explainable score. Every job shows where it came from and links to the original posting.

> Status: v0, launching at [techlatam.dev](https://techlatam.dev).

## How it works
- **Connect your AI** (Claude, ChatGPT, Cursor or any MCP client) and ask "what's new for me today?".
- **Or use the website:** sign in with Google, set up your profile, see today's ranked list.
- **Deterministic and explainable:** parsing, eligibility and ranking are rules and a formula, not AI; every score shows its breakdown.
- **Private by design:** no CV files or contact details stored; no trackers, no third-party scripts.
- **Never auto-applies:** techlatam helps you apply; you send every application yourself.

## Quality numbers
How well the rules read a fixed set of invented jobs, release by release. The same numbers are on the website at [/en/quality](https://techlatam.dev/en/quality). `make eval` writes this section and `evals/<version>.json`; `make eval-gate` fails a PR when a number gets worse than on `main` (tolerances in `evals/tolerances.yaml`).

The AI re-ranking is scored the same way (same personas, labels, P@10 and NDCG@10) from a recording kept in the repository: `make eval-live MODELS=<model> BUDGET_USD=<n> EFFORT=none POOL=rules REPEATS=3 RECORD=internal/evallive/testdata/recorded` ranks each persona against the rules' best 30 matches, as the monthly AI run does, and saves only the model's answers and the ids of the jobs sent (never the prompt, a key or a header). That is a paid call, made by hand and never in CI. `make eval` and `make eval-gate` only read the recording: they never call the provider and need no key. The recording is used while it matches the settings' model and reasoning effort; otherwise this section says "No AI comparison recorded." until a new one is committed.

<!-- quality:start -->
Release 2.9.1, change in points since 2.9.0. Every job in the test set is invented: the numbers show regressions between rule versions, not real-world accuracy.

| Parser field | Accuracy | Unknown share |
|---|---|---|
| employment_type | 100.0% (=) | 88.9% (=) |
| hiring_model | 100.0% (=) | 85.2% (=) |
| languages | 100.0% (=) | 90.7% (=) |
| red_flags | 100.0% (=) | n/a |
| role_family | 98.1% (=) | 1.9% (=) |
| salary | 100.0% (=) | 96.3% (=) |
| seniority | 96.3% (=) | 75.9% (=) |
| skill_years | 100.0% (=) | 0.0% (=) |
| skills | 100.0% (=) | 77.8% (=) |
| skills_nice_to_have | 100.0% (=) | 88.9% (=) |
| work_mode | 100.0% (=) | 55.6% (=) |
| authorization_required | 100.0% (=) | 94.4% (=) |
| tz_window | 100.0% (=) | 92.6% (=) |

| Region | Precision | Recall |
|---|---|---|
| Centroamérica | 100.0% (=) | 100.0% (=) |
| LATAM | 100.0% (=) | 100.0% (=) |
| Sudamérica | 100.0% (=) | 100.0% (=) |
| caribbean | 100.0% (=) | 100.0% (=) |
| worldwide | 100.0% (=) | 100.0% (=) |

| Persona | P@10 | NDCG@10 |
|---|---|---|
| data_engineer_co | 70.0% (=) | 79.7% (=) |
| designer_br | 70.0% (=) | 74.7% (=) |
| engineer_cl | 70.0% (=) | 76.2% (=) |
| sales_mx | 70.0% (=) | 83.9% (=) |

AI re-ranking vs rules (GPT Luna, recorded 2026-12-25). Difference is AI minus rules, in points.

| Persona | Rules P@10 | AI P@10 | Difference | Rules NDCG@10 | AI NDCG@10 | Difference |
|---|---|---|---|---|---|---|
| data_engineer_co | 70.0% | 70.0% | = | 79.7% | 85.4% | +5.6 |
| designer_br | 70.0% | 90.0% | +20.0 | 74.7% | 93.4% | +18.7 |
| engineer_cl | 70.0% | 90.0% | +20.0 | 76.2% | 93.6% | +17.4 |
| sales_mx | 70.0% | 80.0% | +10.0 | 83.9% | 92.9% | +9.0 |

Cost per ranking request, failed calls included: US$0.0016 (real-size prompts).

Country accuracy: 100.0% (=)
<!-- quality:end -->

## Connect your AI (hosted)
1. Sign in at [techlatam.dev](https://techlatam.dev) and fill in your profile.
2. Open **Connect your AI** and create a personal access token. It is shown once; copy it.
3. Add the server to your client. That page shows the exact snippet for Claude Desktop, Claude Code, Codex and Cursor. For Claude Code:

   ```bash
   claude mcp add --transport http techlatam https://mcp.techlatam.dev/mcp \
     --header "Authorization: Bearer <your token>"
   ```

   Any other client: URL `https://mcp.techlatam.dev/mcp`, transport Streamable HTTP, header `Authorization: Bearer <your token>`.

   Clients that take only a URL (Claude Desktop, ChatGPT web) need no token: add `https://mcp.techlatam.dev/mcp`, and the client sends you to TechLatam to sign in and approve.

The tools are `list_new_jobs`, `get_job`, `update_job_status`, `add_job`, `get_profile` and `set_profile`. Every job carries its `source`. The MCP tools never call an AI model.

`add_job` saves one job you found on another site to your own private list (also on the website: "Add a job from anywhere"). The link is stored and never opened; the job is shown only to you, with its origin. A user can add `ADDED_JOBS_DAILY_LIMIT` jobs a day (default 10, UTC days) and `ADDED_JOBS_TOTAL_LIMIT` in total (default 200); admins have no limit. Both are optional settings of the API and the MCP server (see `.env.example`).

## Run it locally
You need **Git, Make, Docker** (running), **Go 1.27** and **Node 26** (the exact versions are pinned in `go.mod` and `.nvmrc`). No cloud account, no secrets: `.env.example` holds fake values only.

```bash
git clone https://github.com/JorgeBoscan/techlatam.git && cd techlatam
cp .env.example .env
make up                                       # Postgres in Docker, then migrations
scripts/dev/quickstart-data.sh                # load the sample settings, without the invented companies
make ingest                                   # collect jobs once, exits 0
```

`make ingest` collects real, public jobs from Get on Board. The sample companies are invented and have no career site to fetch, so `scripts/dev/quickstart-data.sh` loads the sample settings without them. To load the whole sample (for example to test settings), run `go run ./cmd/admin load-data ./data-sample`; then `make ingest` reports those companies as `failed` and exits 1, which is expected.

Then, in two more terminals:

```bash
make run-api     # http://localhost:8080  (curl localhost:8080/healthz → {"status":"ok","version":"0.5.0","commit":"unknown"}; a built binary gives its short commit)
make run-mcp     # http://localhost:8081/mcp
```

### Connect an AI to your local server
`AUTH_MODE=dev` lets you act as a test user with the bearer `dev-user`, no Google needed. Create a personal access token with it, then use the token with the MCP server:

```bash
curl -s -X POST localhost:8080/v1/me/tokens \
  -H 'Authorization: Bearer dev-user' -H 'Content-Type: application/json' \
  -d '{"name":"local"}'
# → {"token":"tlk_…", …}

claude mcp add --transport http techlatam-local http://localhost:8081/mcp \
  --header "Authorization: Bearer tlk_…"
```

Ask your AI to save a profile (for example "I'm a senior backend engineer in Argentina, Go and PostgreSQL, remote only"); it calls `set_profile`, then `list_new_jobs` returns the collected jobs, best match first.

### The website
```bash
cd web && npm ci --ignore-scripts
NEXT_PUBLIC_API_MOCK=1 npm run dev            # http://localhost:3000
```

`NEXT_PUBLIC_API_MOCK=1` runs the site against an in-memory stand-in API, so every page, signed-in ones included, works without Google sign-in.

## Contributing
See [CONTRIBUTING.md](CONTRIBUTING.md): the full tool setup ([SETUP.md](SETUP.md)), `make lint` / `make test` / `make e2e`, and the project rules in [AGENTS.md](AGENTS.md). Security problems: [SECURITY.md](SECURITY.md), never a public issue.

### More you can run
- `go run ./cmd/admin skipped --counts`: how many jobs the settings skipped, and why.
- `make eval`: accuracy of the parsing rules on a fixed set of invented jobs (en/es/pt), written to `.eval/latest.json`. Run directly: `go run ./internal/eval -data ./data-sample [-out FILE]` (`-data` is required, `-out` defaults to `.eval/latest.json`). The jobs are invented, so the numbers show regressions between rule versions, not real-world accuracy.
- `make help`: every target.

The settings (sources, companies, parsing rules, places, taxonomy, scoring) are data files validated against JSON Schemas in [`/schemas`](schemas), never code. `./data-sample` holds an invented sample; the production set lives in a private repository and is loaded with `admin refresh-config`.

## Documentation
- [Product requirements](docs/PRD.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Design system and screens](docs/design/README.md)
- [Decisions](docs/DECISIONS.md)
- [Design records](docs/adr/README.md): one page each for the hard choices
- [How techlatam ingests and ranks jobs within a US$10 ceiling](docs/how-techlatam-ingests-and-ranks.md): the architecture, the cost table and the quality numbers
- [Load test](docs/LOAD.md): `make load` results and the 429s of every limit
- [Which doc answers what](docs/INDEX.md)
- [Rules for coding agents](AGENTS.md)

## License
[Functional Source License 1.1, Apache 2.0 future license (FSL-1.1-ALv2)](LICENSE.md). You can use, modify and share techlatam for any purpose except offering a competing product or service; each version becomes available under the Apache License 2.0 two years after its release. The bundled fonts are under the SIL Open Font License 1.1 (`web/src/fonts/*/OFL.txt`). Curated data is not part of this repository.
