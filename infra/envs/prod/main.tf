# main.tf — provider wiring and shared locals (prod environment)
#
# This file is intentionally resource-free: it only configures providers,
# declares locals and points at the ARCHITECTURE sections the follow-on
# infrastructure mission will implement. A `provider` block and a `locals`
# block are configuration, not resources — see the work package note at the
# top of versions.tf.

# Default provider: every regional service (Lambda, SSM, Secrets Manager,
# Cognito, SES, ...) runs in us-east-2. On this AWS account type, an
# AWS-managed SCP (`UsEast1Partitional`) denies regional services in
# us-east-1 outright, so anything that isn't global/edge must be
# provisioned here (ARCHITECTURE §2).
provider "aws" {
  region = var.aws_region
}

# Aliased provider: only the global/edge services that *require* us-east-1
# — ACM certificates for CloudFront, CloudFront itself, Route 53, WAF — use
# this alias. Everything else uses the default provider above. Getting this
# split wrong surfaces later as a confusing SCP permissions failure, which
# is why it is declared and explained here before any resource exists. No
# resource references this alias yet, because this work package declares
# none (see versions.tf); tflint-ignore below is that, not a dead config.
# tflint-ignore: terraform_unused_declarations # declared per T042 step 3; no resource consumes this alias until the infrastructure mission (ARCHITECTURE section 2)
provider "aws" {
  alias  = "us_east_1"
  region = "us-east-1"
}

provider "neon" {
  # The API key is read from the NEON_API_KEY environment variable by the
  # provider itself; it is never passed as a literal here (infra/AGENTS.md:
  # nothing private in this folder).
}

locals {
  # Every resource name the infrastructure mission creates carries this
  # prefix (ARCHITECTURE §20.5): tl-dev-* here, tl-prod-* in envs/prod.
  name_prefix = "tl-${var.environment}"
}

# Follow-on work for the infrastructure mission (none of it belongs here):
#   - ARCHITECTURE §12: Lambda + API Gateway + CloudFront for the API/website
#   - ARCHITECTURE §20.3: Cognito user pool with Google as an identity provider
#   - ARCHITECTURE §20.4: budget alarms and the kill switch
#   - ARCHITECTURE §20.5: the Neon project and its dev/main branches
