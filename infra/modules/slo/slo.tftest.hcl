# slo.tftest.hcl — behavioural assertions with no credential and no real AWS
# state: every SLO resource is off by default, one switch makes the three
# filters and the three alarms, and the alarms watch only the SLO metrics.
# There is no dashboard (v1-65); offline-checks.sh stage "no dashboards"
# refuses the resource type anywhere in the tree.

mock_provider "aws" {}

variables {
  name_prefix           = "tl-dev"
  alarm_topic_arn       = "arn:aws:sns:us-east-2:000000000000:tl-dev-budget-alerts"
  mcp_log_group_name    = "/aws/lambda/tl-dev-mcp"
  ingest_log_group_name = "/aws/lambda/tl-dev-ingest"
}

run "defaults_create_nothing" {
  command = plan

  assert {
    condition     = length(aws_cloudwatch_log_metric_filter.slo) == 0
    error_message = "metric filters must not exist with the defaults."
  }
  assert {
    condition     = length(aws_cloudwatch_metric_alarm.slo) == 0
    error_message = "alarms must not exist with the defaults."
  }
}

run "alarms_on_makes_three_filters_and_three_alarms" {
  command = plan

  variables {
    alarms_enabled = true
  }

  assert {
    condition     = length(aws_cloudwatch_log_metric_filter.slo) == 3
    error_message = "alarms on must create exactly 3 metric filters."
  }
  assert {
    condition     = length(aws_cloudwatch_metric_alarm.slo) == 3
    error_message = "alarms on must create exactly 3 alarms."
  }
  assert {
    condition     = length(output.metric_filter_names) == 3
    error_message = "alarms on must name exactly 3 metric filters."
  }
  assert {
    condition = alltrue([
      for a in aws_cloudwatch_metric_alarm.slo :
      a.alarm_actions == toset([var.alarm_topic_arn]) && a.ok_actions == toset([var.alarm_topic_arn])
    ])
    error_message = "every alarm must notify the alerts topic, and only it."
  }
  assert {
    condition     = alltrue([for a in aws_cloudwatch_metric_alarm.slo : startswith(a.namespace, "TechLatam/SLO")])
    error_message = "no alarm may watch a namespace other than TechLatam/SLO (no CPU, memory or AWS/Lambda metrics)."
  }
  assert {
    condition     = aws_cloudwatch_metric_alarm.slo["on_time"].treat_missing_data == "breaching"
    error_message = "the on-time alarm must treat a missing run as breaching."
  }
  assert {
    condition = alltrue([
      for k in ["latency", "sources_failed"] :
      aws_cloudwatch_metric_alarm.slo[k].treat_missing_data == "notBreaching"
    ])
    error_message = "the latency and sources-failing alarms must treat missing data as not breaching."
  }
  assert {
    condition     = aws_cloudwatch_metric_alarm.slo["latency"].extended_statistic == "p95"
    error_message = "the latency alarm must use p95."
  }
  assert {
    condition = alltrue([
      for k in ["on_time", "sources_failed"] :
      aws_cloudwatch_log_metric_filter.slo[k == "on_time" ? "IngestRunDurationSeconds" : "IngestSourcesFailedPct"].pattern
      == "{ ($.msg = \"ingest run finished\") && ($.sources_total > 0) }"
    ])
    error_message = "both ingest filters must require sources_total > 0 so an early-error run posts no datapoint."
  }
  assert {
    condition     = aws_cloudwatch_log_metric_filter.slo["ListNewJobsLatencyMs"].log_group_name == var.mcp_log_group_name
    error_message = "the latency filter must read the mcp log group."
  }
}

run "thresholds_reach_the_alarms" {
  command = plan

  variables {
    alarms_enabled        = true
    ingest_max_duration_s = 111
    list_new_jobs_p95_ms  = 222
    sources_failed_pct    = 33
  }

  assert {
    condition = (
      aws_cloudwatch_metric_alarm.slo["on_time"].threshold == 111 &&
      aws_cloudwatch_metric_alarm.slo["latency"].threshold == 222 &&
      aws_cloudwatch_metric_alarm.slo["sources_failed"].threshold == 33
    )
    error_message = "each threshold variable must reach its own alarm."
  }
}
