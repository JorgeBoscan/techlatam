# Service level objectives

Three objectives, each measured from one JSON log line the running code already writes, alarmed by email through the existing alerts topic (prod only; there is no dashboard and dev has no alarms). They exist so that "is the service healthy?" has an answer that is not CPU or memory. Terraform is `infra/modules/slo`; everything there is **off by default**, costs nothing by construction, and the alarms are switched on in prod only with the maintainer's OK (`infra/COSTS.md`).

**Status: the targets are not set yet.** They are set from 14 days of dev and prod data (see "Setting the targets"). Until then each alarm uses a provisional threshold, marked as such below, so an alarm that fires is a prompt to look, not yet a measured breach of a target.

## The measurements

Two log lines, one metric filter each (Terraform namespace `TechLatam/SLO/<environment prefix>`, for example `TechLatam/SLO/tl-dev`; the environment is in the namespace because a metric filter dimension cannot be a fixed value).

| Line (`msg`) | Written | Fields |
|---|---|---|
| `mcp tool call` | by every MCP tool call | `tool`, `outcome` (`ok`, `tool_error` or `error`), `duration_ms` (integer) |
| `ingest run finished` | by every ingest run that returns, success or failure | `duration_s` (float), `sources_total`, `sources_failed`, `sources_failed_pct` (float, 0 to 100) |

What counts as **failed**: a source counts in `sources_failed` only when its outcome is `failed`, that is, it had a failure and no success. A source with outcome `partial` (some companies or pages worked) or `not_reached` does not count. A run in which one company of fifty fails is therefore `partial` for that source and adds nothing to the failed share; the run still ends with an error, which the existing `ingest-errors` alarm reports.

Two things the lines do on purpose:

- **A run that fails before any source starts** still writes `ingest run finished`, with `sources_total = 0`, `sources_failed_pct = 0` and a short duration. Taken at face value that would look like a fast, perfect run. Both ingest filters therefore require `sources_total > 0`, so such a run posts no datapoint. For SLO 1 that means the day has no datapoint, and a day with none counts as late (below). The failure itself still reaches the maintainer through the `ingest-errors` alarm.
- **An admin's re-run of one source** (`POST /v1/admin/sources/{source}/rerun`) runs the same code and writes its own summary line, with `sources_total = 1`. If that source is still broken the line says 100% failed and can trip the sources-failing alarm. That is expected, for example during the rehearsal (`docs/runbooks/failure-rehearsal.md`). Making single-source re-runs report to a separate metric is a listed follow-up.

All budgets below use a **30-day rolling window**.

## SLO 1: the daily ingestion run finishes on time

- **What users feel:** today's jobs are not there, or they are yesterday's. The product promises a refresh at least every 24 hours (PRD §8.2).
- **SLI:** `IngestRunDurationSeconds`, the `duration_s` of `ingest run finished`. A day is **good** when at least one run finished and its longest duration is within the target. A day with no run, or only runs that stopped before any source started, is **late**.
- **Target:** to set from 14 days of dev and prod data (the observed maximum plus headroom, and well under the function's own timeout). **Provisional alarm threshold:** 3600 s (`slo_ingest_max_duration_s`); it is a placeholder, not a measurement.
- **Error budget:** the share of days allowed to be late is 1 minus the target share. With a target of N good days in 30, the budget is 30 minus N days. The budget is spent by every late day, whatever the cause.
- **Alarm:** `<prefix>-slo-on-time`: Maximum of the metric over 24 hours above the threshold. **Missing data counts as breaching**, so a day with no run fires it.
- **Reading the budget:** in the CloudWatch metrics console, graph the metric `IngestRunDurationSeconds` in the namespace `TechLatam/SLO/<prefix>` (prod), daily maximum over 30 days, and draw the threshold by hand; each day above it, or with no point, is one spent day.
- **When it fires:** check whether the run happened (the ingest log group and the Sources page of the admin area), then how long it took (trace of the run, one span per source task). If a source is slow or failing, follow Scenario A of `docs/runbooks/failure-rehearsal.md`.
- **When the budget is spent:** stop feature work on ingestion and sources until the 30-day window recovers; spend the time on the cause.

## SLO 2: `list_new_jobs` is fast

- **What users feel:** the assistant waits on the main tool before answering.
- **SLI:** `ListNewJobsLatencyMs`, the `duration_ms` of `mcp tool call` where `tool` is `list_new_jobs`, over every outcome. An hour is **good** when its p95 is within the target. An hour with no calls is neither good nor bad.
- **Target:** to set from 14 days of dev and prod data. **Provisional alarm threshold:** 2000 ms (`slo_list_new_jobs_p95_ms`).
- **Error budget:** the share of hours with calls whose p95 may exceed the target is 1 minus the target share. With a target of 99% of hours, about 7 of 720 hours may be slow, fewer in a quiet month because only hours with calls count.
- **Alarm:** `<prefix>-slo-latency`: p95 over one hour above the threshold; missing data is not breaching.
- **Reading the budget:** the second widget shows the hourly p95 with the threshold as a line over the 30-day range; each point above the line is one spent hour.
- **When it fires:** open a trace of a slow `list_new_jobs` call: the request, the tool and one span per database query, each with its duration. A cold start shows as a long first span with no database work.
- **When the budget is spent:** freeze changes to the MCP read path and the queries behind it until the window recovers.

## SLO 3: few sources fail per run

- **What users feel:** a source's jobs go stale or disappear from the list while its failure is still unnoticed.
- **SLI:** `IngestSourcesFailedPct`, the `sources_failed_pct` of `ingest run finished`: the share of sources, among those the run covered, whose outcome is `failed` (see the definition above). A run is **good** when that share is within the target.
- **Target:** to set from 14 days of dev and prod data. **Provisional alarm threshold:** 25 percent (`slo_sources_failed_pct`).
- **Error budget:** the share of runs allowed over the threshold is 1 minus the target share; with a daily run and a 30-day window each run is about 3 percent of the budget.
- **Alarm:** `<prefix>-slo-sources-failed`: Maximum of the metric over 24 hours above the threshold; missing data is not breaching (no run is SLO 1's alarm, not this one).
- **Reading the budget:** the third widget shows the failed share per day with the threshold as a line.
- **When it fires:** open the admin Sources page and the failure list of the affected source (`GET /v1/admin/sources/{source}/failures`), then Scenario A of the runbook for mitigation. A one-source re-run by an admin also writes a line (see above), so a 100% reading right after an admin re-run is that, not a new failure.
- **When the budget is spent:** pause adding or changing sources until the window recovers.

## How the alarms behave

- Every alarm sends to the existing alerts topic, on entering ALARM and on returning to OK (the alerts email subscription must be confirmed).
- The two daily alarms take the Maximum over 24 hours, so after a bad datapoint they cannot return to OK until that datapoint is outside the 24-hour window: **up to a day after the cause is fixed.** The next clean run is the proof of recovery; the OK email trails it. The rehearsal records both times.
- Nothing here alarms on CPU, memory, or any raw infrastructure metric. The only other alarms in the account are the `Errors` alarms (ingest and sitestats, in dev and prod: 4, so 7 with these three) and the spend budgets.

## Why these three

They are the three ways the product visibly fails the person using it: no fresh jobs (SLO 1), a slow main tool (SLO 2), and sources quietly dropping out (SLO 3). Each has a number the code already produces, one alarm and a clear next step. More objectives can be added when one of these stops being enough; an objective nobody acts on is noise.

## Setting the targets

1. Switch tracing on in **dev** (`tracing_enabled`; the maintainer applies; the cost is in `infra/COSTS.md`). Dev has no alarms or metrics: it is exercised through the two log lines the metric filters match, which the failure rehearsal reads in dev's log groups. Each prod alarm is proven once with `aws cloudwatch set-alarm-state` (run by the maintainer) once prod's alarms are on.
2. Collect 14 days of the two log lines from dev, and prod's metrics when its alarms are on.
3. For each SLO take the observed maximum (SLO 1), p95 of the hourly p95 (SLO 2) and the highest failed share on a normal day (SLO 3), add headroom, and choose the target share of good days or hours.
4. Update the three `slo_*` values in the environments' tfvars and this document (targets and budgets in numbers) **in one PR**.
