# main.tf — Neon project/branch/endpoint adoption and parameter reads
# (data module)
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
# `prevent_destroy` stops a `terraform destroy` in dev — the environment
# most likely to be destroyed deliberately — from taking the one shared
# project with it.
resource "neon_project" "this" {
  lifecycle {
    prevent_destroy = true
  }
}

# Adopts this module call's branch ("production" or "dev") inside the
# shared project above. Like the project resource, this exists only to be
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

locals {
  parameter_prefix = "/techlatam/${var.env}"
}

# None of the four data sources below ever read `insecure_value`: the AWS
# provider documents that attribute as never marked sensitive, unlike
# `value` (whose use in an unmarked output fails planning outright — proof
# recorded in the WP02 handover note, not reproducible here because a
# passing fixture cannot demonstrate a command that must fail). Reading
# `insecure_value` from a SecureString would bypass that guard entirely
# (C-006); do not add it.

# The Neon provider itself reads its API key from the NEON_API_KEY
# environment variable (infra/envs/*/main.tf), never from a literal in
# this configuration. This data source exists so WP08's deploy role and
# WP03's function roles can be granted read access to exactly this
# parameter's ARN (outputs.tf) — not to pass the key into the provider.
#
# This is a SecureString: its decrypted value lands in Terraform state,
# which is private and encrypted (ARCHITECTURE §20.1). No output below
# re-exposes it (C-006).
data "aws_ssm_parameter" "neon_api_key" {
  name            = coalesce(var.neon_api_key_parameter_name, "${local.parameter_prefix}/neon_api_key")
  with_decryption = true
}

# SecureString; its value lands in state for the same reason as above. The
# application reads this parameter itself at runtime — this data source
# only resolves its ARN for WP03's grant, and never re-exposes the value.
# Pooled — the runtime connection string (ARCHITECTURE §1).
data "aws_ssm_parameter" "database_url" {
  name            = coalesce(var.database_url_parameter_name, "${local.parameter_prefix}/database_url")
  with_decryption = true
}

# SecureString; its value lands in state for the same reason as above.
# Direct (unpooled) — migrations only (research.md R7). This data source
# only resolves its ARN for WP08's deploy-role grant; no Lambda execution
# role may be granted this ARN (outputs.tf).
data "aws_ssm_parameter" "database_url_direct" {
  name            = coalesce(var.database_url_direct_parameter_name, "${local.parameter_prefix}/database_url_direct")
  with_decryption = true
}

# SecureString; its value lands in state for the same reason as above.
data "aws_ssm_parameter" "model_provider_api_key" {
  name            = coalesce(var.model_provider_api_key_parameter_name, "${local.parameter_prefix}/openrouter_api_key")
  with_decryption = true
}
