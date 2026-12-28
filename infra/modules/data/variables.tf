# variables.tf — inputs for adopting the existing Neon project and reading
# its parameters (data module)
#
# Each environment's Neon project, its branch ("production" in prod, the root
# branch of dev's own project in dev, v1-77) and its pooled endpoint already
# exist (ARCHITECTURE §20.5). This module cannot create
# any of them (C-011): every identifier below is an import target or a
# parameter path, never a value this module decides for itself.

variable "neon_project_id" {
  type        = string
  description = "Identifier of the existing Neon project. This module adopts it by `import`; it has no resource type capable of creating a project."
}

variable "neon_branch_name" {
  type        = string
  description = "Name of the Neon database branch this module call adopts (ARCHITECTURE §20.5): \"production\" for prod, the root branch of prod's project; for dev, the root branch of dev's own project (v1-77), \"dev\" once renamed in the console or \"main\" as Neon's API and CLI name it."

  # "production" is prod's alone: it is the one name that would let a dev call
  # pointed at the wrong ids adopt prod's live branch.
  validation {
    condition     = var.env == "prod" ? var.neon_branch_name == "production" : contains(["dev", "main"], var.neon_branch_name)
    error_message = "neon_branch_name must be \"production\" in prod, and \"dev\" or \"main\" in dev — any other value would adopt the wrong branch or plan to create a new one."
  }
}

variable "neon_branch_id" {
  type        = string
  description = "Identifier of the existing database branch named by neon_branch_name; part of the import target for the adopted branch and its pooled endpoint."
}

variable "neon_endpoint_id" {
  type        = string
  description = "Identifier of the existing primary compute endpoint on the adopted branch (reachable through its pooler host); part of the import target for the adopted endpoint."
}

variable "env" {
  type        = string
  description = "Deployment environment name used to compose the /techlatam/<env>/... parameter paths this module reads (distinct from neon_branch_name, whose prod value is \"production\" rather than \"prod\")."

  validation {
    condition     = contains(["dev", "prod"], var.env)
    error_message = "env must be \"dev\" or \"prod\"."
  }
}

variable "neon_api_key_parameter_name" {
  type        = string
  description = "SSM parameter name holding the Neon API key. Null adopts the documented default, /techlatam/<env>/neon_api_key (data-model.md Stored parameter table)."
  default     = null
}

variable "database_url_parameter_name" {
  type        = string
  description = "SSM parameter name holding the pooled Neon connection string, for the application's runtime connections (ARCHITECTURE §1 requires Neon's pooler; nothing stays running between requests). Null adopts the documented default, /techlatam/<env>/database_url. This module builds the parameter's ARN from this name and never reads its value (C-006)."
  default     = null
}

variable "database_url_direct_parameter_name" {
  type        = string
  description = "SSM parameter name holding the direct (unpooled) Neon connection string, for migrations only (research.md R7: goose's session-level work, including advisory locks, is not reliable through a transaction-mode pooler). Null adopts the documented default, /techlatam/<env>/database_url_direct. This module builds the parameter's ARN from this name and never reads its value (C-006). No Lambda execution role may be granted this ARN — a runtime role that can read it will eventually use it, and the resulting connection exhaustion arrives as an intermittent production fault rather than an obvious misconfiguration. The only legitimate consumer is the deploy role in infra/modules/deploy-identity."
  default     = null
}

variable "model_provider_api_key_parameter_name" {
  type        = string
  description = "SSM parameter name holding the model provider (OpenRouter) API key. Null adopts the documented default, /techlatam/<env>/openrouter_api_key."
  default     = null
}

variable "admin_totp_key_parameter_name" {
  type        = string
  description = "SSM parameter name holding the admin second-factor key (the AES-256 key that seals each admin's TOTP secret, admin-totp 1.4.0). Stored by hand, never by Terraform. Null adopts the documented default, /techlatam/<env>/admin_totp_key."
  default     = null
}

variable "ai_subject_key_secret_parameter_name" {
  type        = string
  description = "SSM parameter name holding the AI subject-key secret (the HMAC key that counts AI runs per person, v0-42). Stored by hand, never by Terraform. Null adopts the documented default, /techlatam/<env>/ai_subject_key_secret."
  default     = null
}

# name_prefix and tags are part of every module's input surface
# (infra/modules/README.md: naming and tagging conventions), kept here for
# a consistent call signature across all seven modules even though no
# resource in this directory consumes either: Neon's project, branch and
# endpoint resource types have no `tags` attribute and no name this module
# prefixes (the branch's name is neon_branch_name, not a prefixed string).
# tflint-ignore: terraform_unused_declarations # per WP02 T005 step 1 (modules/README.md naming/tagging convention); no Neon resource type takes a name_prefix or tags argument
variable "name_prefix" {
  type        = string
  description = "Resource name prefix for this environment (tl-dev or tl-prod), per the modules convention. Unused in this module: no Neon resource type accepts a prefixed name."
}

# tflint-ignore: terraform_unused_declarations # per WP02 T005 step 1 (modules/README.md naming/tagging convention); no Neon resource type takes a tags argument
variable "tags" {
  type        = map(string)
  description = "Tags carrying at minimum the environment and the mission that created it, per the modules convention. Unused in this module: no Neon resource type accepts a tags argument."
  default     = {}
}
