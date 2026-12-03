# outputs.tf — never a secret or a connection string (C-006); neither
# output below carries one.

output "topic_arn" {
  description = "ARN of the budget alerts SNS topic, so the environment root can reference it if a later work package needs to. Nothing in this mission subscribes to it besides the one email subscription declared in this module (C-008) — do not add a second subscriber by referencing this output elsewhere without reopening that boundary."
  value       = aws_sns_topic.alerts.arn
}

output "budget_names" {
  description = "Names of the two budgets this module creates, keyed by their threshold amount (e.g. {\"5\" = \"tl-dev-budget-5-...\", \"10\" = \"tl-dev-budget-10-...\"}), for a maintainer checking the console matches what Terraform declared."
  value       = { for k, b in aws_budgets_budget.this : k => b.name }
}
