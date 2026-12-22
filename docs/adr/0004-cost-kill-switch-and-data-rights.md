# 0004. Cost kill switch and the data rights that survive it

Status: Accepted. Decided 2026-12-18 (DECISIONS row, v1-39, release 1.15.0), after the earlier rows below; recorded 2026-12-22 (written after the decision, see [README](README.md)). The 2026-12-02 row is **superseded**, and so is the pausing mechanism of the 2026-11-28 row; see Context.

## Context

The ceiling is US$10 a month ([PRD §11](../PRD.md)). The decision changed several times. In date order:

1. **2026-11-28.** When a cost kill switch pauses the service, account settings, data export and account deletion stay available. Data rights must never pause. The pausing mechanism it assumed is **superseded** by the next item; the data-rights rule still holds.
2. **2026-12-02. Superseded by item 3.** The 2026-11-28 row assumed a pausing mechanism (budget action, SNS, a Lambda) that was not built. At the US$5 and US$10 AWS Budgets thresholds the application only sent alarms. Only provider-side caps stopped spending.
3. **2026-12-05.** Supersedes item 2. A manual pause: a settings flag, applied by the audited settings refresh. Every route outside a fixed allowlist answers 503 `service_paused`. No automatic trip.
4. **2026-12-05 and 2026-12-06.** Spend is read with AWS Budgets `DescribeBudget`. `COST_CEILING_USD` is required at start-up. The first allowlist is set.
5. **2026-12-18 (v1-39). Current.** The service pauses itself at the ceiling. The manual flag of item 3 stays as a second, independent cause.
6. **2026-12-20 (v1-46).** Withdrawing a consent is added to what works while paused.

## Options

- **SNS-triggered Lambda on the Budgets alarm.** Rejected: new AWS resources and a cost approval (v1-39 research R1).
- **A scheduled function.** Rejected: a new EventBridge rule and Terraform (v1-39 research R1).
- **Trip state in instance memory only.** Rejected: a cold instance would not see it (v1-39 research R1).
- **Cost Explorer for the month's spend.** Rejected at US$0.01 a call (DECISIONS 2026-12-05).
- **Re-trip at once after a resume.** Rejected: Resume would do nothing while spend stays over the ceiling (v1-39 research R4).

## Decision

The service pauses itself when this UTC month's spend reaches `COST_CEILING_USD` (DECISIONS 2026-12-18; [ARCHITECTURE §16](../ARCHITECTURE.md), "Spend ceiling").

- **Spend** is the AWS Budgets actual spend of the one configured budget plus this month's AI ledger. The budget does not see OpenRouter.
- **US$10.00 trips** (`>=`). The trip is one row per UTC month in `cost_ceiling_trips`.
- **Fail safe.** A spend that cannot be read never pauses and never resumes.
- **A trip never ends by itself.** An admin resumes it with `POST /v1/admin/service/resume`, audited.
- **Ingestion skips its run** while paused. The MCP server stays fully paused.

**What still works while paused** is the `pauseAllowlist` in `internal/httpapi/killswitch.go` ([ARCHITECTURE §16](../ARCHITECTURE.md), "While paused"):
- Health, and the account: read or delete it, pause or resume it.
- Settings and data export.
- Consents: withdraw each one and read where each stands. Granting stays paused (DECISIONS 2026-12-20).
- Admin routes that are the way back: settings refresh, service resume, metrics, usage tabs, sources, companies, users, second factor.

## Consequences

- Fail safe means an outage of the observer is not an outage of the service. The hard stops are outside the code: OpenRouter's prepaid cap and the AWS account's spend limit (DECISIONS 2026-12-18; [infra/COSTS.md](../../infra/COSTS.md)).
- A trip needs a person to end it, even in a new month.
- No Terraform, SNS or IAM was added for it (DECISIONS 2026-12-18).
- The failure rehearsal is **not run yet**. [PRD §12.2](../PRD.md) item 11 says it waits for the maintainer in dev, and `docs/postmortems/` holds only a template.

## Sources

- DECISIONS 2026-11-28, 2026-12-02, 2026-12-05, 2026-12-06, 2026-12-18, 2026-12-20.
- [ARCHITECTURE §16](../ARCHITECTURE.md); [PRD §11, §12.2](../PRD.md); [infra/COSTS.md](../../infra/COSTS.md).
- `internal/httpapi/killswitch.go`; `internal/store/migrations/00035_cost_ceiling_trips.sql`.
- `kitty-specs/v1-39-pause-01MA54WB/research.md` R1, R4.
