# outputs.tf — values a human or the workflows need (dev environment).
#
# No secret, no connection string (C-006) — every value below is an id,
# an ARN, a name or a hostname, read by WP10's deploy workflow, WP12's
# runbook, or the maintainer checking a console against what Terraform
# declared.

output "name_prefix" {
  description = "Resource name prefix for this environment (tl-dev-* or tl-prod-*), per ARCHITECTURE §20.5."
  value       = local.name_prefix
}

output "public_hostname" {
  description = "This environment's public site hostname."
  value       = var.public_hostname
}

output "distribution_id" {
  description = "Id of the site CloudFront distribution. Consumer: WP10's deploy workflow (create-invalidation)."
  value       = module.site.distribution_id
}

output "bucket_name" {
  description = "Name of the site bucket. Consumer: WP10's deploy workflow (upload)."
  value       = module.site.bucket_name
}

output "api_function_name" {
  description = "Name of the api Lambda function. Consumer: WP10's deploy workflow (update-function-code)."
  value       = module.api.api_function_name
}

output "mcp_function_name" {
  description = "Name of the mcp Lambda function. Consumer: WP10's deploy workflow."
  value       = module.api.mcp_function_name
}

output "ingest_function_name" {
  description = "Name of the ingest Lambda function. Consumer: WP10's deploy workflow."
  value       = module.ingest.function_name
}

output "deploy_role_arn" {
  description = "ARN of the federated deploy role. Consumer: WP10's deploy workflow (configure-aws-credentials)."
  value       = module.deploy_identity.deploy_role_arn
}

output "oidc_provider_arn" {
  description = "ARN of the GitHub OIDC provider this call looked up (create_oidc_provider = false in dev). Confirms, against prod's own output, that both environments resolved to the same provider."
  value       = module.deploy_identity.oidc_provider_arn
}

output "user_pool_id" {
  description = "Identifier of the Cognito user pool. Consumer: the website (ARCHITECTURE §16) and the admin CLI."
  value       = module.auth.user_pool_id
}

output "app_client_id" {
  description = "Client id of the web app client (no secret)."
  value       = module.auth.app_client_id
}

output "hosted_domain" {
  description = "The pool's hosted sign-in hostname — the value the Google OAuth client's redirect URI needs (infra/modules/auth/README.md's ordering loop)."
  value       = module.auth.hosted_domain
}

output "topic_arn" {
  description = "ARN of the budget alerts SNS topic."
  value       = module.cost.topic_arn
}
