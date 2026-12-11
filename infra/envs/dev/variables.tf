# variables.tf — identity, DNS and deploy-identity inputs (dev
# environment). Limits (concurrency, throttling, retention, memory,
# timeout, schedule, budget) live in variables_limits.tf — split once
# this file reached NFR-008's 200-line ceiling, the same move
# infra/modules/README.md's Size section sanctions for a module file.
#
# Every variable has a type and a description (infra/AGENTS.md). Fake
# example values live in /infra/example.tfvars; real values live in the
# private data repository or GitHub environment variables, never here
# (C-005).

variable "environment" {
  type        = string
  description = "Deployment environment name; selects the tl-<environment>-* resource name prefix (ARCHITECTURE §20.5)."
  default     = "dev"

  validation {
    condition     = contains(["dev", "prod"], var.environment)
    error_message = "environment must be \"dev\" or \"prod\"."
  }
}

variable "aws_region" {
  type        = string
  description = "AWS region for regional services. Fixed to us-east-2: an AWS-managed SCP (UsEast1Partitional) denies regional services in us-east-1 on this account type (ARCHITECTURE §2)."
  default     = "us-east-2"

  validation {
    condition     = var.aws_region == "us-east-2"
    error_message = "aws_region must be \"us-east-2\" — the SCP on this account denies regional services in us-east-1."
  }
}

# --- DNS and hostnames (data-model.md's Environment table) ----------------

variable "public_hostname" {
  type        = string
  description = "This environment's own site hostname, e.g. dev.techlatam.dev (data-model.md's Environment table). Composes api.<host>, mcp.<host> and, in prod, auth.<host> as locals in main.tf. Never a literal here (C-005); real value lives in the private data repository or a GitHub environment variable."

  validation {
    condition     = can(regex("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$", var.public_hostname))
    error_message = "public_hostname must be a valid DNS hostname with no scheme and no trailing slash (e.g. dev.techlatam.dev)."
  }
}

variable "hosted_zone_id" {
  type        = string
  description = "Id of the shared Route 53 hosted zone every DNS record in this mission is created in. Dev's half of the hosted-zone ownership asymmetry (data-model.md's Environment table): prod's environment root owns the zone (an aws_route53_zone resource in infra/envs/prod/zone.tf) and outputs its id; dev reads the same id here, supplied via tfvars — never created in this root. Apply-order consequence: prod's zone must exist before dev's first apply (infra/RUNBOOK.md, WP12). This variable exists only in dev's variables.tf; prod declares no equivalent, because prod creates the zone instead of reading its id (infra/envs/parity-check.sh documents this exact asymmetry by name, not as drift)."

  validation {
    condition     = can(regex("^Z[A-Z0-9]+$", var.hosted_zone_id))
    error_message = "hosted_zone_id must look like a Route 53 hosted zone id (starts with \"Z\", e.g. Z1D633PJN98FT9)."
  }
}

# --- Cost (infra/modules/cost) ---------------------------------------------

variable "alert_email" {
  type        = string
  description = "Email address that receives budget-alarm notifications (infra/modules/cost). Real value lives in the private data repository or a GitHub environment variable; this folder only ever sees alerts@example.invalid (C-005)."

  validation {
    condition     = can(regex("^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$", var.alert_email))
    error_message = "alert_email must look like an email address (local@domain.tld)."
  }
}

# --- Neon (infra/modules/data) ---------------------------------------------

variable "neon_project_id" {
  type        = string
  description = "Identifier of the existing Neon project (created manually with Postgres 18.7 selected explicitly — see /infra/README.md). This mission does not create the project; infra/modules/data adopts it by import."
}

variable "neon_branch_id" {
  type        = string
  description = "Identifier of the existing Neon database branch this environment adopts (infra/modules/data's import target). Dev's own dev branch id — never prod's."
}

variable "neon_endpoint_id" {
  type        = string
  description = "Identifier of the existing primary compute endpoint on the adopted Neon branch (infra/modules/data's import target)."
}

variable "neon_branch_name" {
  type        = string
  description = "Name of the Neon branch infra/modules/data adopts: \"dev\" here, \"production\" in prod (data-model.md's Environment table — \"Database branch\" row). docs/ARCHITECTURE.md §20.5 calls prod's branch \"main\"; data-model.md and infra/modules/data's own validation both say \"production\" — this is a documentation inconsistency to raise with the maintainer, not something this root resolves silently (data-model.md is this work package's source of truth per its own brief)."
  default     = "dev"

  validation {
    condition     = contains(["dev", "production"], var.neon_branch_name)
    error_message = "neon_branch_name must be \"dev\" or \"production\" — infra/modules/data's own validation accepts no other value."
  }
}

# --- Deploy identity (infra/modules/deploy-identity) -----------------------

variable "github_repository" {
  type        = string
  description = "\"<owner>/<repo>\" this environment's deploy role trusts (infra/modules/deploy-identity's whole security boundary). Never a literal here (C-005); example.tfvars uses example-owner/example-repo. GitHub's immutable subject form, \"<owner>@<owner-id>/<repo>@<repo-id>\" (digits only after each @), is accepted: a repository with use_immutable_subject on sends it in the OIDC sub claim, and the trust policy must match it exactly."

  validation {
    condition     = can(regex("^[A-Za-z0-9._-]+(@[0-9]+)?/[A-Za-z0-9._-]+(@[0-9]+)?$", var.github_repository))
    error_message = "github_repository must look like \"<owner>/<repo>\" (or GitHub's immutable form \"<owner>@<id>/<repo>@<id>\") using only letters, digits, \".\", \"_\" and \"-\" — no \"*\" or other glob character."
  }
}

variable "deploy_ref" {
  type        = string
  description = "Dev's shape of infra/modules/deploy-identity's subject condition: the full git ref its deploy job runs from with no protected-environment gate (FR-014: dev deploys on every merge to main). Null in prod, which uses github_environment instead — the two are mutually exclusive (infra/modules/deploy-identity's own validation)."
  default     = "refs/heads/main"

  validation {
    condition     = var.deploy_ref == null || can(regex("^refs/(heads|tags)/[A-Za-z0-9._/-]+$", var.deploy_ref))
    error_message = "deploy_ref must be null or a full ref under refs/heads/ or refs/tags/."
  }
}

variable "github_environment" {
  type        = string
  description = "Prod's shape of infra/modules/deploy-identity's subject condition: the protected GitHub Environment name its deploy job targets (FR-014: a release tag and explicit approval). Null in dev, which uses deploy_ref instead."
  default     = null
}

variable "allowed_tag_ref_pattern" {
  type        = string
  description = "Prod-only StringLike pattern for infra/modules/deploy-identity's tag-ref condition (e.g. refs/tags/v*). Must travel with github_environment; null in dev."
  default     = null
}

variable "web_adapter_layer_arn" {
  type        = string
  description = "Version-pinned ARN of the AWS-published Lambda Web Adapter layer, arm64 build, for us-east-2 (infra/modules/api/README.md). Account 753240598075 is AWS's own published account for this layer — public and documented, not a leaked identifier (C-005) — so, unlike every other no-default input in this file, a real value is safe to default here. Same value in both environments; bump only deliberately, reviewed like a provider upgrade (research.md's Supply chain section)."
  default     = "arn:aws:lambda:us-east-2:753240598075:layer:LambdaAdapterLayerArm64:30"

  validation {
    condition     = can(regex("^arn:aws:lambda:[a-z0-9-]+:753240598075:layer:[A-Za-z0-9_-]+:[0-9]+$", var.web_adapter_layer_arn))
    error_message = "web_adapter_layer_arn must be a layer ARN published by the AWS Lambda Web Adapter's publisher account (753240598075)."
  }
}

variable "state_bucket_arn" {
  type        = string
  description = "ARN of the Terraform state bucket (research.md R8), once bootstrapped by hand. When set, infra/modules/deploy-identity adds an explicit Deny on every s3 action against it to the deploy role's policy. Null (the default) adds no Deny — this mission's composition does not know the bootstrapped bucket's real ARN, so it is left for the maintainer to supply once that one-time step runs (infra/RUNBOOK.md, WP12), never guessed here."
  default     = null
}

# --- Settings refresh (v0-09, infra/modules/api) ------------------------------

variable "settings_repo" {
  type        = string
  description = "The private data repo the API's settings refresh reads, as owner/name. No default: set it in the environment's tfvars or as a GitHub environment variable, never from the data repo (FR-019)."
}

variable "settings_ref" {
  type        = string
  description = "The branch or tag of settings_repo the refresh reads."
  default     = "main"
}

variable "ingest_schedule_enabled" {
  type        = bool
  description = "Manual lever for the daily ingest: false sets the EventBridge schedule to DISABLED without destroying the function. The maintainer sets it in the private tfvars; not the spend kill switch (ARCHITECTURE §16). Default true leaves the schedule running."
  default     = true
}

variable "ai_provider_key_enabled" {
  type        = bool
  description = "Whether the API and airank functions may read the model provider (OpenRouter) key (v0-42, spec C-007). True in dev; false in prod until v1-01's abuse controls are merged, so AI stays off there. The key itself is never set here."
  default     = true
}
