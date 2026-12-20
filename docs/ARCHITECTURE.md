# techlatam — Architecture

Status: Draft v3 · Last updated: 2026-11-28

Related documents: [PRD](PRD.md) · [Agent rules](../AGENTS.md) · [Decisions](DECISIONS.md)

This document describes **how** techlatam is built. Product scope and acceptance criteria live in the PRD; feature numbers (F1–F22) refer to it.

---

## 1. Overview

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

No VPC, NAT Gateway, load balancer, RDS or always-on compute.

**Service shape:** the backend is a normal Go HTTP server (`net/http`: API and MCP handlers, middleware). Locally it runs as a long-running server; on AWS a thin adapter (e.g., AWS Lambda Web Adapter or the `aws-lambda-go` proxy) runs the same server inside Lambda, so handlers don't depend on Lambda and the binary can move to Fargate or a VM without a rewrite. The same binary also runs under Kubernetes from a Helm chart (API and MCP as deployments, ingestion as a `CronJob`) with no change to handlers — a portability check, not a production target. Because nothing stays running between requests: no in-memory state (state lives in Postgres), use Neon's connection pooler, keep MCP tools as short request/response calls (API Gateway cuts requests after ~30 s), and run long work as scheduled jobs.

## 2. Tech stack

- **Go** for every backend service, the MCP server and the admin CLI.
- **TypeScript + Next.js** (static export) for the website.
- **PostgreSQL** with `pgx`, `sqlc`, `goose` migrations. Hosted on **Neon** (free plan, scales to zero); the schema must also run on RDS.
- **Terraform** for all cloud resources; GitHub Actions with OIDC for deployments.
- **AWS region:** `us-east-2` for all regional services (Cognito, SSM, Lambda, Secrets Manager). `us-east-1` is used only for the global/edge services that require it: ACM certificates for CloudFront, CloudFront itself, Route 53 and WAF. This split is forced by the AWS account type: on the "Sign up for AWS (new)" path, an AWS-managed SCP (`UsEast1Partitional`) denies every regional service in `us-east-1`, allowing only global ones; regional workloads must run in the project's selected region, which is `us-east-2`.
- **Contracts:** OpenAPI 3.1 (`/api/openapi.yaml`) for the HTTP API and JSON Schema (`/schemas`) for `profile.v1`, MCP tool inputs/outputs and data files. These are the source of truth: Go types and server stubs are generated with `oapi-codegen`, TypeScript types with `openapi-typescript`; generated code is committed and CI fails if it's out of date.
- **Pinned toolchain:** Go version in `go.mod` (`toolchain` line); Node in `.nvmrc`; golangci-lint, Terraform, tflint, sqlc, goose and oapi-codegen pinned to exact versions in CI and the Makefile (Go tools via `go tool` / `tools.go`).
- **Linting and formatting:** golangci-lint v2 (`.golangci.yml`), ESLint + Prettier + strict TypeScript (`web/`), `terraform fmt` + tflint (`infra/.tflint.hcl`). Rules and limits: [AGENTS.md](../AGENTS.md).
- **Security scanning:** `gosec` and `eslint-plugin-security` (code patterns), `govulncheck`, `npm audit` and OSV-Scanner (vulnerable dependencies), `gitleaks` (secrets), CodeQL once public (Semgrep before), Dependabot (alerts and update PRs).

## 3. Local first

Everything runs locally (Docker Compose) until the AWS deploy step. Infrastructure sits behind Go interfaces with a local implementation and an AWS implementation. **Business logic never imports AWS SDKs**; only adapter packages do.

| Interface | Local | AWS |
|---|---|---|
| Database | Postgres in Docker Compose | Neon |
| `Scheduler` (daily ingestion trigger) | `make ingest` / ticker in the dev server | EventBridge |
| `BlobStore` (backups, exports) | Local folder | S3 |
| `Secrets` | `.env` (never committed) | SSM Parameter Store (the API reads the database address from it once, at startup) |
| Settings fetch (the private data repo) | `admin load-data ./data-sample` reads a folder; no network | `internal/settings/github` reads the one configured private data repo from `api.github.com` at an admin's request (`admin refresh-config` or `POST /v1/admin/settings/refresh`): read-only, token from Parameter Store, no redirects, size and time limits (§16, §19) |
| `Tracer` | No-op implementation (spans created and discarded); the default | X-Ray exporter behind `TRACING_ENABLED` and the Terraform tracing switch, off by default (§17) |
| `Auth` | Dev login (bearer `dev-admin` / `dev-user`, two built-in fake people); personal tokens from v0-05 | Cognito + Google; MCP OAuth sign-in for URL-only clients (built) |
| HTTP API and MCP server | Go HTTP servers on `localhost` | Same handlers in Lambda behind API Gateway |
| Website | Next.js dev server | Static export on S3 + CloudFront |
| Cost guards | AI caps (F12) | Throttling, reserved concurrency, budgets, kill switch (§16) |

The settings fetch sits next to the source client as the only other outbound call besides sign-in: the base address is a constant, the repository and ref come from configuration, and a request or a token can never change them. No other package builds an HTTP client (a test over the source tree enforces the allowlist).

Claude Code can connect to an HTTP MCP server on `localhost`, so MCP can be tested end to end before AWS.

## 4. Repository layout

```
/cmd/api            HTTP API
/cmd/mcp            MCP server (Streamable HTTP); stdio build for development only
/cmd/ingest         ingestion job: goroutine pool over all sources (adapters, parse, eligibility)
/cmd/rank           ranking + digest
/cmd/api            also F12's AI ranking, in ranking mode (TECHLATAM_MODE=airank; website only)
/cmd/fx             daily exchange rates
/cmd/stats          per-country aggregates for public country pages (F19)
/cmd/lifecycle      placeholder: no backup job; Neon history only
/cmd/killswitch     stub, not built and not deployed: the pause is the settings flag and the cost-ceiling trip, both read by the API (§16)
/cmd/admin          admin CLI
/internal/source    company ATS adapters (greenhouse, lever, ashby, gem, teamtailor, workday, recruitee, personio, workable, pinpoint) + boards (getonbrd, himalayas, remoteok, jobicy)
/internal/ingest    the run: tasks, the goroutine pool, upsert and attribution, freshness and closure
/internal/boards    himalayas, remoteok, jobicy, arbeitnow (credit + link back; company discovery)
/internal/normalize dedup + normalization
/internal/parse     rule-based job parser
/internal/geo       gazetteer + eligibility
/internal/taxonomy  occupations, skills, aliases, relations
/internal/match     filters, scorer, confidence, explanations
/internal/store     sqlc queries, goose migrations
/internal/ratelimit fixed-window counters in Postgres: the rate limits of the API and the MCP server (§11, §16)
/api                openapi.yaml (source of truth for the HTTP API)
/schemas            JSON Schemas: profile.v1, MCP tool I/O, data files
/e2e                Playwright tests
/.claude            agent settings, hooks, skills and subagents (§21)
/internal/platform  infrastructure interfaces and their local/AWS adapters
/web                Next.js app (static export)
/infra              Terraform (modules + envs/dev, envs/prod)
/testdata           parser, eligibility and ranking fixtures
/data-sample        small sample of every curated data file
/docs               PRD, ARCHITECTURE, DECISIONS
/prompts            profile_from_cv, draft_application and tailor_cv prompts
AGENTS.md  CLAUDE.md  SETUP.md  SECURITY.md  Makefile  README.md  LICENSE.md  .nvmrc
```

## 5. Profile schema

Versioned JSON schema `profile.v1`, validated server-side. Example (invented person):

```json
{
  "schema": "profile.v1",
  "role_families": ["engineering"],
  "target_titles": ["Senior Backend Engineer", "Tech Lead"],
  "seniority": "senior",
  "years_experience": 8,
  "skills": [{"name": "Python", "years": 6, "level": "expert"}, {"name": "PostgreSQL", "years": 5, "level": "advanced"}],
  "leadership": {"people_managed": 3, "years": 2},
  "domains": ["e-commerce"],
  "languages": [{"code": "en", "level": "B2"}, {"code": "es", "level": "native"}],
  "location": {"country": "CO", "city": "Bogotá"},
  "work_modes": ["remote"],
  "employment_types": ["employee", "contractor"],
  "min_salary": {"amount": 6000, "currency": "USD", "period": "month", "basis": "gross"},
  "exclude_keywords": ["PHP"]
}
```

- **CV part:** `role_families`, `target_titles`, `seniority`, `years_experience`, `skills`, `leadership`, `domains`, `languages`.
- **Preferences:** `location`, `work_modes`, `employment_types` (`employee`, `contractor`), `min_salary` (with `basis`: `gross` | `net`), `exclude_keywords`.
- **Required set (v0-36):** `/location/country` and at least one `/work_modes`, `/target_titles`, `/skills` and `/languages` entry. It is written once, as the `x-required-profile` keyword of `schemas/mcp/set_profile.input.json` (not JSON-Schema `required`, so a CV-only update stays valid), advertised to MCP clients, and read by the Go server (`profile.RequiredPointers`) and the website. `set_profile` and `PUT /v1/me/profile?source=paste` overlay the incoming document on the stored profile (the CV part is replaced, preferences it carries overlay the stored ones, those it leaves out are kept) and check the set on the result, inside the write; a miss refuses with one error naming every missing field and no value (MCP text `The profile is missing required fields: location.country, work_modes`; HTTP 422 `invalid_profile` with `fields` as JSON pointers) and writes nothing. Form saves over an incomplete stored profile are not checked, because short-form step 1 saves its half alone; but any write (form, preferences, `set_profile`, `set_preferences`) that would turn a complete stored profile into an incomplete one is refused the same way, so a stored profile never loses the set. While the stored profile is incomplete, the 30-day rule treats it as no CV yet, and the save that completes it starts the window and cooldown. Old profiles without a country still load.
- **Role families and seniority (v1-46):** every profile write (`PUT /v1/me/profile`, `PUT /v1/me/preferences`, `set_profile`, `set_preferences`) checks each role family against the taxonomy's keys and the canonical seniority against `seniority_levels` of the active scoring settings, in `profile.Service.write`. A value that is not there and not already stored on the profile (compared per element, after canonicalization) is refused: 422 `invalid_profile` with `error.fields` and a message listing the allowed values, or the MCP tool's error naming them. A stored value outside the lists is accepted back unchanged; there is no data migration. An empty list in the data turns that check off. Role families are trimmed and lower-cased on every write (like the seniority) and a stored one is compared in that form. The AI run's CV read (F12, `internal/airun/cvread`) saves through the same path with `profile.WithVocabularyDrop`: model-produced values outside the lists, and not already stored, are dropped instead of refused, so a read never fails on them.
- **Work modes (v0-36):** `work_modes` stays free text, but every write maps each entry with `profile.CanonicalWorkMode` (lowercase, ignoring spaces, hyphens and underscores, so `on_site` is `onsite`; other values only trimmed and lowercased), drops empty entries and repeats, and stores the result; migration 00022 did the same for stored profiles. No enum in `profile.v1`, so no spelling is refused before the mapping runs.
- **Profile source (v0-36):** `profiles.source` (`form` | `paste` | `mcp`, NULL for rows saved earlier, read as `form`) is set by `PUT /v1/me/profile` (`?source=form|paste`; without it the stored source stays, and a first save stores none) and `set_profile` (`mcp`); `PUT /v1/me/preferences` leaves it. `GET /v1/me` returns `onboarding.profile_source` and `onboarding.profile_complete` (a row exists and nothing required is missing).
- Update limits (config): `profile_cv_cooldown_days = 30`, `profile_correction_window_hours = 24`. Every accepted CV-part change is kept in `profile_history`.
- Skills and titles are normalized against the taxonomy on save; unknown terms go to `unknown_terms`.

### 5.1 CV content schema (`cv_content.v1`)
CV content without personal details, produced by the monthly AI run (§14) and used by tailoring (F22) and, with consent, statistics (F15).

```json
{
  "schema": "cv_content.v1",
  "summary": "Backend engineer focused on payments…",
  "roles": [{"title": "Senior Backend Engineer", "company": "Acme", "industry": "fintech", "company_size": "201-1000",
             "start_year": 2021, "duration_months": 40, "bullets": ["Designed REST APIs in Go…"]}],
  "education": [{"degree": "BSc", "field": "Computer Science", "year": 2016}],
  "certifications": [{"name": "AWS Solutions Architect – Associate", "year": 2023}]
}
```

- **No fields exist** for name, email, phone, address, ID numbers, date of birth, age, gender, nationality, marital status, photo, or profile links. `additionalProperties: false` everywhere.
- **Contact block (`contact.v1`)**, returned by the same call but **never persisted** server-side: `name`, `email`, `phone`, `city`, `links[]`. Sent back in the HTTP response only.

## 6. Sources and ingestion

### 6.1 Adapters
Each source implements `Source.List(ctx, target) ([]RawJob, []Rejection, error)`. `target` is deliberately not called `board`: it names a company's board identifier for an ATS source, or the page to fetch for a job board — two different things spec.md's Domain Language warns against collapsing into one word. The second return reports a posting rejected for a stated reason (a missing link, an unparseable field) without discarding the postings that did parse (FR-025). The full adapter contract (RawJob fields, obligations, errors) is in [source-adapter-contract.md](source-adapter-contract.md).

| Source | Endpoint |
|---|---|
| Greenhouse | `boards-api.greenhouse.io/v1/boards/{board}/jobs?content=true` |
| Lever | `api.lever.co/v0/postings/{board}?mode=json` |
| Ashby | `api.ashbyhq.com/posting-api/job-board/{board}?includeCompensation=true` |
| Gem | `api.gem.com/job_board/v0/{board}/job_posts/` (one JSON array; a link on gem.com or a subdomain of it, in practice `jobs.gem.com`, is kept, else rewritten to `jobs.gem.com/{board}/{id}`) |
| Teamtailor | `{career site}/jobs.rss?per_page=100[&offset=N]` (RSS; the company id is the career-site host, which the site's `company_hosts: true` adds to the client's allowlist; links off that host are rejected) |
| Workday | `POST {tenant}.wd{N}.myworkdayjobs.com/wday/cxs/{tenant}/{site}/jobs` (JSON body `{appliedFacets, limit: 20, offset, searchText}`; the first page's `total` sets the walk), then `GET …/wday/cxs/{tenant}/{site}{externalPath}` per posting for its description; the company id is `{tenant}.wd{N}.myworkdayjobs.com/{site}` (`company_hosts: true`); links are built as `https://{host}/{site}{externalPath}`; any other reply shape or a bot-challenge page fails the task |
| Recruitee | `{board}.recruitee.com/api/offers/` |
| Personio | `{company}.jobs.personio.de/xml` |
| Workable | `www.workable.com/api/accounts/{subdomain}` (not the widget endpoint) |
| Pinpoint | `{company}.pinpointhq.com/postings.json` |
| Get on Board | `www.getonbrd.com/api/v0/search/jobs?query={q}&page={n}&per_page={m}`, public, no key; `/api/v0/jobs` returns 401, so listing is search-based rather than credentialed; currently 20 requests / 5 s per IP, never spread across IPs |
| Himalayas | `himalayas.app/jobs/api?limit=20[&cursor=…]` (browse feed, newest updated first, no key); the link is its `applicationLink`; `max_pages: 25` walks only the newest pages, treated as the whole board; an empty `locationRestrictions` is the API's documented worldwide |
| Remote OK | `remoteok.com/api` (one array, newest ~100 jobs; the first element is the legal notice); the link is the job's `url` on remoteok.com, never `apply_url`; logos not read |
| Jobicy | `jobicy.com/api/jobs?count=100&geo=latam[&cursor=…]` (no key; last 7 days; Latin America and Anywhere only); `jobGeo` is split on commas into places; 30 req/s per IP published |
| Arbeitnow | free Job Board API |

Source policy and per-source conditions: PRD §8.

**Get on Board tags (v0-03).** The adapter asks for each job's country and region tags in the same search request with `expand=["location_tenants","location_regions"]`. The published API description lists `expand` as a string parameter with the example `["company"]` and does not list these two values; our evidence is live checks of 2026-12-03. Get on Board may therefore drop them without notice. If tag names stop arriving, the job is unknown and the run goes on (FR-022); nothing else breaks.

### 6.2 Pipeline
- **Daily run:** EventBridge starts one ingestion job (`RunIngestion(ctx, tasks)`, a Go package independent of Lambda). A **goroutine worker pool** processes the tasks with a global concurrency limit (e.g., 20) and a per-host limit (e.g., 5; many companies share one ATS host).
- **Tasks:** one per company (one API call returns all its jobs) and one per job board (paginated, pages fetched in order within that board's rate limit). Each task: adapter → normalize → parse → eligibility → upsert.
- **Progress in Postgres:** each source's last run, status and error are saved, so a run can resume and failures are visible; per-request timeouts keep one slow source from stalling the run.
- **Capacity:** ~100 companies + a few job boards finish in seconds to a couple of minutes; Lambda allows 15 minutes per run, enough for a few thousand companies given the per-host limits. Since v0-16 the run uses the whole 15 minutes (`ingest_timeout` 900s), because a company may set its own `task_timeout` of up to 10 minutes (a big Workday tenant makes one detail call per posting). The next step past that is this binary as a scheduled Fargate task, or skipping detail calls for postings already stored; never a larger timeout.
- **Scaling path:** when a run approaches ~10 minutes, run the same binary as a **scheduled Fargate task** (no time limit; public subnet with a public IP, no NAT Gateway; cents per month). Use **SQS fan-out** (one message per company or board page) only if per-source retries and a dead-letter queue become necessary at large scale.
- **Polite client:** User-Agent with contact, timeouts, retries with backoff, per-host concurrency, 429 handling, caching.
- **robots.txt (v0-26):** the client reads each host's `/robots.txt` once per run (through the same rate limit, gates, timeouts and retries; cached in memory for that run only) and never sends a request whose path and query it disallows for us: the group naming `TechLatam`, else the `*` group; longest match wins, Allow wins a tie, `*` and `$` wildcards. A 4xx means no rules; a 5xx or network error disallows that host for the run (WARN with the host). A refused request is a skip, not a failure: logged at INFO with source, target and path, counted per source (`skipped`), untrusted for closure, and it never fails the source or trips the ingest error alarm. **Known fault (v0-02):** the rate limiter is a token bucket that refills to a full burst, so after an idle pause it can send a source more than its published rate for a while. Its fix must land before any real collection run.
- **Company discovery:** when a board job's apply URL points to a supported ATS (`jobs.ashbyhq.com/{board}/…`, `job-boards.greenhouse.io/{board}/…`, `jobs.lever.co/{board}/…`, `apply.workable.com/{subdomain}/…`, `{company}.pinpointhq.com/…`, `{board}.recruitee.com/…`, `{company}.jobs.personio.de/…`), add the company with status `discovered`, then `active` after a first successful fetch. **Not built: none of our sources carries an employer ATS link (checked 2026-12-18: 99 of 99 Remote OK `apply_url` values point to remoteok.com); build it when a source carries one** (maintainer, 2026-12-18).
- **Dedup:** canonical posting URL (resolving board apply links to the ATS URL when possible); secondary match on normalized company + title + location (lowercase, accents removed, suffixes like "(LATAM)" or "- Remote" stripped). Prefer the ATS record.
- **Closed jobs:** missing in 2 consecutive runs → `closed`; hidden within 24 h; rows deleted 30 days after closing unless saved by a user.
- **Storage:** parsed fields + short summary + content hash (~2 KB per job). Full descriptions aren't kept. A rule change is applied without fetching again: the run already receives every posting, so a new rule set version re-parses every job still published at the next run in which its source is fetched, even when the posting did not change, and the job is still counted as unchanged. Two things decide "changed": the job fingerprint (source input: places, work mode, salary fields and a hash of the full text) and the rule set version (every rule and place file plus the code versions). A job whose parsing crashed or gave a result that breaks its schema carries no version and is retried on the next run.
- **Exchange rates:** daily reference rates (e.g., European Central Bank) into `fx_rates`; salary checks are `unknown` when a currency has no rate.

## 7. Job parsing (no AI)

- Structured API fields first (location, workplace type, employment type, compensation).
- Then config-driven rules in per-language data files (en, es, pt; all languages run on every job, there is no language detection). Rules are Go regular expressions (linear time, so hostile text cannot stall them), compiled before any source is contacted; a rule id is a short hash of the rule.
- **Built in v0-03:** work mode, published salary, seniority and red flags (`internal/parse`, stored in `job_features.features_json`, `schemas/job_features.v1.json`).
  - Work mode: the source's field wins; otherwise text rules; two different outputs are a conflict and give `unknown`.
  - Salary (min, max, currency, period, basis `gross`|`net`|`unknown`) comes only from the source's own fields, converts nothing, and a missing part is `unknown`. **Salary from text comes later**, so Greenhouse salaries stay `unknown` (maintainer decision). Get on Board sends no currency or period.
  - Seniority comes from the title only; the earliest match wins.
  - Red flags ("must reside in", in en/es/pt, case-insensitive) are searched in the title and every text the source sends; only a rule id and a language are stored, never the matched text.
- **Built in v0-17 (all from data rules; nothing guessed, unknown when not stated, a conflict gives unknown; every known value has its origin; only canonical values from the data are stored, never matched text):**
  - Rule kinds in `parsing/rules.yaml`, each with an `output` its schema restricts (`schemas/data/parsing/rules.json`): `language` (ISO 639-1 code; optional `level` A1-C2 and `required`, default true), `hiring_model` (`employee`|`contractor`), `eor` (`yes`), `pay_currency` (ISO 4217), `employment_type` (`full_time`|`part_time`|`contract`|`internship`|`temporary`), `skills_optional_marker` (`marker`), `tz_window` (`window`, with `min_utc_offset` and `max_utc_offset`, -12 to 14, min not above max) and `work_authorization` (ISO 3166 alpha-2). A rule id hashes these extra fields too.
  - Skills (`skills.required[]`, `skills.nice_to_have[]`) come from the vocabulary: `taxonomy/skills.yaml` (canonical names) plus `taxonomy/skill_aliases.yaml` (alias to canonical name; a target missing from `skills.yaml` fails the load). A term matches as a whole word, ignoring case and accents (except an alias flagged `case_sensitive`, which matches only as written and makes a canonical name of the same spelling case-sensitive too: `Go: {skill: Go, case_sensitive: true}`, v1-08), and Unicode-aware (no letter or digit beside it), so "Go" is not in "good" and "Java" is not in "JavaScript", while "C++", "C#" and "Node.js" work. They are searched in the title and the text. The first `skills_optional_marker` match in the text is the cut: skills before it (and in the title) are required, those after it are nice to have unless already required; a skill is in one list only, in order of first appearance. The origin is the vocabulary term's rule id.
  - Languages (`languages[]`, one entry per language): the level is the one every matching rule that states a level agrees on, left out when they disagree or none states one; a language is required when any matching rule says so.
  - Hiring model (`hiring_model`): the engagement is unknown when `hiring_model` rules disagree; `eor` is true when any `eor` rule matches; the pay currency is unknown when two `pay_currency` rules disagree. The origin of the hiring model is the engagement rule's; when the engagement is unknown it falls back to the first matching `eor` rule, then to the `pay_currency` rule. Employment type (`employment_type`): the source's own value first (`Facts.EmploymentType`, mapped through a small table of source words to our enum; origin `api`; Lever `categories.commitment`, Gem `employment_type`, Workday `timeType`), then the text rules, where a conflict gives unknown. `Facts.Tags` (the source's skill tags) exists but no adapter fills it yet: no recorded reply shows one.
  - Time-zone window and work authorization: found by `tz_window` and `work_authorization` rules (several windows: their overlap, none when they do not overlap; countries sorted and unique). They are optional in the features and are copied onto the eligibility (§8), never shown as features.
  - `codeVersion` is 3 and the version covers the vocabulary, so a new alias or skill makes stored jobs parse again at their source's next run.
- Not built yet: role family, occupation, salary from text, a table of cities beyond the alias data; `unknown_terms` kind `skill` (`source.RawJob` has no tag field to read).
- Unresolved fields are stored as `unknown`; each known value records its origin (`api` or `rule:<id>`). A value with conflicting evidence is `unknown`, never guessed.
- Rules are data (`parsing/rules.yaml`, `parsing/red_flags.yaml`): adding a pattern needs no code change. A pattern that does not compile, an output its field does not allow, or a file that breaks its schema stops the run before any source is contacted, with an error that names the file and, for a problem in one entry of a list file, the entry number (a broken alias file or broken YAML gives the file only), and never the content (FR-017, mission spec; a red-flag phrase that does not compile is matched as plain text).

## 8. Eligibility (no GIS, no AI)

- **Gazetteer (v0-03; mission spec, FR-008 and C-005; the spec names no decider for this choice and does not name the library):** country names in en, es and pt come from `golang.org/x/text/language/display`, so no data file is needed for them; matching ignores case and accents, and a two-letter code matches only in a source's own country field, never in free text. Aliases (`geo/aliases.yaml`) and regions (`geo/regions.yaml`, configurable country sets) are data files. City aliases (a bare LATAM city such as "Mexico City" or "Bogota" resolves to its country) are data in `geo/aliases.yaml` (maintainer, 2026-12-10); a table of cities, GeoNames and time zones come later (the country → time-zone ranges are not built).
- **Rules:** split location strings on separators (`/`, `;`, `|`, `or`, commas); recognize "Remote - X", "Remote (X)", "City, Country" (a bare LATAM city resolves to its country through the alias data), "Anywhere" (an alias of worldwide, in the data); map each part to countries; apply red flags and time-zone constraints. The rules sit behind one replaceable evaluator (`geo.Evaluator`) with a shared test suite (`internal/geotest`). `geo.Current()` returns the real one once it is registered and `geo.Unknown` until then, and `cmd/ingest` passes `geo.Current()`; callers use only `geo.Decide`.
- **Output:** `eligibility = {countries[], regions[], work_mode, status: eligible|restricted|unknown, reasons[]}` (`schemas/eligibility.v1.json`). `tz_window?` (`{min_utc_offset, max_utc_offset}`, UTC hours) and `authorization_required?` (sorted ISO countries) are the requirements the posting states, found by the parser (§7) and copied by `geo.Decide` onto every result, restricted and unknown included. They never change the status and are left out when the posting states none.
- **Restricted lists nobody (maintainer, A-6; the red-flag restriction stays outside the eligibility rules, maintainer, A-2).** A red flag makes the job `restricted` with no countries and no regions. `geo.Decide` applies this itself, before and after the eligibility rules exist: with a red flag it never calls the evaluator, so the rules cannot undo it. The cost: a "must live in the United States" job is also hidden from a person in the US, because red-flag data has no country field, and a wrong match hides a good job.
- **Places that do not resolve (mission spec, edge cases; the spec names no decider):** `unknown`. "Remote" alone and a city that is also a country ("Atlanta, Georgia", through an alias) give `unknown`, never a guess. **Hybrid and onsite (maintainer, A-8):** the job lists the country of its place (a bare LATAM city resolves to its country through the alias data), and matching stays country-level; the cost is that a person in the same country but another city can see it.
- **Source codes (maintainer, 2026-12-03 and 2026-12-04):** a job whose source country field is a code such as `CA` is eligible in that country only when no location part names a place: the list is empty, or holds only remote words or text without letters ("Remote" with `CL` is Chile). If any part names something, known or unknown ("Atlantis" with `CA`, "LATAM" with `US`, "Chile" with `BR`), the code is not used. A code in ordinary text is not a country.
- **Default country (maintainer-approved mission draft, 2026-12-05; mechanics confirmed by the coordinator):** a job that names no place (same meaning as for source codes), has no usable source code, and got nothing from `remote_without_place` gets its site's or company's `default_country`: eligible there, reason `default_country`. Order: a named place, then a usable source code, then (remote job with `remote_without_place` set) `remote_without_place`, then `default_country`, then unknown. The setting must be a country the gazetteer knows, or loading the settings fails. A red flag still gives restricted with no countries.
- **Exclusions (maintainer, 2026-12-04; mechanics by the coordinator):** an exclusion gives the remaining countries: "LATAM except Brazil", "LATAM, not Brazil", "LATAM, sin Brasil" and "LATAM, menos Brasil" are LATAM without Brazil. Everything after the first exclusion word in a location text is excluded, and an excluded country is in no part of the result, even if another entry names it. An excluded region removes all its countries. **Stored regions never name a region that lost a country** (LATAM, worldwide or any other); the remaining countries stay. The whole job is `unknown`, with no country or region, when an excluded part does not resolve ("US, except California", "LATAM, not sure", "not in Brazil"), a base part is missing or unresolved or there is no base, a second exclusion word appears in the same text, or nothing is left. The words come from data (kind `location_exclusion`), and each rule's own pattern decides what matches: the sample's patterns use word boundaries, so "LATAM nothing Brazil" has none.
- **Country then two letters (coordinator, 2026-12-04):** a country name followed by a two-letter part in the same text ("Lebanon, NH", "Lebanon / NH", "Lebanon, N.H.", "Lebanon, NH, USA") makes that text `unknown` and lists nothing from it, unless the two letters are themselves a known place ("Canada, US"); other entries still count and the text is recorded as unresolved.
- **Anywhere (coordinator, 2026-12-04):** when one comma text holds the worldwide region and a country ("Anywhere, Chile", "Worldwide, Chile"), the whole job is `unknown`, as for an exclusion that cannot be worked out. Other separators ("Chile / Worldwide") are unchanged.
- **Words from data (coordinator, 2026-12-04):** remote words (kind `location_remote`: "remoto", "remota") and separators (kind `location_separator`: "o", "ou", never "e") come from `parsing/rules.yaml` as whole words, Unicode-aware, after a known place's full name is recognized. English "remote" and "or" stay in code as the base. Remote words alone are not recorded as unresolved.
- **Unmatched bracket (coordinator, 2026-12-04, not a maintainer decision):** if a part still has an unmatched bracket after splitting and cleaning its ends, and the whole text is not itself a known place, the job is `unknown`, lists no country, and the part is recorded as unresolved ("LATAM (Brazil, Chile)", with or without LATAM in the data).
- **Limits (mission spec, FR-010 and its edge case on long locations; the spec names no decider; the constants are in `internal/source/facts.go`):** a source location over 300 characters, a country code over 10 characters, or more than 50 locations or codes: nothing is passed on and the job is `unknown` unless it has a red flag, because cutting could lose "except Brazil".
- **Parsed again (mission spec, FR-014; the spec names no decider):** the new word kinds change the rule set version, so every stored job is parsed again at the next run in which its source is fetched (§6.2).
- **Regions missing from the data (mission spec, FR-020 to FR-022; "worldwide means the countries listed for it" is the coordinator, A-7; the "Chile or LATAM" case was confirmed by the maintainer, 2026-12-03, as was keeping countries beside a missing region, FR-022):** a place that names LATAM or worldwide when that region is missing gives `unknown` and the region is reported (FR-021); data validation (FR-020) fails when either is missing or when worldwide lacks a LATAM country, but the run does not refuse to start. Get on Board's country and region tags (FR-022) are passed on as places beside its countries: listed countries beside any other region missing from the data are kept and the region is recorded as unresolved.
- Unresolved location strings are counted in `unknown_terms` (kind `location`), cut to 200 characters; restricted jobs are not counted and no description text is stored.

## 9. Taxonomy

- Base: **ESCO** occupations and skills (multilingual). **Check the license before importing** and record it in [DECISIONS.md](DECISIONS.md); O\*NET as fallback.
- Tech overlay: aliases (`golang`→Go, `k8s`→Kubernetes, `postgres`→PostgreSQL) and related-skill weights (Java↔Kotlin 0.7).
- Role families: engineering, data, product, design, devops/SRE, security, QA, IT, sales, marketing, customer success/support, operations, finance, people/HR, legal.
- The vocabulary (skills with en/es/pt labels, aliases, related-skill weights, role families) is kept in data files and loaded in memory with the scoring data; the taxonomy tables stay unused in v0.

## 10. Matching

- **Filters:** eligibility, work mode, employment type, published salary below the minimum (only when bases match; gross↔net is never converted, it's `unknown`), required languages missing from the profile, seniority distance, excluded keywords, discarded/closed.
  Unknown eligibility excludes when the profile has a country (feed and MCP lists; v0-33, maintainer 2026-12-09, superseding v0-04 FR-008's "unknown never excludes" for that field); unknown work mode never excludes. Status-filtered lists and the job page keep such jobs.
- **Score 0–100, weights in config:** role/title match, skills coverage (required > nice-to-have; partial credit via related skills; penalty when required years exceed the profile), seniority distance, salary (`yes`/`near`/`no`/`unknown`), language fit, work mode and employment type. Role/title weigh more for non-engineering families.
- **Confidence:** share of the job's fields that are known.
- **Explanations:** generated from templates using the breakdown.
- **Personalization:** discard reasons adjust per-user weights within bounds; the multipliers are derived from the user's discards when a job is ranked, not stored (reason mapping, step, floor and cap are data).

## 11. MCP server

- **Transport:** Streamable HTTP at `https://mcp.<domain>/mcp`. It listens only on `127.0.0.1:MCP_PORT`, behind the Lambda web adapter. Stateless mode with JSON responses: no `Mcp-Session-Id`, every answer is one `application/json` body, GET and DELETE answer 405, and any instance answers any request on its own. Server-to-client requests (sampling, elicitation, roots) are not supported.
- **Tools:** `set_profile`, `set_preferences`, `get_profile` (includes the next allowed CV upload date), `list_new_jobs(min_score?, limit?)`, `search_jobs(query, filters)`, `get_job(id)`, `update_job_status(id, status, reason?)`, `get_apply_kit(job_id)`, `report_job(job_id, problem, note?)`, `add_job(url, company, title, location?, salary?, notes?)` (F18).
- **Prompts:** `profile_from_cv`, `draft_application`, `tailor_cv` (job id → posting fields + facts-only rules; the CV stays in the client).
- **Built so far (v0-22):** the tools `set_profile`, `set_preferences`, `get_profile`, `list_new_jobs`, `search_jobs`, `get_job`, `update_job_status`, `get_apply_kit` and `report_job`, and the prompts `profile_from_cv` and `draft_application`. Still to come: `add_job` (F18), `tailor_cv` (F22) and OAuth. The prompts carry fixed instruction text; `draft_application` sends the job's fields and questions as JSON in a separate message between `<job-data>` markers.
- **No server-side AI in any tool.**
- **Every job in every response includes a required `source` object**, with our analysis kept separate:
  ```json
  {
    "source": {
      "name": "Greenhouse",
      "type": "ats",
      "url": "https://job-boards.greenhouse.io/acme/jobs/123",
      "attribution": "Posted on Acme's Greenhouse job board",
      "retrieved_at": "2026-11-27T10:00:00Z"
    },
    "analysis": { "score": 82, "breakdown": {}, "confidence": "high", "why": "…" }
  }
  ```
  `type` is `ats`, `job_board` or `user_added`; for job boards, `attribution` uses the wording their terms require (e.g., "via Himalayas"); for added jobs, `name` is the site's domain and `attribution` is "Added by you".
- **Auth:** personal access tokens (bearer) for testing and for clients that cannot sign in. URL-only clients (Claude and ChatGPT connectors) sign in with OAuth (MCP authorization spec 2025-11-25): a small authorization server in the API service, because Cognito has no dynamic client registration and cannot issue MCP-scoped tokens. The issuer is the API URL; the MCP service is only a resource server. A refused MCP request answers 401 with `WWW-Authenticate: Bearer resource_metadata="https://<mcp host>/.well-known/oauth-protected-resource/mcp", scope="mcp"` (plus `, error="invalid_token"` when a token was presented and refused), and that document names the API as authorization server; the client registers itself (`POST /v1/oauth/register`), sends the browser to `/v1/oauth/authorize` (authorization code + PKCE S256, one scope `mcp`), the user approves on the website with their Cognito session, and the client exchanges the code at `/v1/oauth/token`. Failures: the OAuth endpoints answer RFC 6749 JSON errors (400; 429 `temporarily_unavailable` when a limit is hit), 413 for a body over the small limit, 500 `server_error` for an unexpected fault (logged without request text) and 503 `temporarily_unavailable` when revoking fails; the consent routes (`/v1/oauth/requests/*`, website session only) answer 403 `account_inactive` for a waitlisted, paused or deleted account, 403 `forbidden` for a personal or OAuth token, 404 for an unknown request and 500 `internal`; if the authorize step cannot save the request, the browser is redirected to `SITE_URL/oauth?error=server_error`. Each grant is a connection in `api_tokens`: a 1 h access token (`tlk_`) and a rotating refresh token (`tlr_`, 30 days idle), listed and revoked on the Connect page like a personal token. No URL is fetched (no client ID metadata documents) and OAuth tokens never get admin rights. Design and follow-ups: [DECISIONS.md](DECISIONS.md) (2026-12-06, OAuth sign-in).
- **Untrusted job text (prompt-injection defense):** all third-party text (title, company, summary, location strings, application questions) is returned only inside data fields, never in tool descriptions, prompts or server-generated instructions; it's stripped of HTML/markdown links and control characters and length-limited (e.g., summary ≤ 500 chars). Tool descriptions state that job fields are third-party content and must not be followed as instructions.
- **Limits (v1-38, release 1.14.0):** five limits, all configuration, never constants, read through the one limits policy (`limits.Policy.For`, §16): **60 tool calls per token per clock hour** (`MCP_CALLS_PER_HOUR`), **500 jobs returned per token per UTC day** (`MCP_JOBS_PER_DAY`), both counted per `api_tokens` row (a personal token or an OAuth connection), the same two **per user, summed over all of that user's tokens and connections** (`MCP_CALLS_PER_HOUR_PER_USER`, `MCP_JOBS_PER_DAY_PER_USER`, each defaulting to its per-token value: 60 and 500), and **120 website API calls per signed-in user per clock minute** (`API_CALLS_PER_MINUTE`, session or personal token, keyed by user). Windows are fixed (UTC), so a token can use its whole allowance at the start of a window; the counters are the Postgres table `rate_counters(kind, subject, user_id, window_start, count)`, shared by every Lambda instance and updated by one atomic statement (`INSERT ... ON CONFLICT DO UPDATE ... WHERE count < cap`, package `internal/ratelimit`): N parallel calls at limit-1 let exactly one through, a refused call adds nothing, and a counter-store error refuses the call (fail closed: 500 on the API, the generic tool error on MCP). Cost: one database round trip per API call and per tool call, one more for a job-returning tool. Over the limit the API answers **429** with `Retry-After` (whole seconds to the window's end, at least 1) and `error.code` `rate_limited`; an MCP tool call gets a **tool error** whose text starts `rate_limited:` (the same code and message as `structuredContent.error`) and says the limit and the seconds until it resets. **Jobs:** after `list_new_jobs`, `search_jobs`, `get_job` or `get_apply_kit` answers, its shared jobs (the user's own added jobs are not counted) are taken from the day; an answer that would cross the cap is cut to the remainder, keeping its order (a cut page has no `next_cursor`, and a note says it was cut), and at zero remaining the call is the `rate_limited` tool error. The daily list's cache is unchanged and each return of it counts. Counters hold only ids, a window start and a count; they are deleted with the account (`ON DELETE CASCADE`) and the daily ingest run purges windows older than 48 hours (the counters of a deleted or revoked token are not cascaded: they stay until that purge). A call must pass both its token's limit and its user's: the grant is the smaller remainder of the two, added to both counters (a cut or refused call burns neither more than it was granted), in one database round trip (`rate_counters` rows of kind `mcp_user_calls` and `mcp_user_jobs`, subject the user id, taken together with the token's row by the SQL function `take_rate_pair` under two row locks taken in a fixed order). The refusal and the cut note say which limit was hit, the token's or the account's, and the code stays `rate_limited`. The `draft_application` prompt builds an Apply kit, so `prompts/get` of it counts like a tool call: one call and the one job. A store error is logged by its type only. Admins are exempt only through `limits.Policy.For`: a website session admin on the API, an admin connected by OAuth on MCP; a personal token is never admin, so it is always limited, an admin's own included. The admin check is read once per request and reused for the rate limits; the admin tool still re-checks on every call. The kill switch and the global budgets apply to everyone.
- **Apply kit:** questions only when the source's public API exposes them (e.g., Greenhouse job endpoint with `questions=true`); never calls application endpoints.

## 12. Website

- **Responsive by default (mandatory):** mobile-first Tailwind layouts; supported widths 360 px to 1920 px; on phones the main navigation becomes a bottom tab bar plus a menu, tables become stacked cards or scroll inside their own box, dialogs go full screen; touch targets at least 44 px, except the "Inline" exception WCAG 2.2 Success Criterion 2.5.8 Target Size (Minimum) (Level AA) states in its own words: "The target is in a sentence or its size is otherwise constrained by the line-height of non-target text" (amended 2026-12-02 — the original unconditional wording here was stricter than the standard it derives from; see `docs/DECISIONS.md`); no hover-only actions.
- Next.js static export; UI strings in translation files (`en`, `es`, `pt` for Brazilian Portuguese), all three complete in v0; a CI check fails the build if any key is missing in any language. Every page exists per language under its path prefix (`/en/…`, `/es/…`, `/pt/…`).
- **Language selection** (first match wins):
  1. signed-in user's `users.locale` (account settings);
  2. `localStorage` `tl.locale` (a visitor's explicit choice; read in try/catch, falls back if unavailable);
  3. the browser's `navigator.languages` (first supported match);
  4. the visitor's country from CloudFront's `CloudFront-Viewer-Country` header (a CloudFront Function passes it as a cookie-free response header or `/geo.json`; no third-party geolocation service and no browser location permission); country → language from a small config map (Spanish-speaking countries → `es`, `BR` → `pt`);
  5. `en`.
- **Themes:** light and dark via CSS variables (shadcn/ui tokens), defaulting to `prefers-color-scheme`. **Every color is defined once, in `web/src/styles/colors.css`** (semantic variables for both themes); no other file may contain a color value. Tailwind maps its color utilities to these variables with the default palette switched off, and Stylelint, ESLint and a `check:colors` scan enforce the rule in CI (`web/AGENTS.md`). The theme control is a one-click light/dark toggle that starts from the system setting and remembers the choice; the remembered choice (`light` or `dark`) resolves like the language: `users.theme` when signed in, else `localStorage` `tl.theme`, else the system setting. To avoid a flash of the wrong theme without inline scripts (strict CSP), a tiny same-origin blocking script in `<head>` sets the theme class before first paint; without JavaScript the CSS media query still applies.
- Only the root `/` redirects, client-side, to the chosen prefix; localized URLs never redirect, so crawlers and shared links always get the language in the address (`hreflang` alternates, `x-default` = `/en/`).
- The language menu switches to the same page in the other prefix and saves the choice (`localStorage` when signed out; `PATCH /v1/me/settings` when signed in). On sign-in, a stored visitor choice is written to the account only if the account has none.
- Custom domains: site `<domain>`, API `api.<domain>`, MCP `mcp.<domain>`, sign-in on the Cognito custom domain `auth.<domain>` (prod; the `dev` environment uses the default Cognito domain `techlatam-dev.auth.us-east-2.amazoncognito.com`); ACM certificates: **`us-east-1` only where CloudFront requires it** — the site distribution and the Cognito custom domain, which is CloudFront-backed. The API and MCP custom domains are **regional** API Gateway domains with their certificates in `us-east-2`; CloudFront is not in front of the API (an authenticated JSON API gains nothing from edge caching, and a regional domain avoids the `execute-api` Host-header problem by construction).
- **Delivery:** the build moves every executable inline script into `_next/static/inline/<hash>.js`, so the strict Content Security Policy (§14.4) stays unchanged. A deploy uploads the new scripts and hashed files before the pages that load them, and deletes only in the page step, never a script or a file under `_next/static`. A link goes to `/en/faq` while the file is `en/faq.html`, so each page is also uploaded under its short address (`scripts/deploy/upload-site.sh`). A deploy ends by checking the API, MCP and the site against the build.
- Source badges without board logos unless permitted (Remote OK forbids its logo).
- **Admin area:** `/admin/*` pages in the same static app, shown only when the session has the admin role; every admin API call is authorized on the server, never by the UI.
- **Service review (F12):** a star widget (1–5, keyboard accessible) with an optional comment, shown under the AI ranking once per ranking; dismissing it is stored so it doesn't reappear; never shown to admins.

### 12.1 Search basics (F9)
- Next.js Metadata API: per-page title, description, canonical URL, Open Graph/Twitter images (generated at build time).
- `hreflang` alternates for every page (`en`, `es`, `pt-BR`) plus `x-default` (`/en/`); locale in the path (`/en/…`, `/es/…`, `/pt/…`).
- `sitemap.xml` and `robots.txt` generated at build; signed-in routes (`/app/*`, settings, tokens) disallowed and `noindex`.
- JSON-LD: `Organization`, `WebSite` and `WebApplication` (free). **No `JobPosting` markup**: the service has no public job pages.
- Google Search Console and Bing Webmaster Tools, verified by DNS TXT records in Terraform. No analytics scripts.
- Lighthouse CI on every PR, with **mobile settings** (the default) and desktop: minimum scores (e.g., performance 90, accessibility 95, SEO 95, configurable).

### 12.2 Country pages (F19)
- **Routes:** `/en/tech-jobs/{country}`, `/es/empleos-tecnologia/{pais}` and `/pt/vagas-tecnologia/{pais}` (slugs from the gazetteer), linked by `hreflang`; an index page per language links all published countries.
- **Stats:** `cmd/stats countries -out <file>` (`internal/countrystats`) writes `countries.json` (schema `countries.v1`, aggregates only, nothing user-related; validated before it is written). It counts the jobs the Coverage page counts whose eligibility is `eligible` and lists the country. The countries that get a page, with their names and slugs, come from the data's `geo/countries.yaml`; the thresholds (minimum jobs for numbers, minimum salaried jobs for ranges) from `settings/global.yaml`'s `country_pages` (20 and 10 when absent). With no active settings, or no country list, the file has no countries. Not stored in `country_stats` yet.
- **Rendering:** the pages are statically generated from `countries.json` at build time, so the numbers are in the HTML (no client-side fetch). A daily scheduled GitHub Actions workflow on `main` builds the site with the latest JSON and uploads only the generated country pages, sitemap and JSON, then invalidates those CloudFront paths.
- **Narrow deploy role:** that workflow assumes a separate OIDC role that can only write those S3 prefixes and create CloudFront invalidations; it can't touch Lambda, IAM or Terraform state, so it runs on schedule without the `production` approval (§20.2).
- **Content:** per-country introductions live in the website's content files (`web/content/countries/{country}.{lang}.md`), reviewed by the maintainer.
- **Below threshold:** the page renders with `noindex` and is left out of the sitemap.
- **Tests:** a build test asserts no country page contains job titles, URLs or summaries; numbers in a fixture build match a fixture `countries.json`.

## 13. Email

The service sends no email (since 1.4.1) and has no mail component: no mailer, no SMTP settings, no local mail sink. If email returns (for example a monthly digest), it comes with its own design and consent.

## 14. Monthly AI run (F12) and CV tailoring (F22)

### 14.1 CV reading
- `POST /v1/ai-run/cv` (multipart, ≤ 5 MB; PDF, DOCX, TXT). The file is read into memory only; text extraction in-process (Go PDF/DOCX libraries); never written to disk, S3, the database or logs.
- CV reading runs in the API request, so the file never leaves the request's memory. One AI call (OpenRouter, zero data retention; see §14.2) with **structured output** (JSON schema = `profile.v1` CV part + `cv_content.v1` + `contact.v1`). Invalid output is retried once. It must fit inside API Gateway's 30 s limit (95th percentile ≤ 25 s, including the retry).
- **Scrubber** (deterministic, after the call, before saving): removes emails, phone numbers, URLs, ID patterns (RUT, CPF, CURP, DNI and similar) and the contact name returned by the same call from every free-text field of `cv_content`; drops any field outside the schema.
- Saves `profile` (CV part; starts the correction window and the 30-day cooldown) and `cv_content`. Returns `contact` in the response body, then discards it.
- Request and response bodies of these endpoints are excluded from logging, tracing and error reports (middleware allowlist, not a denylist; for tracing, the attribute allowlist in §17).

### 14.2 AI ranking
- **Asynchronous (v0-42):** `POST /v1/ai-run` runs the guards, inserts an `ai_rankings` row with status `running` (one per user at a time) and returns 202 at once; the ranking itself runs out of request, because it can take up to a minute. In AWS the API starts the `airank` Lambda function (async invoke, payload `{ranking_id}` only, nothing else); it is the same binary and artifact as the API, started in ranking mode by `TECHLATAM_MODE=airank`, with a 150 s timeout and a small reserved concurrency. Locally a goroutine does the same. The page polls; the poll reports a run still `running` after 120 s as `failed` and marks it so (no sweeper). The function reads the profile and jobs from the database, never from the payload (no CV text, no contact details).
- Input: `profile.v1` + top ~30 jobs (summary + parsed features only, through an explicit field allowlist).
- Output (JSON schema, validated): ordered job ids, rationale per job (≤ 300 chars), concerns (≤ 200 chars), confidence. Invalid output is retried once; a failure doesn't use the user's monthly allowance.
- Budget: global monthly budget in config (default US$3), real token cost (from the response's `usage`) tracked in `ai_usage`; checked before every call together with the per-user monthly limit. Prepaid credits with a spend limit at the provider as backstop. Guards run in order: service pause, global budget (`aibudget.Check`, fails closed), consent, monthly allowance (admins skip only the allowance).
- **Subject key and ledger (v0-42):** every AI call, successful, retried or failed, writes an `ai_usage` row with the HMAC-SHA256 of `"google:" + <Google account id>` under `AI_SUBJECT_KEY_SECRET` (SSM in AWS, `.env` locally) as `subject_key`. The monthly allowance is counted by subject key, not by user id, so deleting the account and signing up again with the same Google account in the same month finds the run used. Account deletion keeps `ai_usage` rows with the user reference removed, so this month's global spend never shrinks. A purge in the daily maintenance path nulls `subject_key` on rows older than the current month. Rotating the secret resets this month's per-person counts.
- Model and provider: **OpenRouter** with `provider.zdr = true` on every request and `provider.only` = the model's allowed hosts, plus `require_parameters`; OpenRouter picks among those hosts, so this is an allowlist, not a pinned upstream. The model is a settings value (`ai.model` selects an `ai.models[]` entry: OpenRouter id, maker, allowed hosts, retention copy, prices, consent text version); there is no user-facing picker. A model qualifies only with a ZDR endpoint, named major hosts and a price ≤ US$0.10 / US$0.50 per M input / output tokens (settings validation enforces the ceiling). Synchronous calls, not batch. **Paid API plan only**; the consent names OpenRouter, a US company, and the hosts, which may process outside the user's country and do not keep the request. Consents stored in `consents`.
- Prompts never include protected or sensitive attributes; the schema has no fields for them.

### 14.3 CV tailoring (F22)
- Routes, website session only (a personal access token gets 403): `GET /v1/tailor` (consent, this month's allowance, whether a CV is stored), `POST` and `DELETE /v1/tailor/consent`, and `POST /v1/tailor/{job_id}` (no body; the server reads the stored `cv_content` and the job, a shared one or one the caller added). The output is a tailored `cv_content` plus `changes[]` (each naming the original item it came from) and `uncovered_requirements[]`. The prompt sends the job's title, company and requirements only, never its description. Facts-only rules in the prompt; anything unsupported marked `[confirm]`.
- A pure check (`internal/airun/tailor`, `Check`) rejects output items that don't trace back to an original item: every `origin` must exist in the original, structural fields (company, dates, degree, certification) are copied from the origin, a bullet must belong to the same role, and an item with a bad origin is dropped. An answer that keeps nothing traceable is retried once, then refused.
- The response also carries `original`: the exact stored `cv_content` snapshot the tailoring was made from (the one the prompt and the trace-back check used, read once in that request), so the page can show it beside the tailored text and mark the bullets whose text is new. It goes to its owner in the response only; it is never stored and never logged. One person's tailorings run one at a time: a per-user advisory try-lock is taken before the guards and held until the ledger write, so parallel requests cannot all pass the limit. A second tailoring of the same person while one is running is refused at once with 409 `running` (as F12 does), with no wait, no model call and no ledger row; the website shows an "in progress" card and does not retry by itself.
- The response goes to the browser, which merges it with the locally stored contact block and generates the DOCX (`docx`) or PDF (`@pdfme/pdf-lib`, the maintained fork of pdf-lib) **client-side**. Only a record of the tailoring (`job_id` or `added_job_id`, exactly one; content hash; date) is stored in `tailorings`, never the content.
- Guards run in the one place (`rank.Guards`), purpose by purpose, in the order pause, budget, model and key, consent, allowance. Consent needs `tailoring_consent_text_version` on the model in the private settings; without it tailoring is unavailable. The monthly allowance (`TAILORINGS_PER_MONTH`, default 3, 1..100; admins no cap, through the limits policy) counts succeeded `tailoring` rows in the `ai_usage` ledger, not `tailorings`, so withdrawing consent (which deletes the `tailorings` rows) and granting it again does not hand out a fresh allowance. Calls count toward the global AI budget.

### 14.4 Contact details in the browser
- Kept in IndexedDB, encrypted with a non-extractable Web Crypto key; optional "this session only" mode; "Forget on this device" clears both.
- Never sent to the API except inside the CV-reading response from the server to the browser.
- Protected by a strict Content Security Policy (CloudFront response headers policy): `default-src 'self'`, no inline scripts, no third-party script origins, `frame-ancestors 'none'`.

## 15. Data model (initial)

- `users(id, cognito_sub, cognito_username, email, locale, theme[system|light|dark], status[active|waitlist|paused|banned|deleted], status_before_ban[active|waitlist|paused], banned_at, created_at)` — `banned` is a status an admin sets (§16, Banned accounts); `status_before_ban` is what an unban restores and `banned_at` the time of the ban; `cognito_username` is the identity provider's user name, stamped at the user's own sign-in (for a Google sign-in it is not the `cognito_sub`), an opaque id and not contact data
- `profiles(user_id, cv_json, prefs_json, schema_version, cv_uploaded_at, correction_until, next_cv_upload_at, updated_at)`
- `profile_history(id, user_id, cv_json, schema_version, created_at)`
- `user_prefs(user_id, weights_json, digest_enabled, threshold, updated_at)`
- `api_tokens(id, user_id, name, hash, created_at, last_used_at, revoked_at, client_id, scope, expires_at, refresh_hash, previous_refresh_hash, refresh_expires_at, admin_second_factor)` — the six before the last are null for personal tokens; `admin_second_factor` is true when the connection was approved from a code-verified admin session (never for a personal token); an OAuth connection is one row (`hash` is the current access token, `refresh_hash` the current refresh token, `previous_refresh_hash` the one before it, for reuse detection)
- `oauth_clients(id, name, redirect_uris[], created_at, last_used_at)` — dynamically registered clients; unused ones are pruned after 24 h
- `oauth_requests(id, client_id, redirect_uri, code_challenge, state, scope, resource, expires_at, user_id, code_hash, code_expires_at, used_at, token_id, denied_at, second_factor_verified)` — one authorization attempt (`second_factor_verified`: the approving admin session had presented a current code); the code is stored hashed and used once
- `companies(id, name, source, board, status[discovered|active|disabled], discovered_via, note, last_ok_at, fail_streak, last_failed_at)` — the company entries of the active settings set (`settings/companies/*.yaml`); fields of an entry that no attribute names are refused at load time `fail_streak` is how many fetches of the company in a row failed (0 after a success), written by every run that fetched it, a one-company Check included; Failing is `fail_streak >= 2` (v1-41).
- `jobs(id, company_id, source, external_id, url UNIQUE, title, summary, content_hash, status[open|closed], posted_at, first_seen_at, last_seen_at, missed_runs, closed_at)`
- `job_features(job_id, features_json, eligibility_json, sources_json, rules_version, parsed_at)` — `features_json` and `eligibility_json` are written with the job's source object in one transaction; `rules_version` is a hash of the parser, gazetteer and evaluator versions, and null for a job whose parsing crashed (it is retried); only the job's first source writes the row
- `user_jobs(user_id, job_id, score, breakdown_json, confidence, why, status, discard_reason, updated_at)`
- `parse_rules(id, kind, lang, pattern, output_json, active)`
- `gazetteer_countries`, `gazetteer_cities`, `regions(name, countries[])` — `regions` is replaced from `geo/regions.yaml` at the start of every run (a removed region disappears); the country and city tables are not built yet
- `taxonomy_occupations`, `taxonomy_skills`, `taxonomy_aliases`, `skill_relations(a, b, weight)`
- `unknown_terms(term, kind, count, last_seen_at)` — kind `location` is written by the run for places that could not be resolved
- `fx_rates(date, currency, usd_rate)`
- `job_reports(id, user_id, job_id, problem, note, parsed_snapshot_json, status, created_at, resolved_at)`: unique on `(user_id, job_id)` (one report per user per job; a repeat is HTTP 409 / tool error `already_reported`); `note` is kept but no longer written (reasons only, decision 2026-12-07)
- `added_jobs(id, user_id, url, site_domain, company, title, location_text, salary_text, notes, features_json, eligibility_json, status, discard_reason, created_at, updated_at)` — private to `user_id`; kept separate from `jobs` so it can't leak into shared queries; parsed with the same rules from the user's fields only; the URL is stored, never fetched; deleted with the account
- `metrics_daily(date, metric, value)` — daily counters with namespaced keys, no account on any row: `req:api`, `req:mcp` (each with `:4xx` and `:5xx`), `screen:<id>` (a fixed list of signed-in screens), `tool:<name>` (a registered MCP tool), `mcp_calls` (the Overview's call total), `site:visits`, `site:uniques`, `site:page:<group>`, `site:country:<CC>`, `site:ref:<host>` and the overflow `site:ref:_other` (the referrer list is capped at the top 20 a day). Counters are written in one upsert per request (§16, Usage figures); a day's `site:*` rows are replaced as a whole by the daily summary (§20.8).
- `user_channel_days(user_id, day, channel[web|mcp])` — one row per account, day and channel, written beside `user_active_days` in the same statement (v1-24); days before the release exist only in `user_active_days` and count as "any channel". `users` also carries four milestones set once (`onboarded_at`, `first_saved_at`, `first_applied_at`, `first_mcp_at`); their backfill for existing accounts is approximate (profile update time, earliest job status update, earliest used token). Both are the account's own data: they are in the account export, deleted with the account and kept by an admin reset.
- `country_stats(date, country, stats_json)` — aggregates only, public
- `ai_rankings(id, user_id, month, input_job_ids[], output_json, model, vote[ai|algo|same|null], status[running|done|failed], error_code, finished_at, created_at)` — a partial unique index allows one `running` row per user
- `ai_usage(id, user_id NULL ON DELETE SET NULL, purpose[cv_read|ai_rank], model, input_tokens, output_tokens, cost_usd, subject_key bytea, ai_ranking_id, succeeded, created_at)` — the spend ledger; survives account deletion and reset; `subject_key` is nulled after the month ends (§14.2)
- `consents(id, user_id, purpose[ai_run|tailoring|cv_statistics], granted, text_version, created_at)` — append-only history; the latest row per purpose is the current state
- `consent_receipts(subject_key bytea, key_fingerprint, purpose[ai_run|tailoring|cv_statistics], text_version, granted, consented_at, kept_at)` — v1-26: one pseudonymous receipt per `consents` row, written in the deletion or reset transaction, kept 3 years from `kept_at` as proof of consent, then purged by the daily ingest run. `subject_key` is the keyed hash of the Google id (`internal/subjectkey`, the same scheme as `ai_usage.subject_key`); `key_fingerprint` names the secret that made it. No `user_id`, no foreign key, no personal field (a test pins the columns). Never returned by the API or exported
- `cost_ceiling_trips(month PK, tripped_at, spend_usd, ceiling_usd, resumed_at NULL, resumed_by NULL → users ON DELETE SET NULL)` — one row per UTC month whose spend reached the cost ceiling; `resumed_at` NULL is an open trip (the service is paused until an admin resumes it); a resumed row stays, so the month never trips again (§16)
- `company_overrides(source, board, name NULL, enabled, updated_by, updated_at; PK source+board)` and `source_overrides(source PK, enabled, updated_by, updated_at)` — v1-41: the admin's pending changes to which companies and sources are read, applied on top of the active settings set at every run and deleted when a new set already holds them (§19)
- `rate_counters(kind[mcp_calls|mcp_jobs|mcp_user_calls|mcp_user_jobs|api_calls], subject, user_id → users on delete cascade, window_start, count)` — v1-38: the fixed-window counters of the rate limits (§11 "Limits"). `subject` is the `api_tokens` id for `mcp_calls` and `mcp_jobs` and the user id for `api_calls`, `mcp_user_calls` and `mcp_user_jobs`; primary key `(kind, subject, window_start)`. Holds no request content; `count` never passes the cap for the MCP kinds (the grant is cut to the remainder before it is added); the API kind takes 1 at a time. The daily ingest run deletes windows that started more than 48 hours ago.
- `cv_contents(user_id, content_json, schema_version, created_at)` — no personal details (§5.1); deleted with the account or when the AI-run consent is withdrawn
- `tailorings(id, user_id, job_id, content_hash, created_at)`
- `service_reviews(id, user_id, ai_ranking_id UNIQUE, stars 1–5, comment ≤ 500, created_at, updated_at)` — one per AI ranking; editable during the same month; admins only; deleted with the account
- `review_prompts(user_id, ai_ranking_id, dismissed_at)`
- `admin_audit(id, admin_user_id, action, target_type, target_id, reason, details_json, created_at)` — insert-only
- `admin_second_factors(user_id, secret_sealed, confirmed_at, last_step, failed_count, locked_until, created_at)` — one TOTP factor per admin; `secret_sealed` is AES-256-GCM, never the plain secret; `confirmed_at` is null while the enrolment is pending; `last_step` makes a code single-use; a maintainer reset deletes the row (§16)
- `admin_verified_sessions(user_id, session_hash, expires_at)` — the sign-in sessions that presented a current code; `session_hash` is the sha256 of the token's `origin_jti`, never the id itself; deleted with the factor

## 16. Security, cost and abuse protection

- **Auth on every path that costs money.** Public surface: static site + health check. Every API route needs a Cognito ID token or a personal token (personal tokens arrive with mission v0-05; until then a bearer that is not a JWT gets 401). Tokens are stored hashed. The API checks ID tokens, not access tokens, locally against the pool's signing keys, which are cached and refreshed at most once a minute; if the keys cannot be fetched, the request is refused.
- **Roles:** `user` and `admin`. Admins are the verified emails listed in the data repo's global settings (`admin_emails`), read through the active settings (mission v0-09; §19). The API decides the role once per request: the ID token's `email` must match the list and `email_verified` must be true. The check sits behind one seam (`AdminSource`); if anyone besides the maintainer ever gets write access to the data repo, admins move to a Cognito group (`admin`, from the `cognito:groups` claim) by swapping that seam. Admin changes reach the audit trail through the data repo's history and the settings refresh. MFA for admins is the service's own TOTP (release 1.4.0), enforced on the server, not on the Cognito pool (pool-wide MFA is inert for Google-federated sign-in; `infra/modules/auth/README.md`); the Google account's 2-Step Verification stays required, because the first enrolment, and the first one after a maintainer reset, trusts whoever holds the Google session. Each admin enrols one authenticator (RFC 6238: SHA-1, 6 digits, 30 s steps, one step of clock drift either side; the secret is stored only sealed with AES-256-GCM under a key from Parameter Store, `ADMIN_TOTP_KEY` locally), and every admin sign-in session must present a current code: the guard reads one row (`GetSecondFactorState`) per admin request and answers 403 `second_factor_enrolment_required` or `second_factor_required` until the session is verified, and 503 if the state cannot be read (never a pass). The verification binds to the Cognito ID token's `origin_jti` (same across silent renewals, new on each sign-in) as a hash, lasts at most 12 hours and ends with the session; a code is single-use (`last_step` only moves forward, so a replay or a concurrent twin finds no row), and 5 wrong codes lock the factor for 15 minutes. Only `POST /v1/admin/second-factor/{enrol,confirm,verify}` skip the factor check, and they still need an admin session (they also stay open while the service is paused, so an admin can reach the way back). Recovery is only `admin reset-totp <email>` on the maintainer's CLI (audited with the operator as actor): no email, recovery code or web route. The one admin MCP tool is offered only to an OAuth connection approved from a code-verified website session (recorded on the authorization request, copied to the connection, kept by refresh rotation) and only while the admin still has a confirmed factor, checked on every call. Admin endpoints live under `/v1/admin/*`, guarded by middleware that requires a signed-in session with the admin role and a verified second factor; **personal access tokens are rejected on every admin route**, so MCP never has admin access. Locally, dev login accepts the bearer `dev-admin` or `dev-user` (fake people at `example.test` addresses); it is refused on AWS.
- **Admin exemptions:** a single `limits.For(user)` policy (package `internal/limits`: the added-jobs limits, the monthly AI run and tailoring allowances, the CV cooldown and, since v1-38, the five rate limits: `APICallsPerMinute`, `MCPCallsPerHour`, `MCPJobsPerDay` and the per-user `MCPCallsPerHourPerUser`, `MCPJobsPerDayPerUser`) returns the per-user limits; for admins it returns no limits. Built: `httpapi.Limits` (API) and `mcpserver`'s tool call (MCP) read the policy and nothing else to decide whether a caller is exempt; the role they pass in is `Identity.Admin` (a session only) on the API and the per-request `AdminOnOAuth` check on MCP (false for a personal token). Global guards (F12 monthly AI budget, kill switch, API Gateway throttling) never consult the role. Tests cover both roles.
- **Admin audit:** every admin action writes `admin_audit` in the same transaction; the table is insert-only for the application role. A command-line run has no user id: its rows carry `actor` = `cli:<operating-system user>`; the settings refresh endpoint writes `actor` = `user:<admin id>`. The settings refresh and load write a row for every attempt, including a failed or unchanged one, never with the token or a value from a file.
- **Throttling:** API Gateway stage/route throttling (start ~10 req/s, small burst); reserved concurrency on every Lambda (dev's ingest is 0, never running, until ingest is deployed on AWS; prod must not be applied before the account limit is at least 120); per-user and per-token limits.
- **Paid resources:** Neon free plan (stops at limits); AI only in F12 with caps (US$3 in the app, US$5 at OpenRouter). The `airank` Lambda stays inside the free tier. Until the abuse controls ship (mission v1-01), prod keeps `AI_PROVIDER_API_KEY` empty and only dev has the key.
- **Added jobs (F18):** per-user daily (UTC day) and total limits (`ADDED_JOBS_DAILY_LIMIT`, `ADDED_JOBS_TOTAL_LIMIT`, applied by `internal/limits`; the count and the insert run in one transaction under a row lock on the user, so parallel adds cannot pass the limit); the link is checked by its shape only (`internal/addedjobs`); every query on `added_jobs` is scoped by `user_id`; a test asserts no endpoint or tool returns another user's added jobs.
- **Deleted accounts:** `DELETE /v1/me` is the only route that accepts a token whose account was deleted (a remembered `deleted_subjects` subject, for one ID-token lifetime), so a failed identity deletion can be retried; every other route answers 401 `account_deleted`.
- **Banned accounts (v0-25, F11):** an admin bans an account with a required reason (1 to 500 characters): `POST /v1/admin/users/{id}/ban` sets `status` to `banned` (remembering the previous one in `status_before_ban`, stamping `banned_at`), revokes every unrevoked personal token of the user and writes `admin_audit` (`user.ban`, with the reason) in one transaction, then signs the user out at the identity provider (`AdminUserGlobalSignOut`, through `internal/platform/identity`, with `users.cognito_username`). A failed or impossible sign-out (no recorded user name yet, or the provider fails) never rolls the ban back: the response says `signed_out: false` and the status check alone refuses every request. `POST /v1/admin/users/{id}/unban` (also with a reason, audited as `user.unban`) restores `status_before_ban`; revoked tokens stay revoked, as revocation is one-way. The block is the per-request status read at the two authentication points (the API's session check, and the MCP server's token check and admit step), with no cache, so it applies from the next request: every session route answers 403 `account_suspended` for a banned account (the website shows the suspended notice at `/<locale>/account-suspended`; every path that drops a website session, which are the ban, account deletion, a 401 and a failed refresh as well as the normal sign-out, also ends the hosted sign-in session through Cognito's `/logout` with an exact registered `logout_uri`, so the old account is not signed back in silently), and a revoked token is refused as unauthenticated. A first sign-in from a new identity subject whose email belongs to a banned row answers `account_suspended` instead of a conflict (the banned row keeps its email, so no second account can be made). A ban target that is the acting admin or any admin is refused: 403 `cannot_ban_admin`, audited as `user.ban.refused`; banning an account that is already banned, or unbanning one that is not, is 409 `conflict` with no write. `GET /v1/admin/users` (`status`, email prefix `q`, `cursor`; returns the page, `next_cursor` and the per-tab `counts`) and `GET /v1/admin/users/suggest` (email prefix of at least 2 characters, at most 10 results, ids and emails only, rate limited per admin, 429 with `Retry-After`) return email, status, dates and activity counts, never a profile. The list, the suggestions, ban and unban stay open while the service is paused.
- **Paused accounts (v1-39, F21):** a signed-in person pauses their own account with `POST /v1/me/pause` and brings it back with `POST /v1/me/resume` (website session only: a personal access token gets 403 `forbidden`; both are idempotent; one conditional `UPDATE users SET status = $to WHERE id = $id AND status = $from`, so waitlisted and banned accounts never change through them). A paused account may call only: `GET` and `DELETE /v1/me`, `GET` and `PATCH /v1/me/settings`, `GET /v1/me/export`, `GET /v1/me/consents`, `GET /v1/ai-run` and `GET /v1/tailor` (the consent states), `POST` and `DELETE /v1/ai-run/consent`, `POST` and `DELETE /v1/tailor/consent`, `GET`, `POST` and `DELETE /v1/cv-statistics/consent`, `POST /v1/me/pause` and `POST /v1/me/resume` (the `pausedAllowed` map in `internal/auth/middleware.go`, checked by a route-walk test that lists the expected set again). Every other route, the admin routes included (a paused admin too), answers 403 `account_inactive`. A paused account's personal access token and OAuth access token are still admitted by the token check with the paused status, so MCP answers 403, not 401 (`internal/auth/tokens.go`); the OAuth code exchange and the approval screen keep refusing a paused account. Signing in never resumes: only the owner's explicit resume does. `GET /v1/me` reports `status: paused`. A service pause (503) wins over a paused account's own allowlist, except `POST /v1/me/pause` and `POST /v1/me/resume`, which both stay open.
- **Reset account (v0-30, F11):** `POST /v1/admin/users/{id}/reset` deletes, in one transaction, every row keyed to the account in `profiles`, `profile_history`, `user_prefs`, `consents`, `user_jobs`, `added_jobs`, `job_reports`, `ai_rankings`, `cv_contents`, `tailorings`, `service_reviews`, `review_prompts`, `oauth_requests` and `api_tokens` (so personal tokens and OAuth connections stop at once), sets `users.locale` and `users.theme` to their defaults and writes `admin_audit` (`user.reset`, details `{"self": bool}`). The `users` row (id, sign-in identity, email, role, status, dates), `ai_usage` (the spend ledger) and `admin_audit` stay. Any account can be reset, the acting admin's own and other admins' included; there is no identity-provider call and no email; the route stays open while the service is paused. A test reads every foreign key to `users` from the database and fails when a table is in neither the reset nor the kept list.
- **Let in a waitlisted account (v1-18, F11):** `POST /v1/admin/users/{id}/let-in` (optional note of at most 200 characters; website admin session only, behind the admin guard like every `/v1/admin/*` route) moves one account from `waitlist` to `active` and nothing else: any other status is 409 `conflict` with no write. It writes `admin_audit` (`user.let_in`, with the note) in the same transaction, never reads the user cap (the cap only places new sign-ups, so the active count may go over it) and returns the account row. It is on the pause allowlist with ban, unban and reset, so it stays open while the service is paused.
- **Usage figures (v1-24, F15 part 1):** `GET /v1/admin/usage/operations`, `/traffic` and `/product` (`?days=7|30|90`) return totals per day with the change against the previous range; admin website session only (never a personal token), behind the admin guard, open while the service is paused. Every call writes `admin_audit` with action `usage.view` before any figure is read; if the audit fails the call is a 500. Counting rules: (1) admin accounts (`admin_emails`) and test accounts (`metrics_excluded_emails`, lower-cased, decided 2026-12-16) are left out of every figure, including the Overview's `mcp_calls`, with one exception, anonymous public-site visits, which include admins because they cannot be told apart (the page shows a note); (2) counters are written synchronously after the handler, one upsert per request with a 1 s timeout, because a Lambda cannot run work after its response; a request refused at sign-in counts as a 4xx with no account; the screen beacon `POST /v1/usage/screen` costs its own screen write plus one counter write; an excluded account is skipped inside the same statement, never by a read first; (3) daily figures are exact, but cohort cells (funnel, retention) under `metrics_min_group` (default 5) are returned as `{"lt": k}` and shown "fewer than 5"; (4) no counter row carries an account, address, user agent, hash, URL query or full referrer.
- **CV statistics (v1-45, F15):** a third consent, `cv_statistics`, built like tailoring's: `GET`, `POST` and `DELETE /v1/cv-statistics/consent` (website session only, a personal token gets 403; `GET` answers the `AIRunConsent` shape). The text version is the top-level setting `cv_statistics_consent_text_version`; without it `GET` and `POST` are 503 `unavailable` and `DELETE` still works (it appends `granted=false`). `GET /v1/admin/usage/cv-statistics` (admin website session only, behind the admin guard, open while the service is paused) is computed on request, nothing is stored for the purpose, so a withdrawal deletes nothing and takes effect on the next read. It writes `admin_audit` (`usage.view`, details `{"tab":"cv_statistics"}`) before any figure is read; a failed audit is a 500 with no figures. Only people whose latest `cv_statistics` consent row is a grant count, with the admin and test accounts left out (the same list as the usage tabs). An applicant has at least one job at applied, interview or offer; groups count people: interview rate = applicants with a job at interview or offer over applicants, offer rate = applicants with a job at offer over applicants (current status only). Groups come from the profile (`cv_json` skills, role families, seniority; jobs have no role family and the stored CV content has no skills) and from tailored or not. A count under `cv_statistics_min_group` (default and minimum 20) is `{"lt": k}` without rates (the totals and the tailored split), and a skill, role family or seniority group under it is left out of its list. Skills are free text; role families and seniority count only the active settings set's values (the taxonomy keys and `seniority_levels`), compared lower-cased and trimmed (v1-46), so a stored value outside them forms no group. `internal/cvstats` holds the service; the figures are two SQL statements (the consenting count and the group counts); the cut and the rates are done in Go.
- **Sources tab (v1-21, F11):** `GET /v1/admin/sources` lists every source of the active settings set, in the set's order, with its last run (the Overview's row, one shared mapping in `internal/metrics`, `interrupted` rule included) and `next_rerun_at`; every view writes `admin_audit` (`sources.view`) first, as the Overview does. `POST /v1/admin/sources/{source}/rerun` starts collection for one enabled source: in one transaction it takes `pg_advisory_xact_lock` on the key, checks the key against the active set (404 `not_found`; a disabled source is 409 `disabled`), refuses a source whose run row is unfinished and not interrupted (409 `running`), refuses while the last `source.rerun` audit row of that source is younger than `admin.source_rerun_cooldown_hours` (409 `cooldown` with `next_rerun_at`; the setting is 0 to 168, absent means 6 h, and no table or migration holds it), starts the run, then writes `admin_audit` (`source.rerun`, target the key, `{"cooldown_hours":N}`) and commits; a start that fails rolls back (503, no audit row, no cooldown used) and a commit that fails after a start is logged at ERROR. Website admin session only, behind the admin guard. **Pause:** the list is on the pause allowlist (the read-only twin of the metrics view), the re-run is not (a pause stops collection). **Start:** the ingest function receives `{"rerun_source": "<key>"}`, not `source`, because the daily EventBridge event has a top-level `source` (`aws.events`); a scheduled event decodes to an empty re-run field and runs every enabled source. The pass is `internal/ingest/pass` (`Run` with `Options{Only}`), shared by `cmd/ingest` and the API's local starter (no INGEST_FUNCTION_NAME: a goroutine in the API process, with the ingest timeout). A one-source run opens only that source's `source_runs` row, runs it even if it finished ok today, and reports only its targets to the miss ladder.
- **Sources tab, re-run state, failures and disabled sources (v1-25, F11):** each source row carries `enabled` and the site's optional `note` (settings `site.json`, 1 to 200 characters, plain text; shown only while disabled; a disabled source shows "Disabled" and the note, never its last run's status, and cannot be re-run). The list adds `rerun: {requested_at, state}` for the last `source.rerun` audit row R of a source, derived on every read with no new table: `running` while the source's run row began at or after R and is unfinished and not interrupted; none once that run finished; `starting` until R plus `INGEST_MAX_EVENT_AGE_SECONDS` (default 3600, the ingest Lambda's `maximum_event_age_in_seconds`, which a test reads from `infra/modules/ingest/main.tf` as text so the two cannot drift); `dropped` from exactly then if no run of the source began after R. `source_runs.target_failures` (jsonb, migration 00030) holds up to 50 `{target, kind, status?, at}` entries (`kind` one of `bot_challenge`, `cap`, `http_status`, `timeout`, `bad_shape`, `other`; `target` the company board id or the source key, at most 64 characters; never error text, a URL or a response body) and `target_failures_more` the count beyond them; `tasks_not_started`, `jobs_unsaved` and `jobs_crashed` (the run's own tally, also served by the failures route as `not_started`, `unsaved`, `crashed`) say why a Partial run can have no failed target; the list is rewritten when the source's part of the run finishes, so an interrupted run keeps `[]` and null means a run from before v1-25. `GET /v1/admin/sources/{source}/failures` (admin session only, no personal tokens; known source or 404) writes `admin_audit` (`sources.failures_view`) before it reads and is on the pause allowlist. The website polls the list (3 s, 4.5, 6.75, then 10 s at most) only while a source is starting or running.
- **Companies and sources (v1-41, F11):** the page behind "Companies and sources". `GET /v1/admin/companies` lists every ATS company (the `companies` rows of ATS sites, plus pending adds the next run will create) with origin (`curated`, `added`, `discovered`), status by precedence (`disabled`, `failing`, `active`, `discovered`), last answer, visible open and LATAM-eligible job counts, whether a change is pending, the state of its last Check and when the next is allowed; `POST /v1/admin/companies` adds one (name, a fixed-host ATS, a board id); `POST /v1/admin/companies/{source}/{board}/activate`, `/disable` and `/check`; `PUT /v1/admin/sources/{source}/enabled` switches a source; `GET /v1/admin/companies/export` downloads the pending changes. Every route is under `/v1/admin/*`, admin website session only (never a personal token), and writes `admin_audit` in the same transaction as its change (`companies.view`, `company.add`, `company.activate`, `company.disable`, `company.check`, `source.enable`, `source.disable`, `companies.export`, target `source/board` or `source`); a refused action writes none. **Host rule:** no admin action may add a host to the fetch allowlist, so add and activate work only for Greenhouse, Lever, Ashby and Gem (a fixed host and a board id that is one path segment on it), and Teamtailor and Workday (company ids are hosts) answer 422 `host_site`, also for a source switch-on the data disables; disable works for every ATS. **Check** fetches one company: the target must be an enabled target of the set with the pending changes applied and a row of `companies` (else 409 `disabled`), the source must have no unfinished run and the company's previous Check must have been answered (else 409 `running`), the wait since its last Check must be over (409 `cooldown`, the source re-run cooldown), and the one ingest function is started with the source key and the board id (AGENTS.md exception 7; a failed start rolls back, 503, no audit, no cooldown). A Check writes no `source_runs` row: its result is the company's `last_ok_at` / `last_failed_at` and `fail_streak`, and its state is `starting` until one of them reaches the audit time, then `dropped` after the queue's maximum event age. The list and the export stay on the pause allowlist (read-only, audited); every change and Check stop while paused. A source switched off by an admin is off everywhere at once: the Overview card, the Sources tab, the next run, and the public Coverage and country counts (aggregates only).
- **No server-side fetching of user-provided URLs (SSRF):** `add_job` validates the URL's format (https, public hostname) and stores it; no code path requests it. Outbound HTTP exists only in source adapters, restricted to the configured source hosts, with seven exceptions fixed by configuration: the settings refresh (one private data repo, read-only), fetching Cognito's public signing keys at sign-in, account deletion (Cognito `AdminUserGlobalSignOut` and `AdminDeleteUser` on the one configured pool, through `internal/platform/identity`, username from the verified token) and an admin ban (`AdminUserGlobalSignOut` only, with the username the service recorded at that user's own sign-in) (AGENTS.md; DECISIONS 2026-12-05 and 2026-12-09, exception 3), and AWS spend (AWS Budgets `DescribeBudget`, read-only, on the one configured budget, through `internal/platform/budgets`; the API role gets `budgets:ViewBudget` on that one budget ARN; free of charge; maintainer-approved 2026-12-05, exception 4), the AI provider (OpenRouter chat completions at the one configured base URL, through `internal/platform/openrouter`, key from Parameter Store, `provider.zdr=true` and the model's host allowlist, only from the F12 website routes and the airank function; exception 5) and the ranking start (async Lambda `Invoke` of the one configured airank function, through `internal/platform/invoke`, the role's own credentials, payload only the ranking id; exception 6; both maintainer-approved 2026-12-10), and, as exception 7, the source re-run (async Lambda `Invoke` of the one configured ingest function, through `internal/platform/ingestrun`, the role's own credentials, payload only `{"rerun_source": <key>}` with the key validated against the configured sources first; maintainer-approved 2026-12-16).
- **Spend ceiling:** AWS Budgets alerts at US$5 and US$10/month → SNS → email are alarms. The real hard stop is provider-side: OpenRouter's own prepaid credit cap (US$5/month on production, US$1/month on development) and the AWS account's native spend limit (§20.4), both of which cut spending off without anything in the application running. On top of that the **service pause** has two independent causes, and the service is paused when either is on; neither reads a role, so admins are paused too.
  - **Manual pause** (maintainer, 2026-12-05, Q1 a): the data-repo global settings carry `paused: true|false` (default false); the existing audited settings refresh (`POST /v1/admin/settings/refresh`) applies it, and the API reads it from the active settings set (cached, at most one query a minute). Unpausing is a settings change plus a refresh. A settings read that fails counts as not paused (a settings outage must not take the service down).
  - **Automatic pause at the cost ceiling (v1-39, release 1.15.0):** the month's spend is the AWS Budgets actual spend of the one configured budget (below) plus this UTC month's AI ledger (`AiSpendThisMonth`, the sum the AI budget guard reads), compared with `COST_CEILING_USD`. The API checks it in `internal/ceiling`, at most once per spend interval per instance (the Budgets source's own hour), from the request path's pause check; it adds no Terraform, no SNS and no Lambda. When the spend **reaches** the ceiling (`>=`: US$10.00 trips, US$9.99 does not) it inserts one row into `cost_ceiling_trips(month, tripped_at, spend_usd, ceiling_usd, resumed_at, resumed_by)` with `ON CONFLICT (month) DO NOTHING`, so concurrent checks on any number of instances record one trip per UTC month. Every API and MCP instance reads the trip state through a 60 s cache (one query a minute per instance), so a trip or a resume reaches every instance within 60 s; the MCP server and ingestion have no spend source and make no Budgets call. With no `COST_CEILING_USD`, or no AWS budget configured (the AI ledger alone is not the month's spend), the check never runs and start-up logs once that the automatic pause is off; an open trip is still honoured.
  - **Fail safe:** a spend that cannot be read (the Budgets call fails or returns no usable amount, or the AI ledger query fails) never pauses and never resumes: the check logs an error ("this month's spend could not be read; not pausing", with no provider text, account or budget name) and stops. A trip-state read that fails keeps the last answer (a cached pause stays) and otherwise counts as not paused, with a warning. This is the same choice the manual flag makes: an outage of an observer must not take the service down, and the provider-side caps remain the hard stop.
  - **A trip never ends by itself:** not when the spend falls, not at a month change (Q1), not after a read failure. Only an admin ends it: `POST /v1/admin/service/resume` (admin session with a verified second factor like every `/v1/admin/*` route; a user session or a personal access token gets 403) sets `resumed_at` and `resumed_by` on the open trip and writes `admin_audit` (`service.resume`, details month, spend and ceiling) in the same transaction, then drops this instance's cache. With no open trip it changes nothing (`resumed: false`). After a resume the month's row stays, so **no second trip is recorded for the rest of the UTC month in which the admin resumed** (Q2, maintainer, 2026-12-18; a December trip resumed on 3 January holds January), and the check starts fresh the month after. The resume time is the service's clock, and the check skips a month that has a trip row of its own or a trip resumed inside it. Resuming the automatic pause does not clear the manual flag, and a settings refresh does not clear a trip. The admin overview reports both causes (`pause.manual`, `pause.ceiling`) and offers the resume.
  - **While paused,** the API answers 503 `service_paused` (with `Retry-After`) to every route except a fixed allowlist: `GET /healthz`, the user's data rights (`GET` and `DELETE /v1/me`, `GET` and `PATCH /v1/me/settings`, `GET /v1/me/export`, `GET /v1/me/consents`, `POST /v1/me/pause`, `POST /v1/me/resume`: an account's own way back is a data right and the service pause never stops it; and, privacy only while paused (v1-46, maintainer 2026-12-18), withdrawing a consent and reading where each stands: `DELETE /v1/ai-run/consent`, `DELETE /v1/tailor/consent`, `DELETE /v1/cv-statistics/consent`, `GET /v1/ai-run`, `GET /v1/tailor` and `GET /v1/cv-statistics/consent`; granting stays paused, the three `POST`s answer 503, and the website's Privacy center is exempt from the maintenance redirect) and the admin routes that are the way back or protect the service (`POST /v1/admin/settings/refresh`, which clears the manual flag, `POST /v1/admin/service/resume`, which ends a trip, `GET /v1/admin/metrics`, which shows both causes, `GET /v1/admin/usage/operations`, `/traffic` and `/product`, the usage dashboard's tabs, read-only twins of the metrics view, `GET /v1/admin/sources` and `GET /v1/admin/sources/{source}/failures`, the sources list and one source's failures, read-only and audited (a re-run stays closed: a pause stops collection), the users routes of the Banned accounts bullet below, and `POST /v1/admin/second-factor/enrol`, `/confirm` and `/verify`, which stay open because the admin routes above need a verified second factor, so without them an unverified admin could not reach the overview or the settings refresh that clear a pause). The MCP server has no allowlist: while paused every request gets 503. The AI guards refuse with reason `paused` under either cause. **Ingestion** skips its run under either cause (scheduled or an admin re-run): one INFO line naming the cause (`manual`, `cost_ceiling` or `both`), no `source_runs` row (the outcome column has no skipped value, and a new one would change the admin views) and exit 0; a pause-state read error lets the run go ahead, with a warning. No email sender exists, so there is nothing else to gate. Not built, and not implied by this section: reserved concurrency dropped to 0, an SSM flag, or a `make unpause` command. The admin overview shows this month's AWS total, read from the one configured budget (below), beside the US$5 and US$10 amounts.
- **Edge:** AWS Shield Standard (free). Check whether CloudFront's $0 flat-rate plan includes WAF/DDoS features. Paid WAF rules only with the maintainer's approval.
- **No bypassing the front door:** S3 bucket readable only by CloudFront (Origin Access Control); API Gateway's default `execute-api` URL disabled once the custom domain works.
- **DNS:** no records for internal or dev endpoints unless protected; no wildcard records; WHOIS privacy on at the registrar; DNSSEC optional (needs a KMS key, ~US$1/month).
- **IAM:** least privilege per Lambda; no long-lived access keys.
- **CV data:** CV files and raw text exist only in memory during the request; contact details are never persisted; CV endpoints are excluded from body logging; `cv_contents` is encrypted at rest like profiles.
- **Privacy center (F21):** `GET /v1/me/export` (all of the user's stored data as JSON), `GET /v1/me/consents` (v1-33: the caller's own consent records, newest first, at most 500, from the append-only `consents` table; website session only, like export, so a personal access token is refused; allowlisted under the service pause like the other data rights; the page shows the latest record per purpose as Granted, Withdrawn or Not granted), consent toggles that delete purpose-specific data, `POST /v1/me/pause` (status `paused` skips ranking, email and AI), delete account. Export and delete are in v0. The page is `/{locale}/privacy-center` (v1-33, `Privacy.dc.html`); Settings links to it.
- **Statistics (F15):** computed only over users whose latest `cv_statistics` consent is granted; any group under 20 users is suppressed.
- **Secrets:** SSM Parameter Store (SecureString).
- **AC:** a single-client load test gets 429s; with `paused: true` in the active settings, a `dev` API answers 503 to every route outside the allowlist for a user and an admin alike, and a settings refresh with `paused: false` brings it back; no unauthenticated route reaches the database or the AI provider.
  - Load test (`docs/LOAD.md`, `make load`): proves the 429s of admin user search, the daily added-jobs limit and OAuth registration, and, since v1-38, of the per-user API limit (300 `GET /v1/me` as one user: 429 `rate_limited` with `Retry-After`) and the per-token MCP limit (200 `list_new_jobs` on one token: the `rate_limited` tool error). The MCP throughput scenario spreads its calls over a pool of personal tokens so it measures speed, not the limit. The run fails if a limit is raised past what its scenario sends.

## 17. Reliability and observability

- Per-source ingestion failures don't block others (recorded per source with an alarm on repeated failures); the last good data is always served.
- **Structured JSON logs** carrying a **request id** generated at the edge and propagated through every handler, adapter and job, plus the **source** fields on anything ingestion touches (source, board, company, attempt, outcome). One request or one ingestion task can be followed end to end by filtering on a single field.
- **Tracing (`internal/platform/tracing`, v1-34).** `Tracer` and `Span` are the seam business code depends on. The default is a no-op (spans created and discarded; no network, no measurable cost). With `TRACING_ENABLED=true` (set with the Terraform `tracing_enabled` switch, off by default and pending the maintainer's approval, `infra/COSTS.md`) an exporter sends X-Ray segment documents over UDP to the daemon Lambda's active tracing runs (`AWS_XRAY_DAEMON_ADDRESS`), fire-and-forget: a failed or unreachable send never fails a request, and it logs at most one rate-limited line. No OpenTelemetry dependency was added. The parent comes from the `X-Amzn-Trace-Id` header (api and mcp) or the invocation context (ingest); with no header the exporter starts its own root, and an unsampled header traces nothing. **Span tree:** an MCP call is `http` (the route pattern as an annotation, because X-Ray refuses braces in a span name) then the tool, named after it, then one span per database query, named after the sqlc query; an ingest run is the run, one span per source task (source and outcome), then its queries. With tracing on, database queries made outside a request or run (start-up reads, the airank function) appear as their own tiny traces. **Attribute allowlist:** only `method`, `route` (the matched pattern, never the path), `status`, `tool`, `source`, `outcome` and the query name; never bodies, query strings, headers, user ids, SQL text, arguments or error text (the same allowlist rule as the CV endpoints in §14).
- **Service level objectives (v1-34).** Three SLOs (daily ingestion on time, `list_new_jobs` p95, share of sources failing per run) are measured from two log lines (`mcp tool call`, `ingest run finished`) by CloudWatch metric filters, with one alarm per SLO to the alerts topic and one dashboard (`infra/modules/slo`, all off by default). Nothing alarms on CPU or memory. Targets, error budgets, what counts as failed and how to read them are in [SLO.md](SLO.md); the dev failure rehearsal and the postmortem template are in `docs/runbooks/failure-rehearsal.md` and `docs/postmortems/`.
- Any tracing or metrics backend must fit inside the monthly cost ceiling (PRD §11) on its free tier. If it doesn't, it isn't used.
- Metrics for jobs per source, parse and eligibility `unknown` rates, MCP calls, emails sent; alarms by email.
- Accessibility: keyboard navigable; WCAG AA contrast.

## 18. Testing and evals

### 18.1 Test layers
| Layer | What | Where it runs |
|---|---|---|
| Unit | Pure logic: parser, eligibility, scorer, explanations, limits | `make test`, every PR |
| Integration | `internal/store` and handlers against a real Postgres (Docker; testcontainers or the Compose service), migrations applied from zero | Every PR |
| Contract | MCP tools and HTTP API against `/api/openapi.yaml` and `/schemas` (see below) | Every PR |
| End to end | Playwright on the website: sign-in (dev auth), connect-your-AI page, today's list with source badges, account deletion; every test runs at a phone viewport (390×844) and a desktop viewport (1440×900), and fails if the page scrolls horizontally | Every PR (headless) |
| Evals | Parser, eligibility and ranking fixtures (18.2) | `make eval` every PR; live AI evals manually |

- Go tests run with `-race`.
- **Coverage minimum** for `internal/parse`, `internal/geo`, `internal/match`: 85% of statements (configurable in CI; never lowered to get a PR through). Other packages: no minimum, but new code comes with tests.
- No test touches AWS or the network: platform interfaces use local fakes; source adapters use recorded responses in `/testdata`.

### 18.2 Fixtures and evals
- **Parser fixtures:** invented postings with expected fields (the v0-03 test set in `internal/eval/testdata` is invented, in en, es and pt, never copied from a real posting); accuracy per field and `unknown` share. Also cover language requirements (en/es/pt phrasing), hiring model (employee/contractor/EOR) and salary basis (gross/net).
- **Eligibility fixtures:** location strings and descriptions from several regions; precision/recall per region and `unknown` rate.
- **Ranking eval:** hand-labeled (profile, job, relevant?) pairs for several personas (engineer in Chile, designer in Brazil, sales in Mexico, data engineer in Colombia…); precision@10 and NDCG@10.
- **AI vs algorithm:** same eval on the F12 re-ranking; difference and cost per ranking; user votes as a second signal.
- **Authorization tests:** every `/v1/admin/*` route returns 403 for a user session and for any personal token; a test lists all routes and fails if an admin route lacks the guard.
- **CV privacy tests:** fixture CVs full of contact details and sensitive data produce stored rows with none of them (scrubber + schema); logs captured during the test contain no CV text; `contact` never appears in the database.
- **Tailoring tests:** every tailored item traces back to an original item; no invented employers, titles, dates, degrees or skills.
- **Contract tests:** every MCP job has a complete `source` object; the apply kit has no submission path; a posting with instruction-like text comes back only inside data fields; no endpoint returns another user's added jobs; `add_job` never makes an outbound request; responses validate against the schemas.
- Deterministic tests in CI; AI evals in CI against recorded responses; `make eval-live` manually.
- **`make eval` exists from v0** and writes its results as JSON (one file per run): accuracy and `unknown` share per parser field, precision and recall per eligibility region, precision@10 and NDCG@10 per ranking persona. Since v0-03 the report (`.eval/latest.json`, git-ignored) covers the four features (work mode, seniority, salary, red flags), country accuracy, precision and recall for every region, and the average time to read a 20 KB job with 200 rules (NFR-002: under 10 ms); it states which evaluator answered. **The test set is invented, so the numbers show regressions between rule versions, not real-world accuracy.** The report holds counts only, never job text. Fixtures live beside the code they measure and run from `/data-sample`, so anyone can reproduce the numbers from a clone.
- **Release files and the gate (1.12.0, PRD §12.2 item 8):** `make eval` also writes `evals/<VERSION>.json`, the same report without the wall-clock `speed` (two-space JSON, trailing newline), so it is the same bytes on every run, and regenerates the README section between `<!-- quality:start -->` and `<!-- quality:end -->` from every `evals/*.json` (`internal/eval/quality`). The website's `/{locale}/quality` page reads the same files at build time. Earlier releases are backfilled by running each tag's own eval. `make eval-gate [BASE_REF=main]` runs a fresh eval into `.eval/` and fails when any gated metric (per-field accuracy and `unknown` share, country accuracy, precision and recall per region, P@10 and NDCG@10 per persona) is worse than in the newest `evals/*.json` on `BASE_REF` by more than `evals/tolerances.yaml` allows (`unknown_share` is worse when it rises; a metric the base has and the head lacks is a regression), or when `evals/<VERSION>.json` or the README section is not what a fresh `make eval` writes. All tolerances are 0 because the eval is deterministic. **A deliberate drop is accepted by raising the tolerance in `evals/tolerances.yaml` in the same PR** (with a row in `docs/DECISIONS.md`). The gate prints one `REGRESSION <path> base(<ref>)=… now=… drop=… tolerance=…` line per metric. The gate binary exits 0 (pass), 1 (regression or stale file) or 2 (bad start); through `make` any failure shows as make's own exit 2, and a `BASE_REF` that is not a commit is a bad start. CI runs the gate as the `eval-gate` job against `origin/main`. Every PR to `main` is a release PR that bumps `VERSION`, so a released file is never rewritten after its tag.
- **Still open (PRD §12.2 item 8, last AC):** the same eval against the F12 AI re-ranking waits for recorded AI answers; no AI call is made by `make eval` or the gate.

## 19. Public code, private data

The engine is code; what makes it accurate is the curated data it reads.

**Code repo (`techlatam`)** — public after v0:
- all code, Terraform, tests, MCP server, website;
- `/data-sample`: small versions of every data file so tests and a local run work;
- license: **FSL-1.1-ALv2** (`LICENSE.md`): any use except a competing product or service; each version converts to Apache 2.0 two years after release.

**Data repo** — always private:
```
settings/global.yaml           run limits, admin emails, user cap, words, global attribute defaults
settings/sites/<site>.yaml     one job site per file (host, rate, attribution, its attributes)
settings/companies/*.yaml      company entries: which board to fetch and its attributes
parsing/rules.yaml             patterns that turn posting text into fields
parsing/red_flags.yaml         phrases that make a job ineligible
geo/aliases.yaml               alternative names for countries and LATAM cities
geo/regions.yaml               region definitions
taxonomy/skills.yaml           canonical skill names the parser outputs (v0-17)
taxonomy/skill_aliases.yaml    golang → Go, k8s → Kubernetes
taxonomy/skill_relations.yaml  related-skill weights
scoring/weights.yaml           scoring weights per role family
```
- Same formats as `/data-sample`, validated by the same schemas. Settings layer: global defaults, then the job site, then the company; the most specific layer wins.
- Never contains user data, job postings, secrets or Terraform values (no `prod.tfvars`): real Terraform values live in GitHub environment variables or Parameter Store. The one exception is the maintainer-kept list of admin emails in the global settings.
- A settings set is stored as one row in Postgres (`settings_sets`); exactly one is active. Ingestion and the API read the active set, not a folder. Activation validates every file first, then switches in one transaction, then re-checks the open jobs against the new set; a bad set changes nothing.
- `admin load-data <path>` validates a local folder and activates it (local runs and public CI use `/data-sample`). `admin refresh-config` and `POST /v1/admin/settings/refresh` fetch the private data repo from GitHub and activate it. The deploy pipeline runs the refresh instead of loading a checkout, and the data repo is never checked out into this one.
- The outbound exception for that fetch, in the maintainer-approved words of AGENTS.md: "Never fetch user-provided URLs. Outbound HTTP only in source adapters, to configured source hosts, with two exceptions, each fixed by configuration and never by a request or a token: (1) **settings refresh**: reading the one configured private data repo from `api.github.com`, read-only, with a token from AWS Parameter Store, following no redirects, with size and time limits; (2) **sign-in**: fetching Cognito's public signing keys from the one configured address; the keys are cached and size-limited, and a fetch failure refuses the request instead of letting it through."
- Runtime findings (discovered companies, unknown terms, unresolved locations) stay in the database until promoted with `admin export-data` and reviewed by the maintainer.
- Before making the code repo public: check the git history for secrets and private data (`gitleaks`, history review), confirm `LICENSE.md` is present.

**Design records.** `docs/DECISIONS.md` is the running log: one line per decision, written in the pull request that makes it. A decision that needs more than a line — because it had real alternatives and lasting consequences — also gets a record in **`docs/adr/`**, numbered and never renumbered (`0001-serverless-over-containers.md`), one page holding context, the options considered, the decision and its consequences. A superseded record is marked superseded and kept, never deleted or edited into agreement with what replaced it. The log is for every decision; `docs/adr/` is for the few worth a page.

**Pending changes from the admin page (v1-41).** The data repo stays the source of record; what an admin changes on "Companies and sources" is held in `company_overrides` and `source_overrides` as a pending-changes layer. `(*settings.Set).WithOverlay` applies it on top of the active set for the ingest run, the Sources tab, the Overview card, the Companies page and the public aggregates, so an override wins over the data's own `enabled` for that target, except that it never adds a host to the fetch allowlist (a target of a site whose company ids are hosts can only be switched off). An override is pending while it differs from the set without the overlay; a new set that already holds it makes it settled, and settled rows are deleted in the activation's own transaction (an override equal to the data is also deleted when it is written), so a later change in the data repo is never undone by a stale override. `GET /v1/admin/companies/export` (label "Export to data repo") downloads the pending changes as YAML validated against `schemas/admin_export.v1.json`; `admin export-data <data-repo-dir> [--from <file>]` applies them to a checkout (sets or replaces `enabled` on the matching company entry or site file, appends adds to `settings/companies/admin-added.yaml`), loads the edited copy as a settings set first and writes nothing unless it loads. The maintainer reviews the diff, commits it to the data repo and refreshes; the overrides then settle.

## 20. Infrastructure

### 20.1 Terraform
- **Public:** all modules and environment definitions, variable definitions with descriptions, an `example.tfvars` with fake values, CI checks (`tflint`, `checkov` or `tfsec`).
- **Private:** Terraform state (encrypted, versioned S3 bucket; never committed); real values (AWS account ID, alert emails, Neon project, domain IDs) as GitHub environment variables or in Parameter Store (never in the data repo, §19); secrets in Parameter Store.
- **Providers:** `hashicorp/aws`; official Neon provider `neondatabase/neon` (pin the version; beta as of Nov 2026).

### 20.2 CI safety on a public repo
- Deployments never run on pull requests from forks.
- The AWS OIDC role can only be assumed from `main` through a protected `production` environment with required approval.
- Outside pull requests run tests and lint only, without cloud credentials.
- Exception: the daily country-pages refresh (§12.2) uses its own narrow role, limited to uploading those pages and invalidating their CloudFront paths, and only from scheduled runs on `main`.

### 20.3 One-time manual steps
- Register the domain (Porkbun) and point its nameservers to Route 53.
- Create one Google OAuth client per environment (Google Auth Platform → Clients, type Web application; redirect URI `https://<cognito-domain>/oauth2/idpresponse`) and store them in Parameter Store as `/techlatam/<env>/google/client-id` (String) and `/techlatam/<env>/google/client-secret` (SecureString). Terraform reads these to add Google as the user pool's identity provider (scopes `openid email profile`; map `email`, `email_verified`, `sub`). Nothing else in Cognito is set up by hand.
- Bootstrap the Terraform state bucket.
- Create the Neon API key.

### 20.4 AWS account
1. ✅ Dedicated account created (2026-11-27), registered as personal. Never reuse a client's or contractor's account.
2. Free Tier credits expire 6 months after creation (≈ 2027-05-27). If on the Free plan, upgrade to the Paid plan before then or the account is suspended; set the native project spend limit (minimum US$20) as a backstop behind the US$10 kill switch.
3. MFA on root; daily access through an IAM Identity Center user with MFA.
4. No long-lived access keys; GitHub Actions deploys through OIDC.
5. Budget alerts at US$5 and US$10 from day one.

### 20.5 Environments
- Two environments, `dev` and `prod`, in the same AWS account, separated by Terraform environment folders (`infra/envs/dev`, `infra/envs/prod`) with separate state files and a name prefix on every resource (`tl-dev-*`, `tl-prod-*`).
- Neon: one project (`small-surf-93702472`, AWS `us-east-2`). The **default branch is named `production`** and is prod; `dev` is a schema-only child branch of it. Terraform manages both with the pinned `neondatabase/neon` provider and **imports** what exists — it must never propose renaming or recreating `production`, which holds live data. Connection strings are the **pooled** (`-pooler`) ones, in SSM at `/techlatam/{dev,prod}/database_url`.
- `dev` deploys on every merge to `main`; `prod` deploys from a tag through the protected `production` environment (20.2).
- `dev` has its own lower throttling limits, budget alarm and kill switch; the service sends no email in any environment.

### 20.6 Database migrations
- `goose` SQL migrations, numbered, never edited after merge.
- **Backward compatible only** (expand/contract): add columns/tables first, deploy code that uses them, remove old ones in a later release. No migration may break the code version currently running.
- Destructive changes (drop, rename, type change) need two releases and the maintainer's approval in the PR.
- The deploy pipeline runs migrations **before** deploying new code; if a migration fails, the deploy stops and the old code keeps running.
- CI applies all migrations from zero on a fresh Postgres and runs integration tests on the result.

### 20.7 Expected monthly cost
| Item | Approx./month |
|---|---|
| Lambda, CloudFront, EventBridge | $0 (always-free tiers) |
| API Gateway | ~$0.05–0.20 |
| S3, CloudWatch | ~$0–0.50 |
| Cognito | $0 at this scale |
| Route 53 hosted zone | $0.50 |
| Domain (`techlatam.dev` at Porkbun: US$8.75 first year, US$12.87/year after) | ~$1 |
| Neon | $0 (free plan) |
| AI ranking (F12) | $0–3 (capped) |
| **Total** | **~$2–6** (hard ceiling $10) |

### 20.8 Site visit counts (v1-24, F15 part 1)

Per environment, in `infra/modules/sitelogs` (gate 1, maintainer 2026-12-16, under US$1/month): CloudFront standard logging v2 delivers gzip W3C access logs of the site distribution to one private S3 bucket (SSE-S3, no ACLs, no versioning, public access blocked), with an explicit field list (`date`, `time`, `c-ip`, `cs-method`, `cs-uri-stem`, `sc-status`, `cs(Referer)`, `cs(User-Agent)`, `c-country`, `sc-content-type`; never the query string or cookies) under `<prefix><DistributionId>/yyyy/MM/dd/`. A lifecycle rule deletes every object after 3 days (`log_expiry_days`; the same variable is the sitestats function's `SITE_LOGS_EXPIRY_DAYS`, and a module test fails if they differ). The `sitestats` Lambda (arm64, 256 MB, 120 s, daily EventBridge rule, its own role: `ListBucket` and `GetObject` on that prefix only, plus the pooled database parameter; AGENTS.md exception 8) summarises the previous UTC day into `metrics_daily` `site:*` rows. Rules: unique visitors are an HMAC of address and user agent with a per-run random salt that is discarded, so only the count survives; the country is CloudFront's own `c-country`; the referrer keeps the full host (not the registrable domain), capped at the top 20 a day with the rest in `site:ref:_other`; bots are not visits; a day 3 or more days old that already has totals is never replaced (its raw logs are gone); lines read before a file's 1 GiB decompressed cap stay in the totals. No address, user agent, hash, salt or referrer path is stored or logged.

## 21. Development tooling

How the repo is set up for AI coding agents. Machine setup: [SETUP.md](../SETUP.md).

| Tool | Where | Purpose |
|---|---|---|
| `AGENTS.md` (root, `web/`, `infra/`) + `CLAUDE.md` pointers | Repo | Rules for every coding tool; area rules load only in their folder |
| `CLAUDE.md` compact instructions | Repo | What to keep when a session is compacted |
| `docs/INDEX.md` | Repo | One line per doc: which question it answers |
| `architecture` skill | `.claude/skills/` | Module map without reading this whole document |
| `log-reader` subagent (Haiku) | `.claude/agents/` | Reads long logs and CI output; returns failures with file:line |
| `gotestsum` (pinned Go tool) | `make test` | Compact test output: one line per package, full detail for failures |
| RTK hook | `.claude/hooks/rtk-rewrite.sh` | Shortens output of read-only commands (`git status/log/diff/show/branch`, `ls`, `find`, `tree`); never touches test or lint commands; does nothing if RTK isn't installed |
| Status line | `.claude/hooks/statusline.sh` | Model, branch and context use |
| Language servers (`gopls`, TypeScript) | Developer machine; plugins enabled in `.claude/settings.json` | Exact symbol lookup for agents |
| **CodeGraph** | **Enabled 2026-12-15** (`.mcp.json`; index `.codegraph/`, git-ignored) | Local code graph, project-scoped MCP server, telemetry off, no LLM; kept only if cost per completed task goes down. At most one code index |

- Not used: prompt-compression proxies (e.g., Headroom, LLMLingua), hosted or vector code indexes. Reason: lossy or redundant at this size; revisit only with `/usage` evidence.
- Personal Claude Code settings go in `.claude/settings.local.json` (git-ignored).
