# outputs.tf — values a human or the workflows need (prod environment).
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
  description = "ARN of the GitHub OIDC provider this call created (create_oidc_provider = true in prod). Consumer: dev's own apply, to confirm (against dev's output) that both environments resolved to the same provider."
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
  description = "The pool's hosted sign-in hostname — the value the Google OAuth client's redirect URI needs (infra/modules/auth/README.md's ordering loop). In prod this is the custom domain itself (auth.<public_hostname>)."
  value       = module.auth.hosted_domain
}

output "topic_arn" {
  description = "ARN of the budget alerts SNS topic."
  value       = module.cost.topic_arn
}

# --- Prod only: the hosted zone (zone.tf) ----------------------------------
# Two consumers, named once here rather than split across comments:
# dev's environment root (hosted_zone_id, read as a variable there) and
# the maintainer (hosted_zone_name_servers, to point the domain
# registrar at this zone — infra/RUNBOOK.md, WP12, one-time step).

output "hosted_zone_id" {
  description = "Id of the shared Route 53 hosted zone this root owns (data-model.md's Environment table). Consumer: dev's environment root, as its hosted_zone_id variable's value."
  value       = aws_route53_zone.shared.zone_id
}

output "hosted_zone_name_servers" {
  description = "Name servers for the shared hosted zone. Consumer: the maintainer, to point the domain registrar (Porkbun, ARCHITECTURE §20.3) at this zone — a one-time manual step, not something this mission automates."
  value       = aws_route53_zone.shared.name_servers
}
