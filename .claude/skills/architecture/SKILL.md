---
name: architecture
description: TechLatam module map, data flow and where each kind of code lives (ingestion, parsing, eligibility, matching, MCP, API, website, infra). Use before exploring unfamiliar parts of the repo or deciding where new code goes.
---
# TechLatam architecture (summary)

**Flow:** daily ingestion → normalize/dedup → rule-based parsing → eligibility → Postgres → ranking per user → MCP tools, HTTP API and static website.

| Path | What lives there | Notes |
|---|---|---|
| `cmd/api`, `cmd/mcp` | HTTP API and MCP server | Plain `net/http`; run in Lambda through an adapter |
| `cmd/ingest` | Daily ingestion job | Goroutine pool, per-host limits, progress in Postgres |
| `cmd/stats`, `cmd/rank`, `cmd/airank`, `cmd/fx`, `cmd/lifecycle`, `cmd/killswitch`, `cmd/admin` | Scheduled jobs and admin CLI | |
| `internal/source`, `internal/boards` | ATS and job-board adapters | Only allowed sources (PRD §8); recorded fixtures in tests |
| `internal/normalize`, `internal/parse`, `internal/geo` | Dedup, rule-based parsing, eligibility | **No AI**; rules live in data files |
| `internal/taxonomy`, `internal/match` | Skills vocabulary, filters, scorer, explanations | **No AI**; weights in data files |
| `internal/store` | sqlc queries, goose migrations | Migrations backward compatible |
| `internal/platform` | Interfaces + local/AWS adapters | The only place AWS SDKs are imported |
| `api/`, `schemas/` | OpenAPI and JSON Schemas | Source of truth; `make generate` |
| `web/` | Next.js static site | See `web/AGENTS.md` |
| `infra/` | Terraform | See `infra/AGENTS.md` |
| `data-sample/`, `testdata/` | Sample curated data, fixtures | Full data lives in the private `techlatam-data` repo |

**AI exists only in** the monthly AI run (F12) and CV tailoring (F22), website only.

For detail, open the matching section of `docs/ARCHITECTURE.md` (see `docs/INDEX.md`); don't read the whole file.
