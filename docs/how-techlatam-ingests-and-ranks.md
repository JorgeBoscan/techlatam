# How techlatam ingests and ranks jobs within a US$10 ceiling

techlatam collects open jobs at tech companies, works out which ones a person in Latin America can take, and ranks them against that person's profile. The whole service has to cost at most US$10 a month. This article shows how the pieces fit that limit. Every number cites the file it came from, so you can check it.

The design decisions behind it have their own pages in [`docs/adr/`](adr/README.md); they are linked where they apply.

## 1. What it does, and the ceiling

- **The ceiling.** The product requirement is a monthly cost ceiling of US$10 ([PRD §11](PRD.md)). The expected cost is about US$2–6 a month ([PRD §4](PRD.md), [ARCHITECTURE §20.7](ARCHITECTURE.md)).
- **MCP-first.** People reach the jobs through their own AI assistant. The service runs no server-side AI in any MCP tool. The recorded reason is "Keep cost near zero; the user's own AI does the reasoning" (DECISIONS 2026-11-27; [ADR 0005](adr/0005-mcp-first-untrusted-job-text.md)).
- **Deterministic.** Parsing, eligibility and ranking follow rules, because they are "explainable, testable, no AI cost" (DECISIONS 2026-11-27; [ADR 0003](adr/0003-no-ai-in-ingestion-or-parsing.md)).
- **AI in two places only.** The monthly AI run (F12) and CV tailoring (F22), both on the website, each behind per-user and global caps ([PRD §4](PRD.md)).

## 2. Architecture

The diagram below is copied from [ARCHITECTURE §1](ARCHITECTURE.md). It is the only architecture diagram in the repository.

```mermaid
flowchart LR
    subgraph Clients
        browser["Browser"]
        mcpclient["AI assistant<br/>(MCP client)"]
    end

    subgraph Edge["Edge"]
        cf["CloudFront"]
        s3["S3<br/>static website"]
        apigw["API Gateway<br/>throttled"]
    end

    subgraph Auth["Auth"]
        cognito["Cognito<br/>+ Google sign-in"]
    end

    subgraph App["Application (Lambda, Go)"]
        api["API + MCP server"]
        rank["Ranking + digest"]
        airank["AI ranking<br/>website only, capped"]
    end

    subgraph Ingestion["Ingestion (Lambda, Go)"]
        sched["EventBridge<br/>daily schedule"]
        worker["Ingest job<br/>goroutine pool<br/>adapters · parse · eligibility"]
    end

    subgraph External["External"]
        sources["Job sources<br/>ATS + job boards"]
        llm["LLM provider"]
    end

    subgraph Data["Data"]
        neon[("Neon<br/>PostgreSQL")]
        ssm["Parameter Store<br/>secrets"]
    end

    subgraph Guard["Cost guard"]
        budgets["AWS Budgets"]
        sns["SNS"]
        kill["Service pause<br/>settings flag or cost-ceiling trip"]
    end

    browser --> cf
    cf --> s3
    cf --> apigw
    mcpclient --> apigw
    browser -. sign-in .-> cognito
    apigw --> api
    api --> neon
    api -. validates tokens .-> cognito

    sched --> worker
    worker --> sources
    worker --> neon

    rank --> neon
    airank --> neon
    airank --> llm

    api -. reads .-> ssm
    worker -. reads .-> ssm

    budgets --> sns
    kill -. 503 .-> App
```

The shape is serverless: no VPC, NAT Gateway, load balancer, RDS or always-on compute ([ARCHITECTURE §1](ARCHITECTURE.md); [ADR 0001](adr/0001-serverless-over-containers.md)). The database is Neon on its free plan ([ADR 0002](adr/0002-neon-over-rds.md)).

## 3. Ingestion

One scheduled run collects every enabled source ([ARCHITECTURE §6.2](ARCHITECTURE.md), "Daily run"; [ADR 0007](adr/0007-when-not-to-add-queue-fan-out.md)).

- **One run, a worker pool.** EventBridge starts one ingestion job. A goroutine worker pool processes one task per company or job board, under a global concurrency limit and a per-host limit, because many companies share one ATS host.
- **Polite.** Timeouts, retries with backoff, per-host concurrency and 429 handling. The client reads each host's `robots.txt` and skips what it disallows ([ARCHITECTURE §6.2](ARCHITECTURE.md), "Polite client" and "robots.txt").
- **Each task** is adapter, normalize, parse, eligibility, upsert. Only parsed fields, a short summary and a content hash are stored, about 2 KB per job. Full descriptions are not kept.
- **Closed jobs.** A job missing in 2 consecutive runs becomes `closed` ([ARCHITECTURE §6.2](ARCHITECTURE.md), "Closed jobs").
- **Parsing, no AI.** Structured source fields come first, then rules kept in data files in English, Spanish and Portuguese. A field with no evidence is `unknown`; a field with conflicting evidence is `unknown`, never guessed ([ARCHITECTURE §7](ARCHITECTURE.md)).
- **Eligibility, no AI.** Location text is split and matched to countries and regions. The result is `eligible`, `restricted` or `unknown`, with reasons. A place that does not resolve is `unknown`, never a guess ([ARCHITECTURE §8](ARCHITECTURE.md)).
- **Job text is untrusted.** It is sanitized, length-limited and returned only in data fields ([ARCHITECTURE §11](ARCHITECTURE.md); [ADR 0005](adr/0005-mcp-first-untrusted-job-text.md)).

## 4. Ranking

**The scorer is deterministic** ([ARCHITECTURE §10](ARCHITECTURE.md), "Matching").

- **Filters first:** eligibility, work mode, employment type, published salary below the minimum, missing required languages, seniority distance, excluded keywords, and discarded or closed jobs.
- **Score 0–100, with the weights in configuration:** role or title match, skills coverage, seniority distance, salary, language fit, work mode and employment type.
- **Confidence** is the share of the job's fields that are known. **Explanations** come from templates over the score breakdown.

**An optional AI re-ranking** exists for signed-in users on the website only (F12; [ARCHITECTURE §14.2](ARCHITECTURE.md)).

- It sends the profile and about 30 jobs, with summaries and parsed features only.
- Every call checks the per-user monthly limit and the global monthly budget first. The global budget defaults to US$3 in configuration ([ARCHITECTURE §14.2](ARCHITECTURE.md)); it is `3` in both environments (DECISIONS 2026-12-06).
- The provider is OpenRouter with zero data retention on every request ([ARCHITECTURE §14.2](ARCHITECTURE.md)). Prepaid credits with a spend limit at the provider are the backstop: US$5 a month in production and US$1 in development ([ARCHITECTURE §16](ARCHITECTURE.md), "Spend ceiling").
- MCP tools never call AI.

## 5. Staying inside the ceiling

Four layers sit between the service and the US$10 limit.

1. **Design.** No always-on compute and a free-plan database, so the fixed cost is small ([ADR 0001](adr/0001-serverless-over-containers.md), [ADR 0002](adr/0002-neon-over-rds.md)).
2. **Limits.** Five limits, all configuration: 60 tool calls per token per clock hour, 500 jobs returned per token per UTC day, the same two per user across all of that user's tokens, and 120 website API calls per signed-in user per clock minute ([ARCHITECTURE §11](ARCHITECTURE.md), "Limits").
3. **The AI budget.** Section 4.
4. **The pause.** The service pauses itself when this UTC month's spend, AWS Budgets actual spend plus the AI spend, reaches `COST_CEILING_USD`; US$10.00 trips it. It fails safe and a trip never ends by itself: an admin resumes it. Ingestion skips its run while paused, and the data rights stay open ([DECISIONS 2026-12-18](DECISIONS.md); [ARCHITECTURE §16](ARCHITECTURE.md); [ADR 0004](adr/0004-cost-kill-switch-and-data-rights.md)). AWS Budgets alarms at US$5 and US$10 only send notifications ([`infra/COSTS.md`](../infra/COSTS.md)).

Outside the code are two more stops: OpenRouter's prepaid credit cap and the AWS account's spend limit ([ARCHITECTURE §16](ARCHITECTURE.md)).

### The cost table

"Expected" figures are expected, not measured: they are estimates from the design. "Measured in dev evals" figures come from paid AI evaluations run in development. Neither kind is a production bill.

| Kind | Item | Figure | Source |
|---|---|---|---|
| Expected | Lambda, CloudFront, EventBridge | $0 (always-free tiers) | [ARCHITECTURE §20.7](ARCHITECTURE.md) |
| Expected | API Gateway | ~$0.05–0.20 a month | [ARCHITECTURE §20.7](ARCHITECTURE.md) |
| Expected | S3, CloudWatch | ~$0–0.50 a month | [ARCHITECTURE §20.7](ARCHITECTURE.md) |
| Expected | Cognito | $0 at this scale | [ARCHITECTURE §20.7](ARCHITECTURE.md) |
| Expected | Route 53 hosted zone | $0.50 a month | [ARCHITECTURE §20.7](ARCHITECTURE.md) |
| Expected | Domain | ~$1 a month | [ARCHITECTURE §20.7](ARCHITECTURE.md) |
| Expected | Neon | $0 (free plan) | [ARCHITECTURE §20.7](ARCHITECTURE.md) |
| Expected | AI ranking (F12) | $0–3 a month (capped) | [ARCHITECTURE §20.7](ARCHITECTURE.md) |
| Expected | **Total** | **~$2–6 a month**, hard ceiling $10 | [ARCHITECTURE §20.7](ARCHITECTURE.md) |
| Expected | Dev, all resources | ~$0.50–2.00 a month | [`infra/COSTS.md`](../infra/COSTS.md), "Totals" |
| Expected | Prod, all resources | ~$1.00–3.50 a month | [`infra/COSTS.md`](../infra/COSTS.md), "Totals" |
| Expected | One AI run (CV reading plus ranking) | about US$0.005 | [`infra/COSTS.md`](../infra/COSTS.md), inventory |
| Measured in dev evals | One AI ranking run, chosen model, paid eval | US$0.0011 | DECISIONS 2026-12-11 |
| Measured in dev evals | One AI ranking run, real-size fixtures, default reasoning and effort `none` | US$0.0016–0.0018 | DECISIONS 2026-12-15; `kitty-specs/v1-12-ai-rank-speed-01M9XNN1/research.md` R2 |
| Measured in dev evals | One AI ranking run, earlier eval with small fixtures | US$0.0018–0.0030 | DECISIONS 2026-12-11 (v1-07); DECISIONS 2026-12-15 |
| Measured in dev evals | The 2026-12-15 measurement: 49 calls, six configurations (five real-size, one with the old fixtures) | US$0.091 in total | DECISIONS 2026-12-15; `kitty-specs/v1-12-ai-rank-speed-01M9XNN1/research.md` R2 |

The 2026-12-15 runs used invented data (DECISIONS 2026-12-15). All of these are measurements of the AI call, not of the service's monthly bill.

Measured monthly AWS and AI spend is recorded daily by the service; `go run ./cmd/admin spend-history` prints it ([`infra/COSTS.md`](../infra/COSTS.md), "Measured figures").

**Status:** no measured monthly spend is published yet. The measured monthly table follows once the service's own daily spend snapshots (a later mission, stored in the database) have a month of prod data. Until then this article shows expected costs and the measured AI cost per run, and it does not estimate the monthly bill.

## 6. How good it is

These are the numbers of the newest release file, [`evals/1.21.2.json`](../evals/1.21.2.json), produced by `make eval`. They are also in the README section "[Quality numbers](../README.md#quality-numbers)" and on the website's `/quality` page ([README](../README.md) links it at https://techlatam.dev/en/quality). A pull request that makes any number worse is blocked ([PRD §12.2](PRD.md), item 8).

> Every job in this test set is invented. These numbers show regressions between rule versions, not real-world accuracy.

The test set is 54 invented jobs: 29 in English, 14 in Spanish and 11 in Portuguese. It is measured from `/data-sample`, so anyone can reproduce it ([ADR 0006](adr/0006-public-code-private-data.md)).

**Parser accuracy and `unknown` share, per field.** Accuracy is measured against the labels of the test set. An `unknown` is a value the rules could not read, which is by design ([ADR 0003](adr/0003-no-ai-in-ingestion-or-parsing.md)).

| Field | Accuracy | Unknown share |
|---|---|---|
| employment_type | 100.0% | 88.9% |
| hiring_model | 100.0% | 85.2% |
| languages | 100.0% | 90.7% |
| red_flags | 100.0% | n/a |
| role_family | 98.1% | 1.9% |
| salary | 100.0% | 96.3% |
| seniority | 96.3% | 75.9% |
| skill_years | 100.0% | 0.0% |
| skills | 100.0% | 77.8% |
| skills_nice_to_have | 100.0% | 88.9% |
| work_mode | 100.0% | 55.6% |
| authorization_required | 100.0% | 94.4% |
| tz_window | 100.0% | 92.6% |

Country accuracy: 100.0%.

**Eligibility, per region.**

| Region | Precision | Recall |
|---|---|---|
| Centroamérica | 100.0% | 100.0% |
| LATAM | 100.0% | 100.0% |
| Sudamérica | 100.0% | 100.0% |
| caribbean | 100.0% | 100.0% |
| worldwide | 100.0% | 100.0% |

**Ranking, per persona.** Four invented personas, with precision@10 and NDCG@10.

| Persona | P@10 | NDCG@10 |
|---|---|---|
| data_engineer_co | 70.0% | 79.7% |
| designer_br | 70.0% | 74.7% |
| engineer_cl | 70.0% | 76.2% |
| sales_mx | 70.0% | 83.9% |

## 7. Load, measured locally

[`docs/LOAD.md`](LOAD.md) records a `make load` run of 2026-12-18 on an Apple M4 Pro, with the API and MCP server built from v1.14.0 on a freshly migrated database that held no jobs. **These are local numbers. LOAD.md is explicit: "Local numbers are not AWS numbers."** The deployed dev run is marked "not run" in LOAD.md.

| Scenario | Rate | p50 | p95 |
|---|---|---|---|
| `public_reads` | 50 req/s for 30 s | 1.1 ms | 3.5 ms |
| `mcp_list_new_jobs` | 10 req/s for 30 s | 8.1 ms | 10.0 ms |

The SLO targets are not set yet; the procedure sets them after 14 days of data ([`docs/SLO.md`](SLO.md), "Setting the targets"; [PRD §12.2](PRD.md), item 11).

## 8. Further reading

- [0001. Serverless over containers](adr/0001-serverless-over-containers.md)
- [0002. Neon over RDS](adr/0002-neon-over-rds.md)
- [0003. No AI in ingestion or parsing](adr/0003-no-ai-in-ingestion-or-parsing.md)
- [0004. Cost kill switch and the data rights that survive it](adr/0004-cost-kill-switch-and-data-rights.md)
- [0005. MCP-first with untrusted job text](adr/0005-mcp-first-untrusted-job-text.md)
- [0006. Public code with private data](adr/0006-public-code-private-data.md)
- [0007. When not to add queue fan-out](adr/0007-when-not-to-add-queue-fan-out.md)
- [Architecture](ARCHITECTURE.md), [Product requirements](PRD.md), [Decisions](DECISIONS.md), [Cost inventory](../infra/COSTS.md).
