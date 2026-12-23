# outputs.tf — values the environment roots and the deploy workflow read.
# Ids, ARNs and names only; nothing secret.

output "bucket_name" {
  description = "Name of the private site-log bucket."
  value       = aws_s3_bucket.logs.id
}

output "bucket_arn" {
  description = "ARN of the private site-log bucket."
  value       = aws_s3_bucket.logs.arn
}

output "function_name" {
  description = "Name of the sitestats Lambda function; the deploy workflow calls update-function-code on it."
  value       = aws_lambda_function.sitestats.function_name
}

output "function_arn" {
  description = "ARN of the sitestats Lambda function; the deploy role may update and publish its code."
  value       = aws_lambda_function.sitestats.arn
}

output "log_expiry_days" {
  description = "Days before a raw log object is deleted (the lifecycle rule's expiration)."
  value       = var.log_expiry_days
}

output "sitestats_budget_statements" {
  description = "The budget statements the sitestats role's policy carries (one ReadOwnBudget, or none), as a list. Read by the environment roots' tests; contains ARNs only."
  value       = local.budget_statements
}
