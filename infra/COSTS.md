# infra/COSTS.md — expected recurring cost against the US$10 ceiling

Built from the **merged** code: every resource type declared by the
seven modules under `infra/modules/` and the two environment roots
under `infra/envs/`, reconciled against `docs/ARCHITECTURE.md` §20.7's
cost table. This doubles as the inventory `infra/RUNBOOK.md`'s
plan-reading step points at ("nothing appears that is not in
`infra/COSTS.md`'s inventory").

**Reminder this document inherits from spec C-008**: the US$5/US$10
figures below are alarm thresholds, nothing more. The application's own
response at either threshold is to alarm; **no resource below pauses
anything, and nothing in this codebase stops itself** at the ceiling.
The real hard stop lives entirely outside this repository — see
"The ceiling itself" at the bottom of this document.

## Per-resource inventory (both environments declare each type)

| Resource | Free, or cost | Notes |
|---|---|---|
| Lambda (`api`, `mcp`, `ingest`, `airank`, `sitestats` functions) | $0 (always-free tier) | No VPC, no NAT gateway, no always-on compute anywhere (C-004). `airank` (v0-42) is the api binary in ranking mode, invoked asynchronously about once per AI run; a run of up to 150 s at the api's memory size stays far inside the free tier at this volume, and its reserved concurrency (2) also bounds the spend rate. |
| AI calls (OpenRouter, F12; not an AWS resource) | Capped: US$3/month in the app (`AI_MONTHLY_BUDGET_USD`), US$5/month at OpenRouter | Expected well under the cap: about US$0.005 per run (CV reading plus ranking, zero-data-retention endpoints). Dev has the key; prod has none until v1-01 (maintainer, 2026-12-10), so prod spends US$0 on AI until then. |
| CloudWatch Logs (6 log groups per environment: `api`, `mcp`, `airank`, gateway access log, `ingest`, `sitestats`) | ~$0–0.50/month | Retention set explicitly everywhere (14 days dev, 30 days prod) — see "Cost cliffs" below for why this is not a rounding detail. |
| API Gateway (HTTP API, one per environment) | ~$0.05–0.20/month | HTTP API, not REST (research R3): ~US$1.00/million requests against ~US$3.50 for REST, at v0 traffic this stays in the lower part of the range. |
| EventBridge (two scheduled rules, `ingest`'s and `sitestats`' triggers) | $0 (always-free tier) | |
| CloudWatch alarms (two per environment: ingest and sitestats `Errors`) | $0 expected (first 10 standard alarms are free) | Notifies the cost module's existing SNS topic; no new topic. |
| S3 (one site bucket per environment) | ~$0–0.20/month | Storage and requests for a small static export; versioning on, SSE-S3 on (both near-free at this size). |
| S3 site-log bucket (one per environment, v1-24) | ~$0.01/month at 10k requests a day, under $1/month at 1M a day | Raw CloudFront logs (standard logging v2, delivery itself is free), SSE-S3, every object expired after 3 days. S3 storage $0.023/GB-month, PUT $0.005 per 1,000, GET $0.0004 per 1,000; lifecycle expiry is free. Approved by the maintainer 2026-12-16 (gate 1). |
| Lambda `sitestats` + EventBridge rule + `Errors` alarm (one each per environment, v1-24) | $0 (inside the always-free tier) | One daily run on arm64, 256 MB, 120 s, reading the day's log files from the log bucket. Its log group follows the same retention as the other functions. Approved with gate 1, 2026-12-16. |
| CloudFront (one distribution per environment, site only) | $0–0.20/month | `PriceClass_200` (adds South America; `infra/modules/site/README.md`). Dev's website password gate runs as a CloudFront Function inside the free allowance (2,000,000 invocations a month; dev traffic is a small fraction): no paid resource. No CloudFront in front of the API (research R5, superseded) — an authenticated JSON API gains nothing from edge caching, so there is exactly one distribution per environment, not two. |
| ACM certificates (site's `us-east-1` cert, api/mcp's regional `us-east-2` cert, prod's Cognito `us-east-1` cert) | $0 | ACM certificates are free; the only cost near them is the hosted zone below, needed for DNS validation. |
| Cognito (one user pool per environment, Google federation only) | $0 at this scale | No native username/password sign-in, no advanced security features (C-007). |
| Route 53 hosted zone | **$0.50/month** | The one paid resource this mission adds — see below. |
| AWS Budgets (2 budgets + 1 SNS topic + 1 email subscription per environment) | $0 (confirm before relying on it) | No `aws_budgets_budget_action` anywhere (C-008) — see `infra/modules/cost/README.md`'s "Free-allowance arithmetic" section: AWS's published free-allowance wording is ambiguous about whether notification-only budgets count against it, confirmed un-settled at the time this module was written. Even in the worse reading, the per-day charge on a few notification-only budgets is a few cents at most — immaterial against this budget, but called out rather than assumed. |
| AWS Budgets `DescribeBudget` (the admin overview's month total, read by the api function; v0-21) | $0 | A read-only call on a budget that already exists; no new resource and no Cost Explorer call (US$0.01 each), which was rejected for that reason. The api role gets `budgets:ViewBudget` on that one budget. Maintainer-approved 2026-12-05. |
| IAM (roles and inline policies for every function and the deploy role) | $0 | IAM itself is always free. |
| GitHub OIDC provider (account-wide, created once by prod) | $0 | No AWS cost; it is an identity-provider registration, not a billable resource. |
| Neon (adopted project, two branches, pooled endpoints) | $0 (free plan) | `infra/modules/data` only `import`s and reads; it creates nothing Neon would charge for. |

## The one paid resource this mission adds

**The shared Route 53 hosted zone, US$0.50/month**, approved during
specify (`docs/DECISIONS.md`). Declared exactly once, by
`infra/envs/prod/zone.tf` (`aws_route53_zone.shared`); dev's
environment root reads the same zone id as a variable rather than
creating a second zone. That ownership split is why this mission's
total carries US$0.50, not US$1.00 — a second zone was explicitly
rejected (see "What was deliberately not added" below).

## Totals

| | Amount |
|---|---|
| dev (everything above except the hosted zone, which prod owns) | ~$0.50–2.00/month |
| prod (everything above, including the $0.50 hosted zone) | ~$1.00–3.50/month |
| **Combined** | **~$2–6/month**, against the **US$10/month hard ceiling** (NFR-004) |

This matches `docs/ARCHITECTURE.md` §20.7's own ~US$2–6/month estimate. The site-log bucket and the sitestats function (v1-24, approved by the maintainer 2026-12-16, under US$1/month per environment, expected cents) sit inside the ranges above; the "Paid CloudFront access logging" exclusion that used to be listed here was lifted by that approval.
The service sends no email (since 1.4.1), so the Terraform declares no SES
resource and none is planned.

## What was deliberately not added, and the cost each exclusion avoided

| Excluded | Avoided cost | Where decided |
|---|---|---|
| DNSSEC on the hosted zone | ~$1/month (needs its own KMS key) | `infra/modules/site/README.md`, `docs/ARCHITECTURE.md` §16 (marked optional) |
| Paid CloudFront/WAF managed rules | varies, not free | `infra/modules/site/README.md`: Shield Standard applies automatically at no cost; paid WAF rules need the maintainer's separate approval, never spent here |
| A second Route 53 hosted zone | $0.50/month | One shared zone, owned by prod, read by dev (above) |
| A DynamoDB lock table | a small but nonzero per-request cost | Terraform's native S3 lock file (`use_lockfile = true`, research R8) replaces it entirely — no lock table exists anywhere in this mission |
| A container registry (ECR) | storage + data transfer | Lambda packaging uses a zip artifact via the custom `provided.al2023` runtime, not a container image (research R4) |
| Customer-managed KMS keys (SNS topic encryption, Lambda environment/log encryption) | a per-key monthly charge | The alerts SNS topic is not encrypted (alert text only; `alias/aws/sns` would block Budgets/CloudWatch publishing — maintainer, 2026-12-05); `infra/modules/api/README.md` and `infra/modules/ingest/README.md` both suppress the customer-managed-KMS checkov findings with a dated reason |
| X-Ray tracing | a per-trace charge past the free tier | Suppressed with a dated `checkov:skip` reason in `infra/modules/api` and `infra/modules/ingest` |
| Lambda code signing | needs a Code Signing Config and a signing profile, neither free to operate at scale | Same suppression pattern, same two modules |

## Cost cliffs that are not a monthly rate

Two items in this mission are not "$X/month" line items and would be
easy to miss if this document only listed rates:

- **Free-Tier credits expire around 2027-05-27** (`docs/ARCHITECTURE.md`
  §20.4). If the account is still on the Free plan at that point, AWS
  suspends it unless it has already moved to the Paid plan — this is an
  account-level cliff, not a resource cost, and `infra/RUNBOOK.md`'s
  "After the sitting" section names the account spend limit as the
  backstop to set before then.
- **CloudWatch log retention.** Every log group in this mission
  (`infra/modules/api`'s two function log groups and its gateway access
  log, `infra/modules/ingest`'s one function log group) sets
  `retention_in_days` explicitly (14 in dev, 30 in prod, research R10) —
  the one line item that silently grows without one. An unset retention
  defaults to "never expire", which turns an otherwise-negligible log
  volume into the surprise line in a US$10 budget months later.

## The ceiling itself (spec C-008 — read before writing anything else about cost)

The US$5 and US$10 alarms this document's totals are measured against
are **notifications, not stops**. `infra/modules/cost` declares no
`aws_budgets_budget_action` (the AWS Budgets resource type that would
let a threshold trigger an automated response) — see that module's own
README for the full reasoning. **The real hard stop at the spend
ceiling is enforced entirely outside this codebase**: OpenRouter's own
prepaid credit cap (US$5/month on production, US$1/month on
development) and the AWS account's native spend limit
(`infra/RUNBOOK.md`'s "After the sitting" step) both cut spending off
without anything in this definition, or in the application, running.
What this mission does not build is an in-app pause behind a
maintenance page — a named post-v0 item. **No part of this document
should be read as describing the application stopping itself; it does
not.**
