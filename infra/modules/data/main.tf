# main.tf — Neon project/branch/endpoint adoption and the ARNs of the
# parameters that hold the secrets (data module)
#
# Pins match infra/envs/*/versions.tf exactly (NFR-006); not this work
# package's to change. Declared via required_providers only — no
# `provider` block — because the environment root configures providers
# and passes them into every module it calls (infra/modules/README.md).
# Kept in main.tf, not a separate versions.tf: the modules convention
# lists exactly five files per module, and this is not one of them.
terraform {
  required_version = "~> 1.17.2"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0" # exact pin; bump only via Dependabot
    }

    # Still beta as of November 2026 (ARCHITECTURE §20.1): an upgrade
    # deserves a changelog read, not just a version bump (see README.md).
    neon = {
      source  = "neondatabase/neon"
      version = "0.19.0-beta.4"
    }
  }
}

# This resource exists only to be imported (see imports.tf) — the Neon
# project it represents already exists (C-011). A `terraform plan` that
# proposes to CREATE this resource, rather than import it, means an
# identifier in imports.tf is wrong and must be fixed before anyone
# applies; see research.md R6 for why this cannot be proven offline.
#
# `prevent_destroy` stops a `terraform destroy` from taking the environment's
# project with it (one project per environment since v1-77).
resource "neon_project" "this" {
  lifecycle {
    prevent_destroy = true
  }
}

# Adopts this module call's branch ("production" in prod; "dev" or "main" in
# dev) inside the environment's project above. Like the project resource, this exists only to be
# imported (imports.tf); it is not created.
resource "neon_branch" "this" {
  project_id = var.neon_project_id
  name       = var.neon_branch_name
}

# Adopts the branch's primary (read/write) compute endpoint, whose
# `host_pooler` attribute is what serves pooled connections. Reading that
# attribute would put the pooled host in state-visible output territory,
# which is exactly what outputs.tf refuses to do (C-006).
resource "neon_endpoint" "this" {
  project_id = var.neon_project_id
  branch_id  = var.neon_branch_id
  type       = "read_write"
}

# The account and region the parameters live in. Neither is a secret and
# neither reads a parameter: both are answered by the provider's own
# credentials, so no account id is written in any file here.
data "aws_caller_identity" "current" {}

data "aws_region" "current" {}

locals {
  parameter_prefix = "/techlatam/${var.env}"

  # The five parameters this module names. Their VALUES are never read here:
  # a data source for an SSM parameter would decrypt the value and write it
  # into Terraform state, and Terraform only ever needs the ARN. The
  # application reads the value itself at runtime; the Neon provider reads its
  # API key from the NEON_API_KEY environment variable (infra/envs/*/main.tf),
  # never from a literal in this configuration.
  parameter_names = {
    neon_api_key           = coalesce(var.neon_api_key_parameter_name, "${local.parameter_prefix}/neon_api_key")
    database_url           = coalesce(var.database_url_parameter_name, "${local.parameter_prefix}/database_url")
    database_url_direct    = coalesce(var.database_url_direct_parameter_name, "${local.parameter_prefix}/database_url_direct")
    model_provider_api_key = coalesce(var.model_provider_api_key_parameter_name, "${local.parameter_prefix}/openrouter_api_key")
    ai_subject_key_secret  = coalesce(var.ai_subject_key_secret_parameter_name, "${local.parameter_prefix}/ai_subject_key_secret")
    admin_totp_key         = coalesce(var.admin_totp_key_parameter_name, "${local.parameter_prefix}/admin_totp_key")
  }

  # An SSM parameter ARN is arn:aws:ssm:<region>:<account>:parameter/<name>
  # where the name's own leading slash is not repeated, so a name given with
  # or without it gives the same ARN.
  parameter_arns = {
    for key, name in local.parameter_names :
    key => "arn:aws:ssm:${data.aws_region.current.region}:${data.aws_caller_identity.current.account_id}:parameter/${trimprefix(name, "/")}"
  }
}
