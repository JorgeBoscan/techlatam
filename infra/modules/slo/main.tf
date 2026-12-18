# main.tf — SLO measurements, alarms and dashboard (v1-34, FR-008).
#
# Everything is measured from two JSON log lines (plan.md "Log contract"):
# no PutMetricData, no EMF, no SDK. One alarm per SLO, all notifying the
# existing alerts topic; nothing watches CPU or memory.
#
# Every resource is gated by a switch that defaults to false.
terraform {
  required_version = "~> 1.17.2"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0" # exact pin; bump only via Dependabot
    }
  }
}

locals {
  # A metric filter dimension must take its value from a log field, never a
  # fixed string, so the environment is carried in the namespace instead.
  namespace = "TechLatam/SLO/${var.name_prefix}"

  # Which counts as one run of the mcp tool, and the two ingest lines: see
  # docs/SLO.md. The sources_total > 0 test keeps a run that failed before
  # any source started (sources_total = 0, 0% failed, a few seconds long)
  # from posting a healthy datapoint: no datapoint means the on-time alarm
  # treats the day as missing, and missing is breaching.
  filters = {
    ListNewJobsLatencyMs = {
      log_group = var.mcp_log_group_name
      pattern   = "{ ($.msg = \"mcp tool call\") && ($.tool = \"list_new_jobs\") }"
      value     = "$.duration_ms"
      unit      = "Milliseconds"
    }
    IngestRunDurationSeconds = {
      log_group = var.ingest_log_group_name
      pattern   = "{ ($.msg = \"ingest run finished\") && ($.sources_total > 0) }"
      value     = "$.duration_s"
      unit      = "Seconds"
    }
    IngestSourcesFailedPct = {
      log_group = var.ingest_log_group_name
      pattern   = "{ ($.msg = \"ingest run finished\") && ($.sources_total > 0) }"
      value     = "$.sources_failed_pct"
      unit      = "Percent"
    }
  }

  # One alarm per SLO. Missing data: no run in a day is late (breaching); no
  # tool calls in an hour, or no run to measure, is not a failure.
  alarms = {
    on_time = {
      metric      = "IngestRunDurationSeconds"
      statistic   = "Maximum"
      extended    = null
      period      = 86400
      threshold   = var.ingest_max_duration_s
      missing     = "breaching"
      description = "SLO 1 (docs/SLO.md): the daily ingest run did not finish on time, or did not run."
    }
    latency = {
      metric      = "ListNewJobsLatencyMs"
      statistic   = null
      extended    = "p95"
      period      = 3600
      threshold   = var.list_new_jobs_p95_ms
      missing     = "notBreaching"
      description = "SLO 2 (docs/SLO.md): list_new_jobs p95 latency over the last hour is above its target."
    }
    sources_failed = {
      metric      = "IngestSourcesFailedPct"
      statistic   = "Maximum"
      extended    = null
      period      = 86400
      threshold   = var.sources_failed_pct
      missing     = "notBreaching"
      description = "SLO 3 (docs/SLO.md): the share of sources that failed in an ingest run is above its target."
    }
  }

  dashboard_titles = {
    on_time        = "Ingest run duration, daily max (seconds)"
    latency        = "list_new_jobs p95 latency, hourly (ms)"
    sources_failed = "Sources failed per run, daily max (%)"
  }
}

resource "aws_cloudwatch_log_metric_filter" "slo" {
  for_each = var.alarms_enabled ? local.filters : {}

  name           = "${var.name_prefix}-slo-${each.key}"
  log_group_name = each.value.log_group
  pattern        = each.value.pattern

  metric_transformation {
    name      = each.key
    namespace = local.namespace
    value     = each.value.value
    unit      = each.value.unit
  }
}

resource "aws_cloudwatch_metric_alarm" "slo" {
  for_each = var.alarms_enabled ? local.alarms : {}

  alarm_name          = "${var.name_prefix}-slo-${replace(each.key, "_", "-")}"
  alarm_description   = each.value.description
  namespace           = local.namespace
  metric_name         = each.value.metric
  statistic           = each.value.statistic
  extended_statistic  = each.value.extended
  period              = each.value.period
  evaluation_periods  = 1
  threshold           = each.value.threshold
  comparison_operator = "GreaterThanThreshold"
  treat_missing_data  = each.value.missing
  alarm_actions       = [var.alarm_topic_arn]
  ok_actions          = [var.alarm_topic_arn]
  tags                = var.tags

  depends_on = [aws_cloudwatch_log_metric_filter.slo]
}

# One dashboard, three widgets, each with its alarm threshold as a line.
resource "aws_cloudwatch_dashboard" "slo" {
  count = var.dashboard_enabled ? 1 : 0

  dashboard_name = "${var.name_prefix}-slo"
  dashboard_body = jsonencode({
    widgets = [
      for i, key in ["on_time", "latency", "sources_failed"] : {
        type   = "metric"
        x      = i * 8
        y      = 0
        width  = 8
        height = 6
        properties = {
          title  = local.dashboard_titles[key]
          region = var.region
          view   = "timeSeries"
          stat   = coalesce(local.alarms[key].extended, local.alarms[key].statistic)
          period = local.alarms[key].period
          metrics = [
            [local.namespace, local.alarms[key].metric]
          ]
          annotations = {
            horizontal = [{ label = "alarm threshold", value = local.alarms[key].threshold }]
          }
        }
      }
    ]
  })
}
