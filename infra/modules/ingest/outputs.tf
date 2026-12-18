# outputs.tf — values WP08 (the deploy role) and WP09/WP10 (environment
# wiring, deploy workflow) read from this module.
#
# Never a secret, a host, a connection string or an insecure_value (C-006,
# and the sharper edge WP02's review found: nonsensitive(...),
# insecure_value and an endpoint's .host attribute all pass Terraform's
# sensitivity guard silently). Nothing below reads any of those — every
# output is an id, an ARN or a name, none of which carry a credential.

output "function_name" {
  description = "Name of the ingest Lambda function. WP08's deploy role and WP10's deploy workflow both need it to call update-function-code."
  value       = aws_lambda_function.ingest.function_name
}

output "function_arn" {
  description = "ARN of the ingest Lambda function."
  value       = aws_lambda_function.ingest.arn
}

output "schedule_rule_name" {
  description = "Name of the EventBridge rule driving the daily collection run."
  value       = aws_cloudwatch_event_rule.schedule.name
}

output "schedule_rule_arn" {
  description = "ARN of the EventBridge rule driving the daily collection run."
  value       = aws_cloudwatch_event_rule.schedule.arn
}

output "schedule_state" {
  description = "State of the EventBridge rule, ENABLED or DISABLED (the schedule_enabled switch). Consumer: the environment roots' tests, which check ingest_schedule_enabled reaches this module."
  value       = aws_cloudwatch_event_rule.schedule.state
}

output "environment_variables" {
  description = "The function's final environment variables, with the module's own TRACING_ENABLED (never secrets, C-006); exposed so the environment root's tests can assert the parameter name it reads."
  value       = aws_lambda_function.ingest.environment[0].variables
}

output "errors_alarm_name" {
  description = "Name of the CloudWatch alarm that fires when the ingest function reports an error."
  value       = aws_cloudwatch_metric_alarm.errors.alarm_name
}

output "log_group_name" {
  description = "Name of the ingest function's log group, where the SLO metric filters read the run summary line."
  value       = aws_cloudwatch_log_group.ingest.name
}
