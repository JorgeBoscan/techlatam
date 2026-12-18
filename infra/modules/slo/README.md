# infra/modules/slo

The three service level objectives of `docs/SLO.md`, measured from the logs
and alarmed by email: three log metric filters, three CloudWatch alarms and
one dashboard. **Everything is off by default** and pending the maintainer's
approval of its cost (`infra/COSTS.md`).

## What this module manages

- **Three metric filters** (`aws_cloudwatch_log_metric_filter.slo`, switch
  `alarms_enabled`), reading two JSON log lines the Go code writes (the log
  contract in `docs/SLO.md`):
  - `ListNewJobsLatencyMs` from the mcp log group, line `mcp tool call` with
    `tool = list_new_jobs`, value `duration_ms`.
  - `IngestRunDurationSeconds` and `IngestSourcesFailedPct` from the ingest
    log group, line `ingest run finished`, values `duration_s` and
    `sources_failed_pct`. Both filters also require `sources_total > 0`: a
    run that fails before any source starts logs `sources_total = 0`, 0% failed
    and a short duration, and must not look healthy. It posts no datapoint,
    so the on-time alarm counts that day as missing, which is breaching.
- **Three alarms** (`aws_cloudwatch_metric_alarm.slo`, same switch), one per
  SLO, each notifying and clearing through the existing alerts topic
  (`alarm_topic_arn`; no new topic):
  `on_time` (Maximum over 24 h, missing data **breaching**), `latency`
  (p95 over 1 h, missing data not breaching) and `sources_failed` (Maximum
  over 24 h, missing data not breaching). None watches CPU, memory or any
  `AWS/Lambda` metric.
- **One dashboard** (`aws_cloudwatch_dashboard.slo`, its own switch
  `dashboard_enabled`): one widget per SLO with its threshold drawn as a line.
  Separate from the alarms because a dashboard is up to US$3 a month once the
  3 free ones in the account are used.

## Metric namespace

A metric filter dimension has to take its value from a field of the log line;
a fixed value such as `Environment = tl-dev` is not accepted. So the
environment is carried in the namespace instead: `TechLatam/SLO/<name_prefix>`
(for example `TechLatam/SLO/tl-dev`). Dev and prod therefore never mix when
they share an AWS account. The alarm, dashboard and filter all use the
`namespace` local.

## Thresholds are provisional

`ingest_max_duration_s` (3600), `list_new_jobs_p95_ms` (2000) and
`sources_failed_pct` (25) are placeholders. They are set from 14 days of dev
and prod data (`docs/SLO.md`, "Setting the targets"), then changed in the
environments' tfvars.

## Tests

`slo.tftest.hcl` (mocked provider): the defaults create nothing; alarms on gives
3 filters and 3 alarms and no dashboard; the dashboard switch gives exactly one
dashboard and nothing else; every alarm notifies the topic and watches only
`TechLatam/SLO*`; the on-time alarm treats missing data as breaching; both
ingest filters carry `sources_total > 0`; each threshold reaches its alarm.
