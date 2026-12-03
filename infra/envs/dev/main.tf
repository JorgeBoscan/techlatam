# main.tf — provider wiring and shared locals (dev environment)
#
# This file is intentionally resource-free: it only configures providers
# and declares locals every module call in modules.tf reads. A `provider`
# block and a `locals` block are configuration, not resources — see the
# work package note at the top of versions.tf.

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
# split wrong surfaces later as a confusing SCP permissions failure.
# Passed explicitly into the two module calls that declare
# configuration_aliases for it (C-009) — modules.tf's "auth" and "site"
# calls, and only those two; see each call's own comment.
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

  # Tags every module call passes through (modules/README.md's Tagging
  # section: "at minimum the environment and the mission that created
  # it"), matching the shape every module's own *.tftest.hcl fixture
  # already asserts against.
  tags = {
    environment = var.environment
    mission     = "v0-07-aws-deployment"
  }

  # api.<host> / mcp.<host> — the two regional custom domains WP03's api
  # module and WP06's site module both need, composed once here so
  # neither value is a literal duplicated in two places (modules.tf
  # passes the same local to both module calls).
  api_domain_name = "api.${var.public_hostname}"
  mcp_domain_name = "mcp.${var.public_hostname}"
}

# All seven modules are wired in modules.tf, in the fixed order prod
# mirrors exactly (infra/envs/parity-check.sh checks this): data, auth,
# cost, api, ingest, site, deploy-identity. This file stays
# resource-free on purpose (provider wiring and locals only) — see the
# comment above provider "aws" for why a provider/locals block here is
# configuration, not a resource.
