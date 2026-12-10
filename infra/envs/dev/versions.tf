# versions.tf — Terraform and provider version pins (dev environment)
#
# Pinning a provider version here is NOT the same as declaring a resource:
# this file only states which Terraform and provider versions this
# environment is allowed to use. No resource block (`resource` + a type and
# a name) exists anywhere in this module (see main.tf). Upgrades to these
# pins come from Dependabot PRs only (infra/AGENTS.md), never a manual bump.

terraform {
  # Terraform version in local use and in CI (kitty-specs research.md R1).
  # Pins the minor so a later patch release can't silently change behaviour.
  required_version = "~> 1.17.2"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0" # exact pin; bump only via Dependabot
    }

    # The official Neon provider was still in beta as of November 2026
    # (ARCHITECTURE §20.1). Beta providers can change behaviour between
    # "patch" releases without the usual semver guarantees, so this pin
    # deserves a changelog read on every upgrade, not just a version bump.
    neon = {
      source  = "neondatabase/neon"
      version = "0.19.0-beta.4"
    }

    # Constraint 3: a third provider, added because this root now calls
    # infra/modules/api and infra/modules/ingest, both of which package
    # their inert placeholder Lambda artifact with archive_file
    # (research.md's Supply chain section). Terraform aggregates
    # required_providers across the whole configuration, so this pin
    # must mirror those modules' own exactly (NFR-006; not this work
    # package's to change independently of theirs). HashiCorp-signed,
    # takes no credential and no region.
    archive = {
      source  = "hashicorp/archive"
      version = "2.8.1"
    }

    # v0-39: generates the dev gate's browser password (dev_gate.tf). Dev
    # only: prod has no gate and so no random resource. HashiCorp-signed,
    # takes no credential and no region. Exact pin, like the others.
    random = {
      source  = "hashicorp/random"
      version = "3.9.1" # exact pin; bump only via Dependabot
    }
  }

  # Terraform state lives in a private, encrypted, versioned S3 bucket,
  # bootstrapped by hand (ARCHITECTURE §20.1, §20.3; research.md R8). The
  # bucket, key and region are partial configuration, supplied at
  # `terraform init` time with `-backend-config=...` flags (or a local,
  # gitignored backend.hcl — see the comment below), never hardcoded and
  # never committed here. Intended key for this environment:
  # envs/dev/terraform.tfstate (research.md R8; prod's own versions.tf
  # names envs/prod/terraform.tfstate — the two never share a key).
  #
  # use_lockfile = true enables Terraform's native S3 lock file (research
  # R8): no separate DynamoDB lock table exists anywhere in this mission,
  # deliberately — S3 now provides that capability natively, and a lock
  # table would be an extra resource for a capability already covered.
  #
  # No backend.hcl.example is committed in this directory: .gitignore (not
  # owned by this work package) does not yet have a rule excluding a real
  # backend.hcl from being committed by mistake (it covers *.tfstate*,
  # .terraform/ and *.tfvars, but not backend.hcl) — reported in this work
  # package's handover note rather than edited here. Until that gap is
  # closed, supply the bucket/key/region via -backend-config flags at
  # `terraform init` time instead of a file:
  #   terraform init \
  #     -backend-config="bucket=<the bootstrapped state bucket>" \
  #     -backend-config="key=envs/dev/terraform.tfstate" \
  #     -backend-config="region=us-east-2"
  backend "s3" {
    use_lockfile = true
  }
}
