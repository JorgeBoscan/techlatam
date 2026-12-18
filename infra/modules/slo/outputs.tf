# outputs.tf — names the environment roots' tests read.

output "alarm_names" {
  description = "Names of the SLO alarms, keyed on_time, latency, sources_failed. Empty when alarms_enabled is false."
  value       = { for k, a in aws_cloudwatch_metric_alarm.slo : k => a.alarm_name }
}

output "metric_namespace" {
  description = "CloudWatch namespace the SLO metrics are written to (one per environment)."
  value       = local.namespace
}

output "dashboard_name" {
  description = "Name of the SLO dashboard, or null when dashboard_enabled is false."
  value       = one(aws_cloudwatch_dashboard.slo[*].dashboard_name)
}
