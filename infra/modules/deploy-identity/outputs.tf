# outputs.tf — never a secret or a connection string (C-006); both
# outputs below are ARNs, not values a reader could use to reach a
# parameter or a database.

output "deploy_role_arn" {
  description = "ARN of the federated deploy role. Consumed by .github/workflows/deploy-dev.yml and deploy-prod.yml (WP10) as the role-to-assume input to configure-aws-credentials — the pipeline's only credential, and it is never long-lived (§16)."
  value       = aws_iam_role.deploy.arn
}

output "oidc_provider_arn" {
  description = "ARN of the GitHub OIDC provider this call either created (create_oidc_provider = true) or looked up (create_oidc_provider = false). Exposed so WP09 can confirm, across its two calls to this module, that both environments resolved to the SAME provider ARN rather than two distinct ones."
  value       = local.oidc_provider_arn
}
