# outputs.tf — values WP08's deploy role and WP03's function roles can
# reference to grant exactly-scoped read access to the parameters this
# module names (FR-010).
#
# Never output a parameter value, a connection string, a host or a
# password (C-006): a caller that needs one reads the same parameter this
# module read, it does not receive it as an output. No output below
# references a data source's `.value` attribute — doing so fails planning
# outright unless marked `sensitive = true` (Terraform's own sensitivity
# propagation, verified by hand for WP02; see README.md). Never read
# `insecure_value` either: the AWS provider never marks it sensitive, so
# that guard would not catch it.

output "neon_branch_id" {
  description = "Identifier of the Neon database branch this module call adopted (the branch named by neon_branch_name)."
  value       = neon_branch.this.id
}

output "neon_api_key_parameter_arn" {
  description = "ARN of the SSM parameter holding the Neon API key. Grant read access to exactly this ARN — never its value."
  value       = data.aws_ssm_parameter.neon_api_key.arn
}

output "database_url_parameter_arn" {
  description = "ARN of the SSM parameter holding the pooled Neon connection string, for the runtime's connections (ARCHITECTURE §1 requires Neon's pooler; nothing stays running between requests). Grant read access to exactly this ARN — never its value."
  value       = data.aws_ssm_parameter.database_url.arn
}

output "database_url_direct_parameter_arn" {
  description = "ARN of the SSM parameter holding the direct (unpooled) Neon connection string, for migrations only (research.md R7). Grant read access to exactly this ARN — never its value — and never to a Lambda execution role: a runtime role that can read the direct string will eventually use it, and the resulting connection exhaustion arrives as an intermittent production fault rather than an obvious misconfiguration. The only legitimate consumer is the deploy role in infra/modules/deploy-identity."
  value       = data.aws_ssm_parameter.database_url_direct.arn
}

output "model_provider_api_key_parameter_arn" {
  description = "ARN of the SSM parameter holding the model provider (OpenRouter) API key. Grant read access to exactly this ARN — never its value."
  value       = data.aws_ssm_parameter.model_provider_api_key.arn
}
