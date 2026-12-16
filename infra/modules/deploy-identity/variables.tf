# variables.tf — every input this module needs to build the trust
# policy and the permission policy from data, never a literal (C-005).
# WP09 is the only caller; the real repository, ARNs and account id
# never appear in this directory (this module's own test fixtures use
# "example-owner/example-repo" and the reserved 000000000000 account id).

variable "name_prefix" {
  type        = string
  description = "Resource name prefix for this environment (tl-dev or tl-prod), per the modules convention."
}

variable "tags" {
  type        = map(string)
  description = "Tags carrying at minimum the environment and the mission that created it, applied to the OIDC provider (when this call creates one) and the deploy role."
  default     = {}
}

# --- OIDC provider create-or-consume switch (T033) --------------------------

variable "create_oidc_provider" {
  type        = bool
  description = "Whether THIS call creates the account-wide GitHub OIDC provider (true) or looks up the one the other environment's call already created, by its well-known url (false). The provider is account-wide and both environments share one account (C-003), so exactly one of the two calls must set this true. In this mission's layout, prod creates it and dev consumes it — mirroring the hosted-zone asymmetry in infra/modules/site. Apply-order consequence: whichever call sets this true must apply before the call that sets it false, the one time this resource does not already exist (README.md's \"Apply order\" section; WP12's runbook)."
}

# --- The repository and the allowed identity (T034) -------------------------

variable "github_repository" {
  type        = string
  description = "\"<owner>/<repo>\" this role's trust policy pins in its subject condition — the whole security boundary this module exists for. Validated against a closed character set that cannot contain \"*\" or any other glob character, so a wildcard repository input is rejected by this module's OWN validation rather than trusted from the caller (T036). GitHub's immutable subject form, \"<owner>@<owner-id>/<repo>@<repo-id>\" (digits only after each @), is accepted: a repository with use_immutable_subject on sends it in the OIDC sub claim, and the trust policy must match it exactly."

  validation {
    condition     = can(regex("^[A-Za-z0-9._-]+(@[0-9]+)?/[A-Za-z0-9._-]+(@[0-9]+)?$", var.github_repository))
    error_message = "github_repository must look like \"<owner>/<repo>\" (or GitHub's immutable form \"<owner>@<id>/<repo>@<id>\") using only letters, digits, \".\", \"_\" and \"-\" — no \"*\" or any other glob character. A wildcard here would let any fork or repository assume this role."
  }
}

variable "deploy_ref" {
  type        = string
  description = "Full git ref (e.g. \"refs/heads/main\") this environment's deploy job runs from when it does NOT target a protected GitHub Environment — dev's shape (FR-014: merges to the main line deploy automatically). Mutually exclusive with github_environment: set this for dev, leave null for prod. Must be null exactly when github_environment is set, and vice versa."
  default     = null

  validation {
    condition     = var.deploy_ref == null || can(regex("^refs/(heads|tags)/[A-Za-z0-9._/-]+$", var.deploy_ref))
    error_message = "deploy_ref must be null or a full ref under refs/heads/ or refs/tags/, with no \"*\" or other glob character."
  }

  validation {
    condition     = (var.deploy_ref == null) != (var.github_environment == null)
    error_message = "exactly one of deploy_ref or github_environment must be set — dev pins a ref directly (no environment gate), prod pins the protected environment instead (see github_environment's description for why the two are not combined in one subject)."
  }
}

variable "github_environment" {
  type        = string
  description = "Name of the protected GitHub Environment (e.g. \"production\") this environment's deploy job targets, with required reviewers configured in GitHub itself (not Terraform-managed — GitHub Environment protection rules have no resource in the AWS provider). Prod's shape (FR-014: a release tag AND explicit approval). When set, the role's subject condition switches to GitHub's environment-based \"sub\" shape (repo:<repo>:environment:<name>) instead of the ref-based shape, which is what makes the approval gate part of the identity rather than only part of the workflow YAML (main.tf's \"The subject condition\" section) — losing this input for prod, or combining a tag pattern into the subject instead of this, is the one-line change that would let a tag push alone assume the role with no approval. Mutually exclusive with deploy_ref."
  default     = null

  validation {
    condition     = var.github_environment == null || can(regex("^[A-Za-z0-9._-]+$", var.github_environment))
    error_message = "github_environment must be null or use only letters, digits, \".\", \"_\" and \"-\" — no \"*\" or other glob character."
  }

  validation {
    condition     = (var.github_environment == null) == (var.allowed_tag_ref_pattern == null)
    error_message = "github_environment and allowed_tag_ref_pattern must travel together — the environment segment alone says nothing about which ref triggered the run, and the tag pattern alone would skip the approval gate (main.tf's \"The subject condition\" section)."
  }
}

variable "allowed_tag_ref_pattern" {
  type        = string
  description = "StringLike pattern matched against the OIDC token's standalone \"ref\" claim (token.actions.githubusercontent.com:ref) — a claim GitHub's token always carries, independent of the \"sub\" shape, which is what lets prod's trust policy pin both the protected environment (via sub, StringEquals) and this tag pattern (via ref, StringLike) at once. Set only together with github_environment (prod); null for dev. Use the narrowest form the release process actually needs — e.g. \"refs/tags/v*\" matches refs/tags/v1.2.3 and refs/tags/v2.0.0; it does NOT match refs/heads/v1.2.3 (a branch literally named like a tag — the ref TYPE, refs/heads/ vs refs/tags/, is part of the full ref string GitHub reports, so a branch can never satisfy a refs/tags/ pattern regardless of what it is named) and does NOT match refs/tags/release-1 (no \"v\" prefix). Must start with \"refs/tags/\" so this pattern can never accidentally reach into refs/heads/."
  default     = null

  validation {
    condition     = var.allowed_tag_ref_pattern == null || startswith(var.allowed_tag_ref_pattern, "refs/tags/")
    error_message = "allowed_tag_ref_pattern must be null or start with \"refs/tags/\" — this role deploys from release tags, never from a branch ref."
  }
}

variable "max_session_duration" {
  type        = number
  description = "Ceiling, in seconds, on how long an assumed session may last. AWS enforces a floor of 3600 (one hour) at the IAM role level — there is no way to configure this resource below that — so 3600 is this module's default, the shortest this layer can express. WP10's workflow requests a shorter actual duration per run (e.g. 900 seconds) from within this ceiling; this input only bounds what the workflow could ever ask for."
  default     = 3600

  validation {
    condition     = var.max_session_duration >= 3600 && var.max_session_duration <= 43200
    error_message = "max_session_duration must be between 3600 (AWS's floor) and 43200 (AWS's ceiling) seconds."
  }
}

# --- What a deploy may touch (T035) -----------------------------------------

variable "api_function_arn" {
  type        = string
  description = "ARN of WP03's api Lambda function. The deploy role may update and publish its code, nothing else."
}

variable "mcp_function_arn" {
  type        = string
  description = "ARN of WP03's mcp Lambda function. The deploy role may update and publish its code, nothing else."
}

variable "ingest_function_arn" {
  type        = string
  description = "ARN of WP04's ingest Lambda function. The deploy role may update and publish its code, nothing else."
}

variable "sitestats_function_arn" {
  type        = string
  description = "ARN of the sitestats Lambda function (the daily site-log summary, v1-24). The deploy role may update and publish its code, nothing else."
}

variable "airank_function_arn" {
  type        = string
  description = "ARN of the airank Lambda function (the api artifact in ranking mode, v0-42). The deploy role may update and publish its code, nothing else."
}

variable "database_url_direct_parameter_arn" {
  type        = string
  description = "ARN of the SSM parameter holding the DIRECT, UNPOOLED Neon connection string — conventionally /techlatam/<env>/database_url_direct (research.md R7, corrected) — read by the migration step only, because transaction-mode pooling drops session-scoped state and breaks schema migrations. This is the ONLY parameter this role may read: the pooled connection string is deliberately not an input here, because the application reads it through its own execution role, never through this deploy role (iam.tf's \"ReadDeployParameters\" statement). This exact parameter name is a three-place coupling (this ARN, WP10's workflow, WP12's runbook); see iam.tf's \"ReadDeployParameters\" statement."
}

variable "kms_key_arn" {
  type        = string
  description = "KMS key ARN the SecureString parameter above uses, only if an explicit (non-AWS-managed) key is in play. Null grants no kms:Decrypt statement."
  default     = null
}

variable "site_bucket_arn" {
  type        = string
  description = "ARN of WP06's site bucket. The deploy role may upload, delete and list objects in this bucket, nothing else."
}

variable "distribution_arn" {
  type        = string
  description = "ARN of WP06's CloudFront distribution in front of the site bucket. The deploy role may create an invalidation on it, nothing else."
}

variable "state_bucket_arn" {
  type        = string
  description = "ARN of the Terraform state bucket (research.md R8), if available as an input. When set, an explicit Deny on every s3 action against this bucket is added to the permission policy (T035 step 4) — belt-and-braces on the one resource whose compromise would undo every other control in this mission. When null, no Deny is added and README.md says why, rather than this module guessing a bucket name."
  default     = null
}
