# outputs.tf — values WP08's deploy role and WP03's function roles can
# reference to grant exactly-scoped read access to the parameters this
# module names (FR-010).
#
# Never output a parameter value, a connection string, a host or a
# password (C-006): a caller that needs one reads the parameter itself, it
# does not receive it as an output. The ARNs below are built from the
# parameter's name, the looked-up region and the looked-up account (main.tf);
# this module never reads a parameter, so no value can reach Terraform state.

output "neon_branch_id" {
  description = "Identifier of the Neon database branch this module call adopted (the branch named by neon_branch_name)."
  value       = neon_branch.this.id
}

output "neon_api_key_parameter_arn" {
  description = "ARN of the SSM parameter holding the Neon API key. Grant read access to exactly this ARN — never its value."
  value       = local.parameter_arns["neon_api_key"]
}

output "database_url_parameter_arn" {
  description = "ARN of the SSM parameter holding the pooled Neon connection string, for the runtime's connections (ARCHITECTURE §1 requires Neon's pooler; nothing stays running between requests). Grant read access to exactly this ARN — never its value."
  value       = local.parameter_arns["database_url"]
}

output "database_url_direct_parameter_arn" {
  description = "ARN of the SSM parameter holding the direct (unpooled) Neon connection string, for migrations only (research.md R7). Grant read access to exactly this ARN — never its value — and never to a Lambda execution role: a runtime role that can read the direct string will eventually use it, and the resulting connection exhaustion arrives as an intermittent production fault rather than an obvious misconfiguration. The only legitimate consumer is the deploy role in infra/modules/deploy-identity."
  value       = local.parameter_arns["database_url_direct"]
}

output "model_provider_api_key_parameter_arn" {
  description = "ARN of the SSM parameter holding the model provider (OpenRouter) API key. Grant read access to exactly this ARN — never its value."
  value       = local.parameter_arns["model_provider_api_key"]
}

output "admin_totp_key_parameter_arn" {
  description = "ARN of the SSM parameter holding the admin second-factor sealing key (admin-totp 1.4.0). Grant read access to exactly this ARN — never its value."
  value       = local.parameter_arns["admin_totp_key"]
}

output "ai_subject_key_secret_parameter_arn" {
  description = "ARN of the SSM parameter holding the AI subject-key secret (v0-42). Grant read access to exactly this ARN — never its value."
  value       = local.parameter_arns["ai_subject_key_secret"]
}
