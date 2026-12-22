# 0007. When not to add queue fan-out

Status: Accepted. This record restates [ARCHITECTURE §6.2](../ARCHITECTURE.md), "Pipeline". No DECISIONS row covered queue fan-out before (the Fargate step was already in DECISIONS 2026-12-05); the row of 2026-12-22 records this. Related decisions: 2026-11-30, 2026-12-05, 2026-12-18. Recorded 2026-12-22 (written after the decision, see [README](README.md)).

## Context

Ingestion has to collect every enabled source daily without paying for always-on compute ([0001](0001-serverless-over-containers.md)). A common answer is a queue: one message per company, many workers. That adds a queue, a dead-letter queue, retry rules and more things to watch.

The size today: "~100 companies + a few job boards finish in seconds to a couple of minutes" ([ARCHITECTURE §6.2](../ARCHITECTURE.md), "Capacity").

## Options

- **One scheduled run with a worker pool and per-host limits.** Chosen.
- **A scheduled Fargate task.** The next step when a run approaches about 10 minutes ([ARCHITECTURE §6.2](../ARCHITECTURE.md), "Scaling path").
- **SQS fan-out,** one message per company or board page. Used "only if per-source retries and a dead-letter queue become necessary at large scale" ([ARCHITECTURE §6.2](../ARCHITECTURE.md), "Scaling path").
- **A larger Lambda timeout.** Never: "never a larger timeout" ([ARCHITECTURE §6.2](../ARCHITECTURE.md), "Capacity").

## Decision

EventBridge starts one ingestion run. A goroutine worker pool takes one task per company or job board, under a global concurrency limit and a per-host limit, because many companies share one ATS host ([ARCHITECTURE §6.2](../ARCHITECTURE.md), "Daily run"). Each source's last run, status and error are saved in Postgres, so failures are visible. Per-request timeouts keep one slow source from stalling the run.

The run is `internal/ingest`, a Go package independent of Lambda (DECISIONS 2026-11-30). On AWS it is a Lambda handler with async retries 0, so a failed run surfaces once and waits for the next schedule instead of hitting third-party sources again (DECISIONS 2026-12-05).

## Consequences

- **The run already uses Lambda's whole limit.** `ingest_timeout` went from 300 s to 900 s so a company's own task timeout of up to 10 minutes fits in one run (DECISIONS 2026-12-05, v0-16). The next steps past it are the Fargate task or skipping detail calls for postings already stored, "never another timeout raise" (same row).
- **When to change:** when a run approaches about 10 minutes, run the same binary as a scheduled Fargate task ([ARCHITECTURE §6.2](../ARCHITECTURE.md)). Add SQS fan-out only for the retry and dead-letter case above.
- **No queue, per-source queue retry or dead-letter queue exists.** A failed run waits for the next schedule (DECISIONS 2026-12-05).
- **Pause:** ingestion skips its run while the service is paused (DECISIONS 2026-12-18; [0004](0004-cost-kill-switch-and-data-rights.md)).
- **Politeness:** the client uses timeouts, retries with backoff, per-host concurrency and 429 handling ([ARCHITECTURE §6.2](../ARCHITECTURE.md), "Polite client").

## Sources

- [ARCHITECTURE §6.2](../ARCHITECTURE.md) (all four bullets named above).
- DECISIONS 2026-11-30, 2026-12-05 (two rows), 2026-12-18.
