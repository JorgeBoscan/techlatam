# variables.tf — inputs the follow-on infrastructure mission will supply
# (prod environment)
#
# Every variable has a type and a description (infra/AGENTS.md). Fake
# example values live in /infra/example.tfvars; real values live in the
# private data repository or GitHub environment variables, never here.

variable "environment" {
  type        = string
  description = "Deployment environment name; selects the tl-<environment>-* resource name prefix (ARCHITECTURE §20.5)."
  default     = "prod"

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

# The following three variables are not yet referenced by any resource,
# because this work package declares none (see versions.tf). tflint's
# terraform_unused_declarations rule cannot distinguish "unused because
# forgotten" from "unused because nothing has been built yet", so each is
# annotated below rather than left to fail a rule this resource-free module
# cannot otherwise satisfy (infra/.tflint.hcl is not owned by this work
# package and is not edited to work around this).

# Reserved for the website/API CloudFront distribution and Route 53 record
# the infrastructure mission will add (ARCHITECTURE §12); no resource
# exists yet to consume it.
# tflint-ignore: terraform_unused_declarations # declared per T043 step 1; no resource consumes this yet (ARCHITECTURE section 12)
variable "domain_name" {
  type        = string
  description = "Public domain name for this environment's website and API, e.g. dev.techlatam.dev. Real value lives in prod.tfvars (private data repo) or a GitHub environment variable."
}

# Reserved for the budget alarm and kill-switch notifications the
# infrastructure mission will add (ARCHITECTURE §20.4); no resource exists
# yet to consume it.
# tflint-ignore: terraform_unused_declarations # declared per T043 step 1; no resource consumes this yet (ARCHITECTURE section 20.4)
variable "alert_email" {
  type        = string
  description = "Email address that receives budget-alarm and kill-switch notifications. Real value lives in prod.tfvars (private data repo) or a GitHub environment variable."
}

# Reserved for the Neon provider data source the infrastructure mission
# will add (ARCHITECTURE §20.3); no resource exists yet to consume it.
# tflint-ignore: terraform_unused_declarations # declared per T043 step 1; no resource consumes this yet (ARCHITECTURE section 20.3)
variable "neon_project_id" {
  type        = string
  description = "Identifier of the existing Neon project (created manually with Postgres 17 selected explicitly — see /infra/README.md). This mission does not create the project."
}
